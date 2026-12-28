package server

import "github.com/vanadiry/serein/core/store"

// trackerDetailRow Tracker 详情行；tracker/list 与后续搜索共用同一构造，避免字段漂移
type trackerDetailRow struct {
	WorkspaceID     string            `json:"workspace_id"`
	WorkspaceName   string            `json:"workspace_name"`
	TrackerID       string            `json:"tracker_id"`
	TrackerName     string            `json:"tracker_name"`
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

type trackerDetailContext struct {
	workspace        store.Workspace
	trackerID        string
	trackerName      string
	trackerType      string
	rules            map[string]store.Rule
	userData         store.UserData
	lockedApps       map[string]bool
	sourceNames      map[string]string
	defaultPlatforms []string
}

func (c trackerDetailContext) isVsix() bool {
	return c.trackerType == "msvsix" || c.trackerType == "openvsx"
}

func buildTrackerDetailRows(ctx trackerDetailContext, entries []store.TrackerEntry) []trackerDetailRow {
	isVsixType := ctx.isVsix()
	result := make([]trackerDetailRow, 0, len(entries))
	for _, entry := range entries {
		d := trackerDetailRow{
			WorkspaceID:    ctx.workspace.ID,
			WorkspaceName:  ctx.workspace.DisplayName(),
			TrackerID:      ctx.trackerID,
			TrackerName:    ctx.trackerName,
			AppID:          entry.AppID,
			CurrentVersion: make(map[string]string),
			Locked:         ctx.lockedApps[entry.AppID],
		}
		if isVsixType {
			d.Name = entry.AppID
			if ctx.trackerType == "openvsx" {
				d.OfficialWebsite = "https://open-vsx.org/extension/" + entry.AppID
			} else {
				d.OfficialWebsite = "https://marketplace.visualstudio.com/items?itemName=" + entry.AppID
			}
		} else {
			rule, ok := ctx.rules[entry.AppID]
			if !ok {
				d.Name = entry.AppID
				d.RuleMissing = true
			} else {
				d.Name = rule.Info.Name
				d.Description = rule.Info.Description
				d.OfficialWebsite = rule.Info.OfficialWebsite
				d.Status = rule.Status
				d.SourceID = rule.SourceID
				d.SourceName = ctx.sourceNames[rule.SourceID]
			}
		}
		platforms := entry.Platforms
		if len(platforms) == 0 {
			if isVsixType {
				platforms = []string{ctx.trackerType}
			} else {
				platforms = ctx.defaultPlatforms
			}
		}
		ud := ctx.userData[entry.AppID]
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
	return result
}
