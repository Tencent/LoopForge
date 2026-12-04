package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// Even if a router accidentally omits the authentication middleware, a
// signed-only Skill JSON mutation must not reach a trusted repository path.
func TestSkillCatalogAuthenticatedWritesMissingActorFailClosed(t *testing.T) {
	for _, action := range []string{"create", "metadata", "delete"} {
		t.Run(action, func(t *testing.T) {
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			f := cvBNewHTTPFixture(t)
			const projectID, skillID = "r173-actorless-project", "r173-actorless-skill"
			if err := f.s.PutProject(domain.Project{ID: projectID, Name: "private", OwnerID: f.user.ID}); err != nil {
				t.Fatal(err)
			}
			original := []byte("# original")
			if action != "create" {
				if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: skillID, Name: "original", ProjectID: projectID},
					[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
					t.Fatal(err)
				}
			}
			method, target := http.MethodPut, "/api/skills"
			var body []byte
			switch action {
			case "create":
				body, _ = json.Marshal(domain.SkillDefinition{ID: skillID, Name: "new", ProjectID: projectID, Content: "# new"})
			case "metadata":
				body, _ = json.Marshal(domain.SkillDefinition{ID: skillID, Name: "changed", ProjectID: projectID})
			case "delete":
				method, target = http.MethodDelete, "/api/skills?id="+skillID
			}
			req := httptest.NewRequest(method, target, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			router := gin.New()
			h := &catalogHandlers{deps: &deps{repo: f.s}}
			router.PUT("/api/skills", h.skills)
			router.DELETE("/api/skills", h.skills)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req) // intentionally skip login middleware
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("missing actor %s status=%d want401: %s", action, rec.Code, rec.Body.String())
			}
			skill, exists := f.s.Skill(skillID)
			if action == "create" {
				if exists {
					t.Fatal("anonymous request created Skill")
				}
			} else {
				if !exists || skill.Name != "original" {
					t.Fatalf("anonymous request modified/deleted Skill: exists=%v %+v", exists, skill)
				}
				data, ok := f.s.SkillFileContent(skillID, "SKILL.md")
				if !ok || !bytes.Equal(data, original) {
					t.Fatal("anonymous request modified Skill content")
				}
			}
		})
	}
}

// The new transaction guard must retain legitimate member and static
// allowlist rights, along with the legacy explicitly unauthenticated mode.
func TestSkillCatalogWriterCompatibilityAfterDBAdminGuard(t *testing.T) {
	t.Run("revoked-admin-is-still-project-member", func(t *testing.T) {
		t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
		t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "")
		f := cvBNewHTTPFixture(t)
		for _, login := range []string{"r173-json-owner", "r173-json-member"} {
			if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
				t.Fatal(err)
			}
		}
		owner, _ := f.s.UserByLoginName("r173-json-owner")
		member, _ := f.s.UserByLoginName("r173-json-member")
		if _, err := f.s.GrantPlatformAdmin(member.LoginName); err != nil {
			t.Fatal(err)
		}
		const projectID, skillID = "r173-json-member-project", "r173-json-member-skill"
		if err := f.s.PutProject(domain.Project{
			ID: projectID, Name: "private", OwnerID: owner.ID,
			Members: []domain.ProjectMember{{UserID: member.ID, Role: domain.ProjectRoleMember}},
		}); err != nil {
			t.Fatal(err)
		}
		original := []byte("# member retains original file")
		if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: skillID, Name: "original", ProjectID: projectID},
			[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
			t.Fatal(err)
		}
		if err := f.s.RevokePlatformAdmin(member.LoginName); err != nil {
			t.Fatal(err)
		}
		changed, _ := json.Marshal(domain.SkillDefinition{ID: skillID, Name: "member may edit", ProjectID: projectID})
		req := authedRequest(t, httptest.NewRequest(http.MethodPut, "/api/skills", bytes.NewReader(changed)), member)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("member metadata PUT status=%d, want200: %s", rec.Code, rec.Body.String())
		}
		skill, _ := f.s.Skill(skillID)
		body, ok := f.s.SkillFileContent(skillID, "SKILL.md")
		if skill.Name != "member may edit" || !ok || !bytes.Equal(body, original) {
			t.Fatalf("member edit corrupted Skill or binary: %+v", skill)
		}
	})

	t.Run("env-allowlisted-platform-admin-create-delete", func(t *testing.T) {
		t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
		t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "r173-json-env-admin")
		f := cvBNewHTTPFixture(t)
		if err := f.s.PutUser(domain.User{LoginName: "r173-json-env-admin"}); err != nil {
			t.Fatal(err)
		}
		admin, _ := f.s.UserByLoginName("r173-json-env-admin")
		const projectID, skillID = "r173-json-env-project", "r173-json-env-skill"
		if err := f.s.PutProject(domain.Project{ID: projectID, Name: "private", OwnerID: f.user.ID}); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(domain.SkillDefinition{ID: skillID, Name: "env admin", ProjectID: projectID, Content: "# permitted"})
		req := authedRequest(t, httptest.NewRequest(http.MethodPut, "/api/skills", bytes.NewReader(data)), admin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("env admin create status=%d, want200: %s", rec.Code, rec.Body.String())
		}
		if body, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || string(body) != "# permitted" {
			t.Fatal("env admin create omitted embedded SKILL.md")
		}
		del := authedRequest(t, httptest.NewRequest(http.MethodDelete, "/api/skills?id="+skillID, nil), admin)
		rec = httptest.NewRecorder()
		f.h.ServeHTTP(rec, del)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("env admin delete status=%d, want204: %s", rec.Code, rec.Body.String())
		}
		if _, exists := f.s.Skill(skillID); exists {
			t.Fatal("env admin delete failed")
		}
	})

	t.Run("auth-disabled-legacy-create-delete", func(t *testing.T) {
		t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
		f := cvBNewHTTPFixture(t)
		const projectID, skillID = "r173-json-noauth-project", "r173-json-noauth-skill"
		if err := f.s.PutProject(domain.Project{ID: projectID, Name: "legacy", OwnerID: f.user.ID}); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(domain.SkillDefinition{ID: skillID, Name: "legacy", ProjectID: projectID, Content: "# noauth permitted"})
		req := httptest.NewRequest(http.MethodPut, "/api/skills", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("legacy noauth create=%d, want200: %s", rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		f.h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/skills?id="+skillID, nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("legacy noauth delete=%d, want204: %s", rec.Code, rec.Body.String())
		}
	})
}

