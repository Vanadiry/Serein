package checker

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vanadiry/serein/core/httpx"
	"github.com/vanadiry/serein/core/store"
)

type preRequestTestTransport struct {
	calls atomic.Int32
}

func (p *preRequestTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	p.calls.Add(1)
	body := `<html><body><a class="next" href="https://example.com/next">next</a></body></html>`
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

func TestRunPreRequestsUsesURLCache(t *testing.T) {
	httpx.ClearURLCache()
	t.Cleanup(httpx.ClearURLCache)

	tr := &preRequestTestTransport{}
	client := &http.Client{Transport: tr}
	steps := []store.PreRequestStep{{
		ID:   "next",
		URL:  "https://example.com/page",
		Type: "html_selector",
		Position: map[string]any{
			"selector": "a.next",
			"attr":     "href",
		},
	}}
	for i := 0; i < 2; i++ {
		res, err := RunPreRequests(context.Background(), steps, client)
		if err != nil {
			t.Fatal(err)
		}
		if res.URL != "https://example.com/next" {
			t.Fatalf("结果 URL 异常: %q", res.URL)
		}
	}
	if got := tr.calls.Load(); got != 1 {
		t.Fatalf("前置请求应复用 urlCache，实际请求 %d 次", got)
	}
}
