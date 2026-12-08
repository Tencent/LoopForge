package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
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

// Resume on a run that is not paused answers in the request language. The
// engine copies the run's language into the message, and most runs are Chinese,
// so the request-language writer used to fall back to its generic 400 copy on
// an English page.
func TestRunControlResumeLocalizedByRequest(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutRun(domain.Run{ID: "gate", Status: "running", ExecutionContext: domain.TelemetryContext{Language: "zh"},
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf", Version: 1, Nodes: []domain.WorkflowNode{{ID: "implement", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1}}},
		Nodes:            map[string]*domain.NodeRun{"implement": {NodeID: "implement", Status: "running"}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ lang, want string }{
		{"en", "The run is not paused."},
		{"zh", "运行当前未暂停"},
	} {
		raw, _ := json.Marshal(map[string]any{})
		req := httptest.NewRequest(http.MethodPost, "/api/runs/gate/resume", bytes.NewReader(raw))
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
