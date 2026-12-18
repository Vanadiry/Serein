package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/vanadiry/serein/core/store"
)

func TestHandleSettings(t *testing.T) {
	home := t.TempDir()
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
	if out.Prefs["theme"] != "auto" {
		t.Fatalf("默认主题 = %q", out.Prefs["theme"])
	}
	if out.Config["监听地址"] == "" {
		t.Fatalf("缺少配置摘要: %+v", out.Config)
	}

	rec = httptest.NewRecorder()
	s.handleSettingsPost(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"theme":"light","bad":"x"}`)))
	if rec.Code != 200 {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["success"] != "theme" || resp["error"] != "bad" {
		t.Fatalf("响应 = %v", resp)
	}
	pref, err := store.LoadPreferences(home)
	if err != nil || pref.Theme != "light" {
		t.Fatalf("偏好未保存: %+v %v", pref, err)
	}
	if _, err := os.Stat(store.PreferencePath(home)); err != nil {
		t.Fatalf("偏好文件未创建: %v", err)
	}
}
