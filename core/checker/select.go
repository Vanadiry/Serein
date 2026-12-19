package checker

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vanadiry/serein/core/version"

	"github.com/vanadiry/serein/locales"
)

// selectIndex 按 first/last/max/min 选出候选下标，空值按 first 处理
func selectIndex(values []string, take string) (int, bool) {
	if len(values) == 0 {
		return -1, false
	}
	switch take {
	case "", "first":
		return 0, true
	case "last":
		return len(values) - 1, true
	case "max":
		best := 0
		for i := 1; i < len(values); i++ {
			if version.Compare(values[i], values[best]) > 0 {
				best = i
			}
		}
		return best, true
	case "min":
		best := 0
		for i := 1; i < len(values); i++ {
			if version.Compare(values[i], values[best]) < 0 {
				best = i
			}
		}
		return best, true
	default:
		return -1, false
	}
}

// selectTake 从候选值中按 take 方式选出最终值
// take = "all" 返回 []string，其余返回 string
func selectTake(values []string, take string) (any, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%s", locales.Get("checker.selectNoValue", nil))
	}
	if take == "all" {
		return values, nil
	}
	idx, ok := selectIndex(values, take)
	if !ok {
		return nil, fmt.Errorf("%s", locales.Get("checker.selectInvalidTake", map[string]any{"take": take}))
	}
	return values[idx], nil
}

// selectTakeFromValue 将步进结果转为候选列表并应用 take
func selectTakeFromValue(v any, take string) (any, error) {
	var values []string
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if s, ok := candidateString(item); ok && strings.TrimSpace(s) != "" {
				values = append(values, s)
			}
		}
	case []string:
		for _, item := range x {
			if strings.TrimSpace(item) != "" {
				values = append(values, item)
			}
		}
	default:
		s, ok := candidateString(x)
		if !ok {
			return nil, fmt.Errorf("%s", locales.Get("checker.selectValueTypeInvalid", map[string]any{"type": fmt.Sprintf("%T", x)}))
		}
		if strings.TrimSpace(s) != "" {
			values = append(values, s)
		}
	}
	return selectTake(values, take)
}

func candidateString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case float64, int, int64, json.Number:
		return toString(x), true
	case map[string]any:
		if _, ok := x["#text"]; ok {
			return toString(x), true
		}
		return "", false
	default:
		return "", false
	}
}

// resolveStepPosition 解析 JSON/XML 的 position（路径数组或含 path 与 take 的表）
func resolveStepPosition(root, pos any, join, typ string) (any, error) {
	if join != "" {
		paths, ok := pos.([]any)
		if !ok {
			return nil, fmt.Errorf("%s", locales.Get("checker.selectMultiPositionInvalid", map[string]any{"typ": typ, "type": fmt.Sprintf("%T", pos)}))
		}
		typedPaths := make([][]any, 0, len(paths))
		for _, p := range paths {
			path, ok := p.([]any)
			if !ok {
				return nil, fmt.Errorf("%s", locales.Get("checker.selectMultiItemInvalid", map[string]any{"typ": typ, "type": fmt.Sprintf("%T", p)}))
			}
			typedPaths = append(typedPaths, path)
		}
		return StepMulti(root, typedPaths, join)
	}
	if obj, ok := pos.(map[string]any); ok {
		rawPath, exists := obj["path"]
		if !exists {
			return nil, fmt.Errorf("%s", locales.Get("checker.selectMissingPath", map[string]any{"typ": typ}))
		}
		path, ok := rawPath.([]any)
		if !ok {
			return nil, fmt.Errorf("%s", locales.Get("checker.selectPathInvalid", map[string]any{"typ": typ, "type": fmt.Sprintf("%T", rawPath)}))
		}
		take, _ := obj["take"].(string)
		v, err := Step(root, path)
		if err != nil {
			return nil, err
		}
		return selectTakeFromValue(v, take)
	}
	path, ok := pos.([]any)
	if !ok {
		return nil, fmt.Errorf("%s", locales.Get("checker.selectPositionInvalid", map[string]any{"typ": typ, "type": fmt.Sprintf("%T", pos)}))
	}
	return Step(root, path)
}
