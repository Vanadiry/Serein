// Package version 提供版本号比较
package version

import (
	"regexp"
	"strings"
)

var (
	strictVersionRe = regexp.MustCompile(`^[vV]?(\d+(?:\.\d+)*)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)
	numberRunRe     = regexp.MustCompile(`\d+(?:\.\d+)*`)
)

type parsedVersion struct {
	segments []string
	pre      []string
}

func parseVersion(s string) (parsedVersion, bool) {
	s = strings.TrimSpace(s)
	if m := strictVersionRe.FindStringSubmatch(s); m != nil {
		var pre []string
		if m[2] != "" {
			pre = strings.Split(m[2], ".")
		}
		return parsedVersion{segments: strings.Split(m[1], "."), pre: pre}, true
	}
	// 非纯版本字符串取段数最多的数字序列，如文件名中的 4.5.18
	best := ""
	bestCount := 0
	for _, m := range numberRunRe.FindAllString(s, -1) {
		count := strings.Count(m, ".") + 1
		if count >= bestCount {
			best = m
			bestCount = count
		}
	}
	if best == "" {
		return parsedVersion{}, false
	}
	return parsedVersion{segments: strings.Split(best, ".")}, true
}

// Compare 比较两个版本字符串，a 小于 b 返回 -1，相等返回 0，大于返回 1
// 支持数字段、缺段补零、前导零、预发布版本与构建元数据
func Compare(a, b string) int {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA || !okB {
		if okA != okB {
			if okA {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	if c := compareSegments(va.segments, vb.segments); c != 0 {
		return c
	}
	if len(va.pre) == 0 && len(vb.pre) == 0 {
		return 0
	}
	if len(va.pre) == 0 {
		return 1
	}
	if len(vb.pre) == 0 {
		return -1
	}
	return comparePrerelease(va.pre, vb.pre)
}

func compareSegments(a, b []string) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		x, y := "0", "0"
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if c := compareNumeric(x, y); c != 0 {
			return c
		}
	}
	return 0
}

func compareNumeric(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if a == "" {
		a = "0"
	}
	if b == "" {
		b = "0"
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func comparePrerelease(a, b []string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if c := compareIdentifier(a[i], b[i]); c != 0 {
			return c
		}
	}
	if len(a) == len(b) {
		return 0
	}
	if len(a) < len(b) {
		return -1
	}
	return 1
}

func compareIdentifier(a, b string) int {
	aNum := isDigits(a)
	bNum := isDigits(b)
	if aNum && bNum {
		return compareNumeric(a, b)
	}
	if aNum {
		return -1
	}
	if bNum {
		return 1
	}
	return compareNatural(a, b)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func compareNatural(a, b string) int {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if isDigitByte(a[i]) && isDigitByte(b[j]) {
			i2, j2 := i, j
			for i2 < len(a) && isDigitByte(a[i2]) {
				i2++
			}
			for j2 < len(b) && isDigitByte(b[j2]) {
				j2++
			}
			if c := compareNumeric(a[i:i2], b[j:j2]); c != 0 {
				return c
			}
			i, j = i2, j2
			continue
		}
		if a[i] != b[j] {
			if a[i] < b[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	if i < len(a) {
		return 1
	}
	if j < len(b) {
		return -1
	}
	return 0
}

func isDigitByte(b byte) bool { return b >= '0' && b <= '9' }
