package checker

import (
	"strings"
	"sync"
	"testing"

	"github.com/vanadiry/serein/core/store"
)

func TestStripVersionAffixes(t *testing.T) {
	oldP, oldS := versionPrefixes.Load(), versionSuffixes.Load()
	t.Cleanup(func() {
		versionPrefixes.Store(oldP)
		versionSuffixes.Store(oldS)
	})

	// 前缀按长度优先（ver 先于 v），后缀同理
	SetVersionPrefixes([]string{"v", "ver"})
	SetVersionSuffixes([]string{"a", "-beta"})

	cases := map[string]string{
		"v1.2.3":      "1.2.3",
		"ver1.2.3":    "1.2.3",
		"1.2.3-beta":  "1.2.3",
		"v1.2.3-beta": "1.2.3",
		"2.0.0":       "2.0.0",
		"":            "",
	}
	for in, want := range cases {
		if got := stripVersionAffixes(in); got != want {
			t.Errorf("stripVersionAffixes(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveDirectURL(t *testing.T) {
	if got, err := resolveDirectURL("https://x/a.bin", "1.0"); err != nil || got != "https://x/a.bin" {
		t.Fatalf("无占位应原样返回: %q %v", got, err)
	}
	if got, err := resolveDirectURL("https://x/{version}/a.bin", "1.0"); err != nil || got != "https://x/1.0/a.bin" {
		t.Fatalf("替换失败: %q %v", got, err)
	}
	if _, err := resolveDirectURL("https://x/{version}/a.bin", ""); err == nil {
		t.Fatal("版本为空且含占位应报错")
	}
}

func TestExtractValue(t *testing.T) {
	// json 单路径
	if v, err := extractValue([]byte(`{"s":"x","n":12}`), "json", []any{"s"}, "", ""); err != nil || toString(v) != "x" {
		t.Fatalf("json: %v %v", v, err)
	}
	// json 多路径拼接
	pos := []any{[]any{"a"}, []any{"b"}}
	if v, err := extractValue([]byte(`{"a":"1","b":"2"}`), "json", pos, "-", ""); err != nil || v != "1-2" {
		t.Fatalf("json join: %v %v", v, err)
	}
	// xml + #text
	if v, err := extractValue([]byte(`<r><v>1.2</v></r>`), "xml", []any{"r", "v", "#text"}, "", ""); err != nil || v != "1.2" {
		t.Fatalf("xml: %v %v", v, err)
	}
	// regex
	if v, err := extractValue([]byte("ver=3.4.5"), "regex", `ver=([0-9.]+)`, "", ""); err != nil || v != "3.4.5" {
		t.Fatalf("regex: %v %v", v, err)
	}
	// html_selector + baseurl
	body := []byte(`<html><body><a class="dl" href="/files/x.bin">x</a></body></html>`)
	pos2 := map[string]any{"selector": ".dl", "attr": "href"}
	if v, err := extractValue(body, "html_selector", pos2, "", "https://h"); err != nil || v != "https://h/files/x.bin" {
		t.Fatalf("selector: %v %v", v, err)
	}
	// 未知类型必须报错。旧实现返回 (nil, nil)，调用方的 toString(nil) 会产出
	// 字面量 "<nil>"，被当成合法版本号写进结果并最终持久化进 user/software.json
	if v, err := extractValue(nil, "nope", nil, "", ""); err == nil {
		t.Fatalf("未知类型应报错，实际返回 %v", v)
	} else if !strings.Contains(err.Error(), "nope") {
		t.Errorf("错误信息应包含出错的类型: %v", err)
	}
	// github / direct 不经由本函数取值，误用要报错而非静默返回 nil
	for _, typ := range []string{"github", "direct"} {
		if _, err := extractValue(nil, typ, nil, "", ""); err == nil {
			t.Errorf("%s 不应经由 extractValue 取值", typ)
		}
	}
}

func TestExtractRegexTake(t *testing.T) {
	body := []byte("ver=1.2.9 ver=1.2.10 ver=1.2.3")
	pos := map[string]any{"regex": `ver=(\d+(?:\.\d+)*)`, "take": "max"}
	if v, err := extractValue(body, "regex", pos, "", ""); err != nil || v != "1.2.10" {
		t.Fatalf("regex take max: %v %v", v, err)
	}
	pos["take"] = "min"
	if v, err := extractValue(body, "regex", pos, "", ""); err != nil || v != "1.2.3" {
		t.Fatalf("regex take min: %v %v", v, err)
	}
	pos["take"] = "last"
	if v, err := extractValue(body, "regex", pos, "", ""); err != nil || v != "1.2.3" {
		t.Fatalf("regex take last: %v %v", v, err)
	}
	pos["take"] = "all"
	if v, err := extractValue(body, "regex", pos, "", ""); err != nil {
		t.Fatalf("regex take all: %v", err)
	} else if list, ok := v.([]string); !ok || len(list) != 3 || list[0] != "1.2.9" || list[1] != "1.2.10" || list[2] != "1.2.3" {
		t.Fatalf("regex take all 结果 = %#v", v)
	}
	if v, err := extractValue(body, "regex", `ver=(\d+(?:\.\d+)*)`, "", ""); err != nil || v != "1.2.9" {
		t.Fatalf("regex string: %v %v", v, err)
	}
	if _, err := extractValue(body, "regex", map[string]any{"take": "max"}, "", ""); err == nil {
		t.Fatal("缺少 regex 应报错")
	}
	if _, err := extractValue([]byte("none"), "regex", pos, "", ""); err == nil {
		t.Fatal("无匹配应报错")
	}
}

func TestMatchRegexErrors(t *testing.T) {
	if _, err := matchRegex("abc", "a(b"); err == nil {
		t.Fatal("非法正则应报错")
	}
	if _, err := matchRegex("abc", "abc"); err == nil {
		t.Fatal("无捕获组应报错")
	}
}

func TestNewPlatformCheckConfig(t *testing.T) {
	pc := store.PlatConfig{
		Type: "json", URL: "https://x", DownloadName: "a-{version}.zip",
		DownloadViaProxy: true, AllowPrerelease: true, VPosition: []any{"v"},
	}
	got := NewPlatformCheckConfig("windows", "App", "0.9", pc)
	if got.OS != "windows" || got.Label != "App" || got.CurrentVersion != "0.9" {
		t.Fatalf("基本字段: %+v", got)
	}
	if !got.AllowPrerelease || !got.DownloadViaProxy || got.DownloadName != "a-{version}.zip" {
		t.Fatalf("透传字段: %+v", got)
	}
	pc.Pick = "max"
	if got := NewPlatformCheckConfig("macos", "App", "0.9", pc); got.Pick != "max" {
		t.Fatalf("pick 未透传: %+v", got)
	}
}

// 拉取动态配置时会在运行时改写前后缀，而检查任务正并发读，不得数据竞争
func TestSetAffixesConcurrent(t *testing.T) {
	oldP, oldS := versionPrefixes.Load(), versionSuffixes.Load()
	t.Cleanup(func() {
		versionPrefixes.Store(oldP)
		versionSuffixes.Store(oldS)
	})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); SetVersionPrefixes([]string{"v", "ver", "release-"}) }()
		go func() { defer wg.Done(); SetVersionSuffixes([]string{"a", "-beta"}) }()
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = stripVersionAffixes("v1.2.3-beta") }()
	}
	wg.Wait()
}

// atomic.Pointer 零值是 nil，未调用过 Set* 时读它不能 panic
// （裸切片时代零值是 nil 切片，range 合法，所以这个坑是引入 atomic 后才有的）
func TestStripAffixesWithoutSet(t *testing.T) {
	oldP, oldS := versionPrefixes.Load(), versionSuffixes.Load()
	t.Cleanup(func() {
		versionPrefixes.Store(oldP)
		versionSuffixes.Store(oldS)
	})
	versionPrefixes.Store(nil)
	versionSuffixes.Store(nil)

	if got := stripVersionAffixes("v1.2.3"); got != "v1.2.3" {
		t.Errorf("未配置前后缀时应原样返回，实际 %q", got)
	}
}
