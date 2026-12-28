package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/progress"
	"github.com/vanadiry/serein/core/store"
)

// 错误必须随 done 事件返回，不另开接口、不写入结果缓存
func TestCheckErrorsRideOnDoneEvent(t *testing.T) {
	ce := &checkErrs{}
	tracker := "v-github"
	report := ce.scoped(tracker)
	report(CheckError{Name: "整条目失败", Message: "boom"})
	// 结果里的 per-platform 错误与告警也要收进来
	recordResultErrors(ce, nil, testWorkspaceID, "W", tracker, tracker, []checker.CheckResponse{{
		AppID: "HMCL", Name: "HMCL",
		Platforms: map[string]checker.CheckPlatform{
			"windows": {Error: "HTTP 500"},
			"macos":   {LatestVersion: "1.0", Warnings: []string{"未找到非预发布版本"}},
			"linux":   {LatestVersion: "1.0"},
		},
	}})

	p := progress.NewProgress(0)
	items := ce.snapshot()
	if items == nil {
		items = []CheckError{}
	}
	p.SetFinalEvent(map[string]any{"errors": items})
	p.Close()

	var done map[string]any
	raw := p.Replay()
	if raw == "" {
		t.Fatal("Replay 应返回结束事件")
	}
	if err := json.Unmarshal([]byte(raw), &done); err != nil {
		t.Fatal(err)
	}
	if done["step"] != "done" {
		t.Fatalf("不是 done 事件: %v", done)
	}
	if _, ok := done["cancelled"]; !ok {
		t.Error("cancelled 应由 Close 一并写入")
	}
	errs, _ := done["errors"].([]any)
	if len(errs) != 3 {
		t.Fatalf("done 应带 3 条错误，实际 %d: %v", len(errs), errs)
	}
	// 每条都要能定位到来源：Tracker + app
	for _, it := range errs {
		m := it.(map[string]any)
		if m["tracker"] != tracker {
			t.Errorf("缺少 Tracker 归属: %v", m)
		}
		if m["message"] == "" {
			t.Errorf("缺少错误内容: %v", m)
		}
	}
	// 断线重连靠的就是这条，payload 必须带上错误列表
	if !strings.Contains(raw, "errors") {
		t.Error("错误列表不在结束事件里，重连就拿不到了")
	}
}

// recordResultErrors 只把明确错误记为 failed，warnings 不算失败
func TestRecordResultErrorsCollectsFailedApps(t *testing.T) {
	ce := &checkErrs{}
	failed := &checkTargets{}
	recordResultErrors(ce, failed, testWorkspaceID, "W", "trk", "Tracker", []checker.CheckResponse{
		{AppID: "bad", Name: "Bad", Platforms: map[string]checker.CheckPlatform{
			"windows": {Error: "HTTP 500"},
			"macos":   {LatestVersion: "1"},
		}},
		{AppID: "warn", Name: "Warn", Platforms: map[string]checker.CheckPlatform{
			"windows": {LatestVersion: "1", Warnings: []string{"warning only"}},
		}},
	})
	got := failed.snapshot()
	if len(got[testWorkspaceID]) != 1 || len(got[testWorkspaceID]["trk"]) != 1 || got[testWorkspaceID]["trk"][0] != "bad" {
		t.Fatalf("failed 应只含 bad，实际 %v", got)
	}
	if len(ce.snapshot()) != 2 {
		t.Fatalf("错误与告警仍应展示，实际 %v", ce.snapshot())
	}
}

