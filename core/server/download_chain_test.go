package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/store"
)

func TestSendToAria2(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("解析请求失败: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"serein","result":"gid-1"}`))
	}))
	defer srv.Close()

	cfg := store.Aria2DownloadConfig{
		Endpoint: srv.URL + "/jsonrpc",
		Secret:   "topsecret",
	}
	if err := sendToAria2(cfg, "https://example.com/a.zip", "/tmp/downloads"); err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if got["jsonrpc"] != "2.0" || got["method"] != "aria2.addUri" {
		t.Errorf("请求 = %v", got)
	}
	params, ok := got["params"].([]any)
	if !ok || len(params) != 3 {
		t.Fatalf("params = %#v", got["params"])
	}
	if params[0] != "token:topsecret" {
		t.Errorf("token = %v", params[0])
	}
	urls, ok := params[1].([]any)
	if !ok || len(urls) != 1 || urls[0] != "https://example.com/a.zip" {
		t.Errorf("urls = %#v", params[1])
	}
	options, ok := params[2].(map[string]any)
	if !ok || options["dir"] != "/tmp/downloads" {
		t.Errorf("options = %#v", params[2])
	}
}

func TestSendToAria2Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"serein","error":{"code":1,"message":"Unauthorized"}}`))
	}))
	defer srv.Close()

	cfg := store.Aria2DownloadConfig{Endpoint: srv.URL + "/jsonrpc", Secret: "topsecret"}
	err := sendToAria2(cfg, "https://example.com/a.zip", "")
	if err == nil || !strings.Contains(err.Error(), "Unauthorized") {
		t.Fatalf("应返回 RPC 错误，实际 %v", err)
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Errorf("错误信息不应包含密钥: %v", err)
	}
	if err := sendToAria2(store.Aria2DownloadConfig{Endpoint: "ftp://x/jsonrpc"}, "https://example.com/a.zip", ""); err == nil {
		t.Fatal("非法 endpoint 应报错")
	}
}

func TestDispatchDownloadChain(t *testing.T) {
	exe, err := exec.LookPath("true")
	if err != nil {
		t.Skip("没有 true 命令")
	}

	oldOpen := openBrowser
	t.Cleanup(func() { openBrowser = oldOpen })
	var opened string
	openBrowser = func(u string) { opened = u }

	// aria2 连接失败后继续尝试 command
	s := &Server{config: store.Config{}}
	s.config.Downloader.Method = store.DownloaderList{"aria2", "command"}
	s.config.Downloader.Aria2.Endpoint = "http://127.0.0.1:1/jsonrpc"
	s.config.Downloader.Aria2.Secret = "secret"
	s.config.Downloader.Command.Args = []string{exe, "{url}"}
	status, msg := s.dispatchDownload("https://example.com/a.zip", "")
	if status != "ok" || msg != "已调用 "+exe {
		t.Fatalf("状态 = %q 消息 = %q", status, msg)
	}
	if opened != "" {
		t.Errorf("不应回落到浏览器，实际打开 %q", opened)
	}

	// 全部失败后回落浏览器
	opened = ""
	s.config.Downloader.Method = store.DownloaderList{"aria2"}
	status, msg = s.dispatchDownload("https://example.com/b.zip", "")
	if status != "ok" || opened != "https://example.com/b.zip" {
		t.Fatalf("状态 = %q 消息 = %q 打开 = %q", status, msg, opened)
	}
	if !strings.Contains(msg, "aria2 RPC 调用失败") || !strings.Contains(msg, "已在浏览器中打开") {
		t.Errorf("消息 = %q", msg)
	}

	// 默认配置直接使用浏览器
	opened = ""
	s.config = store.Config{}
	status, msg = s.dispatchDownload("https://example.com/c.zip", "")
	if status != "ok" || opened != "https://example.com/c.zip" || msg != "已在浏览器中打开" {
		t.Fatalf("默认: 状态 = %q 消息 = %q 打开 = %q", status, msg, opened)
	}

	// command 找不到时回落到浏览器
	opened = ""
	s.config.Downloader.Method = store.DownloaderList{"command"}
	s.config.Downloader.Command.Args = []string{"definitely-not-a-command-serein", "{url}"}
	status, msg = s.dispatchDownload("https://example.com/d.zip", "")
	if status != "ok" || opened != "https://example.com/d.zip" || !strings.Contains(msg, "未找到") {
		t.Fatalf("命令缺失: 状态 = %q 消息 = %q 打开 = %q", status, msg, opened)
	}
}

func TestCommandPathWithSpace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 shell 脚本")
	}
	dir := filepath.Join(t.TempDir(), "dir with space")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	program, err := runDownloadCommand(store.CommandDownloadConfig{
		Args: []string{script, "{url}", "{dir}"},
	}, "https://example.com/a.zip", "/tmp/downloads")
	if err != nil || program != script {
		t.Fatalf("program = %q err = %v", program, err)
	}
}
