package checker

import "testing"

func TestGitHubPickMax(t *testing.T) {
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

	// pick = max 按版本号取最大
	pr, err = pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Pick: "max", DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "1.2.10" || pr.URL != "https://x/1.2.10.exe" {
		t.Fatalf("pick=max 应取 1.2.10: %+v %v", pr, err)
	}
}

func TestGitHubPickMaxSkipsPrerelease(t *testing.T) {
	body := `[
		{"tag_name":"3.6.3","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/3.6.3.exe"}]},
		{"tag_name":"4.0.0-beta","prerelease":true,"assets":[{"name":"app.exe","browser_download_url":"https://x/4.0.0.exe"}]},
		{"tag_name":"4.0.0","prerelease":false,"assets":[{"name":"app.exe","browser_download_url":"https://x/4.0.0.exe"}]}
	]`
	root, arr := mustParse(t, body), mustArr(t, body)

	pr, err := pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Pick: "max", DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "4.0.0" || pr.URL != "https://x/4.0.0.exe" {
		t.Fatalf("应跳过预发布并取 4.0.0: %+v %v", pr, err)
	}

	pr, err = pickLatestRelease(root, arr, GitHubConfig{Owner: "o", Repo: "r", Pick: "max", AllowPrerelease: true, DPosition: `app\.exe$`}, 3)
	if err != nil || pr.LatestVersion != "4.0.0" {
		t.Fatalf("允许预发布时最大值仍是 4.0.0: %+v %v", pr, err)
	}
}
