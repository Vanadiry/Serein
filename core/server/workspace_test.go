package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/store"
)

func writeTestWorkspace(t *testing.T, home, id string, order int) string {
	t.Helper()
	dir, err := store.WorkspaceDir(home, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"", "tracker", "user"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	meta := filepath.Join(dir, "workspace.toml")
	if err := os.WriteFile(meta, []byte(fmt.Sprintf("order = %d\n", order)), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeTestTracker(t *testing.T, wsDir, id, displayName string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(wsDir, "tracker"), 0700); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("display_name = %q\n[[tracker]]\napp_id = %q\n", displayName, id)
	if err := os.WriteFile(filepath.Join(wsDir, "tracker", id+".toml"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func decodeWorkspaceResponse(t *testing.T, rec *httptest.ResponseRecorder) workspaceResponse {
	t.Helper()
	var out workspaceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应解析失败: %v body=%s", err, rec.Body)
	}
	return out
}

func TestHandleWorkspacesListAndSelect(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	writeTestWorkspace(t, home, "beta", 2)
	writeTestWorkspace(t, home, "alpha", -1)
	s := newTestServer(home)
	s.registerRoutes()

	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/workspaces", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	got := decodeWorkspaceResponse(t, rec)
	if got.Current != "alpha" {
		t.Fatalf("默认应选 order 最小的工作区: %+v", got)
	}
	if len(got.Workspaces) != 3 || got.Workspaces[0].ID != "alpha" || got.Workspaces[1].ID != store.DefaultWorkspaceID || got.Workspaces[2].ID != "beta" {
		t.Fatalf("工作区排序异常: %+v", got.Workspaces)
	}
	if got.Workspaces[1].Name != store.DefaultWorkspaceID {
		t.Fatalf("未配置 name 时展示名应使用目录名: %+v", got.Workspaces[1])
	}

	// 切换后当前工作区与数据都跟着变
	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/workspaces/select", strings.NewReader(`{"id":"beta"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("切换失败 code=%d body=%s", rec.Code, rec.Body)
	}
	if cur := decodeWorkspaceResponse(t, rec).Current; cur != "beta" {
		t.Fatalf("切换后 current=%q", cur)
	}
	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/workspaces", nil))
	if cur := decodeWorkspaceResponse(t, rec).Current; cur != "beta" {
		t.Fatalf("再次查询 current=%q", cur)
	}
}

func TestWorkspaceSelectionIsolatesData(t *testing.T) {
	home := t.TempDir()
	defaultDir := ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	writeTestTracker(t, defaultDir, "defaulttrk", "Default")
	writeTestTracker(t, secondDir, "secondtrk", "Second")
	s := newTestServer(home)
	s.registerRoutes()

	listTrackers := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("tracker list code=%d body=%s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if body := listTrackers(); !strings.Contains(body, `"defaulttrk"`) || strings.Contains(body, `"secondtrk"`) {
		t.Fatalf("默认工作区列表异常: %s", body)
	}

	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/workspaces/select", strings.NewReader(`{"id":"second"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("select code=%d body=%s", rec.Code, rec.Body)
	}
	if body := listTrackers(); !strings.Contains(body, `"secondtrk"`) || strings.Contains(body, `"defaulttrk"`) {
		t.Fatalf("切换后列表异常: %s", body)
	}

	// 确认版本只写入当前工作区
	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/check/confirm", strings.NewReader(`{"app_id":"a","macos":"1.0"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm code=%d body=%s", rec.Code, rec.Body)
	}
	ud, err := store.LoadUserData(secondDir)
	if err != nil {
		t.Fatal(err)
	}
	if ud["a"]["macos"] != "1.0" {
		t.Fatalf("应写入第二个工作区: %+v", ud)
	}
	if ud, _ := store.LoadUserData(defaultDir); len(ud) != 0 {
		t.Fatalf("不应写入默认工作区: %+v", ud)
	}
}

