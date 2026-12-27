package server

import (
	"fmt"

	"github.com/vanadiry/serein/core/store"
	"github.com/vanadiry/serein/locales"
)

// workspaceBase 返回当前工作区目录；本阶段固定取排序最前的工作区
func (s *Server) workspaceBase() (string, error) {
	list, err := store.LoadWorkspaces(s.home)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", fmt.Errorf("%s", locales.Get("store.noWorkspace", nil))
	}
	return store.WorkspaceDir(s.home, list[0].ID)
}
