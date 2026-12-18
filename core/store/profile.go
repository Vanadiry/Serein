package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/vanadiry/serein/core/log"
)

const DefaultProfileID = "official"

var profileIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func profileIDProblem(id string) string {
	if id == "" {
		return "缺少 profile_id"
	}
	if !profileIDRe.MatchString(id) {
		return "profile_id 不合法"
	}
	return ""
}

type Profile struct {
	KnownExtensions []string `json:"known_extensions"`
	VersionPrefixes []string `json:"version_prefixes"`
	VersionSuffixes []string `json:"version_suffixes"`
}

type ProfileSource struct {
	ProfileID       string   `json:"profile_id"`
	KnownExtensions []string `json:"known_extensions"`
	VersionPrefixes []string `json:"version_prefixes"`
	VersionSuffixes []string `json:"version_suffixes"`
}

func (s ProfileSource) profile() Profile {
	return Profile{
		KnownExtensions: s.KnownExtensions,
		VersionPrefixes: s.VersionPrefixes,
		VersionSuffixes: s.VersionSuffixes,
	}
}

func profileDir(home string) string {
	return filepath.Join(home, "profiles")
}

func loadProfileFile(path string) (ProfileSource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ProfileSource{}, err
	}
	var p ProfileSource
	if err := json.Unmarshal(data, &p); err != nil {
		return ProfileSource{}, fmt.Errorf("解析 profile.json: %w", err)
	}
	return p, nil
}

// LoadProfile 读取 profiles 下全部 profile 并在内存中合并为运行时配置
func LoadProfile(home string) (Profile, error) {
	dir := profileDir(home)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Profile{}, err
	}
	var merged Profile
	valid := 0
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		p, err := loadProfileFile(filepath.Join(dir, e.Name()))
		if err != nil {
			log.LogfWarn("[profile] 跳过 %s: %v", e.Name(), err)
			continue
		}
		mergeProfile(&merged, p.profile())
		valid++
	}
	if valid == 0 {
		return Profile{}, fmt.Errorf("未找到可用 profile")
	}
	return merged, nil
}

func mergeProfile(dst *Profile, src Profile) {
	dst.KnownExtensions = mergeUnique(dst.KnownExtensions, src.KnownExtensions)
	dst.VersionPrefixes = mergeUnique(dst.VersionPrefixes, src.VersionPrefixes)
	dst.VersionSuffixes = mergeUnique(dst.VersionSuffixes, src.VersionSuffixes)
}

func mergeUnique(dst, src []string) []string {
	seen := make(map[string]bool, len(dst))
	for _, v := range dst {
		seen[v] = true
	}
	for _, v := range src {
		if seen[v] {
			continue
		}
		dst = append(dst, v)
		seen[v] = true
	}
	return dst
}

// SyncProfiles 拉取或读取配置的 profile 源并写入对应 profile_id 缓存
func SyncProfiles(ctx context.Context, home string, sources []string) (Profile, bool, []string, error) {
	dir := profileDir(home)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return Profile{}, false, nil, err
	}
	var warnings []string
	addWarn := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}
	claimed := map[string]bool{}
	valid := 0
	updated := false
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return Profile{}, false, warnings, err
		}
		body, err := readURLOrFile(ctx, src, maxFetchBytes)
		if err != nil {
			addWarn("读取 %s 失败：%s", src, syncErrorText(err))
			continue
		}
		var remote ProfileSource
		if err := json.Unmarshal(body, &remote); err != nil {
			addWarn("解析 %s 失败：%v", src, err)
			continue
		}
		if problem := profileIDProblem(remote.ProfileID); problem != "" {
			addWarn("%s: %s", src, problem)
			continue
		}
		if claimed[remote.ProfileID] {
			addWarn("忽略重复的 profile_id %q：%s", remote.ProfileID, src)
			continue
		}
		claimed[remote.ProfileID] = true
		valid++

		localPath := filepath.Join(dir, remote.ProfileID+".json")
		old, err := os.ReadFile(localPath)
		if err == nil && bytes.Equal(old, body) {
			continue
		}
		if err != nil && !os.IsNotExist(err) {
			addWarn("读取本地 profile %s 失败：%v", remote.ProfileID, err)
		}
		if err := os.WriteFile(localPath, body, 0644); err != nil {
			addWarn("写入 profile %s 失败：%v", remote.ProfileID, err)
			continue
		}
		updated = true
	}
	if valid == 0 && len(sources) > 0 {
		return Profile{}, false, warnings, fmt.Errorf("profile 更新失败：%s", strings.Join(warnings, "；"))
	}
	merged, err := LoadProfile(home)
	if err != nil {
		return Profile{}, false, warnings, err
	}
	return merged, updated, warnings, nil
}
