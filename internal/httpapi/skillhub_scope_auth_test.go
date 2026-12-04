package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"agentflow/internal/domain"
)

// SkillHub writes bypass the general catalog write middleware. Both install
// and update must check the target project's writer before any remote fetch.
func TestSkillhubInstallUpdateRequireProjectWriterBeforeFetch(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "skillhub-scope-test-secret")
	f := newFakeSkillhub(t)
	f.publish("team", "scope-install", "1.0.0", map[string]string{"SKILL.md": "# install"})
	f.publish("team", "scope-update", "2.0.0", map[string]string{"SKILL.md": "# update"})
	t.Setenv("SKILLHUB_BASE_URL", f.api.URL)
	t.Setenv("SKILLHUB_API_KEY", "server-test-key")
	s := newSkillFileServer(t)
	for _, login := range []string{"hub-scope-owner", "hub-scope-stranger"} {
		if err := s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := s.UserByLoginName("hub-scope-owner")
	stranger, _ := s.UserByLoginName("hub-scope-stranger")
	if err := s.PutProject(domain.Project{ID: "hub-scope-private", Name: "Private", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSkill(domain.SkillDefinition{
		ID: "hub-scope-skill", Name: "Installed", ProjectID: "hub-scope-private",
		Source: &domain.SkillSource{Provider: domain.SkillSourceSkillHub, Namespace: "team", Slug: "scope-update", Version: "1.0.0"},
	}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)
	post := func(user domain.User, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, authedRequest(t, req, user))
		return rec
	}
	if rec := post(stranger, "/api/skillhub/install", map[string]string{
		"projectId": "hub-scope-private", "slug": "scope-install", "namespace": "team",
		"version": "1.0.0", "id": "hub-stranger-install",
	}); rec.Code != http.StatusForbidden {
		t.Errorf("foreign project SkillHub install = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if count := f.hitCount("/api/v1/skills/scope-install"); count != 0 {
		t.Errorf("unauthorized install fetched SkillHub detail %d times", count)
	}
	if rec := post(stranger, "/api/skillhub/update", map[string]string{
		"skillId": "hub-scope-skill", "version": "2.0.0",
	}); rec.Code != http.StatusForbidden {
		t.Errorf("foreign project SkillHub update = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if count := f.hitCount("/api/v1/download"); count != 0 {
		t.Errorf("unauthorized update fetched SkillHub archive %d times", count)
	}
	// Platform-wide SkillHub snapshots have no project owner. Only platform
	// administrators may update them, never arbitrary authenticated users.
	f.publish("team", "scope-global", "2.0.0", map[string]string{"SKILL.md": "# global"})
	if err := s.PutSkill(domain.SkillDefinition{
		ID: "hub-global-skill", Name: "Global", Source: &domain.SkillSource{
			Provider: domain.SkillSourceSkillHub, Namespace: "team", Slug: "scope-global", Version: "1.0.0",
		},
	}); err != nil {
		t.Fatal(err)
	}
	if rec := post(stranger, "/api/skillhub/update", map[string]string{
		"skillId": "hub-global-skill", "version": "2.0.0",
	}); rec.Code != http.StatusForbidden {
		t.Errorf("non-admin global SkillHub update = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if _, err := s.GrantPlatformAdmin(owner.LoginName); err != nil {
		t.Fatal(err)
	}
	if rec := post(owner, "/api/skillhub/update", map[string]string{
		"skillId": "hub-global-skill", "version": "2.0.0",
	}); rec.Code != http.StatusOK {
		t.Errorf("admin global SkillHub update = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec := post(owner, "/api/skillhub/install", map[string]string{
		"projectId": "hub-scope-private", "slug": "scope-install", "namespace": "team",
		"version": "1.0.0", "id": "hub-owner-install",
	}); rec.Code != http.StatusCreated {
		t.Errorf("authorized SkillHub install = %d, want 201: %s", rec.Code, rec.Body.String())
	}
}
