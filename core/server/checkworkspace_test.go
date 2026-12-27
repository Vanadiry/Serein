package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/store"
)

func writeRawTracker(t *testing.T, wsDir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(wsDir, "tracker"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "tracker", name+".toml"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestHandleCheckCrossWorkspaceValidation(t *testing.T) {
	home := t.TempDir()
	ensureTestWorkspace(home)
	writeTestWorkspace(t, home, "second", 1)
	s := newTestServer(home)
	s.registerRoutes()

	bad := []string{
		`{"scope":"trackers","all_workspaces":true}`,
		`{"scope":"all","all_workspaces":true,"workspace_id":"second"}`,
		`{"scope":"all","all_workspaces":true,"tracker_ids":["t"]}`,
		`{"scope":"all","all_workspaces":true,"ids":{"second":{"t":["a"]}}}`,
		`{"scope":"ids","ids":{"t":["a"]}}`,
		`{"scope":"ids","ids":{"../bad":{"t":["a"]}}}`,
		`{"scope":"ids","ids":{"missing":{"t":["a"]}}}`,
	}
	for _, body := range bad {
		rec := httptest.NewRecorder()
		s.handleCheck(rec, httptest.NewRequest("POST", "/api/check", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Errorf("body=%s code=%d body=%s", body, rec.Code, rec.Body)
		}
	}
}

func TestHandleCheckCrossWorkspaceScopes(t *testing.T) {
	home := t.TempDir()
	defaultDir := ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	writeRawTracker(t, defaultDir, "t", "display_name = \"Default\"\n[[tracker]]\napp_id = \"a\"\n")
	writeRawTracker(t, secondDir, "t", "display_name = \"Second\"\n[[tracker]]\napp_id = \"b\"\n")
	s := newTestServer(home)
	s.registerRoutes()

	run := func(body string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.handleCheck(rec, httptest.NewRequest("POST", "/api/check", strings.NewReader(body)))
		if rec.Code == http.StatusOK {
			waitCheckUnlocked(t, s)
		}
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}

	code, resp := run(`{"scope":"all","all_workspaces":true}`)
	if code != http.StatusOK {
		t.Fatalf("all_workspaces code=%d body=%s", code, resp)
	}
	var task struct {
		TaskID string `json:"task_id"`
		Total  string `json:"total"`
	}
	if err := json.Unmarshal([]byte(resp), &task); err != nil {
		t.Fatal(err)
	}
	if task.Total != "2" || task.TaskID == "" {
		t.Fatalf("应汇总两个工作区的条目: %+v", task)
	}

	code, resp = run(`{"scope":"all","workspace_id":"second"}`)
	if code != http.StatusOK {
		t.Fatalf("workspace_id code=%d body=%s", code, resp)
	}
	task = struct {
		TaskID string `json:"task_id"`
		Total  string `json:"total"`
	}{}
	if err := json.Unmarshal([]byte(resp), &task); err != nil {
		t.Fatal(err)
	}
	if task.Total != "1" {
		t.Fatalf("指定工作区应只检查一个条目: %+v", task)
	}

	code, resp = run(`{"scope":"ids","ids":{"second":{"t":["b"]}}}`)
	if code != http.StatusOK {
		t.Fatalf("ids 新结构 code=%d body=%s", code, resp)
	}
	task = struct {
		TaskID string `json:"task_id"`
		Total  string `json:"total"`
	}{}
	if err := json.Unmarshal([]byte(resp), &task); err != nil {
		t.Fatal(err)
	}
	if task.Total != "1" {
		t.Fatalf("按工作区 ids 检查条目数异常: %+v", task)
	}

	// 多选模式仍只支持当前工作区
	list, err := s.buildCheckListForWorkspace(store.Workspace{ID: "second"}, secondDir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].workspaceID != "second" || list[0].workspaceName != "second" {
		t.Fatalf("检查列表缺少工作区归属: %+v", list)
	}
}

func TestHandleCheckStateAllWorkspaceCounts(t *testing.T) {
	home := t.TempDir()
	defaultDir := ensureTestWorkspace(home)
	secondDir := writeTestWorkspace(t, home, "second", 1)
	// VSIX Tracker 的条目始终可检查，不依赖规则文件
	writeRawTracker(t, defaultDir, "v", "display_name = \"V\"\ntype = \"msvsix\"\n\n[tracker]\napp_id = [\"a.b\", \"c.d\"]\n")
	writeRawTracker(t, secondDir, "v", "display_name = \"V\"\ntype = \"msvsix\"\n\n[tracker]\napp_id = [\"x.y\"]\n")
	s := newTestServer(home)
	s.registerRoutes()
	s.mergeFailedState("second", map[string][]string{"v": {"x.y"}}, map[string][]string{"v": {"x.y"}})

	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/check/state", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	var out struct {
		AllChecked bool `json:"all_checked"`
		AllMissing int  `json:"all_workspaces_missing"`
		AllFailed  int  `json:"all_workspaces_failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.AllMissing != 3 || out.AllFailed != 1 {
		t.Fatalf("所有工作区统计异常: %+v body=%s", out, rec.Body)
	}
}

func TestCheckTargetsNestedWorkspace(t *testing.T) {
	var f checkTargets
	f.add("w1", "t", "a")
	f.add("w1", "t", "a")
	f.add("w2", "t", "b")
	got := f.snapshot()
	if len(got) != 2 || len(got["w1"]["t"]) != 1 || got["w1"]["t"][0] != "a" {
		t.Fatalf("w1 目标异常: %+v", got)
	}
	if len(got["w2"]["t"]) != 1 || got["w2"]["t"][0] != "b" {
		t.Fatalf("w2 目标异常: %+v", got)
	}
}
