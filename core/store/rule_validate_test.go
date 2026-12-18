package store

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestRuleSemanticValidation(t *testing.T) {
	// v_type / d_type 覆盖时无需 type
	if is := parseIssues(t, infoHead+`[config]
v_url = "https://x/v"
v_type = "regex"
v_position = "v([0-9.]+)"
d_url = "https://x/d"
d_type = "html_selector"
d_position = { selector = "a", attr = "href" }
`); len(is) != 0 {
		t.Fatalf("v_type/d_type 覆盖时不应报错: %+v", is)
	}

	// github 缺 owner
	if is := parseIssues(t, infoHead+`[config]
type = "github"
repo = "r"
`); !hasIssue(is, "error", "缺少 owner") {
		t.Fatalf("应报 github 缺少 owner: %+v", is)
	}

	// regex 类型但 position 对象缺少 regex
	if is := parseIssues(t, infoHead+`[config]
type = "regex"
url = "https://x"
v_position = { selector = "a" }
`); !hasIssue(is, "warn", "缺少 regex") {
		t.Fatalf("应报 position 形态错误: %+v", is)
	}

	// 正则无法编译
	if is := parseIssues(t, infoHead+`[config]
type = "regex"
url = "https://x"
v_position = "([0-9"
`); !hasIssue(is, "warn", "正则无法编译") {
		t.Fatalf("应报正则无法编译: %+v", is)
	}

	// url 缺少 scheme
	if is := parseIssues(t, infoHead+`[config]
type = "json"
url = "example.com/api"
`); !hasIssue(is, "warn", "不是 http(s) 链接") {
		t.Fatalf("应报 url scheme: %+v", is)
	}
}

// 拼写错误的解析器类型必须在规则检查阶段就报出来
// 旧实现一路放行，直到运行时才炸出一个字面量 "<nil>" 的“版本号”
func TestValidateRejectsUnknownParserType(t *testing.T) {
	cases := []struct {
		name string
		cfg  PlatConfig
		want string
	}{
		{"type 拼错", PlatConfig{Type: "jsno", VPosition: []any{"v"}, DPosition: []any{"d"}}, "jsno"},
		{"v_type 拼错", PlatConfig{Type: "json", VType: "xml1", VPosition: []any{"v"}, DPosition: []any{"d"}}, "xml1"},
		{"d_type 拼错", PlatConfig{Type: "json", DType: "regexp", VPosition: []any{"v"}, DPosition: []any{"d"}}, "regexp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			issues := validatePlatConfig("config", tc.cfg)
			if !hasIssue(issues, "error", tc.want) {
				t.Errorf("未报出未知类型 %q: %+v", tc.want, issues)
			}
		})
	}
}

// 合法的 6 种解析器不得被误伤
func TestValidateAcceptsAllParserTypes(t *testing.T) {
	for _, typ := range []string{"json", "xml", "regex", "html_selector", "github", "direct"} {
		cfg := PlatConfig{Type: typ, VPosition: []any{"v"}, DPosition: []any{"d"}}
		if typ == "github" {
			cfg.Owner, cfg.Repo = "o", "r"
		}
		if typ == "html_selector" {
			cfg.VPosition = map[string]any{"selector": ".v"}
			cfg.DPosition = map[string]any{"selector": ".d"}
		}
		if issues := validatePlatConfig("config", cfg); hasIssue(issues, "error", "解析器") {
			t.Errorf("%s 被误判: %+v", typ, issues)
		}
	}
}

// html_selector 的 take = "all" 仅允许在 d_position
func TestValidateHTMLSelectorAll(t *testing.T) {
	cfg := PlatConfig{
		Type:      "html_selector",
		DPosition: map[string]any{"selector": ".d", "attr": "href", "take": "all"},
	}
	if issues := validatePlatConfig("config", cfg); len(issues) != 0 {
		t.Errorf("d_position 的 take = all 不应报错: %+v", issues)
	}

	cfg.VPosition = map[string]any{"selector": ".v", "take": "all"}
	cfg.DPosition = map[string]any{"selector": ".d", "attr": "href", "take": "all"}
	if issues := validatePlatConfig("config", cfg); !hasIssue(issues, "warn", `take = "all" 仅支持 d_position`) {
		t.Errorf("v_position 的 take = all 应报 warn: %+v", issues)
	}
}

