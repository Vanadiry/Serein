package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/vanadiry/serein/core/log"
)

// Preferences 运行时前端偏好
type Preferences struct {
	Theme            string
	HighlightUpdates string
	Language         string
}

var preferenceDefaults = map[string]string{
	"theme":             "auto",
	"highlight_updates": "true",
	"language":          "auto",
}

var DefaultPreferences = Preferences{Theme: "auto", HighlightUpdates: "true", Language: "auto"}

// PreferencePath 返回偏好覆盖文件路径
func PreferencePath(home string) string {
	return filepath.Join(home, "user", "settings", "preferences.json")
}

// loadPreferenceOverrides 读取稀疏覆盖文件 {key: value}
func loadPreferenceOverrides(home string) (map[string]string, error) {
	data, err := os.ReadFile(PreferencePath(home))
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func savePreferenceOverrides(home string, m map[string]string) error {
	path := PreferencePath(home)
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "    ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return WriteAtomic(path, data, filePerm)
}

// LoadPreferences 读取偏好，缺失项使用默认值
func LoadPreferences(home string) (*Preferences, error) {
	m, err := loadPreferenceOverrides(home)
	if err != nil {
		if os.IsNotExist(err) {
			p := DefaultPreferences
			return &p, nil
		}
		return nil, err
	}
	values := make(map[string]string, len(preferenceDefaults))
	for k, v := range preferenceDefaults {
		values[k] = v
	}
	for k, v := range m {
		if _, ok := preferenceDefaults[k]; ok && v != "" {
			values[k] = v
		}
	}
	return &Preferences{
		Theme:            values["theme"],
		HighlightUpdates: values["highlight_updates"],
		Language:         values["language"],
	}, nil
}

// BuildPreferencesKV 返回偏好纯 KV，未设置或空值使用默认值
func BuildPreferencesKV(home string) map[string]string {
	m, err := loadPreferenceOverrides(home)
	if err != nil {
		if !os.IsNotExist(err) {
			log.LogfWarn("[preferences] %v", err)
		}
		m = nil
	}
	result := make(map[string]string, len(preferenceDefaults))
	for k, def := range preferenceDefaults {
		v, ok := m[k]
		if !ok || v == "" {
			v = def
		}
		result[k] = v
	}
	return result
}

// ApplyPreferenceOverrides 合并设置更新到覆盖文件，空白或默认值则删除该项
func ApplyPreferenceOverrides(home string, updates map[string]any) (okList, failList []string, err error) {
	m, loadErr := loadPreferenceOverrides(home)
	if loadErr != nil && !os.IsNotExist(loadErr) {
		return nil, nil, loadErr
	}
	if m == nil {
		m = map[string]string{}
	}
	for k := range m {
		if _, exists := preferenceDefaults[k]; !exists {
			delete(m, k)
		}
	}
	for k, v := range updates {
		def, exists := preferenceDefaults[k]
		if !exists {
			failList = append(failList, k)
			continue
		}
		s, ok := v.(string)
		if !ok {
			failList = append(failList, k)
			continue
		}
		if s == "" || s == def {
			delete(m, k)
		} else {
			m[k] = s
		}
		okList = append(okList, k)
	}
	sort.Strings(okList)
	sort.Strings(failList)

	if len(m) == 0 {
		removeErr := os.Remove(PreferencePath(home))
		if removeErr != nil && !os.IsNotExist(removeErr) {
			return nil, nil, removeErr
		}
		return okList, failList, nil
	}
	if err := savePreferenceOverrides(home, m); err != nil {
		return nil, nil, err
	}
	return okList, failList, nil
}
