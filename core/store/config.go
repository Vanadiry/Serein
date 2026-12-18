package store

import (
	"bytes"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type SourcesConfig struct {
	Rules     []string `toml:"rules,omitempty"`
	Profiles  []string `toml:"profiles,omitempty"`
	SourceDev []string `toml:"source_dev,omitempty"` // 可选：本地开发目录（含 _source.json 或 profile.json）
}

type Config struct {
	Serein     SereinConfig                 `toml:"serein"`
	Downloader DownloaderConfig             `toml:"downloader"`
	Access     AccessConfig                 `toml:"access"`
	Proxy      ProxyConfig                  `toml:"proxy"`
	Sources    SourcesConfig                `toml:"sources"`
	RuleValues map[string]map[string]string `toml:"rule_values,omitempty"`
}

// ProxyConfig 上游拉取使用的 HTTP 代理，host 为空则不启用
type ProxyConfig struct {
	Host string `toml:"host"`
	Port int    `toml:"port"`
}

// ProxyURL 返回配置的代理地址；未配置或非法则返回 nil
func (c Config) ProxyURL() *url.URL {
	if c.Proxy.Host == "" || c.Proxy.Port < 1 || c.Proxy.Port > 65535 {
		return nil
	}
	return &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(c.Proxy.Host, strconv.Itoa(c.Proxy.Port)),
	}
}

type SereinConfig struct {
	Host             string   `toml:"host"`
	Port             int      `toml:"port"`
	FetchConcurrency int      `toml:"fetch_concurrency"`
	Platforms        []string `toml:"platforms,omitempty"`
	AllowPrivate     bool     `toml:"allow_private,omitempty"` // 放行私网与保留地址，关闭 SSRF 防护
}

// DownloaderList 下载器名称列表，TOML 中只接受字符串数组
type DownloaderList []string

// DefaultAria2Endpoint 为 aria2 未配置 endpoint 时的默认地址
const DefaultAria2Endpoint = "http://127.0.0.1:6800/jsonrpc"

type Aria2DownloadConfig struct {
	Endpoint string `toml:"endpoint,omitempty"`
	Secret   string `toml:"secret,omitempty"`
}

// EffectiveEndpoint 返回实际使用的 aria2 RPC 地址
func (a Aria2DownloadConfig) EffectiveEndpoint() string {
	if ep := strings.TrimSpace(a.Endpoint); ep != "" {
		return ep
	}
	return DefaultAria2Endpoint
}

type CommandDownloadConfig struct {
	Args []string `toml:"args,omitempty"`
}

type DownloaderConfig struct {
	Method  DownloaderList        `toml:"method,omitempty"`
	Aria2   Aria2DownloadConfig   `toml:"aria2,omitempty"`
	Command CommandDownloadConfig `toml:"command,omitempty"`
}

// EffectiveDownloaders 返回实际使用的下载器顺序，未配置时为 browser
func (c DownloaderConfig) EffectiveDownloaders() []string {
	if len(c.Method) == 0 {
		return []string{"browser"}
	}
	return append([]string(nil), c.Method...)
}

type AccessConfig struct {
	Token TokenConfig `toml:"token,omitempty"`
}

type TokenConfig struct {
	Github string `toml:"github,omitempty"`
}

