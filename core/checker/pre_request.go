// 前置请求链执行器。按编号升序执行，上一步提取 URL 自动传入下一步
// 支持 UA/headers/baseurl 注入，最后一步输出作为 config 的请求 URL
package checker

import (
	"context"
	"fmt"
	"net/http"

	"github.com/vanadiry/serein/core/httpx"
	"github.com/vanadiry/serein/core/store"

	"github.com/vanadiry/serein/locales"
)

// PreRequestResult 前置请求链的结果
type PreRequestResult struct {
	URL   string            // 最后一步输出，作为 config 的请求地址
	Steps map[string]string // 每一步 ID 到该步输出 URL 的映射
}

// RunPreRequests 执行前置请求链，返回最终 URL 与各步骤输出
func RunPreRequests(ctx context.Context, steps []store.PreRequestStep, client *http.Client) (PreRequestResult, error) {
	if len(steps) == 0 {
		return PreRequestResult{}, nil
	}

	res := PreRequestResult{Steps: make(map[string]string, len(steps))}
	var nextURL string
	for i, step := range steps {
		url := step.URL
		if url == "" {
			url = nextURL
		}
		if url == "" {
			return PreRequestResult{}, fmt.Errorf("%s", locales.Get("checker.preRequestNoUrl", map[string]any{"step": i}))
		}
		switch step.Type {
		case "json", "xml", "regex", "html_selector":
		default:
			return PreRequestResult{}, fmt.Errorf("%s", locales.Get("checker.preRequestUnknownType", map[string]any{"step": i, "type": step.Type}))
		}

		respBody, err := httpx.Request(ctx, client, url, step.UA, step.Headers)
		if err != nil {
			return PreRequestResult{}, fmt.Errorf("pre_request %d: %w", i, err)
		}

		// 复用通用提取（与版本/下载解析器同一套逻辑）
		v, err := extractValue(respBody, step.Type, step.Position, "", step.BaseURL)
		if err != nil {
			return PreRequestResult{}, fmt.Errorf("pre_request %d: %w", i, err)
		}
		if _, ok := v.([]string); ok {
			return PreRequestResult{}, fmt.Errorf("%s", locales.Get("checker.preRequestTakeAll", map[string]any{"step": i}))
		}
		nextURL = httpx.JoinURL(step.BaseURL, toString(v))
		if step.ID != "" {
			res.Steps[step.ID] = nextURL
		}
	}
	res.URL = nextURL
	return res, nil
}
