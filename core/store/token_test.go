package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/log"
)

func TestInitGeneratesAPITokenOnFirstCreate(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(log.CloseLogger)
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Serein.APIToken) != 64 {
		t.Fatalf("首次创建应生成 64 位令牌，实际长度 %d", len(cfg.Serein.APIToken))
	}
	path := filepath.Join(home, "config.toml")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), `api_token = "`+cfg.Serein.APIToken+`"`) {
		t.Fatal("配置文件里没有写入令牌")
	}

	// 再次启动不应修改配置文件
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("再次启动不应修改配置文件")
	}
	again, err := LoadConfig(home)
	if err != nil {
		t.Fatal(err)
	}
	if again.Serein.APIToken != cfg.Serein.APIToken {
		t.Fatal("重启后令牌应保持不变")
	}
}

func TestInitLeavesExistingConfigWithoutTokenUntouched(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(log.CloseLogger)
	body := `[serein]
host = "127.0.0.1"
port = 12510
fetch_concurrency = 16
`
	path := filepath.Join(home, "config.toml")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(home)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Serein.APIToken != "" {
		t.Fatalf("缺少 api_token 时应留空，实际为 %q", cfg.Serein.APIToken)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != body {
		t.Fatal("已有配置缺少 api_token 时不应被修改")
	}
}

func TestLoadConfigReadsAPIToken(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "config.toml")
	body := "[serein]\napi_token = \"abc\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(home)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Serein.APIToken != "abc" {
		t.Fatalf("令牌 = %q", cfg.Serein.APIToken)
	}
}
