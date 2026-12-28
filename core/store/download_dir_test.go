package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveDownloadDirLayers(t *testing.T) {
	dir, warnings := ResolveDownloadDir(DownloadDirLayers{
		DownloaderDir: "/Users/x/Downloads",
		WorkspaceDir:  "macmini",
		TrackerDir:    "ShareX",
	})
	if dir != "/Users/x/Downloads/macmini/ShareX" || len(warnings) != 0 {
		t.Fatalf("dir=%q warnings=%v", dir, warnings)
	}
	// 条目级覆盖 Tracker 顶层，而不是拼接
	dir, warnings = ResolveDownloadDir(DownloadDirLayers{
		DownloaderDir: "/Users/x/Downloads",
		WorkspaceDir:  "macmini",
		TrackerDir:    "Top",
		EntryDir:      "Entry",
	})
	if dir != "/Users/x/Downloads/macmini/Entry" || len(warnings) != 0 {
		t.Fatalf("条目覆盖异常: dir=%q warnings=%v", dir, warnings)
	}
	// 空层跳过
	dir, warnings = ResolveDownloadDir(DownloadDirLayers{DownloaderDir: "  ", WorkspaceDir: "/tmp"})
	if dir != "/tmp" || len(warnings) != 0 {
		t.Fatalf("空层应跳过: dir=%q warnings=%v", dir, warnings)
	}
}

func TestResolveDownloadDirRelativeWithoutBase(t *testing.T) {
	dir, warnings := ResolveDownloadDir(DownloadDirLayers{
		DownloaderDir: "relative-global",
		WorkspaceDir:  "relative-ws",
	})
	if dir != "" {
		t.Fatalf("无绝对 base 时不应产出目录: %q", dir)
	}
	if len(warnings) != 2 {
		t.Fatalf("应报告两条相对路径警告，实际 %v", warnings)
	}
	// 后续出现绝对路径仍可重新建立 base
	dir, warnings = ResolveDownloadDir(DownloadDirLayers{
		DownloaderDir: "",
		WorkspaceDir:  "rel",
		EntryDir:      "/abs/game/sub",
	})
	if dir != "/abs/game/sub" || len(warnings) != 1 {
		t.Fatalf("后续绝对路径应恢复 base: dir=%q warnings=%v", dir, warnings)
	}
	if !strings.Contains(warnings[0], "workspace") {
		t.Fatalf("警告应指明层级: %q", warnings[0])
	}
}

func TestResolveDownloadDirTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, warnings := ResolveDownloadDir(DownloadDirLayers{
		DownloaderDir: "~/Downloads",
		WorkspaceDir:  "games",
	})
	want := filepath.Join(home, "Downloads", "games")
	if dir != want || len(warnings) != 0 {
		t.Fatalf("dir=%q want=%q warnings=%v", dir, want, warnings)
	}
}

func TestResolveDownloadDirCrossPlatform(t *testing.T) {
	cases := []struct {
		name   string
		layers DownloadDirLayers
		want   string
	}{
		{
			name:   "Windows 盘符 base 拼接",
			layers: DownloadDirLayers{DownloaderDir: `C:\Users\me\Downloads`, WorkspaceDir: "macmini", TrackerDir: "ShareX"},
			want:   `C:\Users\me\Downloads\macmini\ShareX`,
		},
		{
			name:   "Windows 正斜杠 base 统一成反斜杠",
			layers: DownloadDirLayers{DownloaderDir: "C:/Downloads", WorkspaceDir: "games"},
			want:   `C:\Downloads\games`,
		},
		{
			name:   "UNC base 拼接",
			layers: DownloadDirLayers{DownloaderDir: `\\server\share`, WorkspaceDir: "games"},
			want:   `\\server\share\games`,
		},
		{
			name:   "中途切换为 Windows 绝对路径",
			layers: DownloadDirLayers{DownloaderDir: "/home/me", WorkspaceDir: `D:\Game`, EntryDir: "save"},
			want:   `D:\Game\save`,
		},
		{
			name:   "中途切换为 POSIX 绝对路径",
			layers: DownloadDirLayers{DownloaderDir: `C:\Downloads`, WorkspaceDir: "/mnt/data", EntryDir: "game"},
			want:   "/mnt/data/game",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings := ResolveDownloadDir(tc.layers)
			if got != tc.want || len(warnings) != 0 {
				t.Fatalf("got=%q want=%q warnings=%v", got, tc.want, warnings)
			}
		})
	}
}

func TestLoadTrackerDownloadDirs(t *testing.T) {
	home := t.TempDir()
	writeTrackerFile(t, home, "apps", `display_name = "Apps"
download_dir = " /top "
[[tracker]]
app_id = "a"
download_dir = " /entry "
[[tracker]]
app_id = "b"
`)
	top, entry, err := LoadTrackerDownloadDirs(home, "apps", "a")
	if err != nil || top != "/top" || entry != "/entry" {
		t.Fatalf("top=%q entry=%q err=%v", top, entry, err)
	}
	top, entry, err = LoadTrackerDownloadDirs(home, "apps", "b")
	if err != nil || top != "/top" || entry != "" {
		t.Fatalf("top=%q entry=%q err=%v", top, entry, err)
	}
	if _, _, err := LoadTrackerDownloadDirs(home, "apps", "missing"); err == nil {
		t.Fatal("找不到条目应报错")
	}
}
