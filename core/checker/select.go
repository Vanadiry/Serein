package checker

import (
	"fmt"

	"github.com/vanadiry/serein/core/version"
)

// selectTake 从候选值中按 take 方式选出最终值
func selectTake(values []string, take string) (string, error) {
	if len(values) == 0 {
		return "", fmt.Errorf("没有可选值")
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
	default:
		return "", fmt.Errorf("take 值 %q 不合法", take)
	}
}
