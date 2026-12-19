package locales

import "testing"

func TestAvailable(t *testing.T) {
	infos := Available()
	if len(infos) < 2 || infos[0].Code != Default {
		t.Fatalf("语言列表异常: %+v", infos)
	}
	names := map[string]string{}
	for _, info := range infos {
		names[info.Code] = info.Name
	}
	if names["zh-CN"] == "" || names["en-US"] != "English" {
		t.Fatalf("语言名称异常: %+v", names)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"":            Default,
		"auto":        Default,
		"zh_CN.UTF-8": "zh-CN",
		"zh-Hans":     "zh-CN",
		"en_US.UTF-8": "en-US",
		"en":          "en-US",
		"fr-FR":       Default,
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestTAndFallback(t *testing.T) {
	got := T("en-US", "topbar.ruleCheckSummary", map[string]any{"errors": 2, "warnings": 1})
	if got != "2 errors / 1 warnings" {
		t.Fatalf("en-US = %q", got)
	}
	got = T("zh-CN", "topbar.ruleCheckSummary", map[string]any{"errors": 2, "warnings": 1})
	if got != "2 个错误 / 1 个警告" {
		t.Fatalf("zh-CN = %q", got)
	}
	if got := T("en-US", "missing.key", nil); got != "missing.key" {
		t.Fatalf("缺失 key = %q", got)
	}
}
