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

func (s *Server) handleTrackerListByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("tracker_id")
	if id == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingTrackerId", nil))
		return
	}
	base, err := s.workspaceBase()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	entries, err := store.LoadTrackerFile(base, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	trackerType := store.GetTrackerType(base, id)
	isVsixType := trackerType == "msvsix" || trackerType == "openvsx"

	var rules map[string]store.Rule
	var userData store.UserData
	if !isVsixType {
		rules = s.getRules()
	}
	userData = s.loadUserData()
	lockedApps, err := store.LoadLockedApps(base)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type detail struct {
		AppID           string            `json:"app_id"`
		Description     string            `json:"description,omitempty"`
		Name            string            `json:"name"`
		OfficialWebsite string            `json:"official_website,omitempty"`
		Status          store.RuleStatus  `json:"status"`
		SourceID        string            `json:"source_id,omitempty"`
		SourceName      string            `json:"source_name,omitempty"`
		CurrentVersion  map[string]string `json:"current_version"`
		ConfirmedAt     string            `json:"confirmed_at,omitempty"`
		RuleMissing     bool              `json:"rule_missing,omitempty"`
		Locked          bool              `json:"locked"`
	}

	var result []detail
	sourceNames := store.SourceNames(s.home)
	for _, entry := range entries {
		d := detail{
			AppID:          entry.AppID,
			CurrentVersion: make(map[string]string),
			Locked:         lockedApps[entry.AppID],
		}
		if isVsixType {
			d.Name = entry.AppID
			if trackerType == "openvsx" {
				d.OfficialWebsite = "https://open-vsx.org/extension/" + entry.AppID
			} else {
				d.OfficialWebsite = "https://marketplace.visualstudio.com/items?itemName=" + entry.AppID
			}
		} else {
			rule, ok := rules[entry.AppID]
			if !ok {
				d.Name = entry.AppID
				d.RuleMissing = true
			} else {
				d.Name = rule.Info.Name
				d.Description = rule.Info.Description
				d.OfficialWebsite = rule.Info.OfficialWebsite
				d.Status = rule.Status
				d.SourceID = rule.SourceID
				d.SourceName = sourceNames[rule.SourceID]
			}
		}
		platforms := entry.Platforms
		if len(platforms) == 0 {
			if isVsixType {
				platforms = []string{trackerType}
			} else {
				platforms = s.config.Serein.Platforms
			}
		}
		ud := userData[entry.AppID]
		if ud != nil {
			for _, p := range platforms {
				if ud[p] != "" {
					d.CurrentVersion[p] = ud[p]
				}
			}
			d.ConfirmedAt = ud["_confirmed_at"]
		} else {
			for _, p := range platforms {
				d.CurrentVersion[p] = ""
			}
		}
		result = append(result, d)
	}
	if result == nil {
		result = []detail{}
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
