// Check API handlers
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/httpx"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/progress"
	"github.com/vanadiry/serein/core/store"

	"github.com/vanadiry/serein/locales"
)

// 写盘函数声明为 var 便于测试注入失败
var (
	saveUserData   = store.SaveUserData
	saveLockedApps = store.SaveLockedApps
)

// checkBucketKey 检查结果、失败状态与检查记录的桶键
type checkBucketKey struct {
	workspaceID string
	trackerID   string
}

// POST /api/check
func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		Scope         string                         `json:"scope"`
		WorkspaceID   string                         `json:"workspace_id"`
		AllWorkspaces bool                           `json:"all_workspaces"`
		TrackerIDs    []string                       `json:"tracker_ids"`
		IDs           map[string]map[string][]string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}
	if body.AllWorkspaces {
		switch body.Scope {
		case "all", "missing", "failed":
		default:
			writeError(w, http.StatusBadRequest, s.t("errors.allWorkspacesConflict", nil))
			return
		}
		if body.WorkspaceID != "" || len(body.TrackerIDs) > 0 || len(body.IDs) > 0 {
			writeError(w, http.StatusBadRequest, s.t("errors.allWorkspacesConflict", nil))
			return
		}
	}

	var list []checkAllTracker
	var allScopeWorkspaces []string
	savePartial := true // 取消时保留已完成部分
	replace := true     // 整表检查：整桶替换；单条/按 id 检查改为 upsert
	validateIDs := func(ids []string) bool {
		for _, id := range ids {
			if !store.ValidTrackerName(id) {
				writeError(w, http.StatusBadRequest, s.t("errors.invalidTrackerId", map[string]any{"id": id}))
				return false
			}
		}
		return true
	}
	resolveTarget := func() (store.Workspace, string, bool) {
		ws, base, err := s.workspaceByID(body.WorkspaceID)
		if err != nil {
			s.writeWorkspaceError(w, err)
			return store.Workspace{}, "", false
		}
		return ws, base, true
	}
	allPairs := func() ([]workspaceDirPair, bool) {
		pairs, err := s.workspaceDirPairs()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return nil, false
		}
		return pairs, true
	}

	switch body.Scope {
	case "all":
		if body.AllWorkspaces {
			pairs, ok := allPairs()
			if !ok {
				return
			}
			for _, p := range pairs {
				part, err := s.buildCheckListForWorkspace(p.workspace, p.dir, nil, nil)
				if err != nil {
					writeError(w, http.StatusInternalServerError, err.Error())
					return
				}
				list = append(list, part...)
				allScopeWorkspaces = append(allScopeWorkspaces, p.workspace.ID)
			}
		} else {
			ws, base, ok := resolveTarget()
			if !ok {
				return
			}
			part, err := s.buildCheckListForWorkspace(ws, base, nil, nil)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			list = part
			allScopeWorkspaces = []string{ws.ID}
		}
	case "missing":
		if !validateIDs(body.TrackerIDs) {
			return
		}
		if body.AllWorkspaces {
			pairs, ok := allPairs()
			if !ok {
				return
			}
			for _, p := range pairs {
				part, err := s.buildMissingCheckListForWorkspace(p.workspace, p.dir)
				if err != nil {
					writeError(w, http.StatusInternalServerError, err.Error())
					return
				}
				list = append(list, part...)
			}
		} else {
			ws, base, ok := resolveTarget()
			if !ok {
				return
			}
			part, err := s.buildMissingCheckListForWorkspace(ws, base)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			list = filterCheckListByTrackers(part, body.TrackerIDs)
		}
		replace = false
	case "failed":
		if !validateIDs(body.TrackerIDs) {
			return
		}
		if body.AllWorkspaces {
			pairs, ok := allPairs()
			if !ok {
				return
			}
			for _, p := range pairs {
				part, err := s.buildFailedCheckListForWorkspace(p.workspace, p.dir, nil)
				if err != nil {
					writeError(w, http.StatusInternalServerError, err.Error())
					return
				}
				list = append(list, part...)
			}
		} else {
			ws, base, ok := resolveTarget()
			if !ok {
				return
			}
			part, err := s.buildFailedCheckListForWorkspace(ws, base, body.TrackerIDs)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			list = part
		}
		replace = false
	case "trackers":
		if len(body.TrackerIDs) == 0 {
			writeError(w, http.StatusBadRequest, s.t("errors.missingTrackerIds", nil))
			return
		}
		if !validateIDs(body.TrackerIDs) {
			return
		}
		ws, base, ok := resolveTarget()
		if !ok {
			return
		}
		part, err := s.buildCheckListForWorkspace(ws, base, body.TrackerIDs, nil)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list = part
	case "ids":
		if len(body.IDs) == 0 {
			writeError(w, http.StatusBadRequest, s.t("errors.missingIds", nil))
			return
		}
		wsIDs := make([]string, 0, len(body.IDs))
		for wsID, trackers := range body.IDs {
			if !store.ValidWorkspaceID(wsID) {
				writeError(w, http.StatusBadRequest, s.t("errors.invalidWorkspaceId", nil))
				return
			}
			for id := range trackers {
				if !store.ValidTrackerName(id) {
					writeError(w, http.StatusBadRequest, s.t("errors.invalidTrackerId", map[string]any{"id": id}))
					return
				}
			}
			wsIDs = append(wsIDs, wsID)
		}
		sort.Strings(wsIDs)
		for _, wsID := range wsIDs {
			ws, base, err := s.workspaceByID(wsID)
			if err != nil {
				s.writeWorkspaceError(w, err)
				return
			}
			part, err := s.buildCheckListForWorkspace(ws, base, nil, body.IDs[wsID])
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			list = append(list, part...)
		}
		replace = false // 只 upsert，保留该桶里其它 app 的结果
	default:
		writeError(w, http.StatusBadRequest, s.t("errors.invalidScope", nil))
		return
	}
	s.startCheckList(w, list, savePartial, replace, allScopeWorkspaces)
}

// filterCheckListByTrackers 按 tracker_ids 过滤检查列表；为空时返回原列表
func filterCheckListByTrackers(list []checkAllTracker, trackerIDs []string) []checkAllTracker {
	if len(trackerIDs) == 0 {
		return list
	}
	want := make(map[string]bool, len(trackerIDs))
	for _, id := range trackerIDs {
		want[id] = true
	}
	out := make([]checkAllTracker, 0, len(list))
	for _, t := range list {
		if want[t.id] {
			out = append(out, t)
		}
	}
	return out
}

// startCheckList 为一个 tracker 列表启动异步检查任务（total 为条目数）
func (s *Server) startCheckList(w http.ResponseWriter, list []checkAllTracker, savePartial, replace bool, allScopeWorkspaces []string) {
	list = append([]checkAllTracker(nil), list...)
	if err := s.fillTrackerWorkspaceIDs(list); err != nil {
		log.LogfWarn("[check] %v", err)
	}
	total := 0
	for _, t := range list {
		total += len(t.entries)
	}
	if total == 0 {
		writeJSON(w, http.StatusOK, map[string]string{"task_id": "", "total": "0"})
		return
	}
	if !s.checkRunning.CompareAndSwap(false, true) {
		writeError(w, http.StatusConflict, s.t("errors.checkRunning", nil))
		return
	}
	log.Logf("[check] %d trackers, %d apps (savePartial=%v, replace=%v)", len(list), total, savePartial, replace)
	httpx.ClearURLCache()
	p := progress.NewProgress(total)
	s.goSafe("check", p, func() {
		defer s.checkRunning.Store(false)
		s.runCheckAllAsync(list, p, savePartial, replace, allScopeWorkspaces)
	})
	writeJSON(w, http.StatusOK, map[string]string{"task_id": p.ID, "total": strconv.Itoa(total)})
}

