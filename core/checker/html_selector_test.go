package checker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractSelectorAll(t *testing.T) {
	body := []byte(`<html><body>
<a class="pkg" href="/files/pkg-rapt.zip">rapt</a>
<a class="pkg" href="/files/pkg-renios.zip">renios</a>
<a class="other" href="/files/other.zip">other</a>
</body></html>`)
	pos := map[string]any{
		"selector": `a[href$='-rapt.zip'], a[href$='-renios.zip']`,
		"attr":     "href",
		"all":      true,
	}
	v, warns, err := extractValueWithWarnings(body, "html_selector", pos, "", "https://example.com")
	if err != nil {
		t.Fatalf("提取失败: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("不应有告警: %v", warns)
	}
	got, ok := v.([]string)
	if !ok {
		t.Fatalf("结果应为 []string，实际 %T", v)
	}
	want := []string{"https://example.com/files/pkg-rapt.zip", "https://example.com/files/pkg-renios.zip"}
	if len(got) != len(want) {
		t.Fatalf("结果 = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("结果[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestExtractSelectorAllPartialFailure(t *testing.T) {
	body := []byte(`<html><body>
<a class="dl" href="/files/a-1.zip">a</a>
<a class="dl" href="/files/b-2.zip">b</a>
<a class="dl" href="/files/readme.txt">bad</a>
<a class="dl">no href</a>
</body></html>`)
	pos := map[string]any{
		"selector": "a.dl",
		"attr":     "href",
		"regex":    `(/files/[ab]-\d+\.zip)`,
		"all":      true,
	}
	v, warns, err := extractValueWithWarnings(body, "html_selector", pos, "", "https://h")
	if err != nil {
		t.Fatalf("部分失败不应整体报错: %v", err)
	}
	got, ok := v.([]string)
	if !ok || len(got) != 2 {
		t.Fatalf("结果 = %#v, want 2 项", v)
	}
	if got[0] != "https://h/files/a-1.zip" || got[1] != "https://h/files/b-2.zip" {
		t.Errorf("结果 = %v", got)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "2 个匹配元素未能提取") {
		t.Errorf("告警 = %v", warns)
	}
}

func TestExtractSelectorAllNoMatch(t *testing.T) {
	_, _, err := extractValueWithWarnings([]byte(`<html><body></body></html>`), "html_selector",
		map[string]any{"selector": ".none", "attr": "href", "all": true}, "", "")
	if err == nil || !strings.Contains(err.Error(), "未找到选择器") {
		t.Fatalf("无匹配应报错: %v", err)
	}
}

func TestHTMLSelectorAllEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body>
<a class="pkg" href="/renpy-rapt.zip">a</a>
<a class="pkg" href="/renpy-renios.zip">b</a>
<a class="pkg" href="/readme.txt">c</a>
</body></html>`))
	}))
	defer srv.Close()

	cfg := PlatformCheckConfig{
		OS:        "windows",
		Type:      "html_selector",
		URL:       srv.URL,
		VType:     "direct",
		VURL:      "1.0",
		DType:     "html_selector",
		BaseURL:   "https://cdn.example.com/downloads",
		DPosition: map[string]any{"selector": "a.pkg", "attr": "href", "regex": `(/renpy-[a-z]+\.zip)`, "all": true},
	}
	pr, err := RunPlatformCheck(context.Background(), cfg, srv.Client())
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	urls, ok := pr.URL.([]string)
	if !ok || len(urls) != 2 {
		t.Fatalf("URL = %#v, want 2 项", pr.URL)
	}
	if urls[0] != "https://cdn.example.com/downloads/renpy-rapt.zip" ||
		urls[1] != "https://cdn.example.com/downloads/renpy-renios.zip" {
		t.Errorf("拼接结果 = %v", urls)
	}
	if len(pr.Warnings) != 1 || !strings.Contains(pr.Warnings[0], "1 个匹配元素未能提取") {
		t.Errorf("告警 = %v", pr.Warnings)
	}

	cp := newCheckPlatform(cfg, pr, nil)
	if len(cp.Warnings) != 1 {
		t.Errorf("CheckPlatform 应带上告警: %+v", cp)
	}
	got, ok := cp.URL.([]string)
	if !ok || len(got) != 2 {
		t.Errorf("CheckPlatform.URL = %#v", cp.URL)
	}
}

func TestHTMLSelectorAllRejectedOnVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body><span class="v">1.0</span><span class="v">2.0</span></body></html>`))
	}))
	defer srv.Close()

	cfg := PlatformCheckConfig{
		OS:        "windows",
		Type:      "html_selector",
		URL:       srv.URL,
		VPosition: map[string]any{"selector": ".v", "all": true},
	}
	if _, err := RunPlatformCheck(context.Background(), cfg, srv.Client()); err == nil ||
		!strings.Contains(err.Error(), "v_position 不支持 all") {
		t.Fatalf("版本号使用 all 应报错: %v", err)
	}
}

func TestNewCheckPlatformCopiesWarnings(t *testing.T) {
	cp := newCheckPlatform(PlatformCheckConfig{}, PlatformResult{Warnings: []string{"w"}}, nil)
	if len(cp.Warnings) != 1 || cp.Warnings[0] != "w" {
		t.Fatalf("告警未透传: %+v", cp)
	}
}
