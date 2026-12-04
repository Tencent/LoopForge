package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A signed-in user may discover only MCP definitions in readable projects,
// along with platform/global definitions and their own personal definitions.
// An unrelated project's private MCP URL/name must not appear in the GET list.
func TestMCPServerListRespectsProjectReadVisibility(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)

	for _, login := range []string{"mcp-list-alice", "mcp-list-bob", "mcp-list-admin"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	alice, _ := f.s.UserByLoginName("mcp-list-alice")
	bob, _ := f.s.UserByLoginName("mcp-list-bob")
	admin, _ := f.s.UserByLoginName("mcp-list-admin")
	if _, err := f.s.GrantPlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}

	projects := []domain.Project{
		{ID: "mcp-alice-private", Name: "Alice", OwnerID: alice.ID},
		{ID: "mcp-bob-private", Name: "Bob", OwnerID: bob.ID},
		{ID: "mcp-alice-viewer", Name: "Viewer", OwnerID: bob.ID, Members: []domain.ProjectMember{{UserID: alice.ID, Role: domain.ProjectRoleViewer}}},
		{ID: "mcp-open", Name: "Open"},
	}
	for _, p := range projects {
		if err := f.s.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	definitions := []domain.MCPServerDefinition{
		{ID: "mcp-private-alice", Name: "Alice private", Scope: "project", ProjectID: "mcp-alice-private", Transport: "http", URL: "https://alice.example.test/mcp"},
		{ID: "mcp-private-bob", Name: "Bob private", Scope: "project", ProjectID: "mcp-bob-private", Transport: "http", URL: "https://bob.example.test/mcp"},
		{ID: "mcp-viewer", Name: "Viewer project", Scope: "project", ProjectID: "mcp-alice-viewer", Transport: "http", URL: "https://viewer.example.test/mcp"},
		{ID: "mcp-open-project", Name: "Open project", Scope: "project", ProjectID: "mcp-open", Transport: "http", URL: "https://open.example.test/mcp"},
		{ID: "mcp-global", Name: "Global", Transport: "http", URL: "https://global.example.test/mcp"},
		{ID: "mcp-personal-alice", Name: "Alice personal", Scope: "personal", OwnerUserID: alice.ID, Transport: "http", URL: "https://personal-alice.example.test/mcp"},
		{ID: "mcp-personal-bob", Name: "Bob personal", Scope: "personal", OwnerUserID: bob.ID, Transport: "http", URL: "https://personal-bob.example.test/mcp"},
	}
	for _, def := range definitions {
		if err := f.s.PutMCPServer(def); err != nil {
			t.Fatal(err)
		}
	}
	list := func(user domain.User) map[string]bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/mcp-servers", nil)
		req = authedRequest(t, req, user)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET user %d: %d %s", user.ID, rec.Code, rec.Body.String())
		}
		var rows []domain.MCPServerDefinition
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		ids := make(map[string]bool, len(rows))
		for _, row := range rows {
			if strings.HasPrefix(row.ID, "mcp-") {
				ids[row.ID] = true
			}
		}
		return ids
	}
	assertIDs := func(user domain.User, want ...string) {
		t.Helper()
		got := list(user)
		expected := make(map[string]bool, len(want))
		for _, id := range want {
			expected[id] = true
		}
		if len(got) != len(expected) {
			t.Fatalf("user %d MCP IDs=%v want=%v", user.ID, got, expected)
		}
		for id := range expected {
			if !got[id] {
				t.Errorf("user %d missing MCP %s, got %v", user.ID, id, got)
			}
		}
	}
	assertIDs(alice, "mcp-private-alice", "mcp-viewer", "mcp-open-project", "mcp-global", "mcp-personal-alice")
	assertIDs(bob, "mcp-private-bob", "mcp-viewer", "mcp-open-project", "mcp-global", "mcp-personal-bob")
	assertIDs(admin, "mcp-private-alice", "mcp-private-bob", "mcp-viewer", "mcp-open-project", "mcp-global")
}
