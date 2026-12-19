package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/store"
)

// 写一条带 pre_request 的规则
func writePreRequestRule(t *testing.T, home, appID, pageURL string) {
	t.Helper()
	writePreRequestRuleWithBaseURL(t, home, appID, pageURL, "")
}

func writePreRequestRuleWithBaseURL(t *testing.T, home, appID, pageURL, baseURL string) {
	t.Helper()
	dir := filepath.Join(home, "rules", "test")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	baseLine := ""
	if baseURL != "" {
		baseLine = "baseurl = \"" + baseURL + "\"\n"
	}
	body := `[info]
app_id = "` + appID + `"
name = "测试应用"
platforms = ["windows"]

[config]
type = "html_selector"
url = "` + pageURL + `"
` + baseLine + `position = { selector = "h1" }

[pre_request.page]
url = "https://example.com/redirect"
type = "html_selector"
position = { selector = "a", attr = "href" }
`
	if err := os.WriteFile(filepath.Join(dir, "r.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func newPreReqServer(t *testing.T, home string) *Server {
	t.Helper()
	s := newTestServer(home)
	s.config.Serein.Platforms = []string{"windows"}
	return s
}

func buildPreReqTask(t *testing.T, s *Server, appID string) (checkTask, *checkErrs) {
	t.Helper()
	ce := &checkErrs{}
	tasks := s.buildCheckTasks([]checkAllTracker{{
		id: "T", name: "T", typ: "app",
		entries: []store.TrackerEntry{{AppID: appID}},
	}}, ce, nil)
	if len(tasks) != 1 {
		t.Fatalf("应产生 1 个任务，实际 %d 个（错误：%+v）", len(tasks), ce.snapshot())
	}
	return tasks[0], ce
}

// Tracker 条目里写了规则未声明的平台时，必须跳过并报错，不能回退共享配置重复产出同一链接
func TestUndeclaredTrackerPlatformsReportedAndSkipped(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "rules", "test")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	body := `[info]
app_id = "renpy"
name = "Ren'Py"
platforms = ["windows", "extra"]

[config]
type = "regex"
url = "https://example.com/latest"
v_position = "v(\\d+(?:\\.\\d+)*)"
d_position = "(https://example\\.com/download[^\"]+)"

[config.extra]
d_position = "(https://example\\.com/extra[^\"]+)"
`
	if err := os.WriteFile(filepath.Join(dir, "r.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	ce := &checkErrs{}
	tasks := []checkTask{{
		id: 0, trackerID: "T", trackerName: "T", appID: "renpy", name: "Ren'Py",
		rule:     store.Rule{Info: store.RuleInfo{AppID: "renpy", Name: "Ren'Py", Platforms: []string{"windows", "extra"}}, Config: store.PlatConfig{Type: "regex", URL: "https://example.com/latest"}, Platforms: map[string]store.PlatConfig{"windows": {Type: "regex", URL: "https://example.com/latest"}, "extra": {Type: "regex", URL: "https://example.com/latest"}}},
		entry:    store.TrackerEntry{AppID: "renpy", Platforms: []string{"windows", "macos", "extra"}},
		userData: store.UserData{},
		report:   ce.scoped("T"),
	}}
	s := newPreReqServer(t, home)
	cfgs, err := s.resolveTaskPlatforms(context.Background(), tasks[0])
	if err != nil {
		t.Fatalf("resolveTaskPlatforms: %v", err)
	}
	if len(cfgs) != 2 {
		t.Fatalf("只应保留已声明平台，实际 %d: %+v", len(cfgs), cfgs)
	}
	if cfgs[0].OS != "windows" || cfgs[1].OS != "extra" {
		t.Errorf("平台顺序或结果异常: %+v", cfgs)
	}
	errs := ce.snapshot()
	if len(errs) != 1 || !strings.Contains(errs[0].Message, "未声明的平台") || !strings.Contains(errs[0].Message, "macos") {
		t.Fatalf("应上报未声明平台错误，实际 %+v", errs)
	}
}

// 预请求失败时绝不能拿规则里的原始 URL 去检查
// 那并非版本页，请求它多半拿到一个错误页，解析器会从里面抠出一个版本号
// （比如 "v2.1.0 not found" 里的 2.1.0）当成成功结果。用户点一下“确认这个更新”
// 错的值就写进 software.json，之后这个应用再也不会提示更新
func TestPreRequestFailureSkipsPlatform(t *testing.T) {
	home := t.TempDir()
	// 原始 URL 是一个语法合法的地址，错误页也能通过 HTTP 200 返回
	writePreRequestRule(t, home, "test.app", "https://example.com/fallback-not-a-real-page")

	s := newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		return checker.PreRequestResult{}, errors.New("目标站点 503")
	}

	task, ce := buildPreReqTask(t, s, "test.app")
	cfgs, err := s.resolveTaskPlatforms(context.Background(), task)
	if err != nil {
		t.Fatalf("resolveTaskPlatforms: %v", err)
	}
	if len(cfgs) != 0 {
		t.Errorf("预请求失败后不应产生任何平台配置（否则会拿原始 URL 去查），实际 %d 个: %+v", len(cfgs), cfgs)
	}
	// 错误必须上报，否则用户只看到“没检查”却不知道为什么
	errs := ce.snapshot()
	if len(errs) == 0 {
		t.Fatal("应上报预请求失败")
	}
	joined := ""
	for _, e := range errs {
		joined += e.Message
	}
	if !strings.Contains(joined, "前置请求失败") {
		t.Errorf("错误信息应说明是前置请求失败: %s", joined)
	}
	if !strings.Contains(joined, "503") {
		t.Errorf("错误信息应带上游原因: %s", joined)
	}
}

// 预请求成功时照常替换 URL 并产生可检查的平台配置
func TestPreRequestSuccessStillChecks(t *testing.T) {
	home := t.TempDir()
	writePreRequestRule(t, home, "test.app", "https://example.com/fallback")

	s := newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		return checker.PreRequestResult{URL: "https://example.com/real-page"}, nil
	}

	task, ce := buildPreReqTask(t, s, "test.app")
	cfgs, err := s.resolveTaskPlatforms(context.Background(), task)
	if err != nil {
		t.Fatalf("resolveTaskPlatforms: %v", err)
	}
	if len(cfgs) != 1 {
		t.Fatalf("预请求成功应产生 1 个平台配置，实际 %d 个（错误：%+v）", len(cfgs), ce.snapshot())
	}
	// 替换后的 URL 必须真的进了平台配置，替换没生效的话查的还是原始地址
	found := false
	for _, pc := range cfgs {
		if strings.Contains(pc.URL, "/real-page") {
			found = true
		}
	}
	if !found {
		t.Errorf("预请求结果应替换 URL: %+v", cfgs)
	}
}

func TestPreRequestStepAsBaseURL(t *testing.T) {
	home := t.TempDir()
	writePreRequestRuleWithBaseURL(t, home, "test.app", "https://example.com/fallback", "{pre_request.page}")

	s := newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		return checker.PreRequestResult{
			URL:   "https://example.com/release/",
			Steps: map[string]string{"page": "https://example.com/release/"},
		}, nil
	}

	task, ce := buildPreReqTask(t, s, "test.app")
	cfgs, err := s.resolveTaskPlatforms(context.Background(), task)
	if err != nil {
		t.Fatalf("resolveTaskPlatforms: %v", err)
	}
	if len(cfgs) != 1 {
		t.Fatalf("应产生 1 个平台配置: %d %+v", len(cfgs), ce.snapshot())
	}
	pc := cfgs[0]
	if pc.URL != "https://example.com/release/" || pc.BaseURL != "https://example.com/release/" {
		t.Errorf("URL=%q BaseURL=%q", pc.URL, pc.BaseURL)
	}

	// {pre_request} 使用最终结果
	home = t.TempDir()
	writePreRequestRuleWithBaseURL(t, home, "test.app", "https://example.com/fallback", "{pre_request}")
	s = newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		return checker.PreRequestResult{URL: "https://example.com/final/"}, nil
	}
	task, _ = buildPreReqTask(t, s, "test.app")
	cfgs, _ = s.resolveTaskPlatforms(context.Background(), task)
	if len(cfgs) != 1 || cfgs[0].BaseURL != "https://example.com/final/" {
		t.Errorf("最终结果 baseurl = %+v", cfgs)
	}
}

