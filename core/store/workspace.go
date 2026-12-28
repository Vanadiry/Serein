// 工作区：workspaces/<id> 下的 tracker 与 user 数据目录
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/locales"
)

// DefaultWorkspaceID 不存在有效工作区时自动创建的工作区目录名
const DefaultWorkspaceID = "_default"

const DefaultWorkspaceTOML = `# Serein 工作区
# name = ""            # 可选，工作区展示名，留空则使用目录名
order = 0            # 排序号，数字小的在前
# download_dir = ""  # 下载目录基础路径，可留空
`

// Workspace 工作区元信息；id 即目录名
type Workspace struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Order       int    `json:"order"`
	DownloadDir string `json:"-"`
}

// DisplayName 返回工作区展示名，未配置时使用目录名
func (w Workspace) DisplayName() string {
	if name := strings.TrimSpace(w.Name); name != "" {
		return name
	}
	return w.ID
}

// workspaceMeta workspace.toml 的字段
type workspaceMeta struct {
	Name        string `toml:"name"`
	Order       int    `toml:"order"`
	DownloadDir string `toml:"download_dir"`
}

// ValidWorkspaceID 校验工作区名称是否安全
func ValidWorkspaceID(name string) bool {
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}

// WorkspaceDir 返回 home/workspaces/<id>，并确保结果不逃出 workspaces 目录
func WorkspaceDir(home, id string) (string, error) {
	if !ValidWorkspaceID(id) {
		return "", fmt.Errorf("%s", locales.Get("store.invalidWorkspaceId", map[string]any{"id": fmt.Sprintf("%q", id)}))
	}
	root := filepath.Join(home, "workspaces")
	dir := filepath.Join(root, id)
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s", locales.Get("store.invalidWorkspaceId", map[string]any{"id": fmt.Sprintf("%q", id)}))
	}
	return dir, nil
}

// 警告按路径记录上次状态，只在首次遇到某个坏状态时发一次
var (
	workspaceWarnMu   sync.Mutex
	workspaceWarnSeen = make(map[string]string)
)

func warnWorkspaceOnce(path, state, msg string) {
	workspaceWarnMu.Lock()
	if workspaceWarnSeen[path] == state {
		workspaceWarnMu.Unlock()
		return
	}
	workspaceWarnSeen[path] = state
	workspaceWarnMu.Unlock()
	log.LogfWarn("[workspace] %s", msg)
	events.Emit("warn", "[workspace]", msg)
}

func clearWorkspaceWarn(path string) {
	workspaceWarnMu.Lock()
	delete(workspaceWarnSeen, path)
	workspaceWarnMu.Unlock()
}

// LoadWorkspaces 每次扫描 workspaces/*，返回按 order、id 排序的有效工作区
// 缺少或无法解析 workspace.toml 的目录警告并跳过
func LoadWorkspaces(home string) ([]Workspace, error) {
	root := filepath.Join(home, "workspaces")
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %w", locales.Get("store.readWorkspaceDirFailed", nil), err)
	}

	var list []Workspace
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		info, infoErr := e.Info()
		if !ValidWorkspaceID(id) {
			state := "invalid-name"
			if infoErr == nil {
				state = fmt.Sprintf("invalid-name:%d", info.ModTime().UnixNano())
			}
			warnWorkspaceOnce(filepath.Join(root, id), state,
				locales.Get("store.workspaceInvalidName", map[string]any{"id": id}))
			continue
		}
		metaPath := filepath.Join(root, id, "workspace.toml")
		st, statErr := os.Stat(metaPath)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				state := "missing"
				if infoErr == nil {
					state = fmt.Sprintf("missing:%d", info.ModTime().UnixNano())
				}
				warnWorkspaceOnce(metaPath, state,
					locales.Get("store.workspaceMissingConfig", map[string]any{"id": id}))
				continue
			}
			warnWorkspaceOnce(metaPath, "stat:"+statErr.Error(),
				locales.Get("store.workspaceInvalidConfig", map[string]any{"id": id, "detail": statErr}))
			continue
		}
		var meta workspaceMeta
		if err := decodeTOML(metaPath, &meta); err != nil {
			warnWorkspaceOnce(metaPath, fmt.Sprintf("parse:%d:%d", st.ModTime().UnixNano(), st.Size()),
				locales.Get("store.workspaceInvalidConfig", map[string]any{"id": id, "detail": err}))
			continue
		}
		clearWorkspaceWarn(metaPath)
		list = append(list, Workspace{ID: id, Name: strings.TrimSpace(meta.Name), Order: meta.Order, DownloadDir: strings.TrimSpace(meta.DownloadDir)})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].ID < list[j].ID
	})
	return list, nil
}

// ensureDefaultWorkspace 没有任何有效工作区时创建 _default
// _default 目录已存在但无效时只保留警告，不覆盖用户文件
func ensureDefaultWorkspace(home string) error {
	list, err := LoadWorkspaces(home)
	if err != nil {
		return err
	}
	if len(list) > 0 {
		return nil
	}
	dir, err := WorkspaceDir(home, DefaultWorkspaceID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	dirs := []string{
		dir,
		filepath.Join(dir, "tracker"),
		filepath.Join(dir, "user"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, dirPerm); err != nil {
			return fmt.Errorf("%s: %w", locales.Get("store.mkdirFailed", map[string]any{"path": d}), err)
		}
		if err := os.Chmod(d, dirPerm); err != nil {
			return fmt.Errorf("%s: %w", locales.Get("store.chmodFailed", map[string]any{"path": d}), err)
		}
	}
	metaPath := filepath.Join(dir, "workspace.toml")
	if _, err := os.Stat(metaPath); os.IsNotExist(err) {
		if err := WriteAtomic(metaPath, []byte(DefaultWorkspaceTOML), 0644); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return nil
}
