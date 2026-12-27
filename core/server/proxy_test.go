package server

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vanadiry/serein/core/checker"
)

func TestProxySignVerify(t *testing.T) {
	secret, _ := newProxySecret()
	s := &Server{proxySecret: secret}

	u := s.proxyURL("https://example.com/a/vspackage", "pub.ext-1.2.3.vsix")
	pu, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	q := pu.Query()
	if q.Get("name") != "pub.ext-1.2.3.vsix" {
		t.Fatalf("name = %q", q.Get("name"))
	}
	if !s.verifyProxy(q.Get("url"), q.Get("name"), q.Get("exp"), q.Get("sig")) {
		t.Fatal("自签 URL 应通过校验")
	}
	if s.verifyProxy(q.Get("url"), "tampered.vsix", q.Get("exp"), q.Get("sig")) {
		t.Fatal("篡改 name 应失败")
	}
	if s.verifyProxy(q.Get("url")+"x", q.Get("name"), q.Get("exp"), q.Get("sig")) {
		t.Fatal("篡改 url 应失败")
	}
	if s.verifyProxy(q.Get("url"), q.Get("name"), "1", q.Get("sig")) {
		t.Fatal("过期应失败")
	}
}

func TestProxyURLExpiry(t *testing.T) {
	secret, _ := newProxySecret()
	s := &Server{proxySecret: secret}
	now := time.Now().Unix()
	u := s.proxyURL("https://example.com/a/vspackage", "a.vsix")
	pu, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	exp, err := strconv.ParseInt(pu.Query().Get("exp"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	want := int64(proxyExpiry / time.Second)
	got := exp - now
	if got < want-2 || got > want+2 {
		t.Fatalf("签名有效期 = %ds, want ~%ds", got, want)
	}
}

// 命令不生成下载代理地址
func TestAttachProxySkipsCommand(t *testing.T) {
	secret, _ := newProxySecret()
	s := &Server{proxySecret: secret}
	resp := checker.CheckResponse{Platforms: map[string]checker.CheckPlatform{
		"windows": {
			URL:              "git clone --mirror git@github.com:owner/repo.git",
			IsCommand:        true,
			DownloadViaProxy: true,
		},
	}}
	s.attachProxyURL(&resp)
	if resp.Platforms["windows"].ProxyURL != nil {
		t.Error("命令不应生成下载代理地址")
	}
}

// 多个下载链接逐个生成签名代理地址
func TestAttachProxySignsMultipleURLs(t *testing.T) {
	secret, _ := newProxySecret()
	s := &Server{proxySecret: secret}
	urls := []string{"https://a.example/one.zip", "https://b.example/two.zip"}
	resp := checker.CheckResponse{AppID: "app", Platforms: map[string]checker.CheckPlatform{
		"extra": {
			LatestVersion:    "1.0",
			URL:              urls,
			DownloadViaProxy: true,
			DownloadName:     "app-{version}.zip",
		},
	}}
	s.attachProxyURL(&resp)
	got, ok := resp.Platforms["extra"].ProxyURL.([]string)
	if !ok || len(got) != len(urls) {
		t.Fatalf("ProxyURL = %#v, want %d 项", resp.Platforms["extra"].ProxyURL, len(urls))
	}
	for i, raw := range got {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("url") != urls[i] {
			t.Errorf("第 %d 项签名目标 = %q, want %q", i, q.Get("url"), urls[i])
		}
		if !s.verifyProxy(q.Get("url"), q.Get("name"), q.Get("exp"), q.Get("sig")) {
			t.Errorf("第 %d 项签名校验失败", i)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		`a/b\c:d*e?f"g<h>i|j`: "a_b_c_d_e_f_g_h_i_j",
		"  ..  ":              "",
		"normal-1.2.3.zip":    "normal-1.2.3.zip",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}

	// 超长中文文件名按字节上限截断时不能切开 UTF-8 字符，扩展名尽量保留
	long := strings.Repeat("中", 100) + ".zip"
	got := sanitizeFilename(long)
	if !utf8.ValidString(got) {
		t.Fatalf("截断后不是合法 UTF-8: %q", got)
	}
	if len(got) > maxProxyName || !strings.HasSuffix(got, ".zip") {
		t.Fatalf("截断结果异常: len=%d name=%q", len(got), got)
	}
	if !utf8.ValidString(sanitizeFilename(strings.Repeat("中", 100))) {
		t.Fatal("无扩展名超长文件名截断后不是合法 UTF-8")
	}
}

func TestFilenameFromResponse(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	resp.Header.Set("Content-Disposition", `attachment; filename="up.bin"`)
	if got := filenameFromResponse(resp, "https://x/y/vspackage"); got != "up.bin" {
		t.Fatalf("按 Content-Disposition = %q", got)
	}
	empty := &http.Response{Header: http.Header{}}
	if got := filenameFromResponse(empty, "https://x/y/foo.dmg"); got != "foo.dmg" {
		t.Fatalf("回退 URL 末段 = %q", got)
	}
}