func TestWorkspaceSelectErrors(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	s := newTestServer(home)
	s.registerRoutes()

	cases := []struct {
		body string
		want int
	}{
		{`{}`, http.StatusBadRequest},
		{`{"id":"../escape"}`, http.StatusBadRequest},
		{`{"id":"missing"}`, http.StatusNotFound},
		{`{bad`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/workspaces/select", strings.NewReader(tc.body)))
		if rec.Code != tc.want {
			t.Errorf("body=%s code=%d want=%d resp=%s", tc.body, rec.Code, tc.want, rec.Body)
		}
	}
}

func TestWorkspaceScanWithoutRestartAndFallback(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	s := newTestServer(home)
	s.registerRoutes()

	getCurrent := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/workspaces", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET workspaces code=%d body=%s", rec.Code, rec.Body)
		}
		return decodeWorkspaceResponse(t, rec).Current
	}
	if cur := getCurrent(); cur != store.DefaultWorkspaceID {
		t.Fatalf("初始 current=%q", cur)
	}

	// 运行中新建工作区立即可见，但不会抢走当前选中
	addedDir := writeTestWorkspace(t, home, "added", -1)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/workspaces", nil))
	got := decodeWorkspaceResponse(t, rec)
	if got.Current != store.DefaultWorkspaceID || len(got.Workspaces) != 2 || got.Workspaces[0].ID != "added" {
		t.Fatalf("运行时新增识别异常: %+v", got)
	}

	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/workspaces/select", strings.NewReader(`{"id":"added"}`)))
	if rec.Code != http.StatusOK || decodeWorkspaceResponse(t, rec).Current != "added" {
		t.Fatalf("select added failed: %s", rec.Body)
	}
	// 选中的工作区被手动删除后回落到排序最前的工作区
	if err := os.RemoveAll(addedDir); err != nil {
		t.Fatal(err)
	}
	if cur := getCurrent(); cur != store.DefaultWorkspaceID {
		t.Fatalf("删除选中工作区后应回落，current=%q", cur)
	}
}

func TestCheckStateIsolatedByWorkspace(t *testing.T) {
	home := t.TempDir()
	defaultDir := ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	writeTestTracker(t, defaultDir, "t", "T")
	writeTestTracker(t, secondDir, "t", "T")
	s := newTestServer(home)
	s.registerRoutes()

	s.setCheckResults(store.DefaultWorkspaceID, "t", []checker.CheckResponse{{AppID: "default-app"}})
	s.setCheckResults("second", "t", []checker.CheckResponse{{AppID: "second-app"}})
	s.mergeFailedState(store.DefaultWorkspaceID, map[string][]string{"t": {"default-bad"}}, map[string][]string{"t": {"default-bad"}})
	s.mergeFailedState("second", map[string][]string{"t": {"second-bad"}}, map[string][]string{"t": {"second-bad"}})
	s.markTrackersChecked([]checkAllTracker{
		{workspaceID: store.DefaultWorkspaceID, id: "t"},
		{workspaceID: "second", id: "t"},
	})
	s.markAllChecked("second")

	// 结果接口可按 workspace_id 读取指定工作区
	result := func(query string) []checker.CheckResponse {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/check/result/t"+query, nil)
		req.SetPathValue("tracker_id", "t")
		s.handleCheckResult(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("query=%s code=%d body=%s", query, rec.Code, rec.Body)
		}
		var out struct {
			Results []checker.CheckResponse `json:"results"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Results
	}
	if got := result(""); len(got) != 1 || got[0].AppID != "default-app" {
		t.Fatalf("默认工作区结果异常: %+v", got)
	}
	if got := result("?workspace_id=second"); len(got) != 1 || got[0].AppID != "second-app" {
		t.Fatalf("指定工作区结果异常: %+v", got)
	}
	for query, want := range map[string]int{
		"?workspace_id=missing": http.StatusNotFound,
		"?workspace_id=../x":    http.StatusBadRequest,
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/check/result/t"+query, nil)
		req.SetPathValue("tracker_id", "t")
		s.handleCheckResult(rec, req)
		if rec.Code != want {
			t.Errorf("query=%s code=%d want=%d body=%s", query, rec.Code, want, rec.Body)
		}
	}

	// all_checked 与失败状态按工作区隔离
	state := func() bool {
		t.Helper()
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/check/state", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("state code=%d body=%s", rec.Code, rec.Body)
		}
		var out struct {
			AllChecked bool `json:"all_checked"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.AllChecked
	}
	if state() {
		t.Fatal("默认工作区不应被第二个工作区标记 all_checked")
	}
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/workspaces/select", strings.NewReader(`{"id":"second"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("select code=%d body=%s", rec.Code, rec.Body)
	}
	if !state() {
		t.Fatal("切换到 second 后 all_checked 应为 true")
	}
	if got := s.getFailedState("second"); len(got["t"]) != 1 || got["t"][0] != "second-bad" {
		t.Fatalf("second 失败状态异常: %v", got)
	}
	if got := s.getFailedState(store.DefaultWorkspaceID); len(got["t"]) != 1 || got["t"][0] != "default-bad" {
		t.Fatalf("默认工作区失败状态异常: %v", got)
	}

	// syncCachedCurrent 只能改目标工作区
	s.setCheckResults(store.DefaultWorkspaceID, "k", []checker.CheckResponse{{
		AppID:     "x",
		Platforms: map[string]checker.CheckPlatform{"windows": {CurrentVersion: "1.0", LatestVersion: "2.0", CompareVersions: true}},
	}})
	s.setCheckResults("second", "k", []checker.CheckResponse{{
		AppID:     "x",
		Platforms: map[string]checker.CheckPlatform{"windows": {CurrentVersion: "1.0", LatestVersion: "2.0", CompareVersions: true}},
	}})
	s.syncCachedCurrent("second", "x", map[string]string{"windows": "2.0"})
	if got := s.getCheckResults(store.DefaultWorkspaceID, "k")[0].Platforms["windows"]; got.CurrentVersion != "1.0" {
		t.Fatalf("默认工作区缓存不应被修改: %+v", got)
	}
	if got := s.getCheckResults("second", "k")[0].Platforms["windows"]; got.CurrentVersion != "2.0" {
		t.Fatalf("目标工作区缓存未更新: %+v", got)
	}
}

