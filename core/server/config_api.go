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
	return (&Server{}).formatSourceURL(url)
}

func (s *Server) formatSourceURL(url string) string {
	if strings.Contains(url, "Vanadiry/SereinRulesList") {
		return s.t("config.sourceOfficial", nil)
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

func (s *Server) buildConfigKV(cfg store.Config) map[string]string {
	configured := s.t("config.configured", nil)
	notConfigured := s.t("config.notConfigured", nil)
	unconfigured := s.t("config.unconfigured", nil)
	kv := map[string]string{
		"listen_address":         fmt.Sprintf("%s:%d", cfg.Serein.Host, cfg.Serein.Port),
		"downloader":             s.formatDownloaderChain(cfg.Downloader),
		"fetch_concurrency":      fmt.Sprintf("%d", cfg.Serein.FetchConcurrency),
		"rule_fetch_concurrency": fmt.Sprintf("%d", cfg.Serein.EffectiveRuleFetchConcurrency()),
		"default_platforms":      strings.Join(cfg.Serein.Platforms, ", "),
	}
	if downloaderUses(cfg.Downloader, "aria2") {
		kv["aria2_endpoint"] = cfg.Downloader.Aria2.EffectiveEndpoint()
		if strings.TrimSpace(cfg.Downloader.Aria2.Secret) != "" {
			kv["aria2_secret"] = configured
		} else {
			kv["aria2_secret"] = notConfigured
		}
	}
	if downloaderUses(cfg.Downloader, "command") {
		kv["command_args"] = formatCommandArgs(cfg.Downloader.Command.Args)
	}

	if len(cfg.Sources.Rules) > 0 {
		var labels []string
		for _, url := range cfg.Sources.Rules {
			labels = append(labels, s.formatSourceURL(url))
		}
		kv["rule_sources"] = strings.Join(labels, "\n")
	} else {
		kv["rule_sources"] = unconfigured
	}

	if len(cfg.Sources.Profiles) > 0 {
		var labels []string
		for _, url := range cfg.Sources.Profiles {
			labels = append(labels, s.formatSourceURL(url))
		}
		kv["profile_sources"] = strings.Join(labels, "\n")
	} else {
		kv["profile_sources"] = unconfigured
	}

	if cfg.Proxy.Host != "" && cfg.Proxy.Port > 0 {
		kv["proxy"] = fmt.Sprintf("%s:%d", cfg.Proxy.Host, cfg.Proxy.Port)
	} else {
		kv["proxy"] = unconfigured
	}
	return kv
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	kv := s.buildConfigKV(s.config)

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
