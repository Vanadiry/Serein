package server

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/vanadiry/serein/core/store"
)

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	source := r.URL.Query().Get("source")

	if q != "" {
		rules := s.getRules()
		var filtered []store.Rule
		ql := strings.ToLower(q)
		for _, rule := range rules {
			if textMatches(ql, rule.Info.Name, rule.Info.AppID, rule.Info.Description) {
				filtered = append(filtered, rule)
			}
		}
		writeJSON(w, http.StatusOK, formatRuleList(s.home, filtered))
		return
	}

	if source != "" {
		rules := s.getRules()
		var filtered []store.Rule
		for _, rule := range rules {
			if rule.SourceID == source {
				filtered = append(filtered, rule)
			}
		}
		writeJSON(w, http.StatusOK, formatRuleList(s.home, filtered))
		return
	}

	list, err := store.ListSourceInfos(s.home)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []store.SourceSummary{}
	}
	writeJSON(w, http.StatusOK, list)
}

// POST /api/rules/check 手动触发一次规则校验；body {dev:true} 则校验本地开发规则源
func (s *Server) handleRulesCheck(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		Dev bool `json:"dev"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	if body.Dev {
		if len(s.config.Sources.RulesDev) == 0 {
			writeError(w, http.StatusBadRequest, "未配置 rules_dev")
			return
		}
		issues := []store.RuleIssue{}
		for _, path := range s.config.Sources.RulesDev {
			found, err := store.ValidateDevSource(path, s.config.RuleValues)
			if err != nil {
				msg := err.Error()
				if !strings.Contains(msg, path) {
					msg = path + ": " + msg
				}
				issues = append(issues, store.RuleIssue{Level: "error", Message: msg})
				continue
			}
			for _, is := range found {
				is.Message = path + ": " + is.Message
				issues = append(issues, is)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
		return
	}

	issues := s.loadRules(false)
	if issues == nil {
		issues = []store.RuleIssue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

type ruleListItem struct {
	AppID           string           `json:"app_id"`
	Name            string           `json:"name"`
	Description     string           `json:"description,omitempty"`
	OfficialWebsite string           `json:"official_website,omitempty"`
	Status          store.RuleStatus `json:"status"`
	Platforms       []string         `json:"platforms"`
	SourceID        string           `json:"source_id"`
	SourceName      string           `json:"source_name,omitempty"`
}

func formatRuleList(home string, rules []store.Rule) []ruleListItem {
	sort.Slice(rules, func(i, j int) bool {
		return strings.ToLower(rules[i].Info.Name) < strings.ToLower(rules[j].Info.Name)
	})
	var result []ruleListItem
	names := store.SourceNames(home)
	for _, rule := range rules {
		item := ruleListItem{
			AppID:           rule.Info.AppID,
			Name:            rule.Info.Name,
			Description:     rule.Info.Description,
			OfficialWebsite: rule.Info.OfficialWebsite,
			Status:          rule.Status,
			Platforms:       rule.Info.Platforms,
			SourceID:        rule.SourceID,
			SourceName:      names[rule.SourceID],
		}
		result = append(result, item)
	}
	if result == nil {
		result = []ruleListItem{}
	}
	return result
}