var errAppLocked = errors.New("该应用已锁定版本，禁止确认更新")

// POST /api/check/confirm

func (s *Server) handleCheckConfirm(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}
	appID, ok := body["app_id"]
	if !ok || appID == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingAppId", nil))
		return
	}

	workspaceID := body["workspace_id"]
	// body 里除 app_id 与 workspace_id 外的键为平台名、值为版本号
	versions := make(map[string]string, len(body))
	for k, v := range body {
		if k == "app_id" || k == "workspace_id" {
			continue
		}
		versions[k] = v
	}
	ws, base, err := s.workspaceByID(workspaceID)
	if err != nil {
		s.writeWorkspaceError(w, err)
		return
	}
	confirmed, err := s.confirmVersion(base, appID, versions)
	if err != nil {
		if errors.Is(err, errAppLocked) {
			writeError(w, http.StatusForbidden, s.t("errors.appLocked", nil))
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 同步内存检查缓存里的 current_version，避免切 tab 时读回旧值、又重新显示更新箭头
	s.syncCachedCurrent(ws.ID, appID, versions)
	log.Logf("[confirm] %s: %v", appID, confirmed)
	writeJSON(w, http.StatusOK, map[string]any{
		"app_id":    appID,
		"status":    "ok",
		"platforms": confirmed,
	})
}

// POST /api/check/edit 手动编辑版本与锁定状态；可以绕过 lock 校验
// 支持部分更新：只提交 locked 或 versions 中实际修改的部分
func (s *Server) handleCheckEdit(w http.ResponseWriter, r *http.Request) {
	limitBody(w, r)
	var body struct {
		AppID       string            `json:"app_id"`
		WorkspaceID string            `json:"workspace_id"`
		Locked      *bool             `json:"locked"`
		Versions    map[string]string `json:"versions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidBody", nil))
		return
	}
	if body.AppID == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingAppId", nil))
		return
	}
	versionsChanged := len(body.Versions) > 0
	lockChanged := body.Locked != nil
	if !versionsChanged && !lockChanged {
		writeError(w, http.StatusBadRequest, s.t("errors.missingLockedOrVersions", nil))
		return
	}

	ws, base, err := s.workspaceByID(body.WorkspaceID)
	if err != nil {
		s.writeWorkspaceError(w, err)
		return
	}

	s.userMu.Lock()
	lockedApps, err := store.LoadLockedApps(base)
	if err != nil {
		s.userMu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var oldLocked map[string]bool
	if lockChanged {
		oldLocked = make(map[string]bool, len(lockedApps))
		for id, v := range lockedApps {
			oldLocked[id] = v
		}
		if *body.Locked {
			lockedApps[body.AppID] = true
		} else {
			delete(lockedApps, body.AppID)
		}
		// 先写 lock.json；失败时还没有改动版本号，直接返回
		if err := saveLockedApps(base, lockedApps); err != nil {
			s.userMu.Unlock()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	var confirmed map[string]string
	if versionsChanged {
		var err error
		confirmed, err = s.confirmVersionLocked(base, body.AppID, body.Versions)
		if err != nil {
			if lockChanged {
				// 版本写失败时回滚刚写入的 lock.json，避免只成功一半
				if rbErr := saveLockedApps(base, oldLocked); rbErr != nil {
					log.LogfWarn("[edit] rollback lock.json failed: %v", rbErr)
				}
			}
			s.userMu.Unlock()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else {
		ud, udErr := s.loadUserDataForWrite(base)
		if udErr != nil {
			if lockChanged {
				if rbErr := saveLockedApps(base, oldLocked); rbErr != nil {
					log.LogfWarn("[edit] rollback lock.json failed: %v", rbErr)
				}
			}
			s.userMu.Unlock()
			writeError(w, http.StatusInternalServerError, udErr.Error())
			return
		}
		if ud[body.AppID] != nil {
			confirmed = ud[body.AppID]
		} else {
			confirmed = map[string]string{}
		}
	}
	locked := lockedApps[body.AppID]
	s.userMu.Unlock()

	if versionsChanged {
		s.syncCachedCurrent(ws.ID, body.AppID, body.Versions)
	}
	log.Logf("[edit] %s: locked=%v versions=%v", body.AppID, locked, body.Versions)
	writeJSON(w, http.StatusOK, map[string]any{
		"app_id":    body.AppID,
		"status":    "ok",
		"platforms": confirmed,
		"locked":    locked,
	})
}

// cloneCheckPlatforms 深拷贝平台结果表；nil 进 nil 出（保持 JSON 形状不变）
func cloneCheckPlatforms(in map[string]checker.CheckPlatform) map[string]checker.CheckPlatform {
	if in == nil {
		return nil
	}
	out := make(map[string]checker.CheckPlatform, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// syncCachedCurrent 把确认后的版本号写回目标工作区中包含该 app 的内存检查缓存
func (s *Server) syncCachedCurrent(workspaceID, appID string, versions map[string]string) {
	if len(versions) == 0 {
		return
	}
	s.resultsMu.Lock()
	defer s.resultsMu.Unlock()
	for key, bucket := range s.results {
		if key.workspaceID != workspaceID {
			continue
		}
		r, ok := bucket[appID]
		if !ok {
			continue
		}
		// 复制后整体换入，绝不原地修改
		// 已发布的表可能正被 JSON 编码读取，Go 对 map 的并发读写是 fatal error
		cp := cloneCheckPlatforms(r.Platforms)
		if cp == nil {
			cp = make(map[string]checker.CheckPlatform)
		}
		for os, v := range versions {
			p := cp[os]
			p.CurrentVersion = v
			p.VersionStatus = checker.ComputeVersionStatus(v, p.LatestVersion, p.CompareVersions)
			cp[os] = p
		}
		r.Platforms = cp
		bucket[appID] = r
	}
}

// 异步检查（后台 goroutine，通过 SSE 推送进度）

// CheckError 一次检查里的一条错误。随 done 事件返回给前端一次性展示
// 不写入结果缓存，缓存存的是版本号与下载链接而非错误
type CheckError struct {
	WorkspaceID   string `json:"workspace_id,omitempty"`
	WorkspaceName string `json:"workspace_name,omitempty"`
	Tracker       string `json:"tracker,omitempty"` // 所属 Tracker，前端按它分组
	AppID         string `json:"app_id,omitempty"`
	Name          string `json:"name,omitempty"`
	OS            string `json:"os,omitempty"` // 空 = 整条目级或任务级
	Message       string `json:"message"`
}

// checkErrs 收集一次检查的错误，四种 scope 共用 runCheckAllAsync
// 所以收集逻辑只有这一份
type checkErrs struct {
	mu    sync.Mutex
	items []CheckError
}

func (c *checkErrs) add(e CheckError) {
	if e.Message == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = append(c.items, e)
}

// scoped 返回一个绑定到某个 Tracker 的 report，用于交给取数阶段的各函数
func (c *checkErrs) scoped(tracker string) func(CheckError) {
	return func(e CheckError) {
		if e.Tracker == "" {
			e.Tracker = tracker
		}
		c.add(e)
	}
}

func (c *checkErrs) snapshot() []CheckError {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.items
}

// checkTargets 按（工作区、Tracker）分组记录检查目标，用于 done 事件下发 failed / checked
type checkTargets struct {
	mu       sync.Mutex
	seen     map[checkBucketKey]map[string]bool
	byBucket map[checkBucketKey][]string
}

func (f *checkTargets) add(workspaceID, trackerID, appID string) {
	if trackerID == "" || appID == "" {
		return
	}
	key := checkBucketKey{workspaceID: workspaceID, trackerID: trackerID}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil {
		f.seen = make(map[checkBucketKey]map[string]bool)
		f.byBucket = make(map[checkBucketKey][]string)
	}
	if f.seen[key] == nil {
		f.seen[key] = make(map[string]bool)
	}
	if f.seen[key][appID] {
		return
	}
	f.seen[key][appID] = true
	f.byBucket[key] = append(f.byBucket[key], appID)
}

func (f *checkTargets) snapshot() map[string]map[string][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]map[string][]string)
	for key, apps := range f.byBucket {
		cp := append([]string(nil), apps...)
		sort.Strings(cp)
		if out[key.workspaceID] == nil {
			out[key.workspaceID] = make(map[string][]string)
		}
		out[key.workspaceID][key.trackerID] = cp
	}
	return out
}

// recordResultErrors 把一次取数结果里的错误与告警收进收集器
// 直接遍历内存里的 results 而非结果缓存，所以天然只含本次的错误
func recordResultErrors(ce *checkErrs, failed *checkTargets, workspaceID, workspaceName, trackerID, tracker string, results []checker.CheckResponse) {
	for _, r := range results {
		for os, cp := range r.Platforms {
			if cp.Error != "" {
				ce.add(CheckError{WorkspaceID: workspaceID, WorkspaceName: workspaceName, Tracker: tracker, AppID: r.AppID, Name: r.Name, OS: os, Message: cp.Error})
				if failed != nil {
					failed.add(workspaceID, trackerID, r.AppID)
				}
			}
			for _, w := range cp.Warnings {
				ce.add(CheckError{WorkspaceID: workspaceID, WorkspaceName: workspaceName, Tracker: tracker, AppID: r.AppID, Name: r.Name, OS: os, Message: w})
			}
		}
	}
}

type checkTask struct {
	id            int
	workspaceID   string
	workspaceName string
	trackerID     string
	trackerName   string
	appID         string
	name          string
	typ           string // "" = 普通规则应用，msvsix/openvsx = direct
	rule          store.Rule
	entry         store.TrackerEntry
	userData      store.UserData
	report        func(CheckError)
}

func (t checkTask) label() string {
	return t.trackerName + "：" + t.name
}

func (t checkTask) reportError(err error) {
	if t.typ == "msvsix" || t.typ == "openvsx" {
		t.report(CheckError{AppID: t.appID, Name: t.appID, Message: fmt.Sprintf("%s: %v", t.appID, err)})
		return
	}
	t.report(CheckError{Name: t.name, Message: fmt.Sprintf("%s: %v", t.name, err)})
}

// loadUserData 读“已确认安装到哪个版本”
// 出错不中断，software.json 坏了不该让检查、搜索、列表整个打不开，用户还能把留档文件手工改回来
// 整份损坏时 LoadUserData 已经把问题通过事件总线推给前端；其他读取错误至少记一条日志
func (s *Server) loadUserData() store.UserData {
	base, err := s.workspaceBase()
	if err != nil {
		log.LogfWarn("[user] %v", err)
		return make(store.UserData)
	}
	return s.loadUserDataAt(base)
}

// loadUserDataAt 读取指定工作区的用户数据
func (s *Server) loadUserDataAt(base string) store.UserData {
	s.userMu.RLock()
	defer s.userMu.RUnlock()
	ud, err := store.LoadUserData(base)
	if err != nil && !store.IsUserDataPartial(err) {
		log.LogfWarn("[user] %v", err)
	}
	return ud
}

// loadUserDataForWrite 写前读取用户数据：个别条目损坏可继续使用，其余读取错误必须拒绝写入
func (s *Server) loadUserDataForWrite(base string) (store.UserData, error) {
	ud, err := store.LoadUserData(base)
	if err != nil && !store.IsUserDataPartial(err) {
		return nil, err
	}
	return ud, nil
}

func (s *Server) loadUserDataErr() (store.UserData, error) {
	base, err := s.workspaceBase()
	if err != nil {
		return make(store.UserData), err
	}
	s.userMu.RLock()
	defer s.userMu.RUnlock()
	return store.LoadUserData(base)
}

// confirmVersion 确认某个 app 的更新版本，返回确认后的平台版本
// 整段 load-modify-save 都在写锁里
// 两个并发确认各自加载、各自保存，后写的会用自己那份旧快照覆盖掉先写的那份，先确认的版本就永久丢了
func (s *Server) confirmVersion(base, appID string, versions map[string]string) (map[string]string, error) {
	s.userMu.Lock()
	defer s.userMu.Unlock()

	locked, err := store.LoadLockedApps(base)
	if err != nil {
		// 读不到锁定列表时拒绝确认，避免把已锁定应用当成未锁定放行
		return nil, err
	}
	if locked[appID] {
		return nil, errAppLocked
	}
	return s.confirmVersionLocked(base, appID, versions)
}

// confirmVersionLocked 在已持有 userMu 写锁时写入版本号
func (s *Server) confirmVersionLocked(base, appID string, versions map[string]string) (map[string]string, error) {
	ud, err := s.loadUserDataForWrite(base)
	if err != nil {
		return nil, err
	}
	if ud[appID] == nil {
		ud[appID] = make(map[string]string)
	}
	for k, v := range versions {
		ud[appID][k] = v
	}
	ud[appID]["_confirmed_at"] = strconv.FormatInt(time.Now().UTC().Unix(), 10)
	if err := saveUserData(base, ud); err != nil {
		return nil, err
	}
	return ud[appID], nil
}

// checkableEntries 过滤出真正能参与检查的 Tracker 条目
func checkableEntries(typ string, entries []store.TrackerEntry, rules map[string]store.Rule) []store.TrackerEntry {
	if typ == "msvsix" || typ == "openvsx" {
		return entries
	}
	out := make([]store.TrackerEntry, 0, len(entries))
	for _, entry := range entries {
		rule, ok := rules[entry.AppID]
		if !ok || rule.Status.Level == "removed" || len(rule.MissingValues) > 0 {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// buildMissingCheckList 构造所有没有检查结果的可检查条目（用于 scope=missing）
// hasValidCheckResult 判断缓存条目是否产出了可用结果；纯错误和取消留下的空占位都不算
func hasValidCheckResult(r checker.CheckResponse) bool {
	for _, p := range r.Platforms {
		if p.LatestVersion != "" || !checker.URLEmpty(p.URL) {
			return true
		}
	}
	return false
}

func (s *Server) buildMissingCheckList() ([]checkAllTracker, error) {
	ws, base, err := s.resolveWorkspace()
	if err != nil {
		return nil, err
	}
	return s.buildMissingCheckListForWorkspace(ws, base)
}

func (s *Server) buildMissingCheckListForWorkspace(ws store.Workspace, base string) ([]checkAllTracker, error) {
	infos, err := store.LoadAllTrackerInfo(base)
	if err != nil {
		return nil, err
	}
	rules := s.getRules()
	failedState := s.getFailedState(ws.ID)
	var list []checkAllTracker
	for _, ti := range infos {
		typ := ti.Type
		if typ == "" {
			typ = "app"
		}
		all, err := store.LoadTrackerFile(base, ti.ID)
		if err != nil {
			return nil, err
		}
		entries := checkableEntries(typ, all, rules)
		if len(entries) == 0 {
			continue
		}
		failedSet := make(map[string]bool, len(failedState[ti.ID]))
		for _, app := range failedState[ti.ID] {
			failedSet[app] = true
		}
		s.resultsMu.RLock()
		bucket := s.results[checkBucketKey{workspaceID: ws.ID, trackerID: ti.ID}]
		missing := make([]store.TrackerEntry, 0, len(entries))
		for _, e := range entries {
			r, ok := bucket[e.AppID]
			// 失败项也算无结果：没有可用结果、或上次检查明确失败，都归入 missing
			if !ok || !hasValidCheckResult(r) || failedSet[e.AppID] {
				missing = append(missing, e)
			}
		}
		s.resultsMu.RUnlock()
		if len(missing) == 0 {
			continue
		}
		list = append(list, checkAllTracker{workspaceID: ws.ID, workspaceName: ws.DisplayName(), id: ti.ID, name: ti.DisplayName, typ: typ, entries: missing})
	}
	return list, nil
}

// buildFailedCheckList 构造上次检查明确失败的条目（用于 scope=failed）
// trackerIDs 非空时只保留这些 Tracker；未指定则覆盖全部 Tracker
func (s *Server) buildFailedCheckList(trackerIDs []string) ([]checkAllTracker, error) {
	ws, base, err := s.resolveWorkspace()
	if err != nil {
		return nil, err
	}
	return s.buildFailedCheckListForWorkspace(ws, base, trackerIDs)
}

func (s *Server) buildFailedCheckListForWorkspace(ws store.Workspace, base string, trackerIDs []string) ([]checkAllTracker, error) {
	infos, err := store.LoadAllTrackerInfo(base)
	if err != nil {
		return nil, err
	}
	failedState := s.getFailedState(ws.ID)
	if len(failedState) == 0 {
		return nil, nil
	}
	filter := make(map[string]bool, len(trackerIDs))
	for _, id := range trackerIDs {
		filter[id] = true
	}
	rules := s.getRules()
	var list []checkAllTracker
	for _, ti := range infos {
		if len(filter) > 0 && !filter[ti.ID] {
			continue
		}
		failedApps := failedState[ti.ID]
		if len(failedApps) == 0 {
			continue
		}
		typ := ti.Type
		if typ == "" {
			typ = "app"
		}
		all, err := store.LoadTrackerFile(base, ti.ID)
		if err != nil {
			return nil, err
		}
		entries := checkableEntries(typ, all, rules)
		if len(entries) == 0 {
			continue
		}
		failedSet := make(map[string]bool, len(failedApps))
		for _, app := range failedApps {
			failedSet[app] = true
		}
		picked := make([]store.TrackerEntry, 0, len(failedApps))
		for _, e := range entries {
			if failedSet[e.AppID] {
				picked = append(picked, e)
			}
		}
		if len(picked) == 0 {
			continue
		}
		list = append(list, checkAllTracker{workspaceID: ws.ID, workspaceName: ws.DisplayName(), id: ti.ID, name: ti.DisplayName, typ: typ, entries: picked})
	}
	return list, nil
}

// buildCheckTasks 将所有 Tracker 的检查条目展开为全局任务列表
// 前置请求与真正的检查都在任务执行阶段完成，统一受并发池限制
func (s *Server) buildCheckTasks(list []checkAllTracker, ce *checkErrs, failed *checkTargets) []checkTask {
	if err := s.fillTrackerWorkspaceIDs(list); err != nil {
		ce.add(CheckError{Message: s.t("errors.loadUserDataFailed", map[string]any{"detail": err})})
	}
	rules := s.getRules()
	userDataByWS := make(map[string]store.UserData)
	loadedWS := make(map[string]bool)
	loadUserData := func(workspaceID string) store.UserData {
		if loadedWS[workspaceID] {
			return userDataByWS[workspaceID]
		}
		loadedWS[workspaceID] = true
		ws, base, err := s.workspaceByID(workspaceID)
		if err != nil {
			ce.add(CheckError{WorkspaceID: workspaceID, Message: s.t("errors.loadUserDataFailed", map[string]any{"detail": err})})
			userDataByWS[workspaceID] = make(store.UserData)
			return userDataByWS[workspaceID]
		}
		s.userMu.RLock()
		ud, err := store.LoadUserData(base)
		s.userMu.RUnlock()
		if err != nil {
			ce.add(CheckError{WorkspaceID: ws.ID, WorkspaceName: ws.DisplayName(), Message: s.t("errors.loadUserDataFailed", map[string]any{"detail": err})})
		}
		if ud == nil {
			ud = make(store.UserData)
		}
		userDataByWS[workspaceID] = ud
		return ud
	}
	var tasks []checkTask
	nextID := 0
	add := func(t checkTask) {
		t.id = nextID
		nextID++
		tasks = append(tasks, t)
	}
	for _, tr := range list {
		userData := loadUserData(tr.workspaceID)
		reportFor := func(appID string) func(CheckError) {
			return func(e CheckError) {
				if e.WorkspaceID == "" {
					e.WorkspaceID = tr.workspaceID
				}
				if e.WorkspaceName == "" {
					e.WorkspaceName = tr.workspaceName
				}
				if e.Tracker == "" {
					e.Tracker = tr.name
				}
				if e.AppID == "" {
					e.AppID = appID
				}
				ce.add(e)
				if failed != nil {
					failed.add(tr.workspaceID, tr.id, appID)
				}
			}
		}
		if tr.typ == "msvsix" || tr.typ == "openvsx" {
			for _, entry := range tr.entries {
				add(checkTask{
					workspaceID:   tr.workspaceID,
					workspaceName: tr.workspaceName,
					trackerID:     tr.id,
					trackerName:   tr.name,
					appID:         entry.AppID,
					name:          entry.AppID,
					typ:           tr.typ,
					entry:         entry,
					userData:      userData,
					report:        reportFor(entry.AppID),
				})
			}
			continue
		}
		for _, entry := range tr.entries {
			rule, ok := rules[entry.AppID]
			if !ok || rule.Status.Level == "removed" || len(rule.MissingValues) > 0 {
				continue
			}
			add(checkTask{
				workspaceID:   tr.workspaceID,
				workspaceName: tr.workspaceName,
				trackerID:     tr.id,
				trackerName:   tr.name,
				appID:         rule.Info.AppID,
				name:          rule.Info.Name,
				rule:          rule,
				entry:         entry,
				userData:      userData,
				report:        reportFor(rule.Info.AppID),
			})
		}
	}
	return tasks
}

// resolveTaskPlatforms 执行前置请求并构建平台配置；预请求错误通过 task.report 上报
func (s *Server) resolveTaskPlatforms(ctx context.Context, task checkTask) ([]checker.PlatformCheckConfig, error) {
	var platCfgs []checker.PlatformCheckConfig
	declared := make(map[string]bool, len(task.rule.Info.Platforms))
	for _, os := range task.rule.Info.Platforms {
		declared[os] = true
	}
	var invalid []string
	seenInvalid := make(map[string]bool)
	for _, os := range store.PlatformsFor(task.entry, s.config.Serein.Platforms) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !declared[os] {
			if !seenInvalid[os] {
				seenInvalid[os] = true
				invalid = append(invalid, os)
			}
			continue
		}
		platCfg := task.rule.MergedConfig(os)
		preSteps := task.rule.PreRequestChain(os)
		preRes := checker.PreRequestResult{}
		if len(preSteps) > 0 {
			runPre := s.runPreRequests
			if runPre == nil {
				runPre = checker.RunPreRequests
			}
			var err error
			preRes, err = runPre(ctx, preSteps, httpx.DefaultClient())
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return nil, context.Canceled
				}
				task.report(CheckError{Name: task.name, Message: s.t("errors.preRequestFailed", map[string]any{"name": task.name, "os": os, "detail": err})})
				continue
			}
			if preRes.URL != "" {
				platCfg.URL = preRes.URL
			}
		}
		if id, ok := store.ParsePreRequestBaseURL(platCfg.BaseURL); ok {
			resolved, err := preRequestBaseURL(id, preRes)
			if err != nil {
				task.report(CheckError{Name: task.name, Message: s.t("errors.preRequestFailed", map[string]any{"name": task.name, "os": os, "detail": err})})
				continue
			}
			platCfg.BaseURL = resolved
		}
		if platCfg.URL == "" && platCfg.VURL == "" && platCfg.DURL == "" && platCfg.Type != "github" {
			continue
		}
		currentVer := ""
		if ud, ok := task.userData[task.appID]; ok {
			currentVer = ud[os]
		}
		platCfgs = append(platCfgs, checker.NewPlatformCheckConfig(os, task.name, currentVer, platCfg))
	}
	if len(invalid) > 0 {
		task.report(CheckError{
			Name: task.name,
			Message: s.t("errors.undeclaredPlatforms", map[string]any{
				"name":      task.name,
				"platforms": strings.Join(invalid, tListSeparator(s.currentLocale())),
			}),
		})
	}
	return platCfgs, nil
}

func (s *Server) runAppTask(ctx context.Context, task checkTask) ([]checker.CheckResponse, error) {
	platCfgs, err := s.resolveTaskPlatforms(ctx, task)
	if err != nil {
		return nil, err
	}
	if len(platCfgs) == 0 {
		return nil, nil
	}
	typeGroups := make(map[string][]checker.PlatformCheckConfig)
	for _, pc := range platCfgs {
		typeGroups[pc.Type] = append(typeGroups[pc.Type], pc)
	}
	types := make([]string, 0, len(typeGroups))
	for typ := range typeGroups {
		types = append(types, typ)
	}
	sort.Strings(types)
	var results []checker.CheckResponse
	for _, typ := range types {
		resp, err := checker.RunCheck(ctx, checker.CheckRequest{
			AppID:           task.rule.Info.AppID,
			Name:            task.rule.Info.Name,
			OfficialWebsite: task.rule.Info.OfficialWebsite,
			RuleType:        typ,
			Platforms:       typeGroups[typ],
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return results, context.Canceled
			}
			task.report(CheckError{Name: task.name, Message: fmt.Sprintf("%s: %v", task.name, err)})
			continue
		}
		// checker 会把被取消的平台写成空占位结果而不是返回 err，这里必须按取消处理
		if ctx.Err() != nil {
			return results, context.Canceled
		}
		results = append(results, resp)
	}
	return results, nil
}

func (s *Server) runDirectTask(ctx context.Context, task checkTask, client *http.Client) ([]checker.CheckResponse, error) {
	checkFn := selectDirectCheckFn(task.typ)
	resp, err := directCheckResponse(ctx, checkFn, client, task.appID, task.typ, task.userData)
	if err != nil {
		return nil, err
	}
	return []checker.CheckResponse{resp}, nil
}

func (s *Server) runCheckTask(ctx context.Context, task checkTask, directClient *http.Client) ([]checker.CheckResponse, error) {
	if task.typ == "msvsix" || task.typ == "openvsx" {
		return s.runDirectTask(ctx, task, directClient)
	}
	return s.runAppTask(ctx, task)
}

// selectDirectCheckFn 返回 typ 对应的 direct（vsix）检查函数
func preRequestBaseURL(id string, res checker.PreRequestResult) (string, error) {
	if id == "" {
		if res.URL == "" {
			return "", fmt.Errorf("%s", locales.Get("check.preRequestNoResult", nil))
		}
		return res.URL, nil
	}
	u, ok := res.Steps[id]
	if !ok || strings.TrimSpace(u) == "" {
		return "", fmt.Errorf("%s", locales.Get("check.preRequestStepMissing", map[string]any{"id": id}))
	}
	return u, nil
}

func selectDirectCheckFn(typ string) func(context.Context, string, *http.Client) (checker.PlatformResult, error) {
	if typ == "openvsx" {
		return checker.CheckOpenVSX
	}
	return checker.CheckMSVSIX
}

// directCheckResponse 执行一次 direct 检查并组装 CheckResponse
func directCheckResponse(ctx context.Context, checkFn func(context.Context, string, *http.Client) (checker.PlatformResult, error), client *http.Client, appID, typ string, userData store.UserData) (checker.CheckResponse, error) {
	pr, err := checkFn(ctx, appID, client)
	if err != nil {
		return checker.CheckResponse{}, err
	}
	// 与其它取值路径同一标准：尝试过却取不到就报错
	// openvsx 的 files.download 缺失时 URL 会是空串，此前一路静默
	if strings.TrimSpace(pr.LatestVersion) == "" {
		return checker.CheckResponse{}, fmt.Errorf("%s", locales.Get("check.directMissingVersion", map[string]any{"typ": typ}))
	}
	if checker.URLEmpty(pr.URL) {
		return checker.CheckResponse{}, fmt.Errorf("%s", locales.Get("check.directMissingLink", map[string]any{"typ": typ}))
	}
	currentVer := ""
	if ud, ok := userData[appID]; ok {
		currentVer = ud[typ]
	}
	return checker.CheckResponse{
		AppID: appID,
		Name:  appID,
		Platforms: map[string]checker.CheckPlatform{
			typ: {
				CurrentVersion:   currentVer,
				LatestVersion:    pr.LatestVersion,
				URL:              pr.URL,
				DownloadViaProxy: true,
				CompareVersions:  true,
				VersionStatus:    checker.ComputeVersionStatus(currentVer, pr.LatestVersion, true),
			},
		},
	}, nil
}

// runConcurrent 以并发上限 conc 执行 items：run 成功收集结果；失败（非取消）交 onError
// 每个成功项交 record。ctx 取消则跳过未开始的任务
func runConcurrent[T any, R any](
	ctx context.Context,
	items []T,
	conc int,
	run func(context.Context, T) (R, error),
	onError func(T, error),
	record func(T, R),
) []R {
	return runConcurrentHooked(ctx, items, conc, run, onError, record, nil, nil)
}

// runConcurrentHooked 与 runConcurrent 相同，额外提供取得并发槽位后的 onStart
// 与任务结束后的 onFinish 钩子
func runConcurrentHooked[T any, R any](
	ctx context.Context,
	items []T,
	conc int,
	run func(context.Context, T) (R, error),
	onError func(T, error),
	record func(T, R),
	onStart func(T),
	onFinish func(T, R, error),
) []R {
	if conc < 1 {
		conc = 1
	}
	sem := make(chan struct{}, conc)
	var mu sync.Mutex
	var results []R
	var wg sync.WaitGroup
	for _, it := range items {
		wg.Add(1)
		go func(it T) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			if onStart != nil {
				onStart(it)
			}
			var resp R
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.LogfError("[check] 检查条目时 panic: %v\n%s", r, debug.Stack())
						err = fmt.Errorf("panic: %v", r)
					}
				}()
				resp, err = run(ctx, it)
			}()
			if err != nil {
				if !errors.Is(err, context.Canceled) && onError != nil {
					onError(it, err)
				}
			} else {
				mu.Lock()
				results = append(results, resp)
				mu.Unlock()
				if record != nil {
					record(it, resp)
				}
			}
			if onFinish != nil {
				onFinish(it, resp, err)
			}
		}(it)
	}
	wg.Wait()
	return results
}

// runConcurrentSlots 固定并发槽位模型：每个 worker 固定占有一个 slot 编号，
// 任务结束后同一个 worker 取下一个任务补位，onStart 可拿到稳定的槽位号
func runConcurrentSlots[T any, R any](
	ctx context.Context,
	items []T,
	conc int,
	run func(context.Context, T) (R, error),
	onError func(T, error),
	record func(T, R),
	onStart func(T, int),
	onFinish func(T, R, error),
) []R {
	if conc < 1 {
		conc = 1
	}
	type job struct{ item T }
	jobs := make(chan job)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var results []R
	for slot := 0; slot < conc; slot++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					continue
				}
				it := j.item
				if onStart != nil {
					onStart(it, slot)
				}
				var resp R
				var err error
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.LogfError("[check] 检查条目时 panic: %v\n%s", r, debug.Stack())
							err = fmt.Errorf("panic: %v", r)
						}
					}()
					resp, err = run(ctx, it)
				}()
				if err != nil {
					if !errors.Is(err, context.Canceled) && onError != nil {
						onError(it, err)
					}
				} else {
					mu.Lock()
					results = append(results, resp)
					mu.Unlock()
					if record != nil {
						record(it, resp)
					}
				}
				if onFinish != nil {
					onFinish(it, resp, err)
				}
			}
		}(slot)
	}
feed:
	for _, it := range items {
		select {
		case jobs <- job{item: it}:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	return results
}

func mergeResults(results []checker.CheckResponse) []checker.CheckResponse {
	merged := make(map[string]*checker.CheckResponse)
	for i := range results {
		r := &results[i]
		if existing, ok := merged[r.AppID]; ok {
			for os, pl := range r.Platforms {
				existing.Platforms[os] = pl
			}
		} else {
			merged[r.AppID] = r
		}
	}
	var final []checker.CheckResponse
	for _, r := range merged {
		final = append(final, *r)
	}
	if final == nil {
		final = []checker.CheckResponse{}
	}
	return final
}

// attachProxyURL 为需要改名的平台补上签名后的下载代理地址（服务端统一处理）
func (s *Server) attachProxyURL(resp *checker.CheckResponse) {
	for os, cp := range resp.Platforms {
		if cp.IsCommand || !cp.DownloadViaProxy || cp.URL == nil {
			continue
		}
		if u := s.signURLs(cp.URL, proxyName(resp, os, cp)); u != nil {
			cp.ProxyURL = u
			resp.Platforms[os] = cp
		}
	}
}

// proxyName 计算代理落盘名：VSIX/OpenVSX 用标准名，其余用 download_name（替换 {version}）
func proxyName(resp *checker.CheckResponse, os string, cp checker.CheckPlatform) string {
	if os == "msvsix" || os == "openvsx" {
		if cp.LatestVersion != "" {
			return fmt.Sprintf("%s-%s.vsix", resp.AppID, cp.LatestVersion)
		}
		return resp.AppID + ".vsix"
	}
	return strings.ReplaceAll(cp.DownloadName, "{version}", cp.LatestVersion)
}

// signURLs 镜像 URL 的形状（string / []string / []any），逐个生成签名代理地址
func (s *Server) signURLs(u any, name string) any {
	switch v := u.(type) {
	case string:
		if v == "" {
			return nil
		}
		return s.proxyURL(v, name)
	case []string:
		out := make([]string, 0, len(v))
		for _, x := range v {
			out = append(out, s.proxyURL(x, name))
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if str, ok := x.(string); ok {
				out = append(out, s.proxyURL(str, name))
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return nil
}

// GET /api/check/result/{tracker_id}
// 可选查询参数 workspace_id，省略时读取当前工作区

func (s *Server) handleCheckResult(w http.ResponseWriter, r *http.Request) {
	trackerID := r.PathValue("tracker_id")
	if trackerID == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingTrackerId", nil))
		return
	}
	if strings.ContainsAny(trackerID, "/\\") {
		writeError(w, http.StatusBadRequest, s.t("errors.invalidTrackerIdOnly", nil))
		return
	}
	ws, _, err := s.workspaceByID(r.URL.Query().Get("workspace_id"))
	if err != nil {
		s.writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": s.getCheckResults(ws.ID, trackerID)})
}

// 检查结果缓存：按（工作区、Tracker 或 direct 的 type）分桶，内层按 app_id；随进程释放
// 不变式：桶内的 Platforms 表发布后不再原地修改，读写两侧都做深拷贝

func (s *Server) setCheckResults(workspaceID, trackerID string, results []checker.CheckResponse) {
	m := make(map[string]checker.CheckResponse, len(results))
	for _, r := range results {
		r.Platforms = cloneCheckPlatforms(r.Platforms)
		m[r.AppID] = r
	}
	s.resultsMu.Lock()
	s.results[checkBucketKey{workspaceID: workspaceID, trackerID: trackerID}] = m
	s.resultsMu.Unlock()
}

func (s *Server) setCheckResult(workspaceID, trackerID string, r checker.CheckResponse) {
	r.Platforms = cloneCheckPlatforms(r.Platforms)
	key := checkBucketKey{workspaceID: workspaceID, trackerID: trackerID}
	s.resultsMu.Lock()
	if s.results[key] == nil {
		s.results[key] = make(map[string]checker.CheckResponse)
	}
	s.results[key][r.AppID] = r
	s.resultsMu.Unlock()
}

func (s *Server) getCheckResults(workspaceID, trackerID string) []checker.CheckResponse {
	key := checkBucketKey{workspaceID: workspaceID, trackerID: trackerID}
	s.resultsMu.RLock()
	defer s.resultsMu.RUnlock()
	out := make([]checker.CheckResponse, 0, len(s.results[key]))
	for _, r := range s.results[key] {
		// 必须在锁内深拷贝：调用方会在锁外用 json.Encoder 遍历这些表
		r.Platforms = cloneCheckPlatforms(r.Platforms)
		out = append(out, r)
	}
	return out
}

type checkAllTracker struct {
	workspaceID   string
	workspaceName string
	id            string
	name          string
	typ           string
	entries       []store.TrackerEntry
}

// fillTrackerWorkspaceIDs 为缺少工作区的检查条目补齐当前工作区，主要供直接构造列表的测试使用
func (s *Server) fillTrackerWorkspaceIDs(list []checkAllTracker) error {
	var currentID string
	for i := range list {
		if list[i].workspaceID != "" {
			continue
		}
		if currentID == "" {
			ws, _, err := s.resolveWorkspace()
			if err != nil {
				return err
			}
			currentID = ws.ID
		}
		list[i].workspaceID = currentID
	}
	return nil
}

// buildCheckList 构造当前工作区的检查列表
func (s *Server) buildCheckList(trackerIDs []string, idFilter map[string][]string) ([]checkAllTracker, error) {
	ws, base, err := s.resolveWorkspace()
	if err != nil {
		return nil, err
	}
	return s.buildCheckListForWorkspace(ws, base, trackerIDs, idFilter)
}

func (s *Server) buildCheckListForWorkspace(ws store.Workspace, base string, trackerIDs []string, idFilter map[string][]string) ([]checkAllTracker, error) {
	infos, err := store.LoadAllTrackerInfo(base)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]store.TrackerInfo, len(infos))
	for _, ti := range infos {
		byID[ti.ID] = ti
	}

	var order []string
	switch {
	case len(idFilter) > 0:
		for id := range idFilter {
			order = append(order, id)
		}
		sort.Strings(order)
	case len(trackerIDs) > 0:
		seen := make(map[string]bool, len(trackerIDs))
		for _, id := range trackerIDs {
			if !seen[id] {
				seen[id] = true
				order = append(order, id)
			}
		}
	default:
		for _, ti := range infos {
			order = append(order, ti.ID)
		}
	}

	var list []checkAllTracker
	for _, id := range order {
		ti, ok := byID[id]
		if !ok {
			continue
		}
		typ := ti.Type
		if typ == "" {
			typ = "app"
		}
		all, err := store.LoadTrackerFile(base, id)
		if err != nil {
			return nil, err
		}
		var entries []store.TrackerEntry
		if idFilter != nil {
			if typ == "msvsix" || typ == "openvsx" {
				// direct：按给定 id 直接检查，不要求在 Tracker 中
				for _, x := range idFilter[id] {
					entries = append(entries, store.TrackerEntry{AppID: x})
				}
			} else {
				want := make(map[string]bool, len(idFilter[id]))
				for _, x := range idFilter[id] {
					want[x] = true
				}
				for _, e := range all {
					if want[e.AppID] {
						entries = append(entries, e)
					}
				}
			}
		} else {
			entries = all
		}
		if len(entries) == 0 {
			continue
		}
		list = append(list, checkAllTracker{workspaceID: ws.ID, workspaceName: ws.DisplayName(), id: ti.ID, name: ti.DisplayName, typ: typ, entries: entries})
	}
	return list, nil
}

type activeTask struct {
	Slot        int    `json:"slot"`
	ID          int    `json:"id"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	TrackerID   string `json:"tracker_id,omitempty"`
	TrackerName string `json:"tracker_name,omitempty"`
	AppID       string `json:"app_id,omitempty"`
	Label       string `json:"label"`
}

type checkActive struct {
	mu    sync.Mutex
	slots []*activeTask
	p     *progress.Progress
}

func newCheckActive(p *progress.Progress, conc int) *checkActive {
	if conc < 1 {
		conc = 1
	}
	return &checkActive{slots: make([]*activeTask, conc), p: p}
}

func (a *checkActive) start(task checkTask, slot int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if slot < 0 || slot >= len(a.slots) {
		return
	}
	a.slots[slot] = &activeTask{
		Slot:        slot,
		ID:          task.id,
		WorkspaceID: task.workspaceID,
		TrackerID:   task.trackerID,
		TrackerName: task.trackerName,
		AppID:       task.appID,
		Label:       task.label(),
	}
	a.emitLocked()
}

func (a *checkActive) finish(task checkTask) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, item := range a.slots {
		if item != nil && item.ID == task.id {
			a.slots[i] = nil
			a.emitLocked()
			return
		}
	}
}

func (a *checkActive) emitLocked() {
	if a.p == nil {
		return
	}
	slots := make([]*activeTask, len(a.slots))
	copy(slots, a.slots)
	a.p.SendMap(map[string]any{"step": "active", "slots": slots})
}

// markTrackersChecked 记录本轮进程内已经执行过检查的 Tracker
func (s *Server) markTrackersChecked(list []checkAllTracker) {
	s.checkedTrackersMu.Lock()
	defer s.checkedTrackersMu.Unlock()
	if s.checkedTrackers == nil {
		s.checkedTrackers = make(map[checkBucketKey]bool)
	}
	for _, t := range list {
		s.checkedTrackers[checkBucketKey{workspaceID: t.workspaceID, trackerID: t.id}] = true
	}
}

func (s *Server) isTrackerChecked(workspaceID, id string) bool {
	s.checkedTrackersMu.RLock()
	defer s.checkedTrackersMu.RUnlock()
	return s.checkedTrackers[checkBucketKey{workspaceID: workspaceID, trackerID: id}]
}

// markAllChecked 记录本轮进程内已经完整执行过“检查全部”
func (s *Server) markAllChecked(workspaceID string) {
	s.allCheckedMu.Lock()
	defer s.allCheckedMu.Unlock()
	if s.allChecked == nil {
		s.allChecked = make(map[string]bool)
	}
	s.allChecked[workspaceID] = true
}

func (s *Server) isAllChecked(workspaceID string) bool {
	s.allCheckedMu.Lock()
	defer s.allCheckedMu.Unlock()
	return s.allChecked[workspaceID]
}

// allWorkspaceCheckCounts 统计所有工作区的无结果项与失败项数量
func (s *Server) allWorkspaceCheckCounts() (missing, failed int, err error) {
	pairs, err := s.workspaceDirPairs()
	if err != nil {
		return 0, 0, err
	}
	for _, p := range pairs {
		missingList, err := s.buildMissingCheckListForWorkspace(p.workspace, p.dir)
		if err != nil {
			return 0, 0, err
		}
		for _, tr := range missingList {
			missing += len(tr.entries)
		}
		failedList, err := s.buildFailedCheckListForWorkspace(p.workspace, p.dir, nil)
		if err != nil {
			return 0, 0, err
		}
		for _, tr := range failedList {
			failed += len(tr.entries)
		}
	}
	return missing, failed, nil
}

// GET /api/check/state
func (s *Server) handleCheckState(w http.ResponseWriter, r *http.Request) {
	ws, _, err := s.resolveWorkspace()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	missing, failed, err := s.allWorkspaceCheckCounts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"all_checked":            s.isAllChecked(ws.ID),
		"all_workspaces_missing": missing,
		"all_workspaces_failed":  failed,
	})
}

