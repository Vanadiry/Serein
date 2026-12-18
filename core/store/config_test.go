package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeTOMLWithBOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(DefaultConfigTOML)...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := decodeTOML(path, &cfg); err != nil {
		t.Fatalf("带 BOM 的配置应能解析: %v", err)
	}
	if cfg.Serein.Host != "127.0.0.1" || cfg.Serein.Port != 12510 {
		t.Fatalf("解析结果异常: %+v", cfg.Serein)
	}
	if len(cfg.Sources.Rules) != 1 || len(cfg.Sources.Profiles) != 1 {
		t.Fatalf("默认源配置解析异常: %+v", cfg.Sources)
	}
}

func TestLegacySourceConfigRejected(t *testing.T) {
	cases := []struct {
		name string
		toml string
		want string
	}{
		{"rule_sources", "[[rule_sources]]\nurl = \"https://example.com/_source.json\"\n", "rule_sources 已移除"},
		{"profile", "[profile]\nurl = \"https://example.com/profile.json\"\n", "profile 已移除"},
		{"sources.profile", "[sources]\nprofile = \"https://example.com/profile.json\"\n", "sources.profile 已移除"},
		{"serein.rule_source_dev", "[serein]\nrule_source_dev = \"/tmp/source.json\"\n", "serein.rule_source_dev 已移除"},
		{"sources.rule_source_dev", "[sources]\nrule_source_dev = \"/tmp/source.json\"\n", "sources.rule_source_dev 已移除"},
		{"sources.rules_dev", "[sources]\nrules_dev = [\"/tmp/source\"]\n", "sources.rules_dev 已移除"},
		{"download", "[download]\nconcurrency = 8\n", "download 已移除"},
		{"tracker.platforms", "[tracker]\nplatforms = [\"macos\"]\n", "tracker.platforms 已移除"},
		{"access.allow_private", "[access]\nallow_private = true\n", "access.allow_private 已移除"},
		{"access.github_token", "[access]\ngithub_token = \"x\"\n", "access.github_token 已移除"},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		if err := os.WriteFile(path, []byte(tc.toml), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfig(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestSourcesConfigParse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	data := `[sources]
rules = ["https://example.com/_source.json", "/tmp/private/_source.json"]
profiles = ["https://example.com/profile.json", "/tmp/private/profile.json"]
source_dev = ["/tmp/a", "/tmp/b"]
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources.Rules) != 2 ||
		cfg.Sources.Rules[0] != "https://example.com/_source.json" ||
		cfg.Sources.Rules[1] != "/tmp/private/_source.json" {
		t.Errorf("rules = %v", cfg.Sources.Rules)
	}
	if len(cfg.Sources.Profiles) != 2 ||
		cfg.Sources.Profiles[0] != "https://example.com/profile.json" ||
		cfg.Sources.Profiles[1] != "/tmp/private/profile.json" {
		t.Errorf("profiles = %v", cfg.Sources.Profiles)
	}
	if len(cfg.Sources.SourceDev) != 2 ||
		cfg.Sources.SourceDev[0] != "/tmp/a" ||
		cfg.Sources.SourceDev[1] != "/tmp/b" {
		t.Errorf("source_dev = %v", cfg.Sources.SourceDev)
	}
}

func TestDownloadConfigParse(t *testing.T) {
	// method 只接受数组
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[downloader]\nmethod = \"ndm\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(dir); err == nil {
		t.Fatal("字符串 method 应解析失败")
	}

	dir = t.TempDir()
	path = filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[downloader]\nmethod = [\"aria2\", \"command\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Downloader.Method) != 2 || cfg.Downloader.Method[0] != "aria2" || cfg.Downloader.Method[1] != "command" {
		t.Errorf("数组解析 = %v", cfg.Downloader.Method)
	}

	dir = t.TempDir()
	path = filepath.Join(dir, "config.toml")
	data := `[downloader]
method = ["aria2"]
aria2.endpoint = "http://127.0.0.1:6801/jsonrpc"
aria2.secret = "s3cret"
command.args = ["/path with space/app", "{url}"]
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Downloader.Aria2.EffectiveEndpoint() != "http://127.0.0.1:6801/jsonrpc" ||
		cfg.Downloader.Aria2.Secret != "s3cret" {
		t.Errorf("aria2 配置 = %+v", cfg.Downloader.Aria2)
	}
	if len(cfg.Downloader.Command.Args) != 2 || cfg.Downloader.Command.Args[0] != "/path with space/app" {
		t.Errorf("command 配置 = %+v", cfg.Downloader.Command)
	}
	if got := (Aria2DownloadConfig{}).EffectiveEndpoint(); got != DefaultAria2Endpoint {
		t.Errorf("默认 endpoint = %q", got)
	}
	if got := (DownloaderConfig{}).EffectiveDownloaders(); len(got) != 1 || got[0] != "browser" {
		t.Errorf("默认 downloader = %v", got)
	}
}

func TestValidateDownloadConfig(t *testing.T) {
	base := func(dl ...string) Config {
		return Config{
			Serein:     SereinConfig{Host: "127.0.0.1", Port: 12510, FetchConcurrency: 4},
			Downloader: DownloaderConfig{Method: DownloaderList(dl)},
		}
	}
	cases := []struct {
		name string
		cfg  Config
		want string
	}{
		{"默认浏览器合法", base(), ""},
		{"未识别下载器", base("aria2", "aria1"), "downloader.method"},
		{"空字符串下载器", base(""), "downloader.method"},
		{"aria2 缺少密钥", base("aria2"), "downloader.aria2.secret 不能为空"},
		{"aria2 非法端点", func() Config {
			c := base("aria2")
			c.Downloader.Aria2.Endpoint = "ftp://127.0.0.1:6800/jsonrpc"
			c.Downloader.Aria2.Secret = "s"
			return c
		}(), "downloader.aria2.endpoint 不合法"},
		{"aria2 默认端点加密钥合法", func() Config {
			c := base("aria2")
			c.Downloader.Aria2.Secret = "s"
			return c
		}(), ""},
		{"command 缺少 args", base("command"), "downloader.command.args 不能为空"},
		{"command 缺少 {url}", func() Config {
			c := base("command")
			c.Downloader.Command.Args = []string{"aria2c"}
			return c
		}(), "downloader.command.args 缺少 {url}"},
		{"command 第一项为空", func() Config {
			c := base("command")
			c.Downloader.Command.Args = []string{"", "{url}"}
			return c
		}(), "downloader.command.args 第一项不能为空"},
		{"command 路径含空格合法", func() Config {
			c := base("command")
			c.Downloader.Command.Args = []string{"/path with space/aria2c", "{url}"}
			return c
		}(), ""},
		{"未使用的配置不校验", func() Config {
			c := base("browser")
			c.Downloader.Aria2.Endpoint = "bad"
			return c
		}(), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := tc.cfg.Validate()
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("不应报错: %v", errs)
				}
				return
			}
			found := false
			for _, e := range errs {
				if strings.Contains(e, tc.want) {
					found = true
				}
			}
			if !found {
				t.Fatalf("错误应含 %q，实际 %v", tc.want, errs)
			}
		})
	}
}

func TestAccessAllowPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	data := []byte("[serein]\nhost = \"127.0.0.1\"\nport = 12510\nallow_private = true\n[access]\ntoken.github = \"ghp_test\"\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if !cfg.Serein.AllowPrivate {
		t.Fatal("allow_private = true 应解析为 true")
	}
	if cfg.Access.Token.Github != "ghp_test" {
		t.Errorf("token.github = %q", cfg.Access.Token.Github)
	}
}

func TestProxyURL(t *testing.T) {
	if u := (Config{}).ProxyURL(); u != nil {
		t.Fatalf("未配置应返回 nil，得到 %v", u)
	}
	if u := (Config{Proxy: ProxyConfig{Host: "h", Port: 0}}).ProxyURL(); u != nil {
		t.Fatalf("端口非法应返回 nil，得到 %v", u)
	}
	if u := (Config{Proxy: ProxyConfig{Host: "h", Port: 70000}}).ProxyURL(); u != nil {
		t.Fatalf("端口越界应返回 nil，得到 %v", u)
	}
	u := (Config{Proxy: ProxyConfig{Host: "127.0.0.1", Port: 7890}}).ProxyURL()
	if u == nil || u.String() != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %v", u)
	}
}

func TestConfigValidate(t *testing.T) {
	valid := Config{
		Serein: SereinConfig{Host: "127.0.0.1", Port: 8080, FetchConcurrency: 4},
	}
	if errs := valid.Validate(); len(errs) != 0 {
		t.Fatalf("合法配置不应报错: %v", errs)
	}

	bad := Config{
		Proxy: ProxyConfig{Port: 1080}, // 有 port 无 host
	}
	errs := bad.Validate()
	// serein.host 空 + serein.port 非法 + fetch_concurrency<1 + proxy.port 无 host
	if len(errs) != 4 {
		t.Fatalf("应报 4 个错误，得到 %d: %v", len(errs), errs)
	}
}