// 未知类型不应在 validatePosition 里重复报错
func TestValidatePositionSkipsUnknownType(t *testing.T) {
	if got := validatePosition("config", "v_position", []any{"v"}, "jsno"); len(got) != 0 {
		t.Errorf("未知类型应由 validatePlatConfig 报 error，validatePosition 不应重复: %+v", got)
	}
}

// IsValidParserType 与 validatePlatConfig 必须用同一份枚举
func TestIsValidParserType(t *testing.T) {
	for _, typ := range []string{"json", "xml", "regex", "html_selector", "github", "direct"} {
		if !IsValidParserType(typ) {
			t.Errorf("%s 应为合法类型", typ)
		}
	}
	for _, typ := range []string{"", "nope", "JSON", "Github", "jsonn"} {
		if IsValidParserType(typ) {
			t.Errorf("%q 不应被视为合法类型", typ)
		}
	}
	if len(validParserTypes) != 6 {
		t.Errorf("枚举大小 = %d，改动时记得同步 checker 侧与文档", len(validParserTypes))
	}
}

// official_website 会被前端直接送进 openUrl。new URL() 对 "javascript:..." 不抛错
// 浏览器分支一旦无校验就会执行规则里带来的脚本
func TestValidateRejectsNonHTTPScheme(t *testing.T) {
	cases := []struct {
		name  string
		value string
		level string
	}{
		{"javascript", "javascript:alert(1)", "error"},
		{"data", "data:text/html,<script>alert(1)</script>", "error"},
		{"vbscript", "vbscript:msgbox(1)", "error"},
		{"file", "file:///etc/passwd", "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := Rule{Info: RuleInfo{AppID: "a", Name: "A", Platforms: []string{"windows"},
				OfficialWebsite: tc.value}}
			found := ""
			for _, is := range r.Validate() {
				if strings.Contains(is.Message, "official_website") {
					found = is.Level
				}
			}
			if found != tc.level {
				t.Errorf("level = %q, want %q（issues: %+v）", found, tc.level, r.Validate())
			}
		})
	}
}

// 合法的官网地址不得被误伤，含协议相对与 http
func TestValidateAcceptsNormalWebsite(t *testing.T) {
	for _, w := range []string{
		"https://example.com",
		"http://example.com/x",
		"//example.com/x", // 协议相对，交由 normalizeURL / 前端补全
		"",
	} {
		r := Rule{Info: RuleInfo{AppID: "a", Name: "A", Platforms: []string{"windows"},
			OfficialWebsite: w}}
		for _, is := range r.Validate() {
			if strings.Contains(is.Message, "official_website") {
				t.Errorf("%q 被误判: %s", w, is.Message)
			}
		}
	}
}

// config 里的 url / v_url / d_url 同样不得使用 javascript: 之类
func TestValidateRejectsNonHTTPSchemeInConfig(t *testing.T) {
	for _, field := range []string{"url", "v_url", "d_url"} {
		cfg := PlatConfig{Type: "json", VPosition: []any{"v"}, DPosition: []any{"d"}}
		switch field {
		case "url":
			cfg.URL = "javascript:alert(1)"
		case "v_url":
			cfg.VURL = "javascript:alert(1)"
		case "d_url":
			cfg.DURL = "javascript:alert(1)"
		}
		issues := validatePlatConfig("config", cfg)
		if !hasIssue(issues, "error", field) {
			t.Errorf("%s = javascript: 未报 error: %+v", field, issues)
		}
	}
}

