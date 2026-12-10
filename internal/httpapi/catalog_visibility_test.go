package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A non-member must not list or read another project's unshared catalog
// assets. The workflow endpoints already applied this rule; roles, rules,
// skills and sandboxes used to expose every project's records to any signed-in
// user.
func TestCatalogReadsHideOtherProjects(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	const projectID = "visibility-team"
	if err := f.s.PutProject(domain.Project{ID: projectID, Key: "VT", Name: "Visibility team", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutAgent(domain.AgentDefinition{ID: "vt-agent", Name: "VT agent", ProjectID: projectID, Prompt: "private role prompt"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRule(domain.RuleDefinition{ID: "vt-rule", Name: "VT rule", ProjectID: projectID, Content: "private rule"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSkill(domain.SkillDefinition{ID: "vt-skill", Name: "VT skill", ProjectID: projectID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSkillFiles("vt-skill", []repo.SkillFileInput{{Path: "notes.txt", Content: []byte("private notes"), Mode: 0o644}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSandbox(domain.SandboxProfile{ID: "vt-sandbox", Name: "VT sandbox", ProjectID: projectID, Driver: "native"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutUser(domain.User{LoginName: "visibility-outsider", ChineseName: "Outsider"}); err != nil {
		t.Fatal(err)
	}
	outsider, ok := f.s.UserByLoginName("visibility-outsider")
	if !ok {
		t.Fatal("outsider user was not stored")
	}

	asOutsider := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req = authedRequest(t, req, outsider)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec
	}
	contains := func(rec *httptest.ResponseRecorder, needle string) bool {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("GET -> %d: %s", rec.Code, rec.Body.String())
		}
		return strings.Contains(rec.Body.String(), needle)
	}

	for _, tc := range []struct{ path, needle string }{
		{"/api/agents", "vt-agent"},
		{"/api/rules", "vt-rule"},
		{"/api/skills", "vt-skill"},
		{"/api/sandboxes", "vt-sandbox"},
	} {
		if contains(asOutsider(http.MethodGet, tc.path), tc.needle) {
			t.Errorf("%s leaked another project's %s", tc.path, tc.needle)
		}
	}
	if rec := asOutsider(http.MethodGet, "/api/agents/vt-agent"); rec.Code != http.StatusForbidden {
		t.Errorf("outsider reading a project role = %d want 403: %s", rec.Code, rec.Body.String())
	}
	if rec := asOutsider(http.MethodGet, "/api/skills/vt-skill/files/notes.txt"); rec.Code != http.StatusForbidden {
		t.Errorf("outsider reading a project skill file = %d want 403: %s", rec.Code, rec.Body.String())
	}

	// The project owner keeps full visibility.
	owner := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req = authedRequest(t, req, f.user)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec
	}
	for _, tc := range []struct{ path, needle string }{
		{"/api/agents", "vt-agent"},
		{"/api/rules", "vt-rule"},
		{"/api/skills", "vt-skill"},
		{"/api/sandboxes", "vt-sandbox"},
	} {
		if !contains(owner(http.MethodGet, tc.path), tc.needle) {
			t.Errorf("owner cannot see %s in %s", tc.needle, tc.path)
		}
	}
	if rec := owner(http.MethodGet, "/api/agents/vt-agent"); rec.Code != http.StatusOK {
		t.Errorf("owner reading the role = %d want 200: %s", rec.Code, rec.Body.String())
	}
	var agent domain.AgentDefinition
	if err := json.Unmarshal(owner(http.MethodGet, "/api/agents/vt-agent").Body.Bytes(), &agent); err != nil || agent.Prompt != "private role prompt" {
		t.Errorf("owner role payload = %+v err=%v", agent, err)
	}
}
