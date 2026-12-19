// 多语言文件加载、语言匹配与占位符替换
package locales

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

const Default = "zh-CN"

// Info 描述一个内置语言
type Info struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Catalog 为单个语言的文案表
type Catalog struct {
	Code     string
	Name     string
	messages map[string]string
}

var catalogCache sync.Map
var currentLocale atomic.Value

func readRaw(code string) (map[string]any, error) {
	data, err := fs.ReadFile(FS, code+".json")
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// Available 返回全部内置语言，默认语言排在最前
func Available() []Info {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		return nil
	}
	var out []Info
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		code := strings.TrimSuffix(entry.Name(), ".json")
		name := code
		if raw, err := readRaw(code); err == nil {
			if v, ok := raw["_name"].(string); ok && v != "" {
				name = v
			}
		}
		out = append(out, Info{Code: code, Name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code == Default {
			return true
		}
		if out[j].Code == Default {
			return false
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// Exists 判断某个语言代码是否为内置语言
func Exists(code string) bool {
	for _, info := range Available() {
		if info.Code == code {
			return true
		}
	}
	return false
}

// Normalize 将语言标签匹配到内置语言，未匹配时回退默认语言
func Normalize(tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return Default
	}
	tag = strings.ReplaceAll(tag, "_", "-")
	if idx := strings.IndexAny(tag, ".@"); idx >= 0 {
		tag = tag[:idx]
	}
	lower := strings.ToLower(tag)
	infos := Available()
	for _, info := range infos {
		if strings.ToLower(info.Code) == lower {
			return info.Code
		}
	}
	base := lower
	if idx := strings.Index(base, "-"); idx >= 0 {
		base = base[:idx]
	}
	for _, info := range infos {
		codeLower := strings.ToLower(info.Code)
		if codeLower == base || strings.HasPrefix(codeLower, base+"-") {
			return info.Code
		}
	}
	return Default
}

// Resolve 将语言偏好解析为实际语言，auto 时读取系统语言
func Resolve(pref string) string {
	if pref == "" || pref == "auto" {
		return Normalize(systemLocale())
	}
	return Normalize(pref)
}

func flatten(prefix string, raw map[string]any, out map[string]string) {
	for key, value := range raw {
		if strings.HasPrefix(key, "_") {
			continue
		}
		full := key
		if prefix != "" {
			full = prefix + "." + key
		}
		switch v := value.(type) {
		case string:
			out[full] = v
		case map[string]any:
			flatten(full, v, out)
		}
	}
}

// Load 读取指定语言文案，缺失项以默认语言补齐
func Load(code string) Catalog {
	code = Normalize(code)
	if cached, ok := catalogCache.Load(code); ok {
		return cached.(Catalog)
	}
	catalog := Catalog{Code: code, Name: code, messages: map[string]string{}}
	if raw, err := readRaw(code); err == nil {
		if name, ok := raw["_name"].(string); ok {
			catalog.Name = name
		}
		flatten("", raw, catalog.messages)
	}
	if code != Default {
		if raw, err := readRaw(Default); err == nil {
			fallback := map[string]string{}
			flatten("", raw, fallback)
			for key, value := range fallback {
				if _, ok := catalog.messages[key]; !ok {
					catalog.messages[key] = value
				}
			}
		}
	}
	catalogCache.Store(code, catalog)
	return catalog
}

// T 读取文案并替换 {name} 占位符，缺失 key 返回 key
func T(lang, key string, params map[string]any) string {
	catalog := Load(lang)
	text, ok := catalog.messages[key]
	if !ok {
		return key
	}
	for name, value := range params {
		text = strings.ReplaceAll(text, "{"+name+"}", fmt.Sprint(value))
	}
	return text
}

// SetCurrent 设置进程当前生效语言
func SetCurrent(code string) {
	currentLocale.Store(Normalize(code))
}

// Current 返回进程当前生效语言，未设置时为默认语言
func Current() string {
	if v, ok := currentLocale.Load().(string); ok && v != "" {
		return Normalize(v)
	}
	return Default
}

// Get 使用当前生效语言读取文案
func Get(key string, params map[string]any) string {
	return T(Current(), key, params)
}
