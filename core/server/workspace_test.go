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
		t.Fatalf("展示名应暂用 id: %+v", got.Workspaces[1])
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