// mergeFailedState 将本次检查结果合并到指定工作区的失败状态
// 本次 checked 的应用覆盖旧状态；未检查的应用保留原来的失败状态
func (s *Server) mergeFailedState(workspaceID string, checked, failed map[string][]string) {
	s.failedMu.Lock()
	defer s.failedMu.Unlock()
	if s.failed == nil {
		s.failed = make(map[checkBucketKey]map[string]bool)
	}
	for tracker, apps := range checked {
		key := checkBucketKey{workspaceID: workspaceID, trackerID: tracker}
		set := s.failed[key]
		if set == nil {
			continue
		}
		for _, app := range apps {
			delete(set, app)
		}
		if len(set) == 0 {
			delete(s.failed, key)
		} else {
			s.failed[key] = set
		}
	}
	for tracker, apps := range failed {
		if len(apps) == 0 {
			continue
		}
		key := checkBucketKey{workspaceID: workspaceID, trackerID: tracker}
		set := s.failed[key]
		if set == nil {
			set = make(map[string]bool)
			s.failed[key] = set
		}
		for _, app := range apps {
			if app != "" {
				set[app] = true
			}
		}
	}
}

// getFailedState 返回指定工作区刷新页面后恢复失败项所需的失败应用快照
func (s *Server) getFailedState(workspaceID string) map[string][]string {
	s.failedMu.RLock()
	defer s.failedMu.RUnlock()
	out := make(map[string][]string)
	for key, set := range s.failed {
		if key.workspaceID != workspaceID || len(set) == 0 {
			continue
		}
		apps := make([]string, 0, len(set))
		for app := range set {
			apps = append(apps, app)
		}
		sort.Strings(apps)
		out[key.trackerID] = apps
	}
	return out
}

