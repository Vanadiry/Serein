// Tracker API handlers
package server

import (
	"encoding/json"
	"net/http"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/store"
)

// GET /api/tracker/list/all

func (s *Server) handleTrackerListAll(w http.ResponseWriter, r *http.Request) {
	ws, base, err := s.resolveWorkspace()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list, err := store.LoadAllTrackerInfo(base)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 附带缓存里的检查状态：checked = 是否检查过；updated = 有更新的条目数；
	// missing = 没有可用结果的可检查条目数（含失败项）；failed = 上次检查明确失败的应用
	type item struct {
		store.TrackerInfo
		Updated   int      `json:"updated"`
		Checked   bool     `json:"checked"`
		Checkable int      `json:"checkable"`
		Missing   int      `json:"missing"`
		Failed    []string `json:"failed,omitempty"`
	}
	missingList, err := s.buildMissingCheckList()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	missingCounts := make(map[string]int)
	for _, mt := range missingList {
		missingCounts[mt.id] = len(mt.entries)
	}
	checkableCounts := make(map[string]int)
	rules := s.getRules()
	for _, ti := range list {
		typ := ti.Type
		if typ == "" {
			typ = "app"
		}
		entries, err := store.LoadTrackerFile(base, ti.ID)
		if err != nil {
			log.LogfWarn("[tracker] load %s: %v", ti.ID, err)
			continue
		}
		checkableCounts[ti.ID] = len(checkableEntries(typ, entries, rules))
	}
	failedState := s.getFailedState(ws.ID)
	lockedApps, err := store.LoadLockedApps(base)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]item, 0, len(list))
	s.resultsMu.RLock()
	for _, ti := range list {
		failed := failedState[ti.ID]
		if len(failed) > 0 {
			if entries, err := store.LoadTrackerFile(base, ti.ID); err == nil {
				present := make(map[string]bool, len(entries))
				for _, e := range entries {
					present[e.AppID] = true
				}
				kept := make([]string, 0, len(failed))
				for _, app := range failed {
					if present[app] {
						kept = append(kept, app)
					}
				}
				failed = kept
			} else {
				log.LogfWarn("[tracker] load %s: %v", ti.ID, err)
				failed = nil
			}
		}
		it := item{TrackerInfo: ti, Checkable: checkableCounts[ti.ID], Missing: missingCounts[ti.ID], Failed: failed}
		if s.isTrackerChecked(ws.ID, ti.ID) {
			it.Checked = true
		}
		if bucket, ok := s.results[checkBucketKey{workspaceID: ws.ID, trackerID: ti.ID}]; ok {
			it.Checked = true
			for _, resp := range bucket {
				if hasActionableUpdate(resp, lockedApps) {
					it.Updated++
				}
			}
		}
		out = append(out, it)
	}
	s.resultsMu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

// hasActionableUpdate 报告应用是否存在需要处理的更新；锁定应用不计入
func hasActionableUpdate(resp checker.CheckResponse, locked map[string]bool) bool {
	if locked[resp.AppID] {
		return false
	}
	for _, p := range resp.Platforms {
		if p.VersionStatus == checker.VersionStatusUpdate {
			return true
		}
	}
	return false
}

// GET /api/tracker/list/{id}
// 可选查询参数 workspace_id，省略时读取当前工作区

func (s *Server) handleTrackerListByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("tracker_id")
	if id == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingTrackerId", nil))
		return
	}
	ws, base, err := s.workspaceByID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		s.writeWorkspaceError(w, err)
		return
	}

	entries, err := store.LoadTrackerFile(base, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	trackerType := store.GetTrackerType(base, id)
	trackerName := id
	if infos, err := store.LoadAllTrackerInfo(base); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	} else {
		for _, ti := range infos {
			if ti.ID == id {
				if ti.DisplayName != "" {
					trackerName = ti.DisplayName
				}
				if ti.Type != "" {
					trackerType = ti.Type
				}
				break
			}
		}
	}

	var rules map[string]store.Rule
	if trackerType != "msvsix" && trackerType != "openvsx" {
		rules = s.getRules()
	}
	userData := s.loadUserDataAt(base)
	lockedApps, err := store.LoadLockedApps(base)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ctx := trackerDetailContext{
		workspace:        ws,
		trackerID:        id,
		trackerName:      trackerName,
		trackerType:      trackerType,
		rules:            rules,
		userData:         userData,
		lockedApps:       lockedApps,
		sourceNames:      store.SourceNames(s.home),
		defaultPlatforms: s.config.Serein.Platforms,
	}
	result := buildTrackerDetailRows(ctx, entries)
	if result == nil {
		result = []trackerDetailRow{}
	}
	writeJSON(w, http.StatusOK, result)
}

// POST /api/tracker/new

func (s *Server) handleTrackerNew(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingId", nil))
		return
	}
	if !store.ValidTrackerName(body.ID) {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidTrackerName", nil))
		return
	}
	base, err := s.workspaceBase()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if store.TrackerExists(base, body.ID) {
		writeError(w, http.StatusConflict, s.t("errors.trackerExists", nil))
		return
	}
	if err := store.CreateTrackerFile(base, body.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": body.ID})
}

// POST /api/tracker/add 仅写入默认 Tracker
func (s *Server) handleTrackerAdd(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		AppID     string   `json:"app_id"`
		Platforms []string `json:"platforms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}
	if body.AppID == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingAppId", nil))
		return
	}
	base, err := s.workspaceBase()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := store.AddToTracker(base, store.DefaultTrackerID, store.TrackerEntry{
		AppID:     body.AppID,
		Platforms: body.Platforms,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"tracker_id": store.DefaultTrackerID,
		"app_id":     body.AppID,
	})
}

// GET /api/tracker/apps

func (s *Server) handleTrackerApps(w http.ResponseWriter, r *http.Request) {
	base, err := s.workspaceBase()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	entries, err := store.LoadTracker(base)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	seen := make(map[string]bool)
	var apps []string
	for _, e := range entries {
		if !seen[e.AppID] {
			seen[e.AppID] = true
			apps = append(apps, e.AppID)
		}
	}
	if apps == nil {
		apps = []string{}
	}
	writeJSON(w, http.StatusOK, apps)
}
