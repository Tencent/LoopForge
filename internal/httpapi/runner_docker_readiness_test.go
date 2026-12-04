package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"agentflow/internal/domain"
)

func TestRunnerDockerReadinessTriStateInProjectDefault(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "docker-ready-project", Name: "Docker readiness", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	issueBindCode := func() string {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/api/runners/bind-codes", map[string]any{}, true)
		var out struct{ Code string }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.Code == "" {
			t.Fatalf("issue binding: status %d", rec.Code)
		}
		return out.Code
	}
	register := func(body map[string]any) (id, session string) {
		t.Helper()
		body["name"] = "docker-runner"
		body["version"] = domain.RunnerVersionConversationCLI
		rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/register", body, map[string]string{"X-Bootstrap-Token": issueBindCode()})
		var out struct{ RunnerID, SessionToken string }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.RunnerID == "" || out.SessionToken == "" {
			t.Fatalf("register: status %d", rec.Code)
		}
		return out.RunnerID, out.SessionToken
	}
	id, session := register(map[string]any{"dockerReady": true})
	if err := f.s.SetRunnerSharedProjects(id, f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetProjectDefaultRunner(f.user.ID, project.ID, id); err != nil {
		t.Fatal(err)
	}
	check := func(want any, present bool) {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodGet, "/api/runners/default?projectId="+project.ID, nil, true)
		var out struct {
			RunnerID string
			Runner   map[string]any
			Online   bool
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.RunnerID != id || !out.Online {
			t.Fatalf("default runner: status %d, runner %q, online %t", rec.Code, out.RunnerID, out.Online)
		}
		got, ok := out.Runner["dockerReady"]
		if got != want || ok != present {
			t.Fatalf("dockerReady = %v (present=%v); want %v (present=%v)", got, ok, want, present)
		}
	}
	heartbeat := func(body map[string]any, token string, expected int) {
		t.Helper()
		rec := requestWithHeaders(t, f.h, http.MethodPost, "/api/runners/heartbeat", body, map[string]string{"Authorization": "Bearer " + token})
		if rec.Code != expected {
			t.Fatalf("heartbeat: status %d, want %d", rec.Code, expected)
		}
	}
	check(true, true)
	heartbeat(map[string]any{"dockerReady": false}, "invalid-session", http.StatusUnauthorized)
	check(true, true)
	heartbeat(map[string]any{"dockerReady": false}, session, http.StatusOK)
	check(false, true)
	heartbeat(map[string]any{}, session, http.StatusOK)
	check(nil, false)
	heartbeat(map[string]any{"dockerReady": true}, session, http.StatusOK)
	check(true, true)
	// A re-registration by an older daemon must not retain stale readiness.
	renewed, _ := register(map[string]any{"runnerId": id})
	if renewed != id {
		t.Fatalf("re-register changed runner id: got %q, want %q", renewed, id)
	}
	check(nil, false)
}
