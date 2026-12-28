package httpx

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countingTransport struct {
	calls   atomic.Int32
	started chan struct{}
	release <-chan struct{}
	body    string
}

func (c *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	if c.started != nil {
		select {
		case c.started <- struct{}{}:
		default:
		}
	}
	if c.release != nil {
		select {
		case <-c.release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(c.body)),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

func TestRequestSingleflightMergesConcurrent(t *testing.T) {
	ClearURLCache()
	t.Cleanup(ClearURLCache)

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	tr := &countingTransport{started: started, release: release, body: "payload"}
	client := &http.Client{Transport: tr}

	const n = 10
	type result struct {
		body string
		err  error
	}
	results := make(chan result, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			body, err := Request(context.Background(), client, "https://example.com/x", "UA", map[string]string{"X-Test": "1"})
			results <- result{body: string(body), err: err}
		}()
	}
	close(start)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("请求未开始")
	}
	// 让其余 goroutine 进入在途合并的等待状态
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(results)

	for r := range results {
		if r.err != nil || r.body != "payload" {
			t.Fatalf("结果异常: body=%q err=%v", r.body, r.err)
		}
	}
	if got := tr.calls.Load(); got != 1 {
		t.Fatalf("并发同 key 应只发 1 次请求，实际 %d", got)
	}
}

func TestRequestSingleflightDifferentHeadersNotMerged(t *testing.T) {
	ClearURLCache()
	t.Cleanup(ClearURLCache)

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	tr := &countingTransport{started: started, release: release, body: "ok"}
	client := &http.Client{Transport: tr}

	var wg sync.WaitGroup
	for _, h := range []string{"1", "2"} {
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			_, err := Request(context.Background(), client, "https://example.com/x", "UA", map[string]string{"X-Test": h})
			if err != nil {
				t.Errorf("请求失败: %v", err)
			}
		}(h)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("不同请求头应分别发起请求")
		}
	}
	close(release)
	wg.Wait()
	if got := tr.calls.Load(); got != 2 {
		t.Fatalf("不同请求头不应合并，实际请求数 %d", got)
	}
}

func TestRequestCacheAndClear(t *testing.T) {
	ClearURLCache()
	t.Cleanup(ClearURLCache)

	tr := &countingTransport{body: "cached"}
	client := &http.Client{Transport: tr}
	for i := 0; i < 2; i++ {
		body, err := Request(context.Background(), client, "https://example.com/cache", "", nil)
		if err != nil || string(body) != "cached" {
			t.Fatalf("请求 %d 异常: %q %v", i, body, err)
		}
	}
	if got := tr.calls.Load(); got != 1 {
		t.Fatalf("命中缓存应只请求 1 次，实际 %d", got)
	}
	ClearURLCache()
	if _, err := Request(context.Background(), client, "https://example.com/cache", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := tr.calls.Load(); got != 2 {
		t.Fatalf("清空缓存后应重新请求，实际 %d", got)
	}
}