// 任务通过 task.report 上报失败时，应自动补齐 tracker_id / app_id 并记入 failed
func TestBuildCheckTasksReportCollectsFailed(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "rules", "test")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	body := `[info]
app_id = "a"
name = "A"
platforms = ["windows"]

[config]
type = "regex"
url = "https://example.com"
v_position = "(\\d+(?:\\.\\d+)*)"
d_position = "(https://example\\.com/[^\"]+)"
`
	if err := os.WriteFile(filepath.Join(dir, "r.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	ce := &checkErrs{}
	failed := &checkTargets{}
	tasks := s.buildCheckTasks([]checkAllTracker{{
		workspaceID: testWorkspaceID, workspaceName: "W", id: "trk", name: "Tracker", typ: "app",
		entries: []store.TrackerEntry{{AppID: "a"}},
	}}, ce, failed)
	if len(tasks) != 1 {
		t.Fatalf("tasks=%+v", tasks)
	}
	tasks[0].reportError(errors.New("boom"))
	got := failed.snapshot()
	if len(got[testWorkspaceID]["trk"]) != 1 || got[testWorkspaceID]["trk"][0] != "a" {
		t.Fatalf("failed 未记录任务失败: %v", got)
	}
	errs := ce.snapshot()
	if len(errs) != 1 || errs[0].Tracker != "Tracker" || errs[0].AppID != "a" {
		t.Fatalf("错误应补齐 Tracker/AppID: %+v", errs)
	}
}

func TestMergeFailedStatePreservesUnchecked(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.mergeFailedState(testWorkspaceID, map[string][]string{"t": {"a", "b"}}, map[string][]string{"t": {"b"}})
	got := s.getFailedState(testWorkspaceID)
	if len(got["t"]) != 1 || got["t"][0] != "b" {
		t.Fatalf("首次失败集合异常: %v", got)
	}
	// 只检查了 a 且成功：a 移出，未检查的 b 保留
	s.mergeFailedState(testWorkspaceID, map[string][]string{"t": {"a"}}, nil)
	got = s.getFailedState(testWorkspaceID)
	if len(got["t"]) != 1 || got["t"][0] != "b" {
		t.Fatalf("未检查的失败项不应被清除: %v", got)
	}
	// b 检查成功：全部清空
	s.mergeFailedState(testWorkspaceID, map[string][]string{"t": {"b"}}, nil)
	if got = s.getFailedState(testWorkspaceID); len(got) != 0 {
		t.Fatalf("全部成功后应清空: %v", got)
	}
}

func TestHandleTrackerListAllIncludesFailedState(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\n[[tracker]]\napp_id = \"b\"\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.mergeFailedState(testWorkspaceID, map[string][]string{"apps": {"a", "b"}}, map[string][]string{"apps": {"a"}})
	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	if rec.Code != 200 {
		t.Fatalf("code=%d", rec.Code)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	failed, _ := out[0]["failed"].([]any)
	if len(failed) != 1 || failed[0] != "a" {
		t.Fatalf("list/all failed=%v", out[0]["failed"])
	}
}

// Tracker 分组：scoped 绑定的名字不能被单条覆盖
func TestCheckErrsScopedTracker(t *testing.T) {
	ce := &checkErrs{}
	a := ce.scoped("Tracker A")
	b := ce.scoped("Tracker B")
	a(CheckError{Message: "1"})
	b(CheckError{Message: "2"})
	a(CheckError{Message: "3"})
	items := ce.snapshot()
	if len(items) != 3 {
		t.Fatalf("应有 3 条: %+v", items)
	}
	got := map[string]int{}
	for _, e := range items {
		got[e.Tracker]++
	}
	if got["Tracker A"] != 2 || got["Tracker B"] != 1 {
		t.Errorf("分组错误: %v", got)
	}
}

// 四种 scope 共用同一个收集器：并发 add 不丢且不乱序
func TestCheckErrsConcurrent(t *testing.T) {
	ce := &checkErrs{}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ce.add(CheckError{Message: "e", Tracker: "t"})
		}(i)
	}
	wg.Wait()
	items := ce.snapshot()
	if len(items) != 50 {
		t.Errorf("并发下应收到 50 条，实际 %d", len(items))
	}
}

// 空消息不进列表；所有错误都应保留
func TestCheckErrsKeepsAllAndIgnoresEmpty(t *testing.T) {
	ce := &checkErrs{}
	ce.add(CheckError{Message: ""})
	ce.add(CheckError{Message: "a"})
	ce.add(CheckError{Message: "b"})
	ce.add(CheckError{Message: "c"})
	items := ce.snapshot()
	if len(items) != 3 {
		t.Errorf("应保留 3 条，实际 %d", len(items))
	}
	for _, e := range items {
		if e.Message == "" {
			t.Error("空消息不应进入列表")
		}
	}
}

// msvsix / openvsix 走 directCheckResponse，同样要判定“取到了没有”
func TestDirectCheckResponseRejectsEmpty(t *testing.T) {
	ok := func(ctx context.Context, appID string, c *http.Client) (checker.PlatformResult, error) {
		return checker.PlatformResult{LatestVersion: "1.0", URL: "https://x/1.0.vsix"}, nil
	}
	noVer := func(ctx context.Context, appID string, c *http.Client) (checker.PlatformResult, error) {
		return checker.PlatformResult{URL: "https://x/1.0.vsix"}, nil
	}
	noURL := func(ctx context.Context, appID string, c *http.Client) (checker.PlatformResult, error) {
		return checker.PlatformResult{LatestVersion: "1.0"}, nil
	}
	ctx := context.Background()
	c := &http.Client{}
	resp, err := directCheckResponse(ctx, ok, c, "a.b", "msvsix", nil)
	if err != nil {
		t.Errorf("正常情况不该报错: %v", err)
	}
	if p := resp.Platforms["msvsix"]; p.VersionStatus != checker.VersionStatusUpdate || !p.CompareVersions {
		t.Errorf("direct 检查应计算版本状态: %+v", p)
	}
	if _, err := directCheckResponse(ctx, noVer, c, "a.b", "msvsix", nil); err == nil {
		t.Error("未能提取版本号应报错")
	}
	if _, err := directCheckResponse(ctx, noURL, c, "a.b", "openvsx", nil); err == nil {
		t.Error("未能提取下载链接应报错")
	}
}
