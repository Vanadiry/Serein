package store

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeProfileFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadProfileMerge(t *testing.T) {
	home := t.TempDir()
	dir := profileDir(home)
	writeProfileFile(t, filepath.Join(dir, "local.json"),
		`{"profile_id":"local","known_extensions":["exe"],"version_prefixes":["V"],"version_suffixes":[" "]}`)
	writeProfileFile(t, filepath.Join(dir, "official.json"),
		`{"profile_id":"official","known_extensions":["dmg","zip"],"version_prefixes":["v","ver-"],"version_suffixes":["-win"]}`)

	got, err := LoadProfile(home)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"exe", "dmg", "zip"}; !reflect.DeepEqual(got.KnownExtensions, want) {
		t.Errorf("known_extensions = %v, want %v", got.KnownExtensions, want)
	}
	if want := []string{"V", "v", "ver-"}; !reflect.DeepEqual(got.VersionPrefixes, want) {
		t.Errorf("version_prefixes = %v, want %v", got.VersionPrefixes, want)
	}
	if want := []string{" ", "-win"}; !reflect.DeepEqual(got.VersionSuffixes, want) {
		t.Errorf("version_suffixes = %v, want %v", got.VersionSuffixes, want)
	}

	// 损坏文件跳过，不影响其它文件合并
	writeProfileFile(t, filepath.Join(dir, "broken.json"), `{"profile_id":`)
	if _, err := LoadProfile(home); err != nil {
		t.Fatalf("损坏文件应被跳过: %v", err)
	}
}

func TestLoadProfileNoFiles(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(profileDir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProfile(home); err == nil {
		t.Fatal("没有任何 profile 文件时应报错")
	}
	if err := os.RemoveAll(profileDir(home)); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProfile(home); err == nil {
		t.Fatal("profile 目录缺失时应报错")
	}
}

func TestSyncProfiles(t *testing.T) {
	home := t.TempDir()
	// 内置配置也是 official，可被官方源覆盖
	writeProfileFile(t, filepath.Join(profileDir(home), "official.json"),
		`{"profile_id":"official","known_extensions":["dmg"],"version_prefixes":[],"version_suffixes":[]}`)

	srcDir := t.TempDir()
	official := filepath.Join(srcDir, "official.json")
	writeProfileFile(t, official,
		`{"profile_id":"official","known_extensions":["zip"],"version_prefixes":["v"],"version_suffixes":["-win"]}`)
	local := filepath.Join(srcDir, "local.json")
	writeProfileFile(t, local,
		`{"profile_id":"local","known_extensions":["exe"],"version_prefixes":["ver-"],"version_suffixes":["-canary"]}`)

	p, updated, warnings, err := SyncProfiles(context.Background(), home, []string{official, local})
	if err != nil {
		t.Fatal(err)
	}
	if !updated || len(warnings) != 0 {
		t.Fatalf("updated=%v warnings=%v", updated, warnings)
	}
	if want := []string{"exe", "zip"}; !reflect.DeepEqual(p.KnownExtensions, want) {
		t.Errorf("known_extensions = %v, want %v", p.KnownExtensions, want)
	}
	if _, err := os.Stat(filepath.Join(profileDir(home), "official.json")); err != nil {
		t.Fatal("未写入 official 缓存")
	}
	if _, err := os.Stat(filepath.Join(profileDir(home), "local.json")); err != nil {
		t.Fatal("未写入 local 缓存")
	}

	// 内容未变化时再次同步不应更新
	_, updated, _, err = SyncProfiles(context.Background(), home, []string{official, local})
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Error("内容未变化不应再次更新")
	}

	// 内容变化时即使没有 version 也要更新
	writeProfileFile(t, local,
		`{"profile_id":"local","known_extensions":["exe","7z"],"version_prefixes":["ver-"],"version_suffixes":["-canary"]}`)
	p, updated, _, err = SyncProfiles(context.Background(), home, []string{official, local})
	if err != nil {
		t.Fatal(err)
	}
	if !updated || !reflect.DeepEqual(p.KnownExtensions, []string{"exe", "7z", "zip"}) {
		t.Errorf("updated=%v known_extensions=%v", updated, p.KnownExtensions)
	}

	// 单个源失败时其它源继续
	missing := filepath.Join(srcDir, "missing.json")
	_, updated, warnings, err = SyncProfiles(context.Background(), home, []string{missing, official})
	if err != nil {
		t.Fatal(err)
	}
	if updated || len(warnings) != 1 || !strings.Contains(warnings[0], "读取") {
		t.Fatalf("updated=%v warnings=%v", updated, warnings)
	}
}

func TestSyncProfilesRejectsInvalidID(t *testing.T) {
	home := t.TempDir()
	writeProfileFile(t, filepath.Join(profileDir(home), "official.json"),
		`{"profile_id":"official"}`)
	src := filepath.Join(t.TempDir(), "bad.json")
	writeProfileFile(t, src, `{"profile_id":"../evil"}`)

	_, _, warnings, err := SyncProfiles(context.Background(), home, []string{src})
	if err == nil || !strings.Contains(err.Error(), "profile_id 不合法") {
		t.Fatalf("非法 profile_id 应报错: %v", err)
	}
	if len(warnings) != 1 {
		t.Errorf("warnings = %v", warnings)
	}
	if _, statErr := os.Stat(filepath.Join(home, "evil.json")); !os.IsNotExist(statErr) {
		t.Errorf("不应写出目录外的文件: %v", statErr)
	}
}
