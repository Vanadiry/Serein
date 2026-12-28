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

	"github.com/vanadiry/serein/locales"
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
	Host                 string   `toml:"host"`
	Port                 int      `toml:"port"`
	APIToken             string   `toml:"api_token,omitempty"`
	FetchConcurrency     int      `toml:"fetch_concurrency"`
	RuleFetchConcurrency int      `toml:"rule_fetch_concurrency,omitempty"`
	Platforms            []string `toml:"platforms,omitempty"`
	AllowPrivate         bool     `toml:"allow_private,omitempty"` // 放行私网与保留地址，关闭 SSRF 防护
}

// DefaultRuleFetchConcurrency 为未配置规则拉取并发时的默认值
const DefaultRuleFetchConcurrency = 4

// EffectiveRuleFetchConcurrency 返回规则拉取实际使用的并发数，未配置时回落默认值
func (s SereinConfig) EffectiveRuleFetchConcurrency() int {
	if s.RuleFetchConcurrency <= 0 {
		return DefaultRuleFetchConcurrency
	}
	return s.RuleFetchConcurrency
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
	Method      DownloaderList        `toml:"method,omitempty"`
	DownloadDir string                `toml:"download_dir,omitempty"`
	Aria2       Aria2DownloadConfig   `toml:"aria2,omitempty"`
	Command     CommandDownloadConfig `toml:"command,omitempty"`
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
		return Config{}, fmt.Errorf("%s: %w", locales.Get("store.readConfigPrefix", nil), err)
	}
	data = trimBOM(data)
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", locales.Get("store.readConfigPrefix", nil), err)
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
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(v); err != nil {
		return err
	}
	return WriteAtomic(path, buf.Bytes(), 0644)
}

// Validate 校验会影响程序正常运行的字段，返回全部错误
func (c Config) Validate() []string {
	var errs []string
	if c.Serein.Host == "" {
		errs = append(errs, locales.Get("store.hostRequired", nil))
	}
	if c.Serein.Port < 1 || c.Serein.Port > 65535 {
		errs = append(errs, locales.Get("store.portRange", map[string]any{"port": c.Serein.Port}))
	}
	if c.Serein.FetchConcurrency < 1 {
		errs = append(errs, locales.Get("store.concurrencyRange", map[string]any{
			"field": "serein.fetch_concurrency",
			"value": c.Serein.FetchConcurrency,
		}))
	}
	if c.Serein.RuleFetchConcurrency < 0 {
		errs = append(errs, locales.Get("store.concurrencyRange", map[string]any{
			"field": "serein.rule_fetch_concurrency",
			"value": c.Serein.RuleFetchConcurrency,
		}))
	}
	usedDownloaders := map[string]bool{}
	for _, dl := range c.Downloader.EffectiveDownloaders() {
		switch dl {
		case "browser", "aria2", "command":
			usedDownloaders[dl] = true
		default:
			errs = append(errs, locales.Get("store.downloaderMethodInvalid", map[string]any{"method": dl}))
		}
	}
	if usedDownloaders["aria2"] {
		ep := c.Downloader.Aria2.EffectiveEndpoint()
		u, err := url.Parse(ep)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, locales.Get("store.aria2EndpointInvalid", nil))
		}
		if strings.TrimSpace(c.Downloader.Aria2.Secret) == "" {
			errs = append(errs, locales.Get("store.aria2SecretRequired", nil))
		}
	}
	if usedDownloaders["command"] {
		args := c.Downloader.Command.Args
		if len(args) == 0 {
			errs = append(errs, locales.Get("store.commandArgsRequired", nil))
		} else {
			if strings.TrimSpace(args[0]) == "" {
				errs = append(errs, locales.Get("store.commandArgsFirstRequired", nil))
			}
			hasURL := false
			for _, a := range args {
				if strings.Contains(a, "{url}") {
					hasURL = true
					break
				}
			}
			if !hasURL {
				errs = append(errs, locales.Get("store.commandArgsUrlRequired", nil))
			}
		}
	}
	if c.Proxy.Host == "" && c.Proxy.Port != 0 {
		errs = append(errs, locales.Get("store.proxyHostRequired", nil))
	} else if c.Proxy.Host != "" && (c.Proxy.Port < 1 || c.Proxy.Port > 65535) {
		errs = append(errs, locales.Get("store.proxyPortRange", map[string]any{"port": c.Proxy.Port}))
	}
	return errs
}

// ValidationError 汇总配置校验错误
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	return locales.Get("store.configInvalid", map[string]any{"detail": strings.Join(e.Errors, "; ")})
}
