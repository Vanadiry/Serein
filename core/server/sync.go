package server

import (
	"encoding/json"
	"net/http"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/progress"
	"github.com/vanadiry/serein/core/store"
)

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		Type string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}

	switch body.Type {
	case "rules":
		s.syncRules(w)
	case "profile":
		s.syncProfile(w, r)
	default:
		writeError(w, http.StatusBadRequest, s.t("errors.unknownSyncType", nil))
	}
}

func (s *Server) syncRules(w http.ResponseWriter) {
	if len(s.config.Sources.Rules) == 0 {
		writeJSON(w, http.StatusOK, map[string]string{"task_id": ""})
		return
	}
	if !s.syncRunning.CompareAndSwap(false, true) {
		writeError(w, http.StatusConflict, s.t("errors.syncRulesRunning", nil))
		return
	}
	log.Logf("[sync] %d sources", len(s.config.Sources.Rules))
	p := progress.NewProgress(0)
	s.goSafe("sync", p, func() {
		defer s.syncRunning.Store(false)
		store.SyncAllSourcesAsync(s.home, s.config.Sources.Rules, s.config.Serein.EffectiveRuleFetchConcurrency(), p, s.reloadRules)
	})
	writeJSON(w, http.StatusOK, map[string]string{"task_id": p.ID})
}

func (s *Server) syncProfile(w http.ResponseWriter, r *http.Request) {
	sources := s.config.Sources.Profiles
	if len(sources) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"updated": false,
			"message": s.t("errors.profileNotConfigured", nil),
		})
		return
	}

	p, updated, warnings, err := store.SyncProfiles(r.Context(), s.home, sources)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, warning := range warnings {
		log.LogfWarn("[profile] %s", warning)
		events.Emit("warn", "[profile]", warning)
	}
	// 同步后更新内存中的合并结果与前后缀，设置页和检查逻辑立即使用新配置
	s.setProfile(p)
	checker.SetVersionPrefixes(p.VersionPrefixes)
	checker.SetVersionSuffixes(p.VersionSuffixes)
	writeJSON(w, http.StatusOK, map[string]any{
		"updated":          updated,
		"known_extensions": p.KnownExtensions,
		"warnings":         warnings,
	})
}