// direct 的 d_url 允许命令文本，其他字段与其他 d_type 仍按 URL 校验
func TestValidateDirectCommandURL(t *testing.T) {
	ok := []string{
		"git clone --mirror git@github.com:owner/repo.git",
		"git clone https://github.com/owner/repo.git",
		"git clone --mirror git@github.com:owner/repo.git --depth 1",
		`C:\tools\sync.cmd`,
		"https://example.com/app.zip",
		"http://example.com/app.zip",
		"//example.com/app.zip",
	}
	for _, u := range ok {
		cfg := PlatConfig{Type: "json", DType: "direct", DURL: u}
		for _, is := range validatePlatConfig("config", cfg) {
			if strings.Contains(is.Message, "d_url") {
				t.Errorf("d_url = %q 不应报问题: %+v", u, is)
			}
		}
	}

	bad := []struct{ value, level string }{
		{"https:/example.com/app.zip", "warn"},
		{"https:example.com/app.zip", "warn"},
		{"https:///example.com/app.zip", "warn"},
		{`https:\example.com\app.zip`, "warn"},
		{`https:\\example.com\app.zip`, "warn"},
		{"ftp://example.com/app.zip", "warn"},
		{"htps://example.com/app.zip", "warn"},
		{"//", "warn"},
		{"javascript:alert(1)", "error"},
		{"data:text/html,x", "error"},
	}
	for _, tc := range bad {
		cfg := PlatConfig{Type: "json", DType: "direct", DURL: tc.value}
		if !hasIssue(validatePlatConfig("config", cfg), tc.level, "d_url") {
			t.Errorf("d_url = %q 应报 %s: %+v", tc.value, tc.level, validatePlatConfig("config", cfg))
		}
	}

	// 非 direct 的 d_url 仍按 URL 校验
	cfg := PlatConfig{Type: "json", DURL: "git clone --mirror git@github.com:owner/repo.git"}
	if !hasIssue(validatePlatConfig("config", cfg), "warn", "d_url") {
		t.Error("非 direct 的 d_url 命令应报 warn")
	}
	// 只放宽显式 d_url，url 不放宽
	cfg = PlatConfig{Type: "direct", URL: "git clone --mirror git@github.com:owner/repo.git"}
	if !hasIssue(validatePlatConfig("config", cfg), "warn", "url") {
		t.Error("url 中的命令应报 warn")
	}
}

func TestIsCommandValue(t *testing.T) {
	commands := []string{
		"git clone --mirror git@github.com:owner/repo.git",
		"git clone https://github.com/owner/repo.git",
		`C:\tools\sync.cmd`,
	}
	for _, v := range commands {
		if !IsCommandValue(v) {
			t.Errorf("%q 应判为命令", v)
		}
	}
	urls := []string{
		"https://example.com/x",
		"https:/example.com/x",
		"https:example.com/x",
		"//example.com/x",
		"javascript:alert(1)",
		"ftp://example.com/x",
		"",
	}
	for _, v := range urls {
		if IsCommandValue(v) {
			t.Errorf("%q 不应判为命令", v)
		}
	}
}

// config 的 url / v_url / d_url 是服务端取数目标，必须是绝对 http(s)
// 无 scheme 与协议相对都会被 http.NewRequest 拒绝
func TestValidateConfigURLMustBeAbsolute(t *testing.T) {
	for _, u := range []string{"example.com/api", "/relative", "not a url at all"} {
		cfg := PlatConfig{Type: "json", VPosition: []any{"v"}, DPosition: []any{"d"}, URL: u}
		issues := validatePlatConfig("config", cfg)
		if !hasIssue(issues, "warn", "url") {
			t.Errorf("config.url = %q 应报 warn（取数目标必须是绝对 http(s)）: %+v", u, issues)
		}
	}
	// 空字段不报
	cfg := PlatConfig{Type: "json", VPosition: []any{"v"}, DPosition: []any{"d"}}
	for _, is := range validatePlatConfig("config", cfg) {
		if strings.Contains(is.Message, "url") {
			t.Errorf("未设置 url 不应报错: %s", is.Message)
		}
	}
	// 协议相对地址合法：消费方是浏览器与下载器，两者都认 //host
	cfg.URL = "//example.com/x"
	for _, is := range validatePlatConfig("config", cfg) {
		if strings.Contains(is.Message, "url") {
			t.Errorf("协议相对 url 不应报错: %s", is.Message)
		}
	}
}