func TestWorkspaceHasUpdatesFlag(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	if err := store.SaveLockedApps(secondDir, map[string]bool{"locked": true}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.registerRoutes()

	s.setCheckResults(store.DefaultWorkspaceID, "t", []checker.CheckResponse{{
		AppID:     "a",
		Platforms: map[string]checker.CheckPlatform{"windows": {VersionStatus: checker.VersionStatusUpdate}},
	}})
	s.setCheckResults("second", "t", []checker.CheckResponse{{
		AppID:     "locked",
		Platforms: map[string]checker.CheckPlatform{"windows": {VersionStatus: checker.VersionStatusUpdate}},
	}})
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/workspaces", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	got := decodeWorkspaceResponse(t, rec)
	byID := map[string]bool{}
	for _, w := range got.Workspaces {
		byID[w.ID] = w.HasUpdates
	}
	if !byID[store.DefaultWorkspaceID] {
		t.Fatal("默认工作区应有更新圆点")
	}
	if byID["second"] {
		t.Fatal("仅锁定应用的更新不应显示圆点")
	}
}

func TestTrackerDetailAndEditsAcceptWorkspaceID(t *testing.T) {
	home := t.TempDir()
	defaultDir := ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	writeTestTracker(t, defaultDir, "apps", "DefaultApps")
	writeTestTracker(t, secondDir, "apps", "SecondApps")
	if err := os.WriteFile(filepath.Join(defaultDir, "tracker", "apps.toml"),
		[]byte("display_name = \"DefaultApps\"\n[[tracker]]\napp_id = \"a\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secondDir, "tracker", "apps.toml"),
		[]byte("display_name = \"SecondApps\"\n[[tracker]]\napp_id = \"b\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(home)
	s.registerRoutes()

	fetchDetail := func(workspaceID string) []trackerDetailRow {
		t.Helper()
		path := "/api/tracker/list/apps"
		if workspaceID != "" {
			path += "?workspace_id=" + workspaceID
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.SetPathValue("tracker_id", "apps")
		s.handleTrackerListByID(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("detail workspace=%q code=%d body=%s", workspaceID, rec.Code, rec.Body)
		}
		var out []trackerDetailRow
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	got := fetchDetail("")
	if len(got) != 1 || got[0].WorkspaceID != store.DefaultWorkspaceID || got[0].WorkspaceName != store.DefaultWorkspaceID ||
		got[0].TrackerID != "apps" || got[0].TrackerName != "DefaultApps" || got[0].AppID != "a" {
		t.Fatalf("默认工作区 detail 异常: %+v", got)
	}
	got = fetchDetail("second")
	if len(got) != 1 || got[0].WorkspaceID != "second" || got[0].WorkspaceName != "second" ||
		got[0].TrackerID != "apps" || got[0].TrackerName != "SecondApps" || got[0].AppID != "b" {
		t.Fatalf("指定工作区 detail 异常: %+v", got)
	}
	for query, want := range map[string]int{
		"second":  http.StatusOK,
		"missing": http.StatusNotFound,
		"../x":    http.StatusBadRequest,
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/tracker/list/apps?workspace_id="+query, nil)
		req.SetPathValue("tracker_id", "apps")
		s.handleTrackerListByID(rec, req)
		if rec.Code != want {
			t.Errorf("detail query=%s code=%d want=%d body=%s", query, rec.Code, want, rec.Body)
		}
	}

	// confirm 指定 workspace_id 只写入目标工作区
	rec := httptest.NewRecorder()
	s.handleCheckConfirm(rec, httptest.NewRequest("POST", "/api/check/confirm",
		strings.NewReader(`{"app_id":"b","workspace_id":"second","macos":"2.0"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm code=%d body=%s", rec.Code, rec.Body)
	}
	ud, err := store.LoadUserData(secondDir)
	if err != nil {
		t.Fatal(err)
	}
	if ud["b"]["macos"] != "2.0" {
		t.Fatalf("应写入 second: %+v", ud)
	}
	if ud["b"]["workspace_id"] != "" {
		t.Fatalf("workspace_id 不应被当成平台版本: %+v", ud)
	}
	if ud, _ := store.LoadUserData(defaultDir); len(ud) != 0 {
		t.Fatalf("不应写入默认工作区: %+v", ud)
	}

	// edit 指定 workspace_id，同时验证缓存只同步目标工作区
	s.setCheckResults(store.DefaultWorkspaceID, "apps", []checker.CheckResponse{{
		AppID:     "b",
		Platforms: map[string]checker.CheckPlatform{"macos": {CurrentVersion: "1.0", LatestVersion: "3.0", CompareVersions: true}},
	}})
	s.setCheckResults("second", "apps", []checker.CheckResponse{{
		AppID:     "b",
		Platforms: map[string]checker.CheckPlatform{"macos": {CurrentVersion: "1.0", LatestVersion: "3.0", CompareVersions: true}},
	}})
	rec = httptest.NewRecorder()
	s.handleCheckEdit(rec, httptest.NewRequest("POST", "/api/check/edit",
		strings.NewReader(`{"app_id":"b","workspace_id":"second","locked":true,"versions":{"macos":"3.0"}}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("edit code=%d body=%s", rec.Code, rec.Body)
	}
	locked, _ := store.LoadLockedApps(secondDir)
	if !locked["b"] {
		t.Fatal("应锁定 second 中的 b")
	}
	if locked, _ := store.LoadLockedApps(defaultDir); locked["b"] {
		t.Fatal("不应修改默认工作区的锁定状态")
	}
	if got := s.getCheckResults("second", "apps")[0].Platforms["macos"]; got.CurrentVersion != "3.0" {
		t.Fatalf("second 缓存未同步: %+v", got)
	}
	if got := s.getCheckResults(store.DefaultWorkspaceID, "apps")[0].Platforms["macos"]; got.CurrentVersion != "1.0" {
		t.Fatalf("默认工作区缓存不应同步: %+v", got)
	}

	for _, body := range []string{
		`{"app_id":"b","workspace_id":"missing","macos":"1.0"}`,
		`{"app_id":"b","workspace_id":"../x","macos":"1.0"}`,
	} {
		rec := httptest.NewRecorder()
		s.handleCheckConfirm(rec, httptest.NewRequest("POST", "/api/check/confirm", strings.NewReader(body)))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
			t.Errorf("body=%s 应返回 400/404，得到 %d", body, rec.Code)
		}
	}
}

func TestWorkspacesEmpty(t *testing.T) {
	home := t.TempDir()
	s := &Server{home: home, config: store.Config{}, mux: http.NewServeMux()}
	s.registerRoutes()
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/workspaces", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("空列表 code=%d body=%s", rec.Code, rec.Body)
	}
	got := decodeWorkspaceResponse(t, rec)
	if got.Current != "" || len(got.Workspaces) != 0 || !strings.Contains(rec.Body.String(), `"workspaces":[]`) {
		t.Fatalf("空列表响应异常: %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/tracker/list/all", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("无可用工作区时列表应 500，得到 %d body=%s", rec.Code, rec.Body)
	}
}
