package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/store"
	"github.com/vanadiry/serein/locales"
)

var (
	errInvalidWorkspaceID = errors.New("invalid workspace id")
	errWorkspaceNotFound  = errors.New("workspace not found")
)

type workspaceItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	HasUpdates bool   `json:"has_updates"`
}

type workspaceResponse struct {
	Current    string          `json:"current"`
	Workspaces []workspaceItem `json:"workspaces"`
}

func (s *Server) workspaceItems(list []store.Workspace) []workspaceItem {
	out := make([]workspaceItem, 0, len(list))
	for _, w := range list {
		item := workspaceItem{ID: w.ID, Name: w.DisplayName()}
		if dir, err := store.WorkspaceDir(s.home, w.ID); err == nil {
			item.HasUpdates = s.workspaceHasUpdates(w.ID, dir)
		}
		out = append(out, item)
	}
	return out
}

// workspaceHasUpdates 报告工作区缓存里是否存在可确认的更新（锁定应用不计入）
func (s *Server) workspaceHasUpdates(workspaceID, base string) bool {
	locked, err := store.LoadLockedApps(base)
	if err != nil {
		log.LogfWarn("[workspace] load locked apps %s: %v", workspaceID, err)
		locked = map[string]bool{}
	}
	s.resultsMu.RLock()
	defer s.resultsMu.RUnlock()
	for key, bucket := range s.results {
		if key.workspaceID != workspaceID {
			continue
		}
		for _, resp := range bucket {
			if hasActionableUpdate(resp, locked) {
				return true
			}
		}
	}
	return false
}

func findWorkspace(list []store.Workspace, id string) (store.Workspace, bool) {
	for _, w := range list {
		if w.ID == id {
			return w, true
		}
	}
	return store.Workspace{}, false
}

// pickCurrentLocked 要求 list 非空且调用方持有 workspaceMu
func (s *Server) pickCurrentLocked(list []store.Workspace) store.Workspace {
	for _, w := range list {
		if w.ID == s.currentWorkspace {
			return w
		}
	}
	s.currentWorkspace = list[0].ID
	return list[0]
}

// workspaceBase 返回当前工作区目录
func (s *Server) workspaceBase() (string, error) {
	_, dir, err := s.resolveWorkspace()
	return dir, err
}

// resolveWorkspace 解析当前工作区；选中的目录消失时回落到排序最前的工作区
func (s *Server) resolveWorkspace() (store.Workspace, string, error) {
	list, err := store.LoadWorkspaces(s.home)
	if err != nil {
		return store.Workspace{}, "", err
	}
	if len(list) == 0 {
		return store.Workspace{}, "", fmt.Errorf("%s", locales.Get("store.noWorkspace", nil))
	}
	s.workspaceMu.Lock()
	w := s.pickCurrentLocked(list)
	s.workspaceMu.Unlock()
	dir, err := store.WorkspaceDir(s.home, w.ID)
	if err != nil {
		return store.Workspace{}, "", err
	}
	return w, dir, nil
}

// workspaceByID 按 id 解析工作区；空 id 使用当前工作区
func (s *Server) workspaceByID(id string) (store.Workspace, string, error) {
	if id == "" {
		return s.resolveWorkspace()
	}
	if !store.ValidWorkspaceID(id) {
		return store.Workspace{}, "", errInvalidWorkspaceID
	}
	list, err := store.LoadWorkspaces(s.home)
	if err != nil {
		return store.Workspace{}, "", err
	}
	w, ok := findWorkspace(list, id)
	if !ok {
		return store.Workspace{}, "", errWorkspaceNotFound
	}
	dir, err := store.WorkspaceDir(s.home, w.ID)
	if err != nil {
		return store.Workspace{}, "", err
	}
	return w, dir, nil
}

type workspaceDirPair struct {
	workspace store.Workspace
	dir       string
}

// workspaceDirPairs 返回全部有效工作区及其目录
func (s *Server) workspaceDirPairs() ([]workspaceDirPair, error) {
	list, err := store.LoadWorkspaces(s.home)
	if err != nil {
		return nil, err
	}
	pairs := make([]workspaceDirPair, 0, len(list))
	for _, w := range list {
		dir, err := store.WorkspaceDir(s.home, w.ID)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, workspaceDirPair{workspace: w, dir: dir})
	}
	return pairs, nil
}

// snapshotWorkspaces 返回当前选中 id 与最新扫描列表；没有有效工作区时 current 为空
func (s *Server) snapshotWorkspaces() (string, []store.Workspace, error) {
	list, err := store.LoadWorkspaces(s.home)
	if err != nil {
		return "", nil, err
	}
	if len(list) == 0 {
		s.workspaceMu.Lock()
		s.currentWorkspace = ""
		s.workspaceMu.Unlock()
		return "", list, nil
	}
	s.workspaceMu.Lock()
	w := s.pickCurrentLocked(list)
	s.workspaceMu.Unlock()
	return w.ID, list, nil
}

// GET /api/workspaces
func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	current, list, err := s.snapshotWorkspaces()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, workspaceResponse{Current: current, Workspaces: s.workspaceItems(list)})
}

// POST /api/workspaces/select
func (s *Server) handleWorkspaceSelect(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}
	if body.ID == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingId", nil))
		return
	}
	if !store.ValidWorkspaceID(body.ID) {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidWorkspaceId", nil))
		return
	}
	list, err := store.LoadWorkspaces(s.home)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w2, ok := findWorkspace(list, body.ID)
	if !ok {
		writeError(w, http.StatusNotFound, s.t("errors.workspaceNotFound", nil))
		return
	}
	s.workspaceMu.Lock()
	s.currentWorkspace = w2.ID
	s.workspaceMu.Unlock()
	writeJSON(w, http.StatusOK, workspaceResponse{Current: w2.ID, Workspaces: s.workspaceItems(list)})
}

// workspaceErrorStatus 将工作区解析错误映射为 HTTP 状态码
func workspaceErrorStatus(err error) int {
	switch {
	case errors.Is(err, errInvalidWorkspaceID):
		return http.StatusBadRequest
	case errors.Is(err, errWorkspaceNotFound):
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) workspaceErrorText(err error) string {
	switch {
	case errors.Is(err, errInvalidWorkspaceID):
		return s.t("errors.invalidWorkspaceId", nil)
	case errors.Is(err, errWorkspaceNotFound):
		return s.t("errors.workspaceNotFound", nil)
	default:
		return err.Error()
	}
}

func (s *Server) writeWorkspaceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errInvalidWorkspaceID):
		writeError(w, http.StatusBadRequest, s.t("errors.invalidWorkspaceId", nil))
	case errors.Is(err, errWorkspaceNotFound):
		writeError(w, http.StatusNotFound, s.t("errors.workspaceNotFound", nil))
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
