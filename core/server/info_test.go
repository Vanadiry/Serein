package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleInfo(t *testing.T) {
	s := newTestServer(t.TempDir())
	rec := httptest.NewRecorder()
	s.handleInfo(rec, httptest.NewRequest("GET", "/api/info", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"name", "version", "license", "repository", "copyright"} {
		if out[k] == "" {
			t.Errorf("缺少字段 %s: %v", k, out)
		}
	}
	if out["copyright"] != "Copyright © 2026-2027 Vanadiry" {
		t.Errorf("copyright = %q", out["copyright"])
	}
}