// 死字段：配了但当前 type 下不会被读取
func TestValidateDeadFields(t *testing.T) {
	cases := []struct {
		name string
		cfg  PlatConfig
		want []string // 期望报出的字段
	}{
		{"github 下 url/v_url/v_position 全死", PlatConfig{
			Type: "github", Owner: "o", Repo: "r", DPosition: "exe",
			URL: "https://x", VURL: "https://y", VPosition: []any{"tag_name"},
			VJoin: "-", DJoin: "-", BaseURL: "https://b",
		}, []string{"baseurl", "d_join", "url", "v_join", "v_position", "v_url"}},
		{"github 下 d_position 是活的（asset 名正则）", PlatConfig{
			Type: "github", Owner: "o", Repo: "r", DPosition: "exe",
		}, nil},
		{"github + d_type=direct 时 d_url 活", PlatConfig{
			Type: "github", DType: "direct", Owner: "o", Repo: "r", DURL: "https://x/{version}.zip",
		}, nil},
		{"github + 非 direct 时 d_url 死", PlatConfig{
			Type: "github", Owner: "o", Repo: "r", DPosition: "exe", DURL: "https://x",
		}, []string{"d_url"}},
		{"非 github 下 owner/repo/per_page/allow_prerelease/pick 死", PlatConfig{
			Type: "json", URL: "https://x", VPosition: []any{"v"}, DPosition: []any{"u"},
			Owner: "o", Repo: "r", PerPage: 5, AllowPrerelease: true, Pick: "max",
		}, []string{"allow_prerelease", "owner", "per_page", "pick", "repo"}},
		{"v_type=direct 时 v_position/v_join 死", PlatConfig{
			Type: "regex", VType: "direct", URL: "1.0", DPosition: []any{"u"},
			VPosition: []any{"v"}, VJoin: "-",
		}, []string{"v_join", "v_position"}},
		{"d_type=direct 时 d_position/d_join/baseurl 死", PlatConfig{
			Type: "regex", URL: "https://x", VPosition: []any{"v"},
			DType: "direct", DURL: "https://x/{version}.zip",
			DPosition: []any{"u"}, DJoin: "-", BaseURL: "https://b",
		}, []string{"baseurl", "d_join", "d_position"}},
		{"两侧都 direct 时 ua/headers 死", PlatConfig{
			Type: "direct", URL: "1.0", UA: "x", Headers: map[string]string{"A": "b"},
		}, []string{"headers", "ua"}},
		{"v_url 与 d_url 都指定时 url 死", PlatConfig{
			Type: "json", URL: "https://shared", VURL: "https://v", DURL: "https://d",
			VPosition: []any{"v"}, DPosition: []any{"u"},
		}, []string{"url"}},
		{"只指定 v_url 时 url 仍是回落来源（活）", PlatConfig{
			Type: "json", URL: "https://shared", VURL: "https://v", DPosition: []any{"u"},
		}, nil},
		{"什么都没配多余的", PlatConfig{
			Type: "json", URL: "https://x", VPosition: []any{"v"}, DPosition: []any{"u"},
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vType := tc.cfg.VType
			if vType == "" {
				vType = tc.cfg.Type
			}
			dType := tc.cfg.DType
			if dType == "" {
				dType = tc.cfg.Type
			}
			got := deadFields(tc.cfg, vType, dType)
			if len(got) != len(tc.want) {
				t.Fatalf("死字段 = %v, want %v", keysOf(got), tc.want)
			}
			for _, w := range tc.want {
				if _, ok := got[w]; !ok {
					t.Errorf("缺少 %s（实际 %v）", w, keysOf(got))
				}
			}
			// 报出的 level 必须是 warn，且带上原因
			for _, is := range validateDeadFields("config", tc.cfg, vType, dType) {
				if is.Level != "warn" {
					t.Errorf("level 应为 warn: %+v", is)
				}
				if !strings.Contains(is.Message, "不会被读取") {
					t.Errorf("消息应说明不会被读取: %s", is.Message)
				}
			}
		})
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// 端到端：linux 把 type 覆盖成 html_selector 后，继承的 owner/repo 变成死字段
func TestValidateRealWorldDeadFields(t *testing.T) {
	const rule = `[info]
app_id = "serein-test"
name = "Serein"
platforms = ["linux"]

[config]
type = "github"
owner = "Vanadiry"
repo = "Serein"
d_position = "unused"

[config.linux]
type = "html_selector"
url = "https://github.com/Vanadiry/Serein/releases"
d_position = { selector = "a[href$='.AppImage']", attr = "href" }
v_position = { selector = "h1", regex = "v(\\d+(?:\\.\\d+)*)" }
`
	p := filepath.Join(t.TempDir(), "Serein.toml")
	if err := os.WriteFile(p, []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	_, issues, err := ParseRuleFile(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, is := range issues {
		t.Logf("  %s: %s", is.Level, is.Message)
		if strings.Contains(is.Message, "config.linux") &&
			(strings.Contains(is.Message, "owner") || strings.Contains(is.Message, "repo")) {
			found[is.Message] = true
		}
	}
	if len(found) != 2 {
		t.Errorf("应报出 linux 的 owner/repo 两条死字段，实际 %d 条: %+v", len(found), issues)
	}
	// 整份规则集不该有别的死字段误报
	warns := 0
	for _, is := range issues {
		if is.Level == "warn" {
			warns++
		}
	}
	if warns != 2 {
		t.Errorf("warn 总数 = %d, want 2（判据若误报会更多）", warns)
	}
}

// github 的 owner/repo 会被拼进 API 路径，不校验字符集就能用 ? & 重塑查询串
func TestValidateRejectsBadGitHubSlug(t *testing.T) {
	bad := []string{"a?per_page=100&", "a/b", "a b", "a#frag", "../evil", "a%2Fb"}
	for _, s := range bad {
		cfg := PlatConfig{Type: "github", Owner: s, Repo: "r", DPosition: "exe"}
		found := false
		for _, is := range validatePlatConfig("config", cfg) {
			if is.Level == "error" && strings.Contains(is.Message, "owner") {
				found = true
			}
		}
		if !found {
			t.Errorf("owner = %q 应报 error", s)
		}
	}
	// 合法值不得误伤（含 GitHub 真实存在的 . 和 -）
	for _, s := range []string{"vanadiry", "Vanadiry", "some.user", "a-b", "a_b", "A1"} {
		cfg := PlatConfig{Type: "github", Owner: s, Repo: s, DPosition: "exe"}
		for _, is := range validatePlatConfig("config", cfg) {
			if is.Level == "error" {
				t.Errorf("owner/repo = %q 被误判: %s", s, is.Message)
			}
		}
	}
}

func TestValidateJSONXMLTake(t *testing.T) {
	for _, typ := range []string{"json", "xml"} {
		valid := PlatConfig{
			Type:      typ,
			VPosition: map[string]any{"path": []any{"versions"}, "take": "max"},
		}
		if issues := validatePlatConfig("config", valid); len(issues) != 0 {
			t.Errorf("%s 合法 path+take 不应报错: %+v", typ, issues)
		}
		missing := PlatConfig{Type: typ, VPosition: map[string]any{"take": "max"}}
		if issues := validatePlatConfig("config", missing); !hasIssue(issues, "warn", "缺少 path") {
			t.Errorf("%s 缺少 path 应报 warn: %+v", typ, issues)
		}
		badPath := PlatConfig{Type: typ, VPosition: map[string]any{"path": "versions"}}
		if issues := validatePlatConfig("config", badPath); !hasIssue(issues, "warn", "path 应为数组") {
			t.Errorf("%s 非法 path 应报 warn: %+v", typ, issues)
		}
		allOnVersion := PlatConfig{Type: typ, VPosition: map[string]any{"path": []any{"v"}, "take": "all"}}
		if issues := validatePlatConfig("config", allOnVersion); !hasIssue(issues, "warn", `take = "all" 仅支持 d_position`) {
			t.Errorf("%s v_position 的 take = all 应报 warn: %+v", typ, issues)
		}
		allOnDownload := PlatConfig{Type: typ, DPosition: map[string]any{"path": []any{"d"}, "take": "all"}}
		if issues := validatePlatConfig("config", allOnDownload); len(issues) != 0 {
			t.Errorf("%s d_position 的 take = all 不应报错: %+v", typ, issues)
		}
	}
}

func TestValidateRegexTake(t *testing.T) {
	valid := PlatConfig{
		Type:      "regex",
		VPosition: map[string]any{"regex": `v(\d+)`, "take": "max"},
	}
	if issues := validatePlatConfig("config", valid); len(issues) != 0 {
		t.Fatalf("合法 regex take 不应报错: %+v", issues)
	}
	missing := PlatConfig{
		Type:      "regex",
		VPosition: map[string]any{"take": "max"},
	}
	if issues := validatePlatConfig("config", missing); !hasIssue(issues, "warn", "缺少 regex") {
		t.Fatalf("缺少 regex 应报 warn: %+v", issues)
	}
	bad := PlatConfig{
		Type:      "regex",
		VPosition: map[string]any{"regex": `v(\d+)`, "take": true},
	}
	if issues := validatePlatConfig("config", bad); !hasIssue(issues, "warn", "take 应为字符串") {
		t.Fatalf("take 类型错误应报 warn: %+v", issues)
	}
}

func TestValidateHTMLSelectorTake(t *testing.T) {
	valid := PlatConfig{
		Type:      "html_selector",
		VPosition: map[string]any{"selector": ".v", "take": "max"},
	}
	if issues := validatePlatConfig("config", valid); len(issues) != 0 {
		t.Fatalf("合法 take 不应报错: %+v", issues)
	}
	bad := PlatConfig{
		Type:      "html_selector",
		VPosition: map[string]any{"selector": ".v", "take": "biggest"},
	}
	if issues := validatePlatConfig("config", bad); !hasIssue(issues, "warn", "take 值") {
		t.Fatalf("非法 take 应报 warn: %+v", issues)
	}
	allOnVersion := PlatConfig{
		Type:      "html_selector",
		VPosition: map[string]any{"selector": ".v", "take": "all"},
	}
	if issues := validatePlatConfig("config", allOnVersion); !hasIssue(issues, "warn", `take = "all" 仅支持 d_position`) {
		t.Fatalf("v_position 的 take = all 应报 warn: %+v", issues)
	}
}

func TestValidatePreRequestBaseURL(t *testing.T) {
	valid := infoHead + `[config]
type = "html_selector"
url = "https://x"
baseurl = "{pre_request.001}"
[pre_request.001]
url = "https://x"
type = "html_selector"
position = { selector = "a", attr = "href" }
`
	if is := parseIssues(t, valid); len(is) != 0 {
		t.Fatalf("合法 pre_request baseurl 不应报错: %+v", is)
	}

	missing := infoHead + `[config]
type = "html_selector"
url = "https://x"
baseurl = "{pre_request.404}"
[pre_request.001]
url = "https://x"
type = "html_selector"
position = { selector = "a", attr = "href" }
`
	if is := parseIssues(t, missing); !hasIssue(is, "error", "baseurl 引用了不存在的 pre_request.404") {
		t.Fatalf("应报不存在的步骤: %+v", is)
	}

	noPre := infoHead + `[config]
type = "json"
url = "https://x"
baseurl = "{pre_request}"
`
	if is := parseIssues(t, noPre); !hasIssue(is, "error", "未配置前置请求") {
		t.Fatalf("应报未配置前置请求: %+v", is)
	}
}
