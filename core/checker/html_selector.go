// HTML CSS 选择器解析器：CSS 选择器定位元素，可选 regex 提取文本，可选 attr 取属性
package checker

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/vanadiry/serein/core/httpx"
)

func extractSelectorValue(body []byte, pos any, baseURL string) (any, []string, error) {
	doc, err := parseHTML(body)
	if err != nil {
		return nil, nil, err
	}
	posMap, ok := pos.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("html_selector 的 position 值为 %T，不合法，应当为表", pos)
	}

	selector, _ := posMap["selector"].(string)
	attr, _ := posMap["attr"].(string)
	regexPat, _ := posMap["regex"].(string)
	all, _ := posMap["all"].(bool)
	take, _ := posMap["take"].(string)
	if all && take != "" {
		return nil, nil, fmt.Errorf("html_selector 的 all 与 take 不能同时使用")
	}

	els := doc.Find(selector)
	if els.Length() == 0 {
		return nil, nil, fmt.Errorf("未找到选择器 %q", selector)
	}

	extract := func(el *goquery.Selection) (string, error) {
		var val string
		if attr != "" {
			v, exists := el.Attr(attr)
			if !exists {
				return "", fmt.Errorf("元素缺少属性 %q", attr)
			}
			val = v
		} else {
			val = strings.TrimSpace(el.Text())
		}
		if strings.TrimSpace(val) == "" {
			return "", fmt.Errorf("元素取值为空")
		}
		if regexPat != "" {
			v, err := matchRegexString(val, regexPat)
			if err != nil {
				return "", err
			}
			val = v
		}
		return val, nil
	}

	if !all && (take == "" || take == "first") {
		val, err := extract(els.First())
		if err != nil {
			return nil, nil, err
		}
		return httpx.JoinURL(baseURL, val), nil, nil
	}

	var values []string
	var failures []string
	els.Each(func(i int, el *goquery.Selection) {
		val, err := extract(el)
		if err != nil {
			failures = append(failures, fmt.Sprintf("第 %d 个元素: %v", i+1, err))
			return
		}
		values = append(values, val)
	})
	if len(values) == 0 {
		return nil, nil, fmt.Errorf("html_selector 未能提取任何值：%s", strings.Join(failures, "；"))
	}
	var warns []string
	if len(failures) > 0 {
		warns = append(warns, fmt.Sprintf("html_selector 有 %d 个匹配元素未能提取：%s", len(failures), strings.Join(failures, "；")))
	}
	if all {
		joined := make([]string, 0, len(values))
		for _, val := range values {
			joined = append(joined, httpx.JoinURL(baseURL, val))
		}
		return joined, warns, nil
	}
	selected, err := selectTake(values, take)
	if err != nil {
		return nil, nil, err
	}
	return httpx.JoinURL(baseURL, selected), warns, nil
}
