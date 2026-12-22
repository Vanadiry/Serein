package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/store"
	"github.com/vanadiry/serein/locales"
)

func TestHandleSettings(t *testing.T) {
	home := t.TempDir()
	t.Cleanup(func() { locales.SetCurrent(locales.Default) })
	s := newTestServer(home)

	rec := httptest.NewRecorder()
	s.handleSettingsGet(rec, httptest.NewRequest("GET", "/api/settings", nil))
	if rec.Code != 200 {
		t.Fatalf("code=%d", rec.Code)
	}
	var out struct {
		Prefs  map[string]string `json:"prefs"`
		Config map[string]string `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Prefs["theme"] != "auto" || out.Prefs["highlight_updates"] != "true" {
		t.Fatalf("默认偏好 = %+v", out.Prefs)
	}
	if _, hasThemeColor := out.Prefs["theme_color"]; hasThemeColor {
		t.Fatalf("不应返回主题配色配置: %+v", out.Prefs)
	}
	if out.Prefs["language"] != "auto" {
		t.Fatalf("默认偏好 = %+v", out.Prefs)
	}
	if out.Config["listen_address"] == "" {
		t.Fatalf("缺少配置摘要: %+v", out.Config)
	}

	rec = httptest.NewRecorder()
	s.handleSettingsPost(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"theme":"light","theme_color":"pink","highlight_updates":"false","language":"en-US","bad":"x"}`)))
	if rec.Code != 200 {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["success"] != "highlight_updates, language, theme" || resp["error"] != "bad, theme_color" {
		t.Fatalf("响应 = %v", resp)
	}
	pref, err := store.LoadPreferences(home)
	if err != nil || pref.Theme != "light" || pref.HighlightUpdates != "false" || pref.Language != "en-US" {
		t.Fatalf("偏好未保存: %+v %v", pref, err)
	}
	if s.currentLocale() != "en-US" {
		t.Fatalf("切换语言后生效语言 = %q", s.currentLocale())
	}
	rec = httptest.NewRecorder()
	s.handleSettingsGet(rec, httptest.NewRequest("GET", "/api/settings", nil))
	var got struct {
		Locale    string `json:"locale"`
		Languages []struct {
			Code string `json:"code"`
			Name string `json:"name"`
		} `json:"languages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Locale != "en-US" || len(got.Languages) < 2 || got.Languages[0].Code != "zh-CN" {
		t.Fatalf("语言信息异常: %+v", got)
	}
	if _, err := os.Stat(store.PreferencePath(home)); err != nil {
		t.Fatalf("偏好文件未创建: %v", err)
	}
}

func TestLocaleStaticRoute(t *testing.T) {
	s := newTestServer(t.TempDir())
	s.registerRoutes()
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest("GET", "/locales/zh-CN.json", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"_name"`) {
		t.Fatalf("静态语言文件异常: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
