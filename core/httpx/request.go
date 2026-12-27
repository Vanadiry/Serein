// 通用 HTTP 请求：GET/POST、UA/headers、响应大小限制、URL 缓存
package httpx

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/vanadiry/serein/locales"
)

// defaultUA 程序默认 User-Agent
const defaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

const (
	maxRespBytes    = 8 << 20 // 响应体上限 8MB
	maxErrBodyBytes = 8 << 10 // 错误响应体上限 8KB
)

type urlFlight struct {
	done     chan struct{}
	body     []byte
	err      error
	waiters  int
	cancel   context.CancelFunc
	finished bool
}

var (
	urlCache = make(map[string][]byte)
	inflight = make(map[string]*urlFlight)
	cacheMu  sync.Mutex
	cacheGen uint64
)

// ClearURLCache 清空 URL 请求缓存。check-all 调用前清一次，批量内共享去重
func ClearURLCache() {
	cacheMu.Lock()
	urlCache = make(map[string][]byte)
	inflight = make(map[string]*urlFlight)
	cacheGen++
	cacheMu.Unlock()
}

// CheckStatus 校验响应状态码，>= 400 时读取有限的错误响应体并返回错误
func CheckStatus(resp *http.Response) error {
	if resp.StatusCode < 400 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBodyBytes))
	return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
}

// Request 发起 GET 请求，带响应大小限制，并缓存结果
// 同一 method + URL + UA + headers 的在途请求会合并为一次上游请求
// SSRF 校验在 RoundTrip 层统一做（见 guardTransport），这里不再重复
func Request(ctx context.Context, client *http.Client, rawURL, ua string, headers map[string]string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	uaVal := ua
	if uaVal == "" {
		uaVal = defaultUA
	}
	req.Header.Set("User-Agent", uaVal)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	// 缓存 key 纳入 UA 与 headers，避免同 URL 不同请求头命中错误缓存
	key := requestKey(req)
	cacheMu.Lock()
	if body, ok := urlCache[key]; ok {
		cacheMu.Unlock()
		return body, nil
	}
	if f, ok := inflight[key]; ok {
		f.waiters++
		cacheMu.Unlock()
		return waitURLFlight(ctx, f)
	}
	flightCtx, cancel := context.WithCancel(context.Background())
	f := &urlFlight{done: make(chan struct{}), waiters: 1, cancel: cancel}
	gen := cacheGen
	inflight[key] = f
	cacheMu.Unlock()

	go func() {
		defer cancel()
		flightReq, reqErr := http.NewRequestWithContext(flightCtx, req.Method, rawURL, nil)
		var body []byte
		var reqErr2 error
		if reqErr != nil {
			reqErr2 = reqErr
		} else {
			flightReq.Header = req.Header.Clone()
			body, reqErr2 = doRequest(client, flightReq)
		}

		cacheMu.Lock()
		if reqErr2 == nil && cacheGen == gen {
			urlCache[key] = body
		}
		if inflight[key] == f {
			delete(inflight, key)
		}
		f.body = body
		f.err = reqErr2
		f.finished = true
		close(f.done)
		cacheMu.Unlock()
	}()

	return waitURLFlight(ctx, f)
}

func waitURLFlight(ctx context.Context, f *urlFlight) ([]byte, error) {
	select {
	case <-f.done:
		return f.body, f.err
	case <-ctx.Done():
		cacheMu.Lock()
		if !f.finished {
			f.waiters--
			if f.waiters <= 0 {
				f.cancel()
			}
		}
		cacheMu.Unlock()
		return nil, ctx.Err()
	}
}

func doRequest(client *http.Client, req *http.Request) ([]byte, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := CheckStatus(resp); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxRespBytes {
		return nil, fmt.Errorf("%s", locales.Get("httpx.responseTooLarge", map[string]any{"limit": maxRespBytes}))
	}
	return body, nil
}

// requestKey 生成请求缓存 key：method + URL + 规范化后的 headers（含 UA）
func requestKey(req *http.Request) string {
	keys := make([]string, 0, len(req.Header))
	for k := range req.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(req.Method)
	b.WriteByte(' ')
	b.WriteString(req.URL.String())
	for _, k := range keys {
		b.WriteByte('\x00')
		b.WriteString(k)
		b.WriteByte(':')
		b.WriteString(strings.Join(req.Header[k], ","))
	}
	return b.String()
}

// PostRequest 发起 POST 请求，带响应大小限制。SSRF 校验同样在 RoundTrip 层
func PostRequest(ctx context.Context, client *http.Client, rawURL, ua string, headers map[string]string, bodyJSON []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(string(bodyJSON)))
	if err != nil {
		return nil, err
	}
	uaVal := ua
	if uaVal == "" {
		uaVal = defaultUA
	}
	req.Header.Set("User-Agent", uaVal)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := CheckStatus(resp); err != nil {
		return nil, err
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxRespBytes {
		return nil, fmt.Errorf("response exceeds limit of %d bytes", maxRespBytes)
	}
	return body, nil
}
