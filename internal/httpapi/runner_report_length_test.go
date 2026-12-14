package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// An oversized daemon report must be rejected as a validation error. Before
// the length check it reached the runners table and the API answered 500 with
// the raw MySQL "Data too long" text (and, on SQLite, silently stored it).
func TestRunnerRegisterRejectsOversizedReportFields(t *testing.T) {
	h := newRunnerTestServer(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")

	cases := []struct {
		name  string
		field string
		value string
	}{
		{"name", "name", strings.Repeat("n", 256)},
		{"os", "os", strings.Repeat("o", 33)},
		{"arch", "arch", strings.Repeat("a", 33)},
		{"version", "version", strings.Repeat("v", 65)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{
				"name": "ok-runner", "os": "linux", "arch": "amd64", "version": "1.0.0",
				tc.field: tc.value,
			}
			rec := requestWithHeaders(t, h, http.MethodPost, "/api/runners/register", body,
				map[string]string{"X-Bootstrap-Token": "boot-secret"})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("oversized %s: status %d body %s", tc.name, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "Data too long") || strings.Contains(rec.Body.String(), "1406") {
				t.Fatalf("oversized %s leaked the storage error: %s", tc.name, rec.Body.String())
			}
		})
	}
}

func TestRunnerRegisterAcceptsReportAtColumnLimit(t *testing.T) {
	h := newRunnerTestServer(t)
	t.Setenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN", "boot-secret")
	body := map[string]any{
		"name":           strings.Repeat("名", 255),
		"os":             strings.Repeat("o", 32),
		"arch":           strings.Repeat("a", 32),
		"version":        strings.Repeat("v", 64),
		"maxConcurrency": 1,
	}
	rec := requestWithHeaders(t, h, http.MethodPost, "/api/runners/register", body,
		map[string]string{"X-Bootstrap-Token": "boot-secret"})
	if rec.Code != http.StatusOK {
		t.Fatalf("report at the column limit: status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestRunnerHeartbeatRejectsOversizedVersion(t *testing.T) {
	h := newRunnerTestServer(t)
	_, session := registerTestRunner(t, h)
	body := map[string]any{"version": strings.Repeat("v", 65)}
	rec := requestWithHeaders(t, h, http.MethodPost, "/api/runners/heartbeat", body,
		map[string]string{"Authorization": "Bearer " + session})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized heartbeat version: status %d body %s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !strings.Contains(out["error"], "64") {
		t.Fatalf("heartbeat error message: %s", rec.Body.String())
	}
	// The runner's registration and session survive a rejected heartbeat.
	ok := requestWithHeaders(t, h, http.MethodPost, "/api/runners/heartbeat", map[string]any{},
		map[string]string{"Authorization": "Bearer " + session})
	if ok.Code != http.StatusOK {
		t.Fatalf("valid heartbeat after rejection: status %d body %s", ok.Code, ok.Body.String())
	}
}