func TestPreRequestMissingStepAsBaseURL(t *testing.T) {
	home := t.TempDir()
	writePreRequestRuleWithBaseURL(t, home, "test.app", "https://example.com/fallback", "{pre_request.missing}")

	s := newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		return checker.PreRequestResult{
			URL:   "https://example.com/release/",
			Steps: map[string]string{"page": "https://example.com/release/"},
		}, nil
	}

	task, ce := buildPreReqTask(t, s, "test.app")
	cfgs, err := s.resolveTaskPlatforms(context.Background(), task)
	if err != nil {
		t.Fatalf("resolveTaskPlatforms: %v", err)
	}
	errs := ce.snapshot()
	if len(cfgs) != 0 || len(errs) == 0 || !strings.Contains(errs[0].Message, "未找到 pre_request.missing") {
		t.Fatalf("cfgs=%d errs=%+v", len(cfgs), errs)
	}
}

// 取消时直接停止解析，不该继续往下处理
func TestPreRequestCancelStopsBuilding(t *testing.T) {
	home := t.TempDir()
	writePreRequestRule(t, home, "test.app", "https://example.com/fallback")

	s := newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		return checker.PreRequestResult{}, context.Canceled
	}

	task, _ := buildPreReqTask(t, s, "test.app")
	cfgs, err := s.resolveTaskPlatforms(context.Background(), task)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("应返回 context.Canceled，得到 %v", err)
	}
	if len(cfgs) != 0 {
		t.Errorf("取消后不应产生平台配置，实际 %d 个", len(cfgs))
	}
}

// 没有 pre_request 的规则不受影响
func TestRuleWithoutPreRequestUnaffected(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "rules", "test")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	body := `[info]
app_id = "plain.app"
name = "普通应用"
platforms = ["windows"]

[config]
type = "html_selector"
url = "https://example.com/page"
position = { selector = "h1" }
`
	if err := os.WriteFile(filepath.Join(dir, "p.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}

	s := newPreReqServer(t, home)
	s.runPreRequests = func(context.Context, []store.PreRequestStep, *http.Client) (checker.PreRequestResult, error) {
		t.Error("没有 pre_request 就不该调用预请求")
		return checker.PreRequestResult{}, errors.New("不该被调用")
	}

	task, _ := buildPreReqTask(t, s, "plain.app")
	cfgs, err := s.resolveTaskPlatforms(context.Background(), task)
	if err != nil {
		t.Fatalf("resolveTaskPlatforms: %v", err)
	}
	if len(cfgs) != 1 {
		t.Errorf("普通规则应正常产生 1 个平台配置，实际 %d 个", len(cfgs))
	}
}
