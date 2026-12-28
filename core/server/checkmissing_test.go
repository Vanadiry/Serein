package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/progress"
)

func TestBuildMissingCheckList(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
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
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "t.toml"), []byte(tracker), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults(testWorkspaceID, "t", []checker.CheckResponse{
		{AppID: "hasresult", Platforms: map[string]checker.CheckPlatform{
			"windows": {LatestVersion: "1.0", URL: "https://example.com/a"},
		}},
		// 取消留下的空占位不算有结果
		{AppID: "placeholder", Platforms: map[string]checker.CheckPlatform{
			"windows": {CurrentVersion: "0.9", DownloadMethod: "browser"},
		}},
	})
	list, err := s.buildMissingCheckList()
	if err != nil {
		t.Fatal(err)
	}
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
	if out[0]["checkable"] != float64(3) {
		t.Fatalf("checkable count=%v", out[0]["checkable"])
	}
}

func TestBuildMissingCheckListIncludesFailed(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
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
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "t.toml"), []byte(tracker), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults(testWorkspaceID, "t", []checker.CheckResponse{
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
	s.mergeFailedState(testWorkspaceID, map[string][]string{"t": {"partial"}}, map[string][]string{"t": {"partial"}})
	list, err := s.buildMissingCheckList()
	if err != nil {
		t.Fatal(err)
	}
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
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "t.toml"),
		[]byte("[[tracker]]\napp_id = \"a\"\nplatforms = [\"windows\"]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	// 没有结果缓存，但执行过检查（即使取消/无结果）也应标记 checked
	s.markTrackersChecked([]checkAllTracker{{workspaceID: testWorkspaceID, id: "t"}})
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

func TestBuildFailedCheckListScoped(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	os.MkdirAll(filepath.Join(home, "rules", "src"), 0755)
	rule := func(id string) string {
		return `[info]
app_id = "` + id + `"
name = "` + id + `"
platforms = ["windows"]

[config]
type = "regex"
url = "https://example.com"
v_position = "v(\\d+(?:\\.\\d+)*)"
d_position = "(https://example\\.com/[^\"]+)"
`
	}
	for _, id := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(home, "rules", "src", id+".toml"), []byte(rule(id)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	t1 := "display_name = \"T1\"\n[[tracker]]\napp_id = \"a\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"b\"\nplatforms = [\"windows\"]\n"
	t2 := "display_name = \"T2\"\n[[tracker]]\napp_id = \"c\"\nplatforms = [\"windows\"]\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "t1.toml"), []byte(t1), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "t2.toml"), []byte(t2), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.mergeFailedState(testWorkspaceID, map[string][]string{"t1": {"a", "b"}, "t2": {"c"}}, map[string][]string{"t1": {"a"}, "t2": {"c"}})

	all, err := s.buildFailedCheckList(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("全部失败项应覆盖两个 Tracker: %+v", all)
	}
	if len(all[0].entries) != 1 || all[0].entries[0].AppID != "a" || all[1].entries[0].AppID != "c" {
		t.Fatalf("失败项内容异常: %+v", all)
	}
	onlyT2, err := s.buildFailedCheckList([]string{"t2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(onlyT2) != 1 || onlyT2[0].id != "t2" || len(onlyT2[0].entries) != 1 || onlyT2[0].entries[0].AppID != "c" {
		t.Fatalf("按 Tracker 过滤失败项异常: %+v", onlyT2)
	}
	onlyT1, err := s.buildFailedCheckList([]string{"t1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(onlyT1) != 1 || onlyT1[0].id != "t1" || len(onlyT1[0].entries) != 1 || onlyT1[0].entries[0].AppID != "a" {
		t.Fatalf("按 Tracker 过滤失败项异常: %+v", onlyT1)
	}
	if got := filterCheckListByTrackers(all, []string{"t2"}); len(got) != 1 || got[0].id != "t2" {
		t.Fatalf("filterCheckListByTrackers 异常: %+v", got)
	}
}

func TestCheckStateAllChecked(t *testing.T) {
	s := newTestServer(t.TempDir())
	state := func() bool {
		rec := httptest.NewRecorder()
		s.handleCheckState(rec, httptest.NewRequest("GET", "/api/check/state", nil))
		if rec.Code != 200 {
			t.Fatalf("code=%d", rec.Code)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		v, _ := out["all_checked"].(bool)
		return v
	}
	if state() {
		t.Fatal("初始 all_checked 应为 false")
	}
	// 执行过 scope=all 即进入全部模式，取消也不退回单 Tracker 模式
	p := progress.NewProgress(0)
	p.Cancel()
	s.runCheckAllAsync(nil, p, true, true, []string{testWorkspaceID})
	if !state() {
		t.Fatal("执行过 scope=all 应标记 all_checked")
	}
}

func TestHandleCheckScopedInvalidTrackerIDs(t *testing.T) {
	s := newTestServer(t.TempDir())
	for _, body := range []string{
		`{"scope":"missing","tracker_ids":["../bad"]}`,
		`{"scope":"failed","tracker_ids":["../bad"]}`,
	} {
		rec := httptest.NewRecorder()
		s.handleCheck(rec, httptest.NewRequest("POST", "/api/check", strings.NewReader(body)))
		if rec.Code != 400 {
			t.Fatalf("body=%s code=%d", body, rec.Code)
		}
	}
	// 没有失败项时 scope=failed 返回空任务而不是报错
	rec := httptest.NewRecorder()
	s.handleCheck(rec, httptest.NewRequest("POST", "/api/check", strings.NewReader(`{"scope":"failed"}`)))
	if rec.Code != 200 {
		t.Fatalf("scope=failed code=%d body=%s", rec.Code, rec.Body.String())
	}
}
