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

func setupDownloadContextServer(t *testing.T) (*Server, string) {
	t.Helper()
	home := t.TempDir()
	ensureTestWorkspace(home)
	mainDir := writeTestWorkspace(t, home, "main", 1)
	if err := os.WriteFile(filepath.Join(mainDir, "workspace.toml"),
		[]byte("name = \"Main\"\norder = 1\ndownload_dir = \"ws\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	writeRawTracker(t, mainDir, "t", "display_name = \"T\"\ndownload_dir = \"top\"\n[[tracker]]\napp_id = \"a\"\ndownload_dir = \"entry\"\n[[tracker]]\napp_id = \"b\"\n")
	s := newTestServer(home)
	s.config.Downloader.DownloadDir = "/global"
	return s, mainDir
}

func TestResolveDownloadDirContextSuccess(t *testing.T) {
	s, _ := setupDownloadContextServer(t)
	dir, warnings, ctxErr := s.resolveDownloadDir("main", "t", "a")
	if dir != "/global/ws/entry" || len(warnings) != 0 || ctxErr != "" {
		t.Fatalf("条目覆盖异常: dir=%q warnings=%v ctxErr=%q", dir, warnings, ctxErr)
	}
	dir, warnings, ctxErr = s.resolveDownloadDir("main", "t", "b")
	if dir != "/global/ws/top" || len(warnings) != 0 || ctxErr != "" {
		t.Fatalf("Tracker 顶层异常: dir=%q warnings=%v ctxErr=%q", dir, warnings, ctxErr)
	}
}

func TestResolveDownloadDirContextFallback(t *testing.T) {
	s, _ := setupDownloadContextServer(t)

	// 缺少任一上下文标识：不叠加工作区/Tracker 层，直接回退全局目录
	dir, warnings, ctxErr := s.resolveDownloadDir("", "t", "a")
	if dir != "/global" || len(warnings) != 0 || ctxErr == "" {
		t.Fatalf("缺少 workspace 应回退全局: dir=%q warnings=%v ctxErr=%q", dir, warnings, ctxErr)
	}
	if _, _, ctxErr := s.resolveDownloadDir("main", "", "a"); ctxErr == "" {
		t.Fatal("缺少 tracker_id 应报告错误")
	}
	if _, _, ctxErr := s.resolveDownloadDir("main", "t", ""); ctxErr == "" {
		t.Fatal("缺少 app_id 应报告错误")
	}
	// 错误上下文同样回退全局
	for _, args := range [][3]string{
		{"missing", "t", "a"},
		{"main", "../bad", "a"},
		{"main", "t", "missing-app"},
	} {
		dir, _, ctxErr := s.resolveDownloadDir(args[0], args[1], args[2])
		if dir != "/global" || ctxErr == "" {
			t.Errorf("args=%v 应回退全局并报错: dir=%q ctxErr=%q", args, dir, ctxErr)
		}
	}
	// 全局为空时目录为空，交由下载器
	s.config.Downloader.DownloadDir = ""
	dir, _, ctxErr = s.resolveDownloadDir("", "t", "a")
	if dir != "" || ctxErr == "" {
		t.Fatalf("全局为空应不传目录: dir=%q ctxErr=%q", dir, ctxErr)
	}
}

func captureAria2Dir(t *testing.T) (*httptest.Server, *map[string]any) {
	t.Helper()
	var options map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params []any `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("解析 aria2 请求失败: %v", err)
		}
		if len(req.Params) >= 3 {
			options, _ = req.Params[2].(map[string]any)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"serein","result":"gid-1"}`))
	}))
	return srv, &options
}

func TestHandleCallDownloaderUsesContextDir(t *testing.T) {
	s, _ := setupDownloadContextServer(t)
	srv, options := captureAria2Dir(t)
	defer srv.Close()
	s.config.Downloader.Method = store.DownloaderList{"aria2"}
	s.config.Downloader.Aria2.Endpoint = srv.URL + "/jsonrpc"
	s.config.Downloader.Aria2.Secret = "secret"

	req := httptest.NewRequest("POST", "/api/call/downloader", strings.NewReader(
		`{"url":"https://example.com/a.zip","workspace_id":"main","tracker_id":"t","app_id":"a"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	s.handleCallDownloader(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	if got := (*options)["dir"]; got != "/global/ws/entry" {
		t.Fatalf("aria2 dir = %#v, options=%v", got, *options)
	}

	// 缺少上下文：回退全局目录
	*options = nil
	req = httptest.NewRequest("POST", "/api/call/downloader",
		strings.NewReader(`{"url":"https://example.com/b.zip"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	s.handleCallDownloader(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	if got := (*options)["dir"]; got != "/global" {
		t.Fatalf("回退全局目录异常: %#v", got)
	}

	// 全局也为空：不传 dir
	s.config.Downloader.DownloadDir = ""
	*options = nil
	req = httptest.NewRequest("POST", "/api/call/downloader",
		strings.NewReader(`{"url":"https://example.com/c.zip"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	s.handleCallDownloader(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	if _, ok := (*options)["dir"]; ok {
		t.Fatalf("不应传 dir: %v", *options)
	}
}

func TestRenderDownloadCommandArgs(t *testing.T) {
	args := renderDownloadCommandArgs(
		[]string{"aria2c", "--dir={dir}", "{url}"},
		"https://example.com/a.zip",
		"/tmp/下载",
	)
	if len(args) != 3 || args[0] != "aria2c" || args[1] != "--dir=/tmp/下载" || args[2] != "https://example.com/a.zip" {
		t.Fatalf("args=%q", args)
	}
	args = renderDownloadCommandArgs([]string{"aria2c", "--dir={dir}", "{url}"}, "https://example.com/a.zip", "")
	if args[1] != "--dir=" {
		t.Fatalf("空目录应替换为空串: %q", args)
	}
}

func TestHandleCallDownloaderRejectsRemote(t *testing.T) {
	s, _ := setupDownloadContextServer(t)
	req := httptest.NewRequest("POST", "/api/call/downloader", strings.NewReader(`{"url":"https://example.com/a.zip"}`))
	req.RemoteAddr = "192.168.1.5:12345"
	rec := httptest.NewRecorder()
	s.handleCallDownloader(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("远程访问不应允许调用本地下载器接口，code=%d body=%s", rec.Code, rec.Body)
	}
}

func TestResolveDownloadDirContextWarnings(t *testing.T) {
	s, mainDir := setupDownloadContextServer(t)
	// 全局为空且工作区为相对路径：产生解析警告
	if err := os.WriteFile(filepath.Join(mainDir, "workspace.toml"),
		[]byte("name = \"Main\"\norder = 1\ndownload_dir = \"ws\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s.config.Downloader.DownloadDir = ""
	dir, warnings, ctxErr := s.resolveDownloadDir("main", "t", "a")
	if dir != "" || ctxErr != "" || len(warnings) == 0 {
		t.Fatalf("相对路径应警告: dir=%q warnings=%v ctxErr=%q", dir, warnings, ctxErr)
	}
}
