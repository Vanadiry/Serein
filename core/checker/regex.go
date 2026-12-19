// 正则解析器：对 HTTP 响应全文跑正则，捕获组取值
package checker

import (
	"fmt"
	"regexp"

	"github.com/vanadiry/serein/locales"
)

func extractRegexValue(body []byte, pos any) (any, error) {
	var pattern, take string
	switch p := pos.(type) {
	case string:
		pattern = p
	case map[string]any:
		pattern, _ = p["regex"].(string)
		take, _ = p["take"].(string)
		if pattern == "" {
			return nil, fmt.Errorf("%s", locales.Get("checker.regexMissing", nil))
		}
	default:
		return nil, fmt.Errorf("%s", locales.Get("checker.regexPositionInvalid", map[string]any{"type": fmt.Sprintf("%T", pos)}))
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("checker.regexPrefix", nil), err)
	}
	matches := re.FindAllStringSubmatch(string(body), -1)
	if len(matches) == 0 || len(matches[0]) < 2 {
		return nil, fmt.Errorf("%s", locales.Get("checker.regexNoMatch", map[string]any{"pattern": fmt.Sprintf("%q", pattern)}))
	}
	values := make([]string, len(matches))
	for i, m := range matches {
		values[i] = m[1]
	}
	return selectTake(values, take)
}
