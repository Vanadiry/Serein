package store

import (
	"fmt"
	"os"
	"strings"

	"github.com/vanadiry/serein/locales"
)

// DownloadDirLayers 下载目录的各层配置，按 全局 → 工作区 → Tracker/条目 顺序叠加
type DownloadDirLayers struct {
	DownloaderDir string
	WorkspaceDir  string
	TrackerDir    string
	EntryDir      string
}

type downloadDirLayer struct {
	name  string
	value string
}

// ResolveDownloadDir 按 C → W → T 规则解析最终下载目录并返回警告
// T 为条目级 download_dir，条目级为空时才使用 Tracker 顶层
func ResolveDownloadDir(layers DownloadDirLayers) (string, []string) {
	trackerValue := layers.TrackerDir
	trackerLayer := "tracker"
	if strings.TrimSpace(layers.EntryDir) != "" {
		trackerValue = layers.EntryDir
		trackerLayer = "entry"
	}
	ordered := []downloadDirLayer{
		{name: "config", value: layers.DownloaderDir},
		{name: "workspace", value: layers.WorkspaceDir},
		{name: trackerLayer, value: trackerValue},
	}

	var warnings []string
	base := ""
	for _, layer := range ordered {
		value := strings.TrimSpace(layer.value)
		if value == "" {
			continue
		}
		expanded, err := expandTildeDownloadDir(value)
		if err != nil {
			warnings = append(warnings, locales.Get("store.downloadDirExpandFailed", map[string]any{
				"layer":  layer.name,
				"value":  value,
				"detail": err,
			}))
			continue
		}
		if isAbsDownloadPath(expanded) {
			base = expanded
			continue
		}
		if base == "" {
			warnings = append(warnings, locales.Get("store.downloadDirRelativeIgnored", map[string]any{
				"layer": layer.name,
				"value": value,
			}))
			continue
		}
		base = joinDownloadPath(base, expanded)
	}
	return base, warnings
}

func expandTildeDownloadDir(value string) (string, error) {
	if value == "~" {
		return os.UserHomeDir()
	}
	if strings.HasPrefix(value, "~/") || strings.HasPrefix(value, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		rest := value[2:]
		if rest == "" {
			return home, nil
		}
		return joinDownloadPath(home, rest), nil
	}
	return value, nil
}

// isAbsDownloadPath 跨系统识别绝对路径：POSIX /、Windows 盘符、UNC
func isAbsDownloadPath(p string) bool {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\\`) {
		return true
	}
	return isWindowsDrivePath(p)
}

func isWindowsStylePath(p string) bool {
	return strings.HasPrefix(p, `\\`) || isWindowsDrivePath(p)
}

// joinDownloadPath 按 base 的路径风格拼接相对路径，避免在非 Windows 主机上混用分隔符
func joinDownloadPath(base, rel string) string {
	if isWindowsStylePath(base) {
		base = strings.ReplaceAll(base, "/", "\\")
		base = strings.TrimRight(base, `\/`)
		rel = strings.TrimLeft(strings.ReplaceAll(rel, "/", "\\"), `\/`)
		if rel == "" {
			return base
		}
		return base + `\` + rel
	}
	base = strings.TrimRight(base, "/")
	rel = strings.TrimLeft(strings.ReplaceAll(rel, `\`, "/"), "/")
	if rel == "" {
		return base
	}
	return base + "/" + rel
}

// LoadTrackerDownloadDirs 读取指定 Tracker 顶层和指定条目的 download_dir
// Tracker 文件不存在、解析失败或找不到条目时返回错误
func LoadTrackerDownloadDirs(base, trackerName, appID string) (trackerDir, entryDir string, err error) {
	path, err := trackerPath(base, trackerName)
	if err != nil {
		return "", "", err
	}
	meta, entries, err := decodeTrackerFile(path)
	if err != nil {
		return "", "", err
	}
	for _, e := range entries {
		if e.AppID == appID {
			return strings.TrimSpace(meta.DownloadDir), strings.TrimSpace(e.DownloadDir), nil
		}
	}
	return "", "", fmt.Errorf("%s", locales.Get("store.trackerEntryNotFound", map[string]any{
		"tracker": trackerName,
		"app_id":  appID,
	}))
}
