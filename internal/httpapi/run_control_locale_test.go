package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A run-control action on a run that no longer exists must answer in the
// request language. Before this, a Chinese UI showed the bare English
// "run not found" toast.
func TestRunControlMissingRunLocalizedByRequest(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	for _, tc := range []struct {
		lang string
		want string
	}{
		{"en", "Run not found"},
		{"zh", "运行不存在"},
	} {
		raw, _ := json.Marshal(map[string]any{"nodeId": "n"})
		req := httptest.NewRequest(http.MethodPost, "/api/runs/missing/approve", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-LoopForge-Language", tc.lang)
		req = authedRequest(t, req, f.user)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400: %s", tc.lang, rec.Code, rec.Body.String())
		}
		if body := rec.Body.String(); !strings.Contains(body, tc.want) {
			t.Fatalf("%s: body = %s, want %q", tc.lang, body, tc.want)
		}
	}
}