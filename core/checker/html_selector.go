// HTML CSS 选择器解析器：CSS 选择器定位元素，可选 regex 提取文本，可选 attr 取属性
package checker

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/vanadiry/serein/core/httpx"

	"github.com/vanadiry/serein/locales"
)

func extractSelectorValue(body []byte, pos any, baseURL string) (any, []string, error) {
	doc, err := parseHTML(body)
	if err != nil {
		return nil, nil, err
	}
	posMap, ok := pos.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("%s", locales.Get("checker.htmlPositionInvalid", map[string]any{"type": fmt.Sprintf("%T", pos)}))
	}

	selector, _ := posMap["selector"].(string)
	attr, _ := posMap["attr"].(string)
	regexPat, _ := posMap["regex"].(string)
	take, _ := posMap["take"].(string)

	els := doc.Find(selector)
	if els.Length() == 0 {
		return nil, nil, fmt.Errorf("%s", locales.Get("checker.htmlSelectorNotFound", map[string]any{"selector": selector}))
	}

	extract := func(el *goquery.Selection) (string, error) {
		var val string
		if attr != "" {
			v, exists := el.Attr(attr)
			if !exists {
				return "", fmt.Errorf("%s", locales.Get("checker.htmlMissingAttr", map[string]any{"attr": attr}))
			}
			val = v
		} else {
			val = strings.TrimSpace(el.Text())
		}
		if strings.TrimSpace(val) == "" {
			return "", fmt.Errorf("%s", locales.Get("checker.htmlEmptyValue", nil))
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

	if take == "" || take == "first" {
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
			failures = append(failures, locales.Get("checker.htmlItemFailed", map[string]any{"index": i + 1, "detail": err}))
			return
		}
		values = append(values, val)
	})
	if len(values) == 0 {
		return nil, nil, fmt.Errorf("%s", locales.Get("checker.htmlNoValue", map[string]any{"details": strings.Join(failures, locales.Get("common.listSeparator", nil))}))
	}
	var warns []string
	if len(failures) > 0 {
		warns = append(warns, locales.Get("checker.htmlPartialFailed", map[string]any{"count": len(failures), "details": strings.Join(failures, locales.Get("common.listSeparator", nil))}))
	}
	selected, err := selectTake(values, take)
	if err != nil {
		return nil, nil, err
	}
	if list, ok := selected.([]string); ok {
		joined := make([]string, 0, len(list))
		for _, val := range list {
			joined = append(joined, httpx.JoinURL(baseURL, val))
		}
		return joined, warns, nil
	}
	return httpx.JoinURL(baseURL, selected.(string)), warns, nil
}
