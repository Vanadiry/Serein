package server

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/vanadiry/serein/core/store"
)

var (
	reGitHubURL = regexp.MustCompile(`github\.com/([^/]+/[^/]+)`)
	reRawGitHub = regexp.MustCompile(`raw\.githubusercontent\.com/([^/]+/[^/]+)`)
)

func formatSourceURL(url string) string {
	if strings.Contains(url, "Vanadiry/SereinRulesList") {
		return "Serein 官方源"
	}
	if m := reGitHubURL.FindStringSubmatch(url); m != nil {
		return m[1] + " (GitHub)"
	}
	if m := reRawGitHub.FindStringSubmatch(url); m != nil {
		return m[1] + " (GitHub Raw)"
	}
	return url
}

func formatCommandArgs(args []string) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		if strings.ContainsAny(arg, " \t\"'") {
			parts[i] = strconv.Quote(arg)
		} else {
			parts[i] = arg
		}
	}
	return strings.Join(parts, " ")
}

func buildConfigKV(cfg store.Config) map[string]string {
	kv := map[string]string{
		"监听地址": fmt.Sprintf("%s:%d", cfg.Serein.Host, cfg.Serein.Port),
		"下载器":  formatDownloaderChain(cfg.Downloader),
		"拉取并发": fmt.Sprintf("%d", cfg.Serein.FetchConcurrency),
		"默认平台": strings.Join(cfg.Serein.Platforms, ", "),
	}
	if downloaderUses(cfg.Downloader, "aria2") {
		kv["aria2 端点"] = cfg.Downloader.Aria2.EffectiveEndpoint()
		if strings.TrimSpace(cfg.Downloader.Aria2.Secret) != "" {
			kv["aria2 密钥"] = "已设置"
		} else {
			kv["aria2 密钥"] = "未设置"
		}
	}
	if downloaderUses(cfg.Downloader, "command") {
		kv["命令参数"] = formatCommandArgs(cfg.Downloader.Command.Args)
	}

	if len(cfg.Sources.Rules) > 0 {
		var labels []string
		for _, url := range cfg.Sources.Rules {
			labels = append(labels, formatSourceURL(url))
		}
		kv["规则源"] = strings.Join(labels, "\n")
	} else {
		kv["规则源"] = "未配置"
	}

	if len(cfg.Sources.Profiles) > 0 {
		var labels []string
		for _, url := range cfg.Sources.Profiles {
			labels = append(labels, formatSourceURL(url))
		}
		kv["动态配置"] = strings.Join(labels, "\n")
	} else {
		kv["动态配置"] = "未配置"
	}

	if cfg.Proxy.Host != "" && cfg.Proxy.Port > 0 {
		kv["代理"] = fmt.Sprintf("%s:%d", cfg.Proxy.Host, cfg.Proxy.Port)
	} else {
		kv["代理"] = "未配置"
	}
	return kv
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	kv := buildConfigKV(s.config)

	profileData := map[string]any{}
	if p, ok := s.getProfile(); ok {
		profileData["known_extensions"] = p.KnownExtensions
		profileData["version_prefixes"] = p.VersionPrefixes
		profileData["version_suffixes"] = p.VersionSuffixes
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"config":     kv,
		"profile":    profileData,
		"source_dev": s.config.Sources.SourceDev,
	})
}
