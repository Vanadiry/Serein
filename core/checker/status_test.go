package checker

import "testing"

func TestComputeVersionStatus(t *testing.T) {
	cases := []struct {
		name    string
		current string
		latest  string
		compare bool
		want    string
	}{
		{"远端更新", "1.2.9", "1.2.10", true, VersionStatusUpdate},
		{"远端更旧", "1.2.10", "1.2.9", true, VersionStatusOlder},
		{"数值相等", "1.2", "1.2.0", true, VersionStatusSame},
		{"预发布低于正式版", "1.2.3", "1.2.3-beta", true, VersionStatusOlder},
		{"当前为预发布", "1.2.3-beta", "1.2.3", true, VersionStatusUpdate},
		{"无本地版本", "", "1.2.3", true, VersionStatusUpdate},
		{"无远端版本", "1.2.3", "", true, VersionStatusUnknown},
		{"关闭比较时字符串不同", "1.2.10", "1.2.9", false, VersionStatusUpdate},
		{"关闭比较时字符串相同", "1.2.3", "1.2.3", false, VersionStatusSame},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ComputeVersionStatus(tc.current, tc.latest, tc.compare); got != tc.want {
				t.Fatalf("ComputeVersionStatus(%q, %q, %v) = %q, want %q",
					tc.current, tc.latest, tc.compare, got, tc.want)
			}
		})
	}
}

func TestNewCheckPlatformVersionStatus(t *testing.T) {
	cfg := PlatformCheckConfig{CurrentVersion: "1.2.10"}
	cp := newCheckPlatform(cfg, PlatformResult{LatestVersion: "1.2.9"}, nil)
	if cp.VersionStatus != VersionStatusOlder {
		t.Fatalf("默认应比较大小并判定更旧: %+v", cp)
	}

	disable := false
	cfg.CompareVersions = &disable
	cp = newCheckPlatform(cfg, PlatformResult{LatestVersion: "1.2.9"}, nil)
	if cp.VersionStatus != VersionStatusUpdate {
		t.Fatalf("关闭比较时不同字符串应视为更新: %+v", cp)
	}
	cp = newCheckPlatform(cfg, PlatformResult{LatestVersion: "1.2.10"}, nil)
	if cp.VersionStatus != VersionStatusSame {
		t.Fatalf("关闭比较时相同字符串应视为无更新: %+v", cp)
	}
}