func (s *Server) runCheckAllAsync(list []checkAllTracker, p *progress.Progress, savePartial, replace bool, allScopeWorkspaces []string) {
	if err := s.fillTrackerWorkspaceIDs(list); err != nil {
		log.LogfWarn("[check] %v", err)
	}
	// 错误随 done 事件一次性返回：收集器只是本次调用的局部状态
	// 不注册、不出接口、不写入结果缓存
	ce := &checkErrs{}
	failed := &checkTargets{}
	checked := &checkTargets{}
	ctx := p.Context()
	defer func() {
		items := ce.snapshot()
		if items == nil {
			items = []CheckError{}
		}
		failedSnap := failed.snapshot()
		checkedSnap := checked.snapshot()
		s.markTrackersChecked(list)
		mergedWS := make(map[string]bool)
		for wsID, checkedApps := range checkedSnap {
			s.mergeFailedState(wsID, checkedApps, failedSnap[wsID])
			mergedWS[wsID] = true
		}
		for wsID, failedApps := range failedSnap {
			if !mergedWS[wsID] {
				s.mergeFailedState(wsID, nil, failedApps)
			}
		}
		// 执行过 scope=all 即进入“全部”模式；取消或部分完成不再退回单 Tracker 模式
		for _, wsID := range allScopeWorkspaces {
			if wsID != "" {
				s.markAllChecked(wsID)
			}
		}
		p.SetFinalEvent(map[string]any{
			"errors":  items,
			"failed":  failedSnap,
			"checked": checkedSnap,
		})
		p.Close()
	}()
	conc := s.config.Serein.FetchConcurrency
	if conc < 1 {
		conc = 1
	}
	totalApps := p.Total

	tasks := s.buildCheckTasks(list, ce, failed)
	active := newCheckActive(p, conc)
	directClient := httpx.DefaultClient()

	var doneMu sync.Mutex
	doneApps := 0
	seen := make(map[string]bool)
	var resultsMu sync.Mutex
	resultsByTracker := make(map[checkBucketKey][]checker.CheckResponse)

	record := func(task checkTask, results []checker.CheckResponse) {
		if len(results) > 0 {
			resultsMu.Lock()
			key := checkBucketKey{workspaceID: task.workspaceID, trackerID: task.trackerID}
			resultsByTracker[key] = append(resultsByTracker[key], results...)
			resultsMu.Unlock()
		}
		checked.add(task.workspaceID, task.trackerID, task.appID)
		doneMu.Lock()
		key := task.workspaceID + "\x00" + task.trackerID + "\x00" + task.appID
		if !seen[key] {
			seen[key] = true
			doneApps++
		}
		d := doneApps
		doneMu.Unlock()
		p.Send("app", task.label(), d, totalApps)
	}

	runConcurrentSlots(ctx, tasks, conc,
		func(ctx context.Context, task checkTask) ([]checker.CheckResponse, error) {
			return s.runCheckTask(ctx, task, directClient)
		},
		nil,
		nil,
		func(task checkTask, slot int) { active.start(task, slot) },
		func(task checkTask, results []checker.CheckResponse, err error) {
			active.finish(task)
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				task.reportError(err)
				record(task, nil)
				return
			}
			record(task, results)
		},
	)

	for _, t := range list {
		results := resultsByTracker[checkBucketKey{workspaceID: t.workspaceID, trackerID: t.id}]
		// per-platform 错误与告警在此收集，不能挂在提交阶段
		// 取消时提交不执行，挂在那里会一条都收不上。遍历的是内存里的 results
		// 遍历的是内存里的 results 而非结果缓存，所以天然只含本次的错误
		recordResultErrors(ce, failed, t.workspaceID, t.workspaceName, t.id, t.name, results)

		// 取消时只 upsert 已完成的结果，未检查条目保留旧缓存（或保持未检查状态）
		// replace：整表检查正常结束时整桶替换；单条/按 id 检查只 upsert（保留该桶其它 app 的结果）
		if ctx.Err() == nil || savePartial {
			merged := mergeResults(results)
			for i := range merged {
				s.attachProxyURL(&merged[i])
			}
			switch {
			case !replace:
				// 单条 / 按 id：只覆盖本次查到的 app
				for _, r := range merged {
					s.setCheckResult(t.workspaceID, t.id, r)
				}
			case len(merged) == 0:
				// 跑了但一个结果都没有：规则全被过滤（removed / 变量缺失 / 无可用平台）
				// 或全部整条目失败。此时整桶替换成空 = 未检查的 app 看起来像“无更新”
				// 而实际是“没查到”。保留旧结果，错误由本次的汇总弹窗报出
				log.LogfWarn("[check] %s 未产出任何结果，保留原缓存", t.id)
			case savePartial && ctx.Err() != nil:
				// 取消：只 upsert 已完成的部分，其余 app 保留历史结果
				// 整桶替换会把未检查的 150 个 app 一起清掉，侧栏全部回退成“有更新”
				for _, r := range merged {
					s.setCheckResult(t.workspaceID, t.id, r)
				}
			default:
				s.setCheckResults(t.workspaceID, t.id, merged)
			}
		}
	}
}
