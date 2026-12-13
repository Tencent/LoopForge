package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Two projects sharing a key render identical requirement references
// (<KEY>-<number>), and a blank key renders "-12", so neither can be told
// apart in lists, search or approvals. The web client already picks unique
// keys; the API has to reject duplicates and blank keys from other callers.
func TestProjectKeyRejectsDuplicatesAndBlanks(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "project-key-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	admin := domain.User{LoginName: "pk-admin", PlatformRole: domain.PlatformRoleAdmin}
	if err := s.PutUser(admin); err != nil {
		t.Fatal(err)
	}
	admin, _ = s.UserByLoginName("pk-admin")
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	created := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-dup-a", "key": "dup", "name": "A",
	}, 200)
	if created.Key != "DUP" {
		t.Fatalf("saved key = %q, want DUP", created.Key)
	}

	conflict := requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-dup-b", "key": " DUP ", "name": "B",
	}, 409)
	if !strings.Contains(conflict["error"], "DUP") || !strings.Contains(conflict["error"], "A") {
		t.Fatalf("duplicate key error does not name key and project: %v", conflict)
	}

	blank := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-blank", "key": "   ", "name": "Blank",
	}, 200)
	if blank.Key != "KEY-BLANK" {
		t.Fatalf("blank key saved as %q, want the project id", blank.Key)
	}

	// An unrelated edit keeps its own key even though the stored payload
	// predates this check (legacy duplicates stay editable).
	renamed := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPut, "/api/projects", map[string]any{
		"id": "key-dup-a", "key": "dup", "name": "A renamed",
	}, 200)
	if renamed.Key != "DUP" {
		t.Fatalf("unchanged key = %q after rename, want DUP", renamed.Key)
	}

	// Moving onto another project's key is refused.
	requestJSONAuthed[map[string]string](t, h, admin, http.MethodPut, "/api/projects", map[string]any{
		"id": "key-blank", "key": "DUP", "name": "Blank",
	}, 409)

	// A deleted project keeps its id, and keeps its key too: restoring it
	// must not bring back a key someone else now uses.
	requestJSONAuthed[map[string]any](t, h, admin, http.MethodDelete, "/api/projects/key-dup-a", nil, 200)
	requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-reused", "key": "DUP", "name": "Reused",
	}, 409)
}
