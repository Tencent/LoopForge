package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// A name made only of spaces rendered as a blank project card, and a name over
// 255 characters leaked the raw MySQL 1406 error. Both are rejected up front;
// surrounding spaces are trimmed instead of stored.
func TestProjectNameIsTrimmedAndBounded(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "project-name-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutUser(domain.User{LoginName: "pn-admin", PlatformRole: domain.PlatformRoleAdmin}); err != nil {
		t.Fatal(err)
	}
	admin, _ := s.UserByLoginName("pn-admin")
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	blank := requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-blank", "name": "   "}, 400)
	if blank["error"] == "" {
		t.Fatalf("blank name was accepted: %v", blank)
	}
	long := requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-long", "name": strings.Repeat("项", 256)}, 400)
	if !strings.Contains(long["error"], "255") || strings.Contains(long["error"], "1406") {
		t.Fatalf("long name error = %q, want a localized length error", long["error"])
	}
	created := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-trim", "name": "  支付网关  "}, 200)
	if created.Name != "支付网关" {
		t.Fatalf("stored name = %q, want it trimmed", created.Name)
	}
	requestJSONAuthed[map[string]string](t, h, admin, http.MethodPut, "/api/projects",
		map[string]any{"id": "pn-trim", "name": " \t "}, 400)
	if latest, ok := s.Project("pn-trim"); !ok || latest.Name != "支付网关" {
		t.Fatalf("rejected update changed the project: %+v", latest)
	}
}
