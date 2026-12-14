package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
	"net/http"
	"path/filepath"
	"testing"
)

// A platform administrator creates projects through the API as well as the
// wizard. When the request omits ownerId the creator must still become the
// owner: an ownerless project is the legacy marker for the public welcome
// project, and treating an admin-created project that way exposed its issues,
// runs and workspaces to every signed-in account.
func TestAdminCreatedProjectKeepsCreatorAsOwner(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "project-owner-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	users := map[string]domain.User{}
	for _, login := range []string{"po-admin", "po-alice", "po-bob"} {
		u := domain.User{LoginName: login}
		if login == "po-admin" {
			u.PlatformRole = domain.PlatformRoleAdmin
		}
		if err := s.PutUser(u); err != nil {
			t.Fatal(err)
		}
		users[login], _ = s.UserByLoginName(login)
	}
	admin, alice, bob := users["po-admin"], users["po-alice"], users["po-bob"]
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	created := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "admin-made", "key": "ADM", "name": "管理员创建",
	}, 200)
	if created.OwnerID != admin.ID {
		t.Fatalf("ownerId = %d, want creator %d", created.OwnerID, admin.ID)
	}

	// The new project is private to its owner and platform administrators.
	requestJSONAuthed[map[string]string](t, h, bob, http.MethodGet, "/api/projects/admin-made", nil, 403)
	requestJSONAuthed[map[string]string](t, h, bob, http.MethodPost, "/api/issues", map[string]any{
		"projectId": "admin-made", "title": "intrusion", "description": "x", "status": "todo", "kind": "requirement",
	}, 403)
	requestJSONAuthed[map[string]any](t, h, admin, http.MethodGet, "/api/projects/admin-made", nil, 200)

	// A non-admin creation keeps the existing rule: the creator is the owner.
	own := requestJSONAuthed[domain.Project](t, h, alice, http.MethodPost, "/api/projects", map[string]any{
		"id": "alice-made", "key": "ALI", "name": "Alice 创建",
	}, 200)
	if own.OwnerID != alice.ID {
		t.Fatalf("ownerId = %d, want creator %d", own.OwnerID, alice.ID)
	}

	// An administrator may still hand a new project to somebody else.
	assigned := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "assigned-made", "key": "ASN", "name": "指派给 Bob", "ownerId": bob.ID,
	}, 200)
	if assigned.OwnerID != bob.ID {
		t.Fatalf("ownerId = %d, want explicitly assigned %d", assigned.OwnerID, bob.ID)
	}
	requestJSONAuthed[map[string]any](t, h, bob, http.MethodGet, "/api/projects/assigned-made", nil, 200)
}
