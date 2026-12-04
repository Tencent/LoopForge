package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// Regression: catalog list and binary download endpoints must not expose
// private project definitions to a different signed-in tenant.
func TestCatalogReadScopeHidesPrivateProjectAssets(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "catalog-scope-test-secret")
	s := newSkillFileServer(t)
	for _, login := range []string{"scope-owner-a", "scope-owner-b", "scope-viewer-b"} {
		if err := s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	alice, _ := s.UserByLoginName("scope-owner-a")
	bob, _ := s.UserByLoginName("scope-owner-b")
	viewer, _ := s.UserByLoginName("scope-viewer-b")
	for _, project := range []domain.Project{
		{ID: "scope-a", Name: "Tenant A", OwnerID: alice.ID},
		{ID: "scope-b", Name: "Tenant B", OwnerID: bob.ID, Members: []domain.ProjectMember{{UserID: viewer.ID, Role: "viewer"}}},
	} {
		if err := s.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []domain.AgentDefinition{
		{ID: "scope-agent-private", Name: "Secret role", Version: 1, ProjectID: "scope-b", Prompt: "PRIVATE_AGENT_PROMPT"},
		{ID: "scope-agent-shared", Name: "Shared role", Version: 1, ProjectID: "scope-b", Shared: true, Prompt: "SHARED_AGENT_PROMPT"},
		{ID: "scope-agent-own", Name: "Own role", Version: 1, ProjectID: "scope-a"},
	} {
		check(s.PutAgent(v))
	}
	privateAgent, _ := s.Agent("scope-agent-private")
	privateAgent.Prompt = "PRIVATE_AGENT_REVISION"
	check(s.PutAgent(privateAgent))
	revisions := s.Revisions("agent", privateAgent.ID)
	if len(revisions) == 0 {
		t.Fatal("expected private agent revision")
	}
	sharedAgent, _ := s.Agent("scope-agent-shared")
	sharedAgent.Prompt = "SHARED_ROLE_CURRENT"
	check(s.PutAgent(sharedAgent))
	sharedRevisions := s.Revisions("agent", sharedAgent.ID)
	if len(sharedRevisions) == 0 {
		t.Fatal("expected historical shared agent revision")
	}
	for _, v := range []domain.RuleDefinition{
		{ID: "scope-rule-private", Name: "Secret rule", ProjectID: "scope-b", Content: "PRIVATE_RULE_CONTENT"},
		{ID: "scope-rule-shared", Name: "Shared rule", ProjectID: "scope-b", Shared: true},
		{ID: "scope-rule-own", Name: "Own rule", ProjectID: "scope-a"},
	} {
		check(s.PutRule(v))
	}
	for _, v := range []domain.SkillDefinition{
		{ID: "scope-skill-private", Name: "Secret skill", ProjectID: "scope-b", Content: "PRIVATE_SKILL_CONTENT"},
		{ID: "scope-skill-shared", Name: "Shared skill", ProjectID: "scope-b", Shared: true},
		{ID: "scope-skill-own", Name: "Own skill", ProjectID: "scope-a"},
	} {
		check(s.PutSkill(v))
	}
	for _, v := range []domain.SandboxProfile{
		{ID: "scope-box-private", Name: "Secret box", ProjectID: "scope-b", Driver: "native", Environment: map[string]string{"SECRET_ENV": "PRIVATE_SANDBOX_ENV"}},
		{ID: "scope-box-shared", Name: "Shared box", ProjectID: "scope-b", Shared: true, Driver: "native"},
		{ID: "scope-box-own", Name: "Own box", ProjectID: "scope-a", Driver: "native"},
	} {
		check(s.PutSandbox(v))
	}
	check(s.PutSkillFiles("scope-skill-private", []repo.SkillFileInput{{Path: "secret.md", Content: []byte("PRIVATE_SKILL_BYTES")}}))
	check(s.PutSkillFiles("scope-skill-shared", []repo.SkillFileInput{{Path: "public.md", Content: []byte("SHARED_SKILL_BYTES")}}))
	// The project was removed, but an old stored skill must not become public.
	check(s.PutSkill(domain.SkillDefinition{ID: "scope-skill-orphan", Name: "Orphan", ProjectID: "scope-deleted"}))
	check(s.PutSkillFiles("scope-skill-orphan", []repo.SkillFileInput{{Path: "orphan.md", Content: []byte("ORPHAN_PRIVATE_BYTES")}}))
	checkMCP := func(def domain.MCPServerDefinition) {
		t.Helper()
		_, err := s.SaveMCPServers(repo.MCPServerChange{Definition: def})
		check(err)
	}
	checkMCP(domain.MCPServerDefinition{ID: "scope-mcp-private", Name: "Private MCP", Scope: "project", ProjectID: "scope-b", Transport: "http", URL: "https://example.test/private"})
	checkMCP(domain.MCPServerDefinition{ID: "scope-mcp-own", Name: "Own MCP", Scope: "project", ProjectID: "scope-a", Transport: "http", URL: "https://example.test/own"})

	h := skillFileHandler(t, s)
	get := func(user domain.User, path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, authedRequest(t, httptest.NewRequest(http.MethodGet, path, nil), user))
		return rec
	}
	for _, tc := range []struct {
		path, secret, shared string
	}{
		{"/api/agents", "scope-agent-private", "scope-agent-shared"},
		{"/api/agents?projectId=scope-b", "scope-agent-private", "scope-agent-shared"},
		{"/api/rules", "scope-rule-private", "scope-rule-shared"},
		{"/api/rules?projectId=scope-b", "scope-rule-private", ""},
		{"/api/skills", "scope-skill-private", "scope-skill-shared"},
		{"/api/skills?projectId=scope-b&includeShared=true", "scope-skill-private", "scope-skill-shared"},
		{"/api/sandboxes", "scope-box-private", "scope-box-shared"},
		{"/api/sandboxes?projectId=scope-b", "scope-box-private", "scope-box-shared"},
		{"/api/mcp-servers", "scope-mcp-private", "scope-mcp-own"},
	} {
		rec := get(alice, tc.path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", tc.path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), tc.secret) {
			t.Errorf("GET %s exposed other project's private %s", tc.path, tc.secret)
		}
		if tc.shared != "" && !strings.Contains(rec.Body.String(), tc.shared) {
			t.Errorf("GET %s hid usable shared/own asset %s", tc.path, tc.shared)
		}
	}
	for _, path := range []string{
		"/api/agents/scope-agent-private",
		"/api/agents/scope-agent-private/revisions",
		"/api/agents/scope-agent-private/revisions/" + revisions[0].ID,
		"/api/skills/scope-skill-private/files/secret.md",
	} {
		if rec := get(alice, path); rec.Code != http.StatusForbidden {
			t.Errorf("GET foreign %s = %d, want 403: %s", path, rec.Code, rec.Body.String())
		}
		if rec := get(bob, path); rec.Code != http.StatusOK {
			t.Errorf("GET owner %s = %d, want 200: %s", path, rec.Code, rec.Body.String())
		}
		if rec := get(viewer, path); rec.Code != http.StatusOK {
			t.Errorf("GET project viewer %s = %d, want 200: %s", path, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{"/api/agents/scope-agent-shared", "/api/skills/scope-skill-shared/files/public.md"} {
		if rec := get(alice, path); rec.Code != http.StatusOK {
			t.Errorf("GET shared %s = %d: %s", path, rec.Code, rec.Body.String())
		}
	}
	// Even a currently shared role may have old private prompt revisions;
	// historical payloads remain accessible only to project members.
	for _, path := range []string{
		"/api/agents/scope-agent-shared/revisions",
		"/api/agents/scope-agent-shared/revisions/" + sharedRevisions[0].ID,
		"/api/skills/scope-skill-orphan/files/orphan.md",
	} {
		if rec := get(alice, path); rec.Code != http.StatusForbidden {
			t.Errorf("GET private revision/orphan %s = %d, want 403: %s", path, rec.Code, rec.Body.String())
		}
	}
}
