package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// withAPIToken 校验本地 API 的 POST 请求令牌
// 只保护写入类请求；GET、页面资源与下载代理不校验
func (s *Server) withAPIToken(next http.Handler) http.Handler {
	token := s.config.Serein.APIToken
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" || r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		got := r.Header.Get("X-Serein-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeError(w, http.StatusForbidden, s.t("errors.missingAPIToken", nil))
			return
		}
		next.ServeHTTP(w, r)
	})
}