func LoadConfig(home string) (Config, error) {
	path := filepath.Join(home, "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	data = trimBOM(data)
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err == nil {
		for _, key := range []string{"rule_sources", "profile"} {
			if _, ok := raw[key]; ok {
				return Config{}, fmt.Errorf("read config: %s 已移除", key)
			}
		}
		if sources, ok := raw["sources"].(map[string]any); ok {
			if _, ok := sources["profile"]; ok {
				return Config{}, fmt.Errorf("read config: sources.profile 已移除")
			}
		}
		if serein, ok := raw["serein"].(map[string]any); ok {
			if _, ok := serein["rule_source_dev"]; ok {
				return Config{}, fmt.Errorf("read config: serein.rule_source_dev 已移除")
			}
		}
		if sources, ok := raw["sources"].(map[string]any); ok {
			for _, key := range []string{"rule_source_dev", "rules_dev"} {
				if _, ok := sources[key]; ok {
					return Config{}, fmt.Errorf("read config: sources.%s 已移除", key)
				}
			}
		}
		if _, ok := raw["download"]; ok {
			return Config{}, fmt.Errorf("read config: download 已移除")
		}
		if tracker, ok := raw["tracker"].(map[string]any); ok {
			if _, ok := tracker["platforms"]; ok {
				return Config{}, fmt.Errorf("read config: tracker.platforms 已移除")
			}
		}
		if access, ok := raw["access"].(map[string]any); ok {
			if _, ok := access["allow_private"]; ok {
				return Config{}, fmt.Errorf("read config: access.allow_private 已移除")
			}
			if _, ok := access["github_token"]; ok {
				return Config{}, fmt.Errorf("read config: access.github_token 已移除")
			}
		}
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	return cfg, nil
}

func decodeTOML(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return toml.Unmarshal(trimBOM(data), v)
}

// trimBOM 去掉 UTF-8 BOM，部分编辑器（如 Windows 记事本）保存时会写入
func trimBOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
}

func encodeTOML(path string, v any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(v)
}

// Validate 校验会影响程序正常运行的字段，返回全部错误
func (c Config) Validate() []string {
	var errs []string
	if c.Serein.Host == "" {
		errs = append(errs, "serein.host 不能为空")
	}
	if c.Serein.Port < 1 || c.Serein.Port > 65535 {
		errs = append(errs, fmt.Sprintf("serein.port 值为 %d，不合法，应当在 1-65535 之间", c.Serein.Port))
	}
	if c.Serein.FetchConcurrency < 1 {
		errs = append(errs, fmt.Sprintf("serein.fetch_concurrency 值为 %d，不合法，应当大于等于 1", c.Serein.FetchConcurrency))
	}
	usedDownloaders := map[string]bool{}
	for _, dl := range c.Downloader.EffectiveDownloaders() {
		switch dl {
		case "browser", "ndm", "aria2", "command":
			usedDownloaders[dl] = true
		default:
			errs = append(errs, fmt.Sprintf("downloader.method 值 %q 不合法，应当为 browser、ndm、aria2 或 command", dl))
		}
	}
	if usedDownloaders["aria2"] {
		ep := c.Downloader.Aria2.EffectiveEndpoint()
		u, err := url.Parse(ep)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, "downloader.aria2.endpoint 不合法，应当为 http 或 https 地址")
		}
		if strings.TrimSpace(c.Downloader.Aria2.Secret) == "" {
			errs = append(errs, "downloader.aria2.secret 不能为空")
		}
	}
	if usedDownloaders["command"] {
		args := c.Downloader.Command.Args
		if len(args) == 0 {
			errs = append(errs, "downloader.command.args 不能为空")
		} else {
			if strings.TrimSpace(args[0]) == "" {
				errs = append(errs, "downloader.command.args 第一项不能为空")
			}
			hasURL := false
			for _, a := range args {
				if strings.Contains(a, "{url}") {
					hasURL = true
					break
				}
			}
			if !hasURL {
				errs = append(errs, "downloader.command.args 缺少 {url}")
			}
		}
	}
	if c.Proxy.Host == "" && c.Proxy.Port != 0 {
		errs = append(errs, "填写了 proxy.port 但缺少 proxy.host")
	} else if c.Proxy.Host != "" && (c.Proxy.Port < 1 || c.Proxy.Port > 65535) {
		errs = append(errs, fmt.Sprintf("proxy.port 值为 %d，不合法，应当在 1-65535 之间", c.Proxy.Port))
	}
	return errs
}

// ValidationError 汇总配置校验错误
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	return "配置有误: " + strings.Join(e.Errors, "; ")
}
