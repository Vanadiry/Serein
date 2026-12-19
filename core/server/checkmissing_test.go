package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/vanadiry/serein/core/checker"
)

func TestBuildMissingCheckList(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "tracker"), 0755)
	os.MkdirAll(filepath.Join(home, "rules", "src"), 0755)
	ruleTpl := func(id string, removed bool) string {
		status := ""
		if removed {
			status = `status = ["已移除", "removed"]` + "\n"
		}
		return `[info]
app_id = "` + id + `"
name = "` + id + `"
platforms = ["windows"]
` + status + `
[config]
type = "regex"
url = "https://example.com"
v_position = "v(\\d+(?:\\.\\d+)*)"
d_position = "(https://example\\.com/[^\"]+)"
`
	}
	for _, id := range []string{"hasresult", "missing", "removed"} {
		if err := os.WriteFile(filepath.Join(home, "rules", "src", id+".toml"), []byte(ruleTpl(id, id == "removed")), 0644); err != nil {
			t.Fatal(err)
		}
	}
	tracker := "display_name = \"T\"\n[[tracker]]\napp_id = \"hasresult\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"missing\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"removed\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"norule\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"placeholder\"\nplatforms = [\"windows\"]\n"
	if err := os.WriteFile(filepath.Join(home, "rules", "src", "placeholder.toml"), []byte(ruleTpl("placeholder", false)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "tracker", "t.toml"), []byte(tracker), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults("t", []checker.CheckResponse{
		{AppID: "hasresult", Platforms: map[string]checker.CheckPlatform{
			"windows": {LatestVersion: "1.0", URL: "https://example.com/a"},
		}},
		// 取消留下的空占位不算有结果
		{AppID: "placeholder", Platforms: map[string]checker.CheckPlatform{
			"windows": {CurrentVersion: "0.9", DownloadMethod: "browser"},
		}},
	})
	list := s.buildMissingCheckList()
	if len(list) != 1 || list[0].id != "t" {
		t.Fatalf("missing list=%+v", list)
	}
	if len(list[0].entries) != 2 {
		t.Fatalf("应包含 missing 与 placeholder，实际 %+v", list[0].entries)
	}
	// tracker/list/all 应返回相同的 missing 计数
	rec2 := httptest.NewRecorder()
	s.handleTrackerListAll(rec2, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	if rec2.Code != 200 {
		t.Fatalf("list all code=%d", rec2.Code)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0]["missing"] != float64(2) {
		t.Fatalf("missing count=%v", out)
	}
}

func TestBuildMissingCheckListIncludesFailed(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "tracker"), 0755)
	os.MkdirAll(filepath.Join(home, "rules", "src"), 0755)
	rule := func(id string) string {
		return `[info]
app_id = "` + id + `"
name = "` + id + `"
platforms = ["windows", "macos"]

[config]
type = "regex"
url = "https://example.com"
v_position = "v(\\d+(?:\\.\\d+)*)"
d_position = "(https://example\\.com/[^\"]+)"
`
	}
	for _, id := range []string{"errored", "partial", "ok"} {
		if err := os.WriteFile(filepath.Join(home, "rules", "src", id+".toml"), []byte(rule(id)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	tracker := "display_name = \"T\"\n[[tracker]]\napp_id = \"errored\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"partial\"\nplatforms = [\"windows\", \"macos\"]\n[[tracker]]\napp_id = \"ok\"\nplatforms = [\"windows\"]\n"
	if err := os.WriteFile(filepath.Join(home, "tracker", "t.toml"), []byte(tracker), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults("t", []checker.CheckResponse{
		// 只有错误、没有可用结果：算无结果
		{AppID: "errored", Platforms: map[string]checker.CheckPlatform{
			"windows": {Error: "请求失败"},
		}},
		// 部分平台有结果但整体被标记失败：也算无结果（失败项）
		{AppID: "partial", Platforms: map[string]checker.CheckPlatform{
			"windows": {LatestVersion: "1.0", URL: "https://example.com/a"},
			"macos":   {Error: "请求失败"},
		}},
		{AppID: "ok", Platforms: map[string]checker.CheckPlatform{
			"windows": {LatestVersion: "1.0", URL: "https://example.com/ok"},
		}},
	})
	s.mergeFailedState(map[string][]string{"t": {"partial"}}, map[string][]string{"t": {"partial"}})
	list := s.buildMissingCheckList()
	if len(list) != 1 || list[0].id != "t" {
		t.Fatalf("missing list=%+v", list)
	}
	got := make(map[string]bool, len(list[0].entries))
	for _, e := range list[0].entries {
		got[e.AppID] = true
	}
	if !got["errored"] || !got["partial"] || got["ok"] || len(got) != 2 {
		t.Fatalf("失败项应计入无结果，且成功项不应包含: %+v", got)
	}
	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0]["missing"] != float64(2) {
		t.Fatalf("missing count=%v", out)
	}
}

func TestTrackerListAllCheckedAfterCanceledRunWithoutResults(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "tracker"), 0755)
	if err := os.WriteFile(filepath.Join(home, "tracker", "t.toml"),
		[]byte("[[tracker]]\napp_id = \"a\"\nplatforms = [\"windows\"]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	// 没有结果缓存，但执行过检查（即使取消/无结果）也应标记 checked
	s.markTrackersChecked([]checkAllTracker{{id: "t"}})
	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0]["checked"] != true {
		t.Fatalf("执行过检查的 Tracker 应返回 checked=true: %v", out)
	}
}
