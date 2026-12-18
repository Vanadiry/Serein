package version

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want int
	}{
		{"数字段", "5.3.10", "5.3.9", 1},
		{"缺段补零相等", "1.2", "1.2.0", 0},
		{"前导零", "01.02.003", "1.2.3", 0},
		{"构建元数据忽略", "1.2.3+5472", "1.2.3+9999", 0},
		{"预发布低于正式版", "1.2.3-rc1", "1.2.3", -1},
		{"alpha 低于 beta", "1.2.3-alpha", "1.2.3-beta", -1},
		{"beta 低于 rc", "1.2.3-beta", "1.2.3-rc1", -1},
		{"rc 数字自然序", "1.2.3-rc2", "1.2.3-rc10", -1},
		{"v 前缀", "v1.2.3", "1.2.3", 0},
		{"文件名版本", "blender-4.5.10-macos-arm64.dmg", "blender-4.5.9-macos-arm64.dmg", 1},
		{"路径中取最长版本片段", "https://download.blender.org/release/Blender4.5/blender-4.5.18-macos-arm64.dmg",
			"https://download.blender.org/release/Blender4.5/blender-4.5.9-macos-arm64.dmg", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Compare(tc.a, tc.b); got != tc.want {
				t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
			if got := Compare(tc.b, tc.a); got != -tc.want {
				t.Errorf("Compare(%q, %q) = %d, want %d", tc.b, tc.a, got, -tc.want)
			}
		})
	}
}
