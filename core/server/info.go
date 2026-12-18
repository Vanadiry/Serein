package server

import "net/http"

const (
	appName       = "Serein"
	appVersion    = "3.0.0-dev.5"
	appLicense    = "AGPL-3.0-only"
	appRepository = "https://github.com/Vanadiry/Serein"
	appCopyright  = "Copyright © 2026 Vanadiry"
)

// handleInfo 返回应用信息，供设置页底部展示
func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":       appName,
		"version":    appVersion,
		"license":    appLicense,
		"repository": appRepository,
		"copyright":  appCopyright,
	})
}
