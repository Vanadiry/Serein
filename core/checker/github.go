// GitHub Release 解析器。一次 /releases 请求，返回最新（非预发布）版本
// 复用 JSON 步进引擎：[0, "tag_name"] 为最新
package checker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/vanadiry/serein/core/httpx"

	"github.com/vanadiry/serein/locales"
)

const (
	githubAPI = "https://api.github.com/repos"
	// repos API 默认返回 30 条数据，可能触发相应上限
	// 以 defaultPerPage 限制返回 3 条，可以覆盖大多数仓库，规则可用 per_page 覆盖
	defaultPerPage = 3
)

// GitHubConfig GitHub Release 检查参数
type GitHubConfig struct {
	Owner           string
	Repo            string
	PerPage         int
	UA              string
	Headers         map[string]string
	DPosition       any
	AllowPrerelease bool   // true 时不过滤 prerelease，直接取最新一条
	Take            string // first（默认）/ last / max / min
	Label           string // 事件标题里的标识，为空时回退 owner/repo
}

// CheckGitHub 请求 /releases，返回最新非预发布版本及其下载链接
func CheckGitHub(ctx context.Context, cfg GitHubConfig, client *http.Client) (PlatformResult, error) {
	perPage := cfg.PerPage
	if perPage <= 0 {
		perPage = defaultPerPage
	}
	url := fmt.Sprintf("%s/%s/%s/releases?per_page=%d", githubAPI, cfg.Owner, cfg.Repo, perPage)
	headers := mergeHeaders(cfg.Headers, "application/vnd.github+json")
	body, err := httpx.Request(ctx, client, url, cfg.UA, headers)
	if err != nil {
		return PlatformResult{}, fmt.Errorf("github: %w", err)
	}

	root, err := parseJSON(body)
	if err != nil {
		return PlatformResult{}, fmt.Errorf("github: %w", err)
	}

	arr, ok := root.([]any)
	if !ok {
		// 尝试解析错误消息
		if errMap, ok := root.(map[string]any); ok {
			if msg, ok := errMap["message"].(string); ok {
				return PlatformResult{}, fmt.Errorf("github: %s", msg)
			}
		}
		return PlatformResult{}, fmt.Errorf("%s", locales.Get("checker.githubUnexpectedFormat", nil))
	}

	return pickLatestRelease(root, arr, cfg, perPage)
}

// pickLatestRelease 从已解析的 releases 数组里选出目标 release，取出版本号与下载链接
// 与 HTTP 无关，便于单测，githubAPI 是硬编码常量，没法指向测试服务
// warn 收集到 PlatformResult.Warnings，由 server 归入本次检查的错误列表
// 不走事件总线，那是程序运行期的问题通道，不该混进某一次 task 的产出
// 必须是局部状态，本函数会被并发调用
func pickLatestRelease(root any, arr []any, cfg GitHubConfig, perPage int) (PlatformResult, error) {
	var warns []string
	collect := func(msg string) {
		for _, w := range warns {
			if w == msg {
				return
			}
		}
		warns = append(warns, msg)
	}

	var versions []string
	var indexes []int
	for i := range arr {
		tag, err := extractGitHubVersion(root, i)
		if err != nil {
			continue
		}
		if !cfg.AllowPrerelease && isGitHubPrerelease(root, i, collect) {
			continue
		}
		versions = append(versions, tag)
		indexes = append(indexes, i)
	}

	if len(versions) == 0 {
		// 版本号与下载链接同时取不到时根因唯一，即没有可用的 release
		// 拆成“未能提取版本”与“未能提取链接”两条会让用户以为是两个问题
		reason := locales.Get("checker.githubNoRelease", nil)
		if len(arr) > 0 {
			if cfg.AllowPrerelease {
				reason = locales.Get("checker.githubNoTag", map[string]any{"count": perPage})
			} else {
				reason = locales.Get("checker.githubOnlyPrerelease", map[string]any{"count": perPage})
			}
		}
		var latest PlatformResult
		latest.Warnings = warns
		return latest, fmt.Errorf("%s", locales.Get("checker.githubNoUsableRelease", map[string]any{"reason": reason}))
	}

	idx, ok := selectIndex(versions, cfg.Take)
	if !ok {
		return PlatformResult{Warnings: warns}, fmt.Errorf("%s", locales.Get("checker.githubInvalidTake", map[string]any{"take": cfg.Take}))
	}
	selected := indexes[idx]
	latest := PlatformResult{LatestVersion: versions[idx]}
	latest.URL = extractGitHubAssets(root, selected, cfg.DPosition, collect)

	// 取到版本号但没有下载链接：同样算失败。否则 UI 会显示“有更新”
	// 用户点确认后版本落盘，软件却永远装不上，且没有任何提示
	if urlEmpty(latest.URL) {
		why := locales.Get("checker.githubNoAssetMatch", nil)
		if cfg.DPosition == nil {
			why = locales.Get("checker.githubMissingDPosition", nil)
		}
		latest.Warnings = warns
		return latest, errors.New(why)
	}

	latest.Warnings = warns
	return latest, nil
}

func extractGitHubVersion(root any, idx int) (string, error) {
	ver, err := stepJSON(root, []any{int64(idx), "tag_name"}, "")
	if err != nil {
		return "", err
	}
	return stripVersionAffixes(fmt.Sprintf("%v", ver)), nil
}

func extractGitHubAssets(root any, idx int, dPosition any, warn func(string)) any {
	if dPosition == nil {
		return nil
	}
	assetReStr, ok := dPosition.(string)
	if !ok {
		return nil
	}
	assetRe, err := regexp.Compile(assetReStr)
	if err != nil {
		warn(locales.Get("checker.githubRegexCompileFailed", map[string]any{"detail": err}))
		return nil
	}

	assets, err := stepJSON(root, []any{int64(idx), "assets"}, "")
	if err != nil {
		warn(locales.Get("checker.githubAssetsParseFailed", map[string]any{"detail": err}))
		return nil
	}
	assetArr, ok := assets.([]any)
	if !ok {
		return nil
	}

	var urls []string
	for _, a := range assetArr {
		asset, ok := a.(map[string]any)
		if !ok {
			continue
		}
		name, _ := asset["name"].(string)
		if assetRe.MatchString(name) {
			if dl, ok := asset["browser_download_url"].(string); ok {
				urls = append(urls, dl)
			}
		}
	}
	if len(urls) == 1 {
		return urls[0]
	}
	if len(urls) > 1 {
		return urls
	}
	return nil
}

func isGitHubPrerelease(root any, idx int, warn func(string)) bool {
	pr, err := stepJSON(root, []any{int64(idx), "prerelease"}, "")
	if err != nil {
		warn(locales.Get("checker.githubPrereleaseFailed", map[string]any{"index": idx, "detail": err}))
		return false
	}
	b, ok := pr.(bool)
	return ok && b
}

func mergeHeaders(headers map[string]string, accept string) map[string]string {
	merged := make(map[string]string, len(headers)+1)
	for k, v := range headers {
		merged[k] = v
	}
	merged["Accept"] = accept
	return merged
}
