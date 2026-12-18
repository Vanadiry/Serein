package checker

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vanadiry/serein/core/version"
)

// selectTake 从候选值中按 take 方式选出最终值
// take = "all" 返回 []string，其余返回 string
func selectTake(values []string, take string) (any, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("没有可选值")
	}
	switch take {
	case "", "first":
		return values[0], nil
	case "last":
		return values[len(values)-1], nil
	case "max":
		best := values[0]
		for _, v := range values[1:] {
			if version.Compare(v, best) > 0 {
				best = v
			}
		}
		return best, nil
	case "min":
		best := values[0]
		for _, v := range values[1:] {
			if version.Compare(v, best) < 0 {
				best = v
			}
		}
		return best, nil
	case "all":
		return values, nil
	default:
		return nil, fmt.Errorf("take 值 %q 不合法", take)
	}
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
			return nil, fmt.Errorf("值类型 %T 不合法，无法按版本选择", x)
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
			return nil, fmt.Errorf("%s 多路径的 position 值为 %T，不合法，应当为 [][]any", typ, pos)
		}
		typedPaths := make([][]any, 0, len(paths))
		for _, p := range paths {
			path, ok := p.([]any)
			if !ok {
				return nil, fmt.Errorf("%s 多路径的每一项值为 %T，不合法，应当为 []any", typ, p)
			}
			typedPaths = append(typedPaths, path)
		}
		return StepMulti(root, typedPaths, join)
	}
	if obj, ok := pos.(map[string]any); ok {
		rawPath, exists := obj["path"]
		if !exists {
			return nil, fmt.Errorf("%s 的 position 缺少 path", typ)
		}
		path, ok := rawPath.([]any)
		if !ok {
			return nil, fmt.Errorf("%s 的 position.path 值为 %T，不合法，应当为 []any", typ, rawPath)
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
		return nil, fmt.Errorf("%s 的 position 值为 %T，不合法，应当为 []any", typ, pos)
	}
	return Step(root, path)
}
