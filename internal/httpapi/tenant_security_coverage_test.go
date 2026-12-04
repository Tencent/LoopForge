package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A private asset remains private even if the caller guesses its exact ID.
// Readers (including viewers) may download it; only project writers may change it.
func TestTenantSecurityPrivateCatalogReadAndWriteMatrix(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"tenant-owner", "tenant-editor", "tenant-viewer", "tenant-outsider", "tenant-admin"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	user := func(login string) domain.User {
		t.Helper()
		u, ok := f.s.UserByLoginName(login)
		if !ok {
			t.Fatalf("missing user %s", login)
		}
		return u
	}
	owner, editor, viewer := user("tenant-owner"), user("tenant-editor"), user("tenant-viewer")
	outsider, admin := user("tenant-outsider"), user("tenant-admin")
	if _, err := f.s.GrantPlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutProject(domain.Project{
		ID: "tenant-secret-project", Name: "Private tenant project", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: editor.ID, Role: domain.ProjectRoleMember}, {UserID: viewer.ID, Role: domain.ProjectRoleViewer}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutProject(domain.Project{ID: "tenant-open-project", Name: "Open project"}); err != nil {
		t.Fatal(err)
	}
	for _, skill := range []domain.SkillDefinition{
		{ID: "tenant-private-skill", Name: "Private skill", ProjectID: "tenant-secret-project"},
		{ID: "tenant-shared-skill", Name: "Published skill", ProjectID: "tenant-secret-project", Shared: true},
	} {
		if err := f.s.PutSkill(skill); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.PutSkillFiles("tenant-private-skill", []repo.SkillFileInput{{Path: "docs/private.txt", Content: []byte("never expose tenant secret"), Mode: 0o644}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSkillFiles("tenant-shared-skill", []repo.SkillFileInput{{Path: "docs/public.txt", Content: []byte("published tenant skill"), Mode: 0o644}}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRule(domain.RuleDefinition{ID: "tenant-private-rule", Name: "Private rule", ProjectID: "tenant-secret-project", Content: "tenant policy"}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "tenant-private-loop", Name: "Private LOOP", ProjectID: "tenant-secret-project", Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Review", Type: "approval"}}}); err != nil {
		t.Fatal(err)
	}

	request := func(u domain.User, method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req = authedRequest(t, req, u)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec
	}
	for _, tc := range []struct {
		name     string
		u        domain.User
		canRead  bool
		canWrite bool
	}{
		{"owner", owner, true, true},
		{"editor", editor, true, true},
		{"viewer", viewer, true, false},
		{"outsider", outsider, false, false},
		{"admin", admin, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRead, wantWrite := http.StatusForbidden, http.StatusForbidden
			if tc.canRead {
				wantRead = http.StatusOK
			}
			if tc.canWrite {
				wantWrite = http.StatusOK
			}
			for _, path := range []string{
				"/api/projects/tenant-secret-project",
				"/api/workflows/tenant-private-loop",
				"/api/skills/tenant-private-skill/files/docs/private.txt",
			} {
				rec := request(tc.u, http.MethodGet, path, nil)
				if rec.Code != wantRead {
					t.Errorf("%s GET %s = %d, want %d: %s", tc.name, path, rec.Code, wantRead, rec.Body.String())
				}
				if path == "/api/skills/tenant-private-skill/files/docs/private.txt" {
					if tc.canRead && rec.Body.String() != "never expose tenant secret" {
						t.Errorf("%s private file content changed: %q", tc.name, rec.Body.String())
					} else if !tc.canRead && strings.Contains(rec.Body.String(), "never expose tenant secret") {
						t.Errorf("%s private file bytes leaked: %q", tc.name, rec.Body.String())
					}
				}
			}
			shared := request(tc.u, http.MethodGet, "/api/skills/tenant-shared-skill/files/docs/public.txt", nil)
			if shared.Code != http.StatusOK || shared.Body.String() != "published tenant skill" {
				t.Errorf("%s published file should remain accessible: %d %q", tc.name, shared.Code, shared.Body.String())
			}
			for _, listed := range []struct{ path, id string }{
				{"/api/projects", "tenant-secret-project"},
				{"/api/rules", "tenant-private-rule"},
				{"/api/workflows", "tenant-private-loop"},
			} {
				rec := request(tc.u, http.MethodGet, listed.path, nil)
				if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), listed.id) != tc.canRead {
					t.Errorf("%s list %s private visibility: %d %s", tc.name, listed.path, rec.Code, rec.Body.String())
				}
			}
			list := request(tc.u, http.MethodGet, "/api/skills", nil)
			if list.Code != http.StatusOK {
				t.Fatalf("list %d: %s", list.Code, list.Body.String())
			}
			if strings.Contains(list.Body.String(), "tenant-private-skill") != tc.canRead {
				t.Errorf("%s private skill visibility: %s", tc.name, list.Body.String())
			}
			if !strings.Contains(list.Body.String(), "tenant-shared-skill") {
				t.Errorf("%s cannot see published shared skill: %s", tc.name, list.Body.String())
			}
			write := request(tc.u, http.MethodPut, "/api/skills", map[string]any{
				"id": "tenant-private-skill", "name": "Private skill", "projectId": "tenant-secret-project",
			})
			if write.Code != wantWrite {
				t.Errorf("%s private Skill PUT = %d, want %d: %s", tc.name, write.Code, wantWrite, write.Body.String())
			}
		})
	}
	// Denied deletes and attempted cross-project takeovers must leave the asset intact.
	for _, u := range []domain.User{viewer, outsider} {
		for _, path := range []string{"/api/skills?id=tenant-private-skill", "/api/rules?id=tenant-private-rule"} {
			rec := request(u, http.MethodDelete, path, nil)
			if rec.Code != http.StatusForbidden {
				t.Errorf("user %d DELETE %s = %d: %s", u.ID, path, rec.Code, rec.Body.String())
			}
		}
		rec := request(u, http.MethodPut, "/api/skills", map[string]any{
			"id": "tenant-private-skill", "name": "Stolen", "projectId": "tenant-open-project",
		})
		if rec.Code != http.StatusForbidden {
			t.Errorf("user %d retarget = %d: %s", u.ID, rec.Code, rec.Body.String())
		}
	}
	skill, ok := f.s.Skill("tenant-private-skill")
	if !ok || skill.ProjectID != "tenant-secret-project" || skill.Name != "Private skill" {
		t.Fatalf("private skill changed after denied attempts: %+v found=%v", skill, ok)
	}
	if _, ok := f.s.Rule("tenant-private-rule"); !ok {
		t.Fatal("foreign DELETE removed private rule")
	}
	for _, tc := range []struct {
		u    domain.User
		want int
	}{
		{outsider, http.StatusForbidden}, {viewer, http.StatusForbidden}, {admin, http.StatusNoContent},
	} {
		rec := request(tc.u, http.MethodDelete, "/api/rules?id=tenant-private-rule", nil)
		if rec.Code != tc.want {
			t.Errorf("user %d DELETE rule = %d, want %d: %s", tc.u.ID, rec.Code, tc.want, rec.Body.String())
		}
	}
}

// The SkillHub snapshot path must authorize a project before contacting the
// external market, including viewers and strangers who know the skill ID.
func TestTenantSecuritySkillHubUpdateAuthorizationBeforeDownload(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "tenant-skillhub-session-secret")
	market := newFakeSkillhub(t)
	market.publish("tenant", "protected", "2.0.0", map[string]string{"SKILL.md": "# approved v2"})
	market.publish("tenant", "protected", "2.1.0", map[string]string{"SKILL.md": "# approved v2.1"})
	market.publish("tenant", "global", "3.0.0", map[string]string{"SKILL.md": "# admin only"})
	t.Setenv("SKILLHUB_BASE_URL", market.api.URL)
	t.Setenv("SKILLHUB_API_KEY", "tenant-security-test-key")
	s := newSkillFileServer(t)
	for _, login := range []string{"hub-tenant-owner", "hub-tenant-member", "hub-tenant-viewer", "hub-tenant-outsider", "hub-tenant-admin"} {
		if err := s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(login string) domain.User {
		t.Helper()
		u, ok := s.UserByLoginName(login)
		if !ok {
			t.Fatalf("missing %s", login)
		}
		return u
	}
	owner, member, viewer := get("hub-tenant-owner"), get("hub-tenant-member"), get("hub-tenant-viewer")
	outsider, admin := get("hub-tenant-outsider"), get("hub-tenant-admin")
	if err := s.PutProject(domain.Project{
		ID: "hub-tenant-private", Name: "SkillHub private", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: member.ID, Role: domain.ProjectRoleMember}, {UserID: viewer.ID, Role: domain.ProjectRoleViewer}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, skill := range []domain.SkillDefinition{
		{ID: "hub-tenant-protected", Name: "Protected", ProjectID: "hub-tenant-private", Source: &domain.SkillSource{Provider: domain.SkillSourceSkillHub, Namespace: "tenant", Slug: "protected", Version: "1.0.0"}},
		{ID: "hub-tenant-global", Name: "Global", Source: &domain.SkillSource{Provider: domain.SkillSourceSkillHub, Namespace: "tenant", Slug: "global", Version: "1.0.0"}},
	} {
		if err := s.PutSkill(skill); err != nil {
			t.Fatal(err)
		}
	}
	h := skillFileHandler(t, s)
	post := func(u domain.User, skillID, version string) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(map[string]string{"skillId": skillID, "version": version})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/skillhub/update", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req = authedRequest(t, req, u)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, u := range []domain.User{viewer, outsider} {
		before := market.hitCount("/api/v1/download")
		rec := post(u, "hub-tenant-protected", "2.0.0")
		if rec.Code != http.StatusForbidden {
			t.Errorf("user %d private update = %d: %s", u.ID, rec.Code, rec.Body.String())
		}
		if after := market.hitCount("/api/v1/download"); after != before {
			t.Errorf("denied private update fetched archive: %d -> %d", before, after)
		}
	}
	for _, tc := range []struct {
		u       domain.User
		version string
	}{
		{member, "2.0.0"}, {owner, "2.1.0"},
	} {
		rec := post(tc.u, "hub-tenant-protected", tc.version)
		if rec.Code != http.StatusOK {
			t.Fatalf("writer %d update = %d: %s", tc.u.ID, rec.Code, rec.Body.String())
		}
		skill, ok := s.Skill("hub-tenant-protected")
		if !ok || skill.Source == nil || skill.Source.Version != tc.version {
			t.Fatalf("writer %d did not update snapshot: %+v found=%v", tc.u.ID, skill, ok)
		}
	}
	for _, u := range []domain.User{owner, member, viewer, outsider} {
		before := market.hitCount("/api/v1/download")
		rec := post(u, "hub-tenant-global", "3.0.0")
		if rec.Code != http.StatusForbidden {
			t.Errorf("non-admin user %d global update = %d: %s", u.ID, rec.Code, rec.Body.String())
		}
		if after := market.hitCount("/api/v1/download"); after != before {
			t.Errorf("non-admin global update fetched archive: %d -> %d", before, after)
		}
	}
	if _, err := s.GrantPlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}
	rec := post(admin, "hub-tenant-global", "3.0.0")
	if rec.Code != http.StatusOK {
		t.Fatalf("platform admin global update = %d: %s", rec.Code, rec.Body.String())
	}
	global, ok := s.Skill("hub-tenant-global")
	if !ok || global.Source == nil || global.Source.Version != "3.0.0" {
		t.Fatalf("admin global snapshot incorrect: %+v found=%v", global, ok)
	}
}
