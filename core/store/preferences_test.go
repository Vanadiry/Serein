package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writePrefs(t *testing.T, home string, m map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(PreferencePath(home)), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(PreferencePath(home), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPreferencesDefaults(t *testing.T) {
	pref, err := LoadPreferences(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if pref.Theme != "auto" || pref.ThemeColor != "teal" || pref.HighlightUpdates != "true" || pref.Language != "auto" {
		t.Fatalf("默认偏好 = %+v", pref)
	}
}

func TestPreferencesMerge(t *testing.T) {
	home := t.TempDir()
	writePrefs(t, home, map[string]string{
		"theme":             "light",
		"highlight_updates": "false",
		"language":          "en-US",
		"unknown":           "ignored",
	})
	pref, err := LoadPreferences(home)
	if err != nil {
		t.Fatal(err)
	}
	if pref.Theme != "light" || pref.ThemeColor != "teal" || pref.HighlightUpdates != "false" || pref.Language != "en-US" {
		t.Fatalf("合并后 = %+v", pref)
	}
}

func TestApplyPreferenceOverrides(t *testing.T) {
	home := t.TempDir()
	ok, fail, err := ApplyPreferenceOverrides(home, map[string]any{
		"theme":             "light",
		"theme_color":       "pink",
		"highlight_updates": "false",
		"bad":               "x",
		"theme2":            1,
	})
	if err != nil {
		t.Fatal(err)
	}
	has := func(list []string, key string) bool {
		for _, v := range list {
			if v == key {
				return true
			}
		}
		return false
	}
	if !has(ok, "theme") || !has(ok, "theme_color") || !has(ok, "highlight_updates") || len(ok) != 3 {
		t.Fatalf("okList = %v", ok)
	}
	if !has(fail, "bad") || !has(fail, "theme2") || len(fail) != 2 {
		t.Fatalf("failList = %v", fail)
	}
	m, err := loadPreferenceOverrides(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 3 || m["theme"] != "light" || m["theme_color"] != "pink" || m["highlight_updates"] != "false" {
		t.Fatalf("覆盖文件 = %v", m)
	}

	if _, _, err := ApplyPreferenceOverrides(home, map[string]any{
		"theme":             "auto",
		"theme_color":       "teal",
		"highlight_updates": "true",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(PreferencePath(home)); !os.IsNotExist(err) {
		t.Fatal("全部恢复默认后应删除覆盖文件")
	}
}

func TestBuildPreferencesKV(t *testing.T) {
	home := t.TempDir()
	writePrefs(t, home, map[string]string{"theme": "", "theme_color": "", "highlight_updates": "", "unknown": "x"})
	kv := BuildPreferencesKV(home)
	if kv["theme"] != "auto" || kv["theme_color"] != "teal" || kv["highlight_updates"] != "true" || kv["language"] != "auto" {
		t.Fatalf("空值应回落到默认值: %+v", kv)
	}
}