// The middleware is allowed to authorize the principal using the old DB role.
// The handler must not trust that decision when the administrator is revoked
// before its own transaction starts.
func TestSkillCatalogDBAdminRevokedAfterRealAuthMiddleware(t *testing.T) {
	for _, action := range []string{"create", "metadata", "delete"} {
		t.Run(action, func(t *testing.T) {
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "")
			f := cvBNewHTTPFixture(t)
			for _, login := range []string{"r173-mw-owner", "r173-mw-admin"} {
				if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
					t.Fatal(err)
				}
			}
			owner, _ := f.s.UserByLoginName("r173-mw-owner")
			admin, _ := f.s.UserByLoginName("r173-mw-admin")
			if _, err := f.s.GrantPlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			const projectID, skillID = "r173-mw-project", "r173-mw-skill"
			if err := f.s.PutProject(domain.Project{ID: projectID, Name: "private", OwnerID: owner.ID}); err != nil {
				t.Fatal(err)
			}
			original := []byte("# original SKILL.md")
			if action != "create" {
				if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: skillID, Name: "original", ProjectID: projectID},
					[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
					t.Fatal(err)
				}
			}

			method, target := http.MethodPut, "/api/skills"
			var payload []byte
			switch action {
			case "create":
				payload, _ = json.Marshal(domain.SkillDefinition{ID: skillID, Name: "new", ProjectID: projectID, Content: "# new SKILL.md"})
			case "metadata":
				payload, _ = json.Marshal(domain.SkillDefinition{ID: skillID, Name: "changed", ProjectID: projectID})
			case "delete":
				method, target = http.MethodDelete, "/api/skills?id="+skillID
			}
			req := httptest.NewRequest(method, target, bytes.NewReader(payload))
			if method == http.MethodPut {
				req.Header.Set("Content-Type", "application/json")
			}
			req = authedRequest(t, req, admin)
			d := &deps{repo: f.s}
			started, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			t.Cleanup(unblock)
			router := gin.New()
			router.Use((&tokenHandlers{deps: d}).userAccessAuth())
			router.Use(d.assetWriteGuard())
			router.Use(func(c *gin.Context) {
				close(started) // after both production authorization middlewares
				<-resume
				c.Next()
			})
			h := &catalogHandlers{deps: d}
			router.PUT("/api/skills", h.skills)
			router.DELETE("/api/skills", h.skills)
			rec, done := httptest.NewRecorder(), make(chan struct{})
			go func() { defer close(done); router.ServeHTTP(rec, req) }()
			t.Cleanup(func() {
				unblock()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Error("catalog request did not finish")
				}
			})
			select {
			case <-started:
			case <-done:
				t.Fatalf("request blocked at auth middleware before transaction: %d %s", rec.Code, rec.Body.String())
			case <-time.After(5 * time.Second):
				t.Fatal("middleware barrier was not reached")
			}
			if err := f.s.RevokePlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			unblock()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("revoked request remained blocked")
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("revoked %s status=%d, want403: %s", action, rec.Code, rec.Body.String())
			}
			skill, exists := f.s.Skill(skillID)
			if action == "create" {
				if exists {
					t.Fatal("revoke did not prevent Skill creation")
				}
			} else {
				if !exists || skill.Name != "original" {
					t.Fatalf("revoked admin mutated Skill: exists=%v skill=%+v", exists, skill)
				}
				data, ok := f.s.SkillFileContent(skillID, "SKILL.md")
				if !ok || !bytes.Equal(data, original) {
					t.Fatal("revoked admin mutated Skill file")
				}
			}
		})
	}
}
