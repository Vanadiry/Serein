package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/vanadiry/serein/core/store"
	"github.com/vanadiry/serein/locales"
)

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"prefs":     store.BuildPreferencesKV(s.home),
		"config":    s.buildConfigKV(s.config),
		"languages": locales.Available(),
		"locale":    s.currentLocale(),
	})
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var updates map[string]any
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}
	okList, failList, err := store.ApplyPreferenceOverrides(s.home, updates)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.setLocaleFromPrefs()
	resp := map[string]any{}
	if len(okList) > 0 {
		resp["success"] = strings.Join(okList, ", ")
	}
	if len(failList) > 0 {
		resp["error"] = strings.Join(failList, ", ")
	}
	writeJSON(w, http.StatusOK, resp)
}
