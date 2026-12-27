package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vanadiry/serein/core/store"
)

func TestAPIToken(t *testing.T) {
	s := &Server{config: store.Config{Serein: store.SereinConfig{APIToken: "secret"}}}
	called := false
	h := s.withAPIToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/sync", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("缺少令牌的 POST 应被拒绝，状态码 = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/sync", nil)
	req.Header.Set("X-Serein-Token", "wrong")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("错误令牌应被拒绝，状态码 = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/sync", nil)
	req.Header.Set("X-Serein-Token", "secret")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("正确令牌应放行，状态码 = %d", rec.Code)
	}

	called = false
	req = httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("GET 不应校验令牌，状态码 = %d", rec.Code)
	}
}

func TestAPITokenSkipsWhenEmpty(t *testing.T) {
	s := &Server{}
	called := false
	h := s.withAPIToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/sync", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("未配置令牌时不应拦截，状态码 = %d", rec.Code)
	}
}
