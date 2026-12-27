package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/log"
)

func writeWorkspaceMeta(t *testing.T, home, id, body string) {
	t.Helper()
	dir := filepath.Join(home, "workspaces", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workspace.toml"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestInitCreatesDefaultWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(log.CloseLogger)
	if err := Init(home); err != nil {
		t.Fatal(err)
	}

	wsDir := filepath.Join(home, "workspaces", DefaultWorkspaceID)
	for _, p := range []string{
		filepath.Join(wsDir, "workspace.toml"),
		filepath.Join(wsDir, "tracker"),
		filepath.Join(wsDir, "user"),
		filepath.Join(home, "settings"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("缺少 %s: %v", p, err)
		}
	}
	for _, old := range []string{"tracker", "user", filepath.Join("user", "settings")} {
		if _, err := os.Stat(filepath.Join(home, old)); !os.IsNotExist(err) {
			t.Errorf("不应创建旧目录 %s", old)
		}
	}
	if got := PreferencePath(home); got != filepath.Join(home, "settings", "preferences.json") {
		t.Errorf("PreferencePath = %q", got)
	}
	list, err := LoadWorkspaces(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != DefaultWorkspaceID || list[0].Order != 0 {
		t.Fatalf("默认工作区 = %+v", list)
	}
}

func TestInitRecreatesDefaultOnlyWhenNoWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(log.CloseLogger)
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	wsDir := filepath.Join(home, "workspaces", DefaultWorkspaceID)
	if err := os.RemoveAll(wsDir); err != nil {
		t.Fatal(err)
	}
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wsDir, "workspace.toml")); err != nil {
		t.Fatalf("没有工作区时应重建 _default: %v", err)
	}

	if err := os.RemoveAll(wsDir); err != nil {
		t.Fatal(err)
	}
	writeWorkspaceMeta(t, home, "mine", "order = 1\n")
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wsDir); !os.IsNotExist(err) {
		t.Fatalf("已有有效工作区时不应重建 _default: %v", err)
	}
}

func TestLoadWorkspacesSortsAndSkipsInvalid(t *testing.T) {
	home := t.TempDir()
	writeWorkspaceMeta(t, home, "b", "name = \"乙工作区\"\norder = 1\ndownload_dir = \"  /tmp/b  \"\n")
	writeWorkspaceMeta(t, home, "a", "order = 1\n")
	writeWorkspaceMeta(t, home, "c", "order = 0\n")
	writeWorkspaceMeta(t, home, "broken", "order = [\n")
	if err := os.MkdirAll(filepath.Join(home, "workspaces", "missing"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "workspaces", "notdir"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}

	list, err := LoadWorkspaces(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].ID != "c" || list[1].ID != "a" || list[2].ID != "b" {
		t.Fatalf("工作区排序异常: %+v", list)
	}
	if list[2].DownloadDir != "/tmp/b" {
		t.Fatalf("download_dir 未解析: %+v", list[2])
	}
	if list[2].Name != "乙工作区" || list[2].DisplayName() != "乙工作区" {
		t.Fatalf("name 未解析: %+v", list[2])
	}
	if list[1].Name != "" || list[1].DisplayName() != "a" {
		t.Fatalf("未配置 name 应回落到目录名: %+v", list[1])
	}

	// 再次扫描同一个坏状态不应重复发事件
	ch := events.Subscribe()
	defer events.Unsubscribe(ch)
	drainEvents(ch)
	if _, err := LoadWorkspaces(home); err != nil {
		t.Fatal(err)
	}
	select {
	case data := <-ch:
		var evt events.Event
		if err := json.Unmarshal(data, &evt); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("同一坏状态不应重复发送警告: %+v", evt)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLoadWorkspacesWarnsOnceAndSeesRuntimeChanges(t *testing.T) {
	home := t.TempDir()
	ch := events.Subscribe()
	defer events.Unsubscribe(ch)
	drainEvents(ch)

	writeWorkspaceMeta(t, home, "good", "order = 1\n")
	if err := os.MkdirAll(filepath.Join(home, "workspaces", "nometa"), 0700); err != nil {
		t.Fatal(err)
	}
	list, err := LoadWorkspaces(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "good" {
		t.Fatalf("应只包含有效工作区: %+v", list)
	}
	select {
	case data := <-ch:
		var evt events.Event
		if err := json.Unmarshal(data, &evt); err != nil {
			t.Fatal(err)
		}
		if evt.Context != "[workspace]" || evt.Message == "" {
			t.Fatalf("警告事件异常: %+v", evt)
		}
	case <-time.After(time.Second):
		t.Fatal("坏目录应发警告事件")
	}

	// 运行时补上 workspace.toml 后立即生效，无需重启
	writeWorkspaceMeta(t, home, "nometa", "order = 0\n")
	list, err = LoadWorkspaces(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "nometa" {
		t.Fatalf("新增工作区应被立即识别: %+v", list)
	}
	// 删除目录后同样立即消失
	if err := os.RemoveAll(filepath.Join(home, "workspaces", "good")); err != nil {
		t.Fatal(err)
	}
	list, err = LoadWorkspaces(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "nometa" {
		t.Fatalf("删除工作区应被立即识别: %+v", list)
	}
}

func TestWorkspaceIDValidation(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, filepath.Join("x", "y")} {
		if ValidWorkspaceID(bad) {
			t.Errorf("%q 不应通过校验", bad)
		}
		if _, err := WorkspaceDir(t.TempDir(), bad); err == nil {
			t.Errorf("WorkspaceDir(%q) 应报错", bad)
		}
	}
	for _, good := range []string{DefaultWorkspaceID, "work-1", "我的工作区"} {
		if !ValidWorkspaceID(good) {
			t.Errorf("%q 应通过校验", good)
		}
	}
	home := t.TempDir()
	dir, err := WorkspaceDir(home, DefaultWorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "workspaces", DefaultWorkspaceID)
	if dir != want {
		t.Fatalf("WorkspaceDir = %q, want %q", dir, want)
	}
}
