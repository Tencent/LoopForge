package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestArtifactFileNameKeepsTheDeliverableExtension(t *testing.T) {
	for _, tc := range []struct {
		artifact domain.Artifact
		want     string
	}{
		{domain.Artifact{Name: "model", Path: "out/model.bin", MediaType: "application/octet-stream"}, "model.bin"},
		{domain.Artifact{Name: "plan", Path: "plan.md", MediaType: "text/markdown"}, "plan.md"},
		{domain.Artifact{Name: "result", Path: "result.md", MediaType: "text/markdown"}, "result.md"},
		{domain.Artifact{Name: "gate", Path: "gate.json", MediaType: "application/json"}, "gate.json"},
		{domain.Artifact{Name: "proto", Path: "out/prototype.html", MediaType: "text/html"}, "prototype.html"},
		{domain.Artifact{Name: "proto", MediaType: "text/html"}, "proto.html"},
		{domain.Artifact{Name: "notes", Path: "notes", MediaType: "text/plain"}, "notes.txt"},
		{domain.Artifact{Name: "legacy", MediaType: "text/markdown"}, "legacy.md"},
	} {
		if got := runArtifactFilename(tc.artifact); got != tc.want {
			t.Fatalf("runArtifactFilename(%q, %q) = %q, want %q", tc.artifact.Name, tc.artifact.Path, got, tc.want)
		}
	}
}

func TestRunHTMLArtifactServedInOpaqueSandboxAndDownloadable(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)

	run := domain.Run{
		ID:         "run-html-proto-1",
		WorkflowID: "wf-proto",
		Status:     "succeeded",
		ExecutionContext: domain.TelemetryContext{
			ProjectID: "platform",
		},
		Artifacts: []domain.Artifact{
			{
				ID:        "art-proto-1",
				RunID:     "run-html-proto-1",
				NodeID:    "design",
				Attempt:   1,
				Name:      "交互原型",
				Path:      "prototype.html",
				MediaType: "text/html",
				Size:      int64(len("<!doctype html><html><body><button>Pay</button></body></html>")),
				SHA256:    "abc123",
				Content:   "<!doctype html><html><body><button>Pay</button></body></html>",
			},
		},
	}
	if err := f.s.PutRun(run); err != nil {
		t.Fatalf("PutRun: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/runs/run-html-proto-1/artifacts/art-proto-1", nil)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, authedRequest(t, req, f.user))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for html artifact preview, got %d: %s", rec.Code, rec.Body.String())
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(csp, "sandbox allow-scripts allow-forms") ||
		strings.Contains(csp, "allow-same-origin") ||
		!strings.Contains(csp, "connect-src 'none'") ||
		rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("unexpected html artifact headers: ct=%q csp=%q xfo=%q", rec.Header().Get("Content-Type"), csp, rec.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(rec.Body.String(), "<button>Pay</button>") {
		t.Fatalf("unexpected html artifact body: %q", rec.Body.String())
	}

	dlReq := httptest.NewRequest(http.MethodGet, "/api/runs/run-html-proto-1/artifacts/art-proto-1?download=1", nil)
	dlRec := httptest.NewRecorder()
	f.h.ServeHTTP(dlRec, authedRequest(t, dlReq, f.user))
	if dlRec.Code != http.StatusOK ||
		!strings.HasPrefix(dlRec.Header().Get("Content-Type"), "application/octet-stream") ||
		!strings.Contains(dlRec.Header().Get("Content-Disposition"), "attachment") ||
		dlRec.Header().Get("Content-Security-Policy") != "default-src 'none'" {
		t.Fatalf("unexpected html download headers: code=%d ct=%q cd=%q csp=%q", dlRec.Code, dlRec.Header().Get("Content-Type"), dlRec.Header().Get("Content-Disposition"), dlRec.Header().Get("Content-Security-Policy"))
	}
}
