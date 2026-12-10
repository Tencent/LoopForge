package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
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

// Every rejection on a run-control action is platform copy, so an English
// request must get the specific English sentence, not the generic 400 copy.
// The run itself stays Chinese (the common case); only the request is English.
func TestRunControlRejectionsLocalizedByRequest(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutRun(domain.Run{ID: "live", Status: "running", ExecutionContext: domain.TelemetryContext{Language: "zh"},
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf", Version: 1, Nodes: []domain.WorkflowNode{{ID: "implement", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1}}},
		Nodes:            map[string]*domain.NodeRun{"implement": {NodeID: "implement", Status: "waiting_approval"}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path, body, want string }{
		{"pass on an active run", "/api/runs/live/pass", `{"nodeId":"implement"}`, "The run is still active; wait for the current step to finish or pause the run before passing manually."},
		{"reject without an upstream target", "/api/runs/live/reject", `{"nodeId":"implement"}`, "This step has no upstream step to send work back to."},
		{"retry of a missing step", "/api/runs/live/retry", `{"nodeId":"missing"}`, ""},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-LoopForge-Language", "en")
		req = authedRequest(t, req, f.user)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code < 400 {
			t.Fatalf("%s: status = %d, want a rejection: %s", tc.name, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if tc.want == "" {
			// The generic fallback is what a missing dictionary entry produces;
			// it must not be used for a run-control rejection any more.
			if strings.Contains(body, "The request could not be accepted") {
				t.Fatalf("%s: fell back to the generic 400 copy: %s", tc.name, body)
			}
			if !strings.Contains(body, "not found") && !strings.Contains(body, "Not found") {
				t.Fatalf("%s: body = %s, want a specific message", tc.name, body)
			}
			continue
		}
		if !strings.Contains(body, tc.want) {
			t.Fatalf("%s: body = %s, want %q", tc.name, body, tc.want)
		}
	}
}

// A rejection formatted from a template keeps its values when the request
// language differs from the run language; the exact lookup alone could not
// match the formatted sentence and used to fall back to the generic copy.
func TestRunControlFormattedRejectionKeepsValues(t *testing.T) {
	msg := "run gate 的工作区绑定在 worker-1:/work/a，请在绑定实例上继续"
	got, ok := locale.EnglishMessageTemplate(msg)
	if !ok {
		t.Fatalf("template lookup missed %q", msg)
	}
	if want := "Run gate has its workspace bound to worker-1:/work/a. Resume it on that instance."; got != want {
		t.Fatalf("translated = %q, want %q", got, want)
	}
}

// refresh-sop on an active run is platform copy too: an English page must get
// the specific sentence, not the generic 400 fallback.
func TestRunControlRefreshSOPLocalizedByRequest(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutRun(domain.Run{ID: "active", Status: "running", ExecutionContext: domain.TelemetryContext{Language: "zh"},
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf", Version: 1, Nodes: []domain.WorkflowNode{{ID: "implement", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1}}},
		Nodes:            map[string]*domain.NodeRun{"implement": {NodeID: "implement", Status: "running"}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ lang, want string }{
		{"en", "Only a stopped run can update its LOOP."},
		{"zh", "只有已停止的运行可以更新其 LOOP"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/runs/active/refresh-sop", nil)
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
