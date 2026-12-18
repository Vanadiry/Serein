package checker

import (
	"strings"
	"testing"
)

func TestGitHubTakeMax(t *testing.T) {
	body := `[
		{"tag_name":"1.2.9","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/1.2.9.exe"}]},
		{"tag_name":"1.2.10","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/1.2.10.exe"}]},
		{"tag_name":"1.2.3","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/1.2.3.exe"}]}
	]`
	root, arr := mustParse(t, body), mustArr(t, body)

	// 默认仍取第一条
	pr, err := pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "1.2.9" || pr.URL != "https://x/1.2.9.exe" {
		t.Fatalf("默认应取第一条: %+v %v", pr, err)
	}

	// take = max 按版本号取最大
	pr, err = pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Take: "max", DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "1.2.10" || pr.URL != "https://x/1.2.10.exe" {
		t.Fatalf("take=max 应取 1.2.10: %+v %v", pr, err)
	}
}

func TestGitHubTakeModes(t *testing.T) {
	body := `[
		{"tag_name":"2.0.0","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/2.exe"}]},
		{"tag_name":"1.0.0","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/1.exe"}]},
		{"tag_name":"3.0.0","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/3.exe"}]}
	]`
	root, arr := mustParse(t, body), mustArr(t, body)
	cases := map[string]string{
		"":      "2.0.0",
		"first": "2.0.0",
		"last":  "3.0.0",
		"max":   "3.0.0",
		"min":   "1.0.0",
	}
	for take, want := range cases {
		pr, err := pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Take: take, DPosition: `app\.exe$`}, 3)
		if err != nil || pr.LatestVersion != want {
			t.Errorf("take=%q → %+v %v, want %s", take, pr, err, want)
		}
	}
	if _, err := pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Take: "all", DPosition: `app\.exe$`}, 3); err == nil ||
		!strings.Contains(err.Error(), "take") {
		t.Errorf("take=all 应报错: %v", err)
	}
}

func TestGitHubTakeMaxSkipsPrerelease(t *testing.T) {
	body := `[
		{"tag_name":"3.6.3","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/3.6.3.exe"}]},
		{"tag_name":"4.0.0-beta","prerelease":true,"assets":[{"name":"app.exe","browser_download_url":"https://x/4.0.0.exe"}]},
		{"tag_name":"4.0.0","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/4.0.0.exe"}]}
	]`
	root, arr := mustParse(t, body), mustArr(t, body)

	pr, err := pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Take: "max", DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "4.0.0" || pr.URL != "https://x/4.0.0.exe" {
		t.Fatalf("应跳过预发布并取 4.0.0: %+v %v", pr, err)
	}

	pr, err = pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Take: "max", AllowPrerelease: true, DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "4.0.0" {
		t.Fatalf("允许预发布时最大值仍是 4.0.0: %+v %v", pr, err)
	}
}
