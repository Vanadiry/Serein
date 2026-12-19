package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vanadiry/serein/locales"
)

// ValidateDevDir 校验本地开发目录下的 _source.json 与 profile.json
func ValidateDevDir(dir string, ruleValues map[string]map[string]string) ([]RuleIssue, error) {
	if l := strings.ToLower(dir); strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return nil, fmt.Errorf("%s", locales.Get("store.sourceDevRemoteUnsupported", map[string]any{"path": dir}))
	}
	root, err := expandHome(dir)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("store.readFailedPrefix", map[string]any{"path": dir}), err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s", locales.Get("store.notDirectory", map[string]any{"path": dir}))
	}
	issues := []RuleIssue{}
	found := false
	sourcePath := filepath.Join(root, sourceFileName)
	if fileExists(sourcePath) {
		found = true
		got, err := ValidateDevSource(sourcePath, ruleValues)
		if err != nil {
			issues = append(issues, RuleIssue{Level: "error", Message: sourcePath + ": " + err.Error()})
		} else {
			for _, is := range got {
				is.Message = sourcePath + ": " + is.Message
				issues = append(issues, is)
			}
		}
	}
	profilePath := filepath.Join(root, "profile.json")
	if fileExists(profilePath) {
		found = true
		got, err := validateDevProfile(profilePath)
		if err != nil {
			issues = append(issues, RuleIssue{Level: "error", Message: profilePath + ": " + err.Error()})
		} else {
			issues = append(issues, got...)
		}
	}
	if !found {
		return nil, fmt.Errorf("%s", locales.Get("store.sourceProfileMissing", map[string]any{"dir": dir, "file": sourceFileName}))
	}
	return issues, nil
}

func validateDevProfile(path string) ([]RuleIssue, error) {
	p, err := loadProfileFile(path)
	if err != nil {
		return nil, err
	}
	if problem := profileIDProblem(p.ProfileID); problem != "" {
		return []RuleIssue{{Level: "error", Message: path + ": " + problem}}, nil
	}
	return nil, nil
}

// ValidateDevSource 校验本地开发规则源
func ValidateDevSource(path string, ruleValues map[string]map[string]string) ([]RuleIssue, error) {
	// 只支持本地路径。远端 dev 源不会工作：规则子源地址用 filepath.Join 拼接
	// 会把 "http://" 压成 "http:/"，请求发不出去。远端地址在这里直接拒绝，避免事后出现难懂的报错
	if l := strings.ToLower(path); strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return nil, fmt.Errorf("%s", locales.Get("store.sourceDevLocalOnly", map[string]any{"path": path}))
	}
	p, err := expandHome(path)
	if err != nil {
		return nil, err
	}
	info, err := loadSourceJSONFile(p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("store.readFailedPrefix", map[string]any{"path": path}), err)
	}
	var issues []RuleIssue
	validateSourceDir(filepath.Dir(p), "", info, ruleValues, &issues)
	if issues == nil {
		issues = []RuleIssue{}
	}
	return issues, nil
}

func expandHome(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return filepath.Abs(p)
}

func loadSourceJSONFile(path string) (*SourceInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s SourceInfo
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// validateSourceDir 递归校验；display 为该目录相对根的展示路径
func validateSourceDir(dir, display string, s *SourceInfo, ruleValues map[string]map[string]string, issues *[]RuleIssue) {
	// 结构非法的条目先剔除，dev 检查要如实报告而非重复报“文件不存在”
	is, rejected := validateSourceFiles(s)
	*issues = append(*issues, is...)
	if rejected {
		return // 源被整体拒绝，逐条校验没有意义
	}

	if s.IsList() {
		for _, f := range s.SubSources {
			rel := filepath.ToSlash(f)
			child := filepath.ToSlash(filepath.Join(display, filepath.Dir(filepath.FromSlash(f))))
			if child == "." {
				child = ""
			}
			full := filepath.Join(dir, filepath.FromSlash(f))
			if !fileExists(full) {
				*issues = append(*issues, RuleIssue{Level: "error", Message: filepath.ToSlash(filepath.Join(display, rel)) + ": " + locales.Get("store.fileNotFound", nil)})
				continue
			}
			sub, err := loadSourceJSONFile(full)
			if err != nil {
				*issues = append(*issues, RuleIssue{Level: "error", Message: filepath.ToSlash(filepath.Join(display, rel)) + ": " + locales.Get("store.parseFailed", map[string]any{"detail": err})})
				continue
			}
			validateSourceDir(filepath.Dir(full), child, sub, ruleValues, issues)
		}
		return
	}

	// rules：逐条校验 + 多余文件检查
	listed := make(map[string]bool, len(s.Files))
	for f := range s.Files {
		listed[f] = true
		mp := filepath.ToSlash(filepath.Join(display, f))
		full := filepath.Join(dir, f)
		if !fileExists(full) {
			*issues = append(*issues, RuleIssue{Level: "error", Message: mp + ": " + locales.Get("store.fileNotFound", nil)})
			continue
		}
		_, is, err := ParseRuleFile(full, ruleValues)
		if err != nil {
			*issues = append(*issues, RuleIssue{Level: "error", Message: mp + ": " + locales.Get("store.parseFailed", map[string]any{"detail": err})})
			continue
		}
		for _, x := range is {
			x.Message = mp + ": " + x.Message
			*issues = append(*issues, x)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		if !listed[e.Name()] {
			*issues = append(*issues, RuleIssue{Level: "warn", Message: filepath.ToSlash(filepath.Join(display, e.Name())) + ": " + locales.Get("store.notListedInSource", nil)})
		}
	}
}
