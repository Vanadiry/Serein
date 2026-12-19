package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadLockedAppsMissingFile(t *testing.T) {
	locked, err := LoadLockedApps(t.TempDir())
	if err != nil {
		t.Fatalf("缺失 lock.json 不应报错: %v", err)
	}
	if len(locked) != 0 {
		t.Fatalf("缺失 lock.json 应为空集合: %v", locked)
	}
}

func TestSaveAndLoadLockedApps(t *testing.T) {
	home := t.TempDir()
	if err := SaveLockedApps(home, map[string]bool{"Zed": true, "Alpha": true}); err != nil {
		t.Fatalf("SaveLockedApps: %v", err)
	}
	// 再次保存相同集合，验证去重与稳定排序
	if err := SaveLockedApps(home, map[string]bool{"Alpha": true, "Zed": true}); err != nil {
		t.Fatalf("SaveLockedApps 2: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(home, "user", lockFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[\n    \"Alpha\",\n    \"Zed\"\n]\n" {
		t.Fatalf("lock.json 格式或排序异常: %q", data)
	}
	locked, err := LoadLockedApps(home)
	if err != nil {
		t.Fatalf("LoadLockedApps: %v", err)
	}
	if len(locked) != 2 || !locked["Alpha"] || !locked["Zed"] {
		t.Fatalf("读取结果异常: %v", locked)
	}
	// 临时文件必须已被替换清理
	entries, _ := os.ReadDir(filepath.Join(home, "user"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".lock-") {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}

func TestLoadLockedAppsCorruptFile(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "user")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, lockFile)
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	locked, err := LoadLockedApps(home)
	if err == nil {
		t.Fatal("损坏的 lock.json 应返回错误")
	}
	if len(locked) != 0 {
		t.Fatalf("损坏时应返回空集合: %v", locked)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("损坏文件应已留档移走: %v", statErr)
	}
	backups, _ := filepath.Glob(path + ".corrupt-*")
	if len(backups) != 1 {
		t.Errorf("应生成 1 个留档文件，实际 %v", backups)
	}
}
