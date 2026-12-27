package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/progress"
	"github.com/vanadiry/serein/core/store"
)

const testWorkspaceID = store.DefaultWorkspaceID

func testWorkspaceDir(home string) string {
	return filepath.Join(home, "workspaces", store.DefaultWorkspaceID)
}

// ensureTestWorkspace 创建默认工作区元数据，模拟 store.Init 的布局
func ensureTestWorkspace(home string) string {
	dir := testWorkspaceDir(home)
	if err := os.MkdirAll(dir, 0700); err == nil {
		meta := filepath.Join(dir, "workspace.toml")
		if _, err := os.Stat(meta); os.IsNotExist(err) {
			_ = os.WriteFile(meta, []byte(store.DefaultWorkspaceTOML), 0600)
		}
	}
	return dir
}

func newTestServer(home string) *Server {
	ensureTestWorkspace(home)
	return &Server{
		home:    home,
		config:  store.Config{},
		mux:     http.NewServeMux(),
		results: map[checkBucketKey]map[string]checker.CheckResponse{},
	}
}

func TestFormatSourceURL(t *testing.T) {
	cases := map[string]string{
		"https://raw.githubusercontent.com/Vanadiry/SereinRulesList/main/_source.json": "Serein 官方源",
		"https://github.com/foo/bar/x":                     "foo/bar (GitHub)",
		"https://raw.githubusercontent.com/foo/bar/main/x": "foo/bar (GitHub Raw)",
		"https://example.com/x":                            "https://example.com/x",
	}
	for in, want := range cases {
		if got := formatSourceURL(in); got != want {
			t.Errorf("formatSourceURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandleConfig(t *testing.T) {
	load := func(t *testing.T, cfg store.Config) (map[string]string, string) {
		t.Helper()
		s := newTestServer(t.TempDir())
		s.config = cfg
		rec := httptest.NewRecorder()
		s.handleConfig(rec, httptest.NewRequest("GET", "/api/config", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
		}
		var out struct {
			Config map[string]string `json:"config"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Config, rec.Body.String()
	}

	// 默认浏览器
	kv, _ := load(t, store.Config{})
	if kv["downloader"] != "浏览器" {
		t.Errorf("默认下载器 = %q", kv["downloader"])
	}
	if kv["rule_fetch_concurrency"] != "4" {
		t.Errorf("默认规则拉取并发 = %q, want 4", kv["rule_fetch_concurrency"])
	}
	if _, ok := kv["aria2_endpoint"]; ok {
		t.Error("未使用 aria2 不应展示端点")
	}
	if _, ok := kv["command_args"]; ok {
		t.Error("未使用 command 不应展示命令参数")
	}

	// 单下载器
	cfg := store.Config{Downloader: store.DownloaderConfig{
		Method: store.DownloaderList{"ndm"},
		Aria2:  store.Aria2DownloadConfig{Secret: "unused"},
	}}
	kv, _ = load(t, cfg)
	if kv["downloader"] != "Neat Download Manager" {
		t.Errorf("ndm 下载器 = %q", kv["downloader"])
	}
	if _, ok := kv["aria2_endpoint"]; ok {
		t.Error("未列出的 aria2 配置不应展示")
	}

	// 调用链与详细配置
	cfg.Downloader = store.DownloaderConfig{
		Method: store.DownloaderList{"aria2", "command"},
		Aria2: store.Aria2DownloadConfig{
			Endpoint: "http://127.0.0.1:6801/jsonrpc",
			Secret:   "supersecretvalue",
		},
		Command: store.CommandDownloadConfig{
			Args: []string{"/path with space/app", "{url}"},
		},
	}
	kv, raw := load(t, cfg)
	if kv["downloader"] != "aria2 → 自定义命令" {
		t.Errorf("调用链 = %q", kv["downloader"])
	}
	if kv["aria2_endpoint"] != "http://127.0.0.1:6801/jsonrpc" {
		t.Errorf("aria2 端点 = %q", kv["aria2_endpoint"])
	}
	if kv["aria2_secret"] != "已设置" {
		t.Errorf("aria2 密钥 = %q", kv["aria2_secret"])
	}
	if kv["command_args"] != `"/path with space/app" {url}` {
		t.Errorf("命令参数 = %q", kv["command_args"])
	}
	if strings.Contains(raw, "supersecretvalue") {
		t.Error("配置摘要不应包含密钥明文")
	}
}

func TestHandleRulesEmpty(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "rules"), 0755)
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	s.handleRules(rec, httptest.NewRequest("GET", "/api/rules", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("空规则源应为 []，得到 %q", got)
	}
}

func TestFormatRuleList(t *testing.T) {
	rules := []store.Rule{
		{Info: store.RuleInfo{AppID: "b", Name: "Beta", Platforms: []string{"macos"}}, SourceID: "S1"},
		{Info: store.RuleInfo{AppID: "a", Name: "alpha", Platforms: []string{"windows"}}, SourceID: "S2"},
	}
	out := formatRuleList(t.TempDir(), rules)
	if len(out) != 2 || out[0].Name != "alpha" || out[1].Name != "Beta" {
		t.Fatalf("应按名称排序: %+v", out)
	}
	if out[1].Name != "Beta" {
		t.Fatal("大小写不敏感排序失败")
	}
}

func TestHandleRulesCheck(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "rules"), 0755)
	s := newTestServer(home)

	// 未配置 dev 源时返回 400
	rec := httptest.NewRecorder()
	s.handleRulesCheck(rec, httptest.NewRequest("POST", "/api/rules/check", strings.NewReader(`{"dev":true}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未配置 dev 源应 400，得到 %d", rec.Code)
	}

	// 普通检查返回 200
	rec2 := httptest.NewRecorder()
	s.handleRulesCheck(rec2, httptest.NewRequest("POST", "/api/rules/check", strings.NewReader(`{}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("普通检查应 200，得到 %d body=%s", rec2.Code, rec2.Body)
	}
}

func TestCheckResultsCache(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.setCheckResult(testWorkspaceID, "k", checker.CheckResponse{AppID: "x", Platforms: map[string]checker.CheckPlatform{"macos": {LatestVersion: "1"}}})
	got := s.getCheckResults(testWorkspaceID, "k")
	if len(got) != 1 || got[0].AppID != "x" {
		t.Fatalf("set/get = %+v", got)
	}
	s.setCheckResults(testWorkspaceID, "k", []checker.CheckResponse{{AppID: "y"}})
	got = s.getCheckResults(testWorkspaceID, "k")
	if len(got) != 1 || got[0].AppID != "y" {
		t.Fatalf("setCheckResults 应整桶替换: %+v", got)
	}
	if len(s.getCheckResults(testWorkspaceID, "nope")) != 0 {
		t.Fatal("不存在的桶应为空")
	}
}

// getCheckResults 必须返回 Platforms 的深拷贝，调用方会在锁外 JSON 编码这些表
// syncCachedCurrent 会写回同一个 app，原地共享会触发不可 recover 的竞争
// fatal error: concurrent map read and map write
func TestCheckResultsCacheIsolatesPlatforms(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.setCheckResults(testWorkspaceID, "k", []checker.CheckResponse{{
		AppID:     "x",
		Platforms: map[string]checker.CheckPlatform{"macos": {LatestVersion: "2"}},
	}})

	got := s.getCheckResults(testWorkspaceID, "k")
	if len(got) != 1 || len(got[0].Platforms) != 1 {
		t.Fatalf("getCheckResults = %+v", got)
	}

	// 读方改动不应污染缓存
	got[0].Platforms["macos"] = checker.CheckPlatform{LatestVersion: "改写"}
	got[0].Platforms["windows"] = checker.CheckPlatform{LatestVersion: "新增"}
	again := s.getCheckResults(testWorkspaceID, "k")
	if len(again[0].Platforms) != 1 || again[0].Platforms["macos"].LatestVersion != "2" {
		t.Fatalf("读方结果与缓存发生别名: %+v", again[0].Platforms)
	}

	// 写方改动不应污染此前已读出的切片
	s.syncCachedCurrent(testWorkspaceID, "x", map[string]string{"macos": "1.5.0"})
	latest := s.getCheckResults(testWorkspaceID, "k")
	if latest[0].Platforms["macos"].CurrentVersion != "1.5.0" {
		t.Fatalf("syncCachedCurrent 未写回: %+v", latest[0].Platforms["macos"])
	}
	if got[0].Platforms["macos"].LatestVersion != "改写" {
		t.Fatalf("syncCachedCurrent 原地改动了已发布的表: %+v", got[0].Platforms["macos"])
	}
	if _, ok := got[0].Platforms["macos"]; !ok {
		t.Fatal("已读出的表被整体换掉")
	}
}

// 复现 #1 的原始崩溃路径：GET /api/check/result 编码结果的同时 POST /api/check/confirm 写回缓存
// 需配合 go test -race 运行
func TestCheckResultsCacheConcurrentReadWrite(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.setCheckResults(testWorkspaceID, "t1", []checker.CheckResponse{{
		AppID:     "x",
		Platforms: map[string]checker.CheckPlatform{"macos": {LatestVersion: "2"}},
	}})

	var wg sync.WaitGroup
	stop := make(chan struct{})

	wg.Add(1)
	go func() { // 读方：模拟 handleCheckResult 的锁外 JSON 编码
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			for _, r := range s.getCheckResults(testWorkspaceID, "t1") {
				if _, err := json.Marshal(r); err != nil {
					t.Errorf("marshal: %v", err)
					return
				}
			}
		}
	}()

	wg.Add(1)
	go func() { // 写方：模拟 handleCheckConfirm
		defer wg.Done()
		for i := range 200 {
			s.syncCachedCurrent(testWorkspaceID, "x", map[string]string{"macos": "1." + strconv.Itoa(i)})
		}
		close(stop)
	}()

	wg.Wait()
}

func TestHandleCheckTemp(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.setCheckResults(testWorkspaceID, "t1", []checker.CheckResponse{{AppID: "a"}})

	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/check/result/t1", nil)
	r.SetPathValue("tracker_id", "t1")
	s.handleCheckResult(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	var out struct {
		Results []checker.CheckResponse `json:"results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 1 || out.Results[0].AppID != "a" {
		t.Fatalf("results=%+v", out.Results)
	}

	rec2 := httptest.NewRecorder()
	r2 := httptest.NewRequest("GET", "/api/check/result/a/b", nil)
	r2.SetPathValue("tracker_id", "a/b")
	s.handleCheckResult(rec2, r2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("含斜杠的 tracker_id 应 400，得到 %d", rec2.Code)
	}
}

func TestBuildCheckList(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\n[[tracker]]\napp_id = \"b\"\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)

	list, err := s.buildCheckList(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].id != "apps" || len(list[0].entries) != 2 {
		t.Fatalf("全量列表: %+v", list)
	}

	list, err = s.buildCheckList(nil, map[string][]string{"apps": {"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || len(list[0].entries) != 1 || list[0].entries[0].AppID != "a" {
		t.Fatalf("按 id 过滤: %+v", list)
	}

	if l, err := s.buildCheckList([]string{"nope"}, nil); err != nil || len(l) != 0 {
		t.Fatalf("不存在的 tracker 应为空: %+v", l)
	}
}

func TestHandleCheckConfirm(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "user"), 0755)
	s := newTestServer(home)

	rec := httptest.NewRecorder()
	s.handleCheckConfirm(rec, httptest.NewRequest("POST", "/api/check/confirm", strings.NewReader(`{"app_id":"a","macos":"1.2"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	ud, err := store.LoadUserData(testWorkspaceDir(home))
	if err != nil {
		t.Fatal(err)
	}
	if ud["a"]["macos"] != "1.2" || ud["a"]["_confirmed_at"] == "" {
		t.Fatalf("user data = %+v", ud)
	}

	rec2 := httptest.NewRecorder()
	s.handleCheckConfirm(rec2, httptest.NewRequest("POST", "/api/check/confirm", strings.NewReader(`{}`)))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("缺 app_id 应 400，得到 %d", rec2.Code)
	}
}

func TestHandleCheckConfirmRejectsLocked(t *testing.T) {
	home := t.TempDir()
	if err := store.SaveLockedApps(testWorkspaceDir(home), map[string]bool{"a": true}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	s.handleCheckConfirm(rec, httptest.NewRequest("POST", "/api/check/confirm", strings.NewReader(`{"app_id":"a","macos":"1.2"}`)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("锁定应用确认更新应 403，得到 %d body=%s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "已锁定版本") {
		t.Errorf("错误信息应说明版本已锁定: %s", rec.Body)
	}
	ud, _ := store.LoadUserData(testWorkspaceDir(home))
	if ud["a"]["macos"] == "1.2" {
		t.Fatal("锁定应用不应写入版本号")
	}
}

func TestHandleCheckEditAllowsLockedAndTogglesLock(t *testing.T) {
	home := t.TempDir()
	s := newTestServer(home)
	s.setCheckResults(testWorkspaceID, "t", []checker.CheckResponse{{
		AppID: "a",
		Platforms: map[string]checker.CheckPlatform{
			"macos": {CurrentVersion: "1.0", LatestVersion: "2.0", VersionStatus: checker.VersionStatusUpdate, CompareVersions: true},
		},
	}})

	rec := httptest.NewRecorder()
	s.handleCheckEdit(rec, httptest.NewRequest("POST", "/api/check/edit", strings.NewReader(`{"app_id":"a","locked":true,"versions":{"macos":"2.0"}}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("edit 应成功，得到 %d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["locked"] != true {
		t.Errorf("响应 locked 应为 true: %v", resp)
	}
	ud, _ := store.LoadUserData(testWorkspaceDir(home))
	if ud["a"]["macos"] != "2.0" {
		t.Fatalf("版本未更新: %+v", ud)
	}
	locked, _ := store.LoadLockedApps(testWorkspaceDir(home))
	if !locked["a"] {
		t.Fatal("lock.json 未写入")
	}
	got := s.getCheckResults(testWorkspaceID, "t")[0].Platforms["macos"]
	if got.CurrentVersion != "2.0" || got.VersionStatus != checker.VersionStatusSame {
		t.Errorf("检查缓存未同步: %+v", got)
	}

	// 锁定状态下 confirm 应被拒绝
	recConfirm := httptest.NewRecorder()
	s.handleCheckConfirm(recConfirm, httptest.NewRequest("POST", "/api/check/confirm", strings.NewReader(`{"app_id":"a","macos":"3.0"}`)))
	if recConfirm.Code != http.StatusForbidden {
		t.Fatalf("锁定后 confirm 应 403，得到 %d", recConfirm.Code)
	}

	// 只切换锁定状态，不修改版本
	rec2 := httptest.NewRecorder()
	s.handleCheckEdit(rec2, httptest.NewRequest("POST", "/api/check/edit", strings.NewReader(`{"app_id":"a","locked":false}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("解锁失败: %d body=%s", rec2.Code, rec2.Body)
	}
	locked, _ = store.LoadLockedApps(testWorkspaceDir(home))
	if locked["a"] {
		t.Fatal("解锁后 lock.json 仍含 a")
	}
	ud, _ = store.LoadUserData(testWorkspaceDir(home))
	if ud["a"]["macos"] != "2.0" {
		t.Errorf("仅切换 lock 不应改动版本: %+v", ud)
	}

	// 只修改版本、不传 locked 时保留当前锁状态且不覆盖其他平台
	rec3 := httptest.NewRecorder()
	s.handleCheckEdit(rec3, httptest.NewRequest("POST", "/api/check/edit", strings.NewReader(`{"app_id":"a","versions":{"windows":"9.0"}}`)))
	if rec3.Code != http.StatusOK {
		t.Fatalf("只改版本失败: %d body=%s", rec3.Code, rec3.Body)
	}
	var resp3 map[string]any
	if err := json.Unmarshal(rec3.Body.Bytes(), &resp3); err != nil {
		t.Fatal(err)
	}
	if resp3["locked"] != false {
		t.Errorf("未传 locked 应返回当前锁状态 false: %v", resp3)
	}
	ud, _ = store.LoadUserData(testWorkspaceDir(home))
	if ud["a"]["macos"] != "2.0" || ud["a"]["windows"] != "9.0" {
		t.Errorf("部分更新不应丢失其他平台版本: %+v", ud)
	}
	ts := ud["a"]["_confirmed_at"]
	if ts == "" {
		t.Fatal("改版本应写入确认时间")
	}

	// 只改 lock 时不覆盖确认时间和版本
	time.Sleep(1100 * time.Millisecond)
	rec4 := httptest.NewRecorder()
	s.handleCheckEdit(rec4, httptest.NewRequest("POST", "/api/check/edit", strings.NewReader(`{"app_id":"a","locked":true}`)))
	if rec4.Code != http.StatusOK {
		t.Fatalf("只改 lock 失败: %d body=%s", rec4.Code, rec4.Body)
	}
	ud, _ = store.LoadUserData(testWorkspaceDir(home))
	if ud["a"]["_confirmed_at"] != ts {
		t.Errorf("只改 lock 不应刷新确认时间: before=%s after=%s", ts, ud["a"]["_confirmed_at"])
	}
	locked, _ = store.LoadLockedApps(testWorkspaceDir(home))
	if !locked["a"] {
		t.Fatal("只改 lock 后应为锁定")
	}

	// 两个字段都没传应 400
	rec5 := httptest.NewRecorder()
	s.handleCheckEdit(rec5, httptest.NewRequest("POST", "/api/check/edit", strings.NewReader(`{"app_id":"a"}`)))
	if rec5.Code != http.StatusBadRequest {
		t.Fatalf("缺 locked/versions 应 400，得到 %d", rec5.Code)
	}
}

// software.json 损坏时确认更新应拒绝，不能用空数据覆盖
func TestHandleCheckConfirmRejectsUnreadableUserData(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(testWorkspaceDir(home), "user"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "user", "software.json"), []byte(`{"a":`), 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	s.handleCheckConfirm(rec, httptest.NewRequest("POST", "/api/check/confirm",
		strings.NewReader(`{"app_id":"a","macos":"2.0"}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("用户数据损坏应返回 500，得到 %d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(testWorkspaceDir(home), "user", "software.json")); !os.IsNotExist(err) {
		t.Fatalf("不应写入新的 software.json: %v", err)
	}
}

// 搜索接口读取 tracker 目录失败时应报错而不是静默返回空结果
func TestHandleSearchTrackerReadFails(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker"), []byte("not a dir"), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	s.handleSearch(rec, httptest.NewRequest("GET", "/api/search?q=x", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("tracker 读取失败应返回 500，得到 %d body=%s", rec.Code, rec.Body)
	}
}

// 缺失项检查读取 tracker 目录失败时应报错
func TestHandleCheckMissingTrackerReadFails(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker"), []byte("not a dir"), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	s.handleCheck(rec, httptest.NewRequest("POST", "/api/check",
		strings.NewReader(`{"scope":"missing"}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("tracker 读取失败应返回 500，得到 %d body=%s", rec.Code, rec.Body)
	}
}

// 规则校验请求体非法时应返回 400，而不是当成 dev=false
func TestHandleRulesCheckRejectsInvalidBody(t *testing.T) {
	s := newTestServer(t.TempDir())
	rec := httptest.NewRecorder()
	s.handleRulesCheck(rec, httptest.NewRequest("POST", "/api/rules/check", strings.NewReader(`{bad`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法请求体应返回 400，得到 %d body=%s", rec.Code, rec.Body)
	}
}

// lock.json 无法读取时确认更新应拒绝，不能当成未锁定放行
func TestHandleCheckConfirmRejectsWhenLockReadFails(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(testWorkspaceDir(home), "user", "lock.json"), 0755); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	s.handleCheckConfirm(rec, httptest.NewRequest("POST", "/api/check/confirm",
		strings.NewReader(`{"app_id":"a","macos":"2.0"}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("锁定列表读取失败应返回 500，得到 %d body=%s", rec.Code, rec.Body)
	}
	ud, err := store.LoadUserData(testWorkspaceDir(home))
	if err != nil {
		t.Fatal(err)
	}
	if ud["a"]["macos"] != "" {
		t.Fatalf("读取锁定列表失败时不应写入版本: %+v", ud)
	}
}

// 版本写入失败时，已写入的 lock 状态要回滚
func TestHandleCheckEditRollsBackLockOnVersionFailure(t *testing.T) {
	home := t.TempDir()
	s := newTestServer(home)
	if err := store.SaveLockedApps(testWorkspaceDir(home), map[string]bool{"keep": true}); err != nil {
		t.Fatal(err)
	}
	oldSave := saveUserData
	saveUserData = func(string, store.UserData) error {
		return errors.New("versions write failed")
	}
	t.Cleanup(func() { saveUserData = oldSave })

	rec := httptest.NewRecorder()
	s.handleCheckEdit(rec, httptest.NewRequest("POST", "/api/check/edit",
		strings.NewReader(`{"app_id":"a","locked":true,"versions":{"macos":"2.0"}}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("版本写入失败应返回 500，得到 %d body=%s", rec.Code, rec.Body)
	}
	locked, err := store.LoadLockedApps(testWorkspaceDir(home))
	if err != nil {
		t.Fatal(err)
	}
	if locked["a"] || !locked["keep"] {
		t.Fatalf("lock 状态未回滚: %v", locked)
	}
}

// lock 写入失败时不写版本号
func TestHandleCheckEditLockFailureLeavesVersionsUntouched(t *testing.T) {
	home := t.TempDir()
	s := newTestServer(home)
	if err := store.SaveUserData(testWorkspaceDir(home), store.UserData{"a": {"macos": "1.0"}}); err != nil {
		t.Fatal(err)
	}
	oldLock := saveLockedApps
	saveLockedApps = func(string, map[string]bool) error {
		return errors.New("lock write failed")
	}
	t.Cleanup(func() { saveLockedApps = oldLock })

	rec := httptest.NewRecorder()
	s.handleCheckEdit(rec, httptest.NewRequest("POST", "/api/check/edit",
		strings.NewReader(`{"app_id":"a","locked":true,"versions":{"macos":"2.0"}}`)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("lock 写入失败应返回 500，得到 %d body=%s", rec.Code, rec.Body)
	}
	ud, err := store.LoadUserData(testWorkspaceDir(home))
	if err != nil {
		t.Fatal(err)
	}
	if ud["a"]["macos"] != "1.0" {
		t.Fatalf("lock 写入失败不应修改版本号: %+v", ud)
	}
}

func TestSameOriginGuard(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := (&Server{}).sameOriginGuard(next)

	serve := func(method, host string, hdr map[string]string) int {
		r := httptest.NewRequest(method, "http://"+host+"/x", nil)
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}

	if code := serve("GET", "host", map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusOK {
		t.Fatalf("GET 不应被拦截: %d", code)
	}
	if code := serve("POST", "host", map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Fatalf("跨站 POST 应 403: %d", code)
	}
	if code := serve("POST", "host", map[string]string{"Origin": "http://evil.com"}); code != http.StatusForbidden {
		t.Fatalf("来源不匹配应 403: %d", code)
	}
	if code := serve("POST", "host", map[string]string{"Origin": "http://host"}); code != http.StatusOK {
		t.Fatalf("同源 POST 应放行: %d", code)
	}
}

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"localhost:12510":  "localhost",
		"[::1]:12510":      "::1",
		"LOCALHOST.:12510": "localhost",
		"127.0.0.1":        "127.0.0.1",
		"  [::1]  ":        "::1",
		"":                 "",
	}
	for in, want := range cases {
		if got := normalizeHost(in); got != want {
			t.Errorf("normalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHostGuard(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	newGuard := func(host string) http.Handler {
		s := &Server{config: store.Config{Serein: store.SereinConfig{Host: host, Port: 12510}}}
		return s.hostGuard(next)
	}
	serve := func(h http.Handler, host string) int {
		r := httptest.NewRequest("GET", "http://example/x", nil)
		r.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}

	h := newGuard("127.0.0.1")
	for _, host := range []string{
		"127.0.0.1:12510",
		"localhost:12510",
		"[::1]:12510",
		"LOCALHOST:12510",
		"localhost.:12510",
	} {
		if code := serve(h, host); code != http.StatusOK {
			t.Errorf("Host %q 应放行，得到 %d", host, code)
		}
	}
	for _, host := range []string{
		"evil.example:12510",
		"evil.example",
		"127.0.0.1.evil.com:12510",
		"evil.localhost:12510",
		"",
	} {
		if code := serve(h, host); code != http.StatusForbidden {
			t.Errorf("Host %q 应拒绝，得到 %d", host, code)
		}
	}

	// 配置具体监听主机时允许它，并拒绝子域伪造
	h = newGuard("192.168.1.50")
	if code := serve(h, "192.168.1.50:12510"); code != http.StatusOK {
		t.Errorf("配置监听主机应放行，得到 %d", code)
	}
	if code := serve(h, "192.168.1.50.evil.com:12510"); code != http.StatusForbidden {
		t.Errorf("伪造子域应拒绝，得到 %d", code)
	}

	// 通配监听地址不能进入白名单，否则 DNS rebinding 仍可绕过
	set := buildAllowedHosts(store.Config{Serein: store.SereinConfig{Host: "0.0.0.0", Port: 12510}})
	if _, ok := set["0.0.0.0"]; ok {
		t.Error("通配地址 0.0.0.0 不应加入 Host 白名单")
	}
	set = buildAllowedHosts(store.Config{Serein: store.SereinConfig{Host: "::", Port: 12510}})
	if _, ok := set["::"]; ok {
		t.Error("通配地址 :: 不应加入 Host 白名单")
	}

	// DNS rebinding：同源 POST 即使通过 sameOriginGuard，也要被 hostGuard 拦住
	s := &Server{config: store.Config{Serein: store.SereinConfig{Host: "127.0.0.1", Port: 12510}}}
	chain := s.hostGuard(s.sameOriginGuard(next))
	r := httptest.NewRequest("POST", "http://evil.example:12510/api/call/downloader", nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Origin", "http://evil.example:12510")
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("DNS rebinding 请求应被拒绝，得到 %d", rec.Code)
	}
	// 正常的本机同源 POST 不受影响
	r = httptest.NewRequest("POST", "http://localhost:12510/api/call/downloader", nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Origin", "http://localhost:12510")
	rec = httptest.NewRecorder()
	chain.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("本机同源 POST 应放行，得到 %d", rec.Code)
	}
}

func TestWithCORS(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := withCORS()(next)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("OPTIONS", "http://host/x", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS 应 204，得到 %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://host" {
		t.Fatalf("Allow-Origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "X-Serein-Token") {
		t.Fatalf("Allow-Headers = %q", got)
	}
}

func TestServeAppJS(t *testing.T) {
	webFS := fstest.MapFS{
		"assets/app.min.js": &fstest.MapFile{Data: []byte(`var a="__DL__";var b="__DL_TYPE__";`)},
	}
	s := &Server{webFS: webFS, config: store.Config{}}
	s.config.Downloader.Method = store.DownloaderList{"ndm"}
	s.config.Serein.APIToken = "tok123"

	rec := httptest.NewRecorder()
	if !s.serveAppJS(rec, "/assets/app.min.js") {
		t.Fatal("应处理 app.min.js")
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"Neat Download Manager"`) || !strings.Contains(body, `"downloader"`) {
		t.Fatalf("注入结果 = %q", body)
	}
	if !strings.HasPrefix(body, `window.SEREIN_API_TOKEN="tok123";`+"\n") {
		t.Fatalf("未注入 API 令牌: %q", body)
	}

	// 调用链按配置顺序展示
	s.config.Downloader.Method = store.DownloaderList{"aria2", "command"}
	rec = httptest.NewRecorder()
	if !s.serveAppJS(rec, "/assets/app.min.js") {
		t.Fatal("应处理 app.min.js")
	}
	body = rec.Body.String()
	if !strings.Contains(body, `"aria2 → 自定义命令"`) || !strings.Contains(body, `"downloader"`) {
		t.Fatalf("调用链注入结果 = %q", body)
	}

	// 默认浏览器
	s.config = store.Config{}
	rec = httptest.NewRecorder()
	if !s.serveAppJS(rec, "/assets/app.min.js") {
		t.Fatal("应处理 app.min.js")
	}
	body = rec.Body.String()
	if !strings.Contains(body, `"浏览器"`) || !strings.Contains(body, `"browser"`) {
		t.Fatalf("默认注入结果 = %q", body)
	}
	if s.serveAppJS(httptest.NewRecorder(), "/other.js") {
		t.Fatal("其它路径不应处理")
	}
}

func TestServeThemeJS(t *testing.T) {
	home := t.TempDir()
	webFS := fstest.MapFS{
		"assets/theme.min.js": &fstest.MapFile{Data: []byte(`console.log("theme");`)},
	}
	s := &Server{home: home, webFS: webFS}

	rec := httptest.NewRecorder()
	if !s.serveThemeJS(rec, "/assets/theme.min.js") {
		t.Fatal("应处理 theme.min.js")
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "window.SEREIN_PREFS={\"highlight_updates\":\"true\",\"language\":\"auto\",\"theme\":\"auto\"};\nwindow.SEREIN_LOCALE=\"zh-CN\";\n") {
		t.Fatalf("应注入默认偏好: %q", body)
	}
	if _, _, err := store.ApplyPreferenceOverrides(home, map[string]any{"theme": "light"}); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	s.serveThemeJS(rec, "/assets/theme.min.js")
	if !strings.Contains(rec.Body.String(), "window.SEREIN_PREFS={\"highlight_updates\":\"true\",\"language\":\"auto\",\"theme\":\"light\"};\nwindow.SEREIN_LOCALE=\"zh-CN\";\n") {
		t.Fatalf("应注入已保存偏好: %q", rec.Body.String())
	}
	if s.serveThemeJS(httptest.NewRecorder(), "/other.js") {
		t.Fatal("其它路径不应处理")
	}
}

func TestServeSSE(t *testing.T) {
	ch := make(chan string, 1)
	ch <- "hello"
	close(ch)
	rec := httptest.NewRecorder()
	serveSSE(rec, httptest.NewRequest("GET", "/x", nil), ch, "")
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if !strings.Contains(rec.Body.String(), "data: hello\n\n") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestHandleProgressCancel(t *testing.T) {
	p := progress.NewProgress(1)
	defer p.Close()

	rec := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/progress/cancel/"+p.ID, nil)
	r.SetPathValue("task_id", p.ID)
	handleProgressCancel(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	if p.Context().Err() == nil {
		t.Fatal("应取消任务")
	}

	rec2 := httptest.NewRecorder()
	r2 := httptest.NewRequest("POST", "/api/progress/cancel/nope", nil)
	r2.SetPathValue("task_id", "nope")
	handleProgressCancel(rec2, r2)
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，得到 %d", rec2.Code)
	}
}

func TestHandleTrackerListByIDLocked(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "user"), 0755)
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\nplatforms = [\"windows\"]\n[[tracker]]\napp_id = \"b\"\nplatforms = [\"windows\"]\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "user", "lock.json"), []byte(`["a"]`), 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/tracker/list/apps", nil)
	r.SetPathValue("tracker_id", "apps")
	s.handleTrackerListByID(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("out=%v", out)
	}
	if got, ok := out[0]["locked"].(bool); !ok || !got {
		t.Errorf("a 应返回 locked=true: %v", out[0])
	}
	if got, ok := out[1]["locked"].(bool); !ok || got {
		t.Errorf("b 应返回 locked=false: %v", out[1])
	}
}

// lock.json 读取失败时 Tracker 列表应明确报错，不把锁定状态显示成未锁定
func TestHandleTrackerListLockReadFails(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	if err := os.MkdirAll(filepath.Join(testWorkspaceDir(home), "user", "lock.json"), 0755); err != nil {
		t.Fatal(err)
	}
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\nplatforms = [\"windows\"]\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)

	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("list/all 应按 500，得到 %d body=%s", rec.Code, rec.Body)
	}

	rec2 := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/tracker/list/apps", nil)
	r.SetPathValue("tracker_id", "apps")
	s.handleTrackerListByID(rec2, r)
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("list/{id} 应按 500，得到 %d body=%s", rec2.Code, rec2.Body)
	}
}

func TestTrackerNewRouteRemoved(t *testing.T) {
	home := t.TempDir()
	s := newTestServer(home)
	s.registerRoutes()

	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/tracker/new", strings.NewReader(`{"id":"mine"}`)))
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("创建 Tracker 路由应已移除，得到 %d body=%s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(testWorkspaceDir(home), "tracker", "mine.toml")); !os.IsNotExist(err) {
		t.Fatalf("不应创建 Tracker 文件: %v", err)
	}
}

func TestHandleTrackerAddUsesSelectedWorkspace(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	s := newTestServer(home)
	s.registerRoutes()

	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/workspaces/select", strings.NewReader(`{"id":"second"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("select code=%d body=%s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/tracker/add", strings.NewReader(`{"app_id":"a","platforms":["macos"]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("add code=%d body=%s", rec.Code, rec.Body)
	}
	entries, err := store.LoadTrackerFile(secondDir, store.DefaultTrackerID)
	if err != nil || len(entries) != 1 || entries[0].AppID != "a" {
		t.Fatalf("应写入所选工作区的默认 Tracker: entries=%+v err=%v", entries, err)
	}
	if entries, _ := store.LoadTrackerFile(testWorkspaceDir(home), store.DefaultTrackerID); len(entries) != 0 {
		t.Fatalf("不应写入其它工作区: %+v", entries)
	}
}

func TestHandleTrackerAddAndApps(t *testing.T) {
	home := t.TempDir()
	s := newTestServer(home)

	rec := httptest.NewRecorder()
	s.handleTrackerAdd(rec, httptest.NewRequest("POST", "/api/tracker/add", strings.NewReader(`{"app_id":"a","platforms":["macos"]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	entries, err := store.LoadTrackerFile(testWorkspaceDir(home), store.DefaultTrackerID)
	if err != nil || len(entries) != 1 || entries[0].AppID != "a" {
		t.Fatalf("entries=%+v err=%v", entries, err)
	}

	rec2 := httptest.NewRecorder()
	s.handleTrackerAdd(rec2, httptest.NewRequest("POST", "/api/tracker/add", strings.NewReader(`{}`)))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("缺 app_id 应 400，得到 %d", rec2.Code)
	}

	rec3 := httptest.NewRecorder()
	s.handleTrackerApps(rec3, httptest.NewRequest("GET", "/api/tracker/apps", nil))
	var apps []string
	if err := json.Unmarshal(rec3.Body.Bytes(), &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0] != "a" {
		t.Fatalf("apps=%v", apps)
	}
}

func TestHandleTrackerListAll(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults(testWorkspaceID, "apps", []checker.CheckResponse{{
		AppID: "a",
		Platforms: map[string]checker.CheckPlatform{
			"macos": {LatestVersion: "2", CurrentVersion: "1", VersionStatus: checker.VersionStatusUpdate},
		},
	}})

	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("out=%v", out)
	}
	if out[0]["checked"] != true || out[0]["updated"] != float64(1) {
		t.Fatalf("checked/updated 错误: %v", out[0])
	}
}

func TestHandleTrackerListAllExcludesLockedFromUpdated(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\n[[tracker]]\napp_id = \"b\"\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLockedApps(testWorkspaceDir(home), map[string]bool{"a": true}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults(testWorkspaceID, "apps", []checker.CheckResponse{
		{AppID: "a", Platforms: map[string]checker.CheckPlatform{"macos": {LatestVersion: "2", CurrentVersion: "1", VersionStatus: checker.VersionStatusUpdate}}},
		{AppID: "b", Platforms: map[string]checker.CheckPlatform{"macos": {LatestVersion: "2", CurrentVersion: "1", VersionStatus: checker.VersionStatusUpdate}}},
	})
	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0]["updated"] != float64(1) {
		t.Fatalf("锁定应用不应计入 updated，实际 %v", out)
	}
}

func TestHandleTrackerListAllOlderNotUpdated(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(testWorkspaceDir(home), "tracker"), 0755)
	body := "display_name = \"Apps\"\n[[tracker]]\napp_id = \"a\"\n"
	if err := os.WriteFile(filepath.Join(testWorkspaceDir(home), "tracker", "apps.toml"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.setCheckResults(testWorkspaceID, "apps", []checker.CheckResponse{{
		AppID: "a",
		Platforms: map[string]checker.CheckPlatform{
			"macos": {LatestVersion: "1", CurrentVersion: "2", VersionStatus: checker.VersionStatusOlder},
		},
	}})
	rec := httptest.NewRecorder()
	s.handleTrackerListAll(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out[0]["checked"] != true || out[0]["updated"] != float64(0) {
		t.Fatalf("远端更旧不应计入更新: %v", out[0])
	}
}

func TestSyncCachedCurrentRecomputesStatus(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.setCheckResults(testWorkspaceID, "k", []checker.CheckResponse{{
		AppID: "x",
		Platforms: map[string]checker.CheckPlatform{
			"macos": {
				CurrentVersion:  "1.0",
				LatestVersion:   "2.0",
				VersionStatus:   checker.VersionStatusUpdate,
				CompareVersions: true,
			},
		},
	}})
	s.syncCachedCurrent(testWorkspaceID, "x", map[string]string{"macos": "2.0"})
	got := s.getCheckResults(testWorkspaceID, "k")[0].Platforms["macos"]
	if got.VersionStatus != checker.VersionStatusSame {
		t.Fatalf("确认后状态应重算为 same: %+v", got)
	}
}
