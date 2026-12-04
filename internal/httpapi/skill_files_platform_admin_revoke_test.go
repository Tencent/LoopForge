package httpapi

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// An administrator granted via users.platform_role must lose that privileged
// path when the DB role is revoked during POST/PUT body streaming.
func TestSkillFileDBPlatformAdminRevokedDuringBodyRead(t *testing.T) {
	for _, tc := range []struct {
		name, method  string
		platformSkill bool
	}{
		{"put-private", http.MethodPut, false},
		{"post-private", http.MethodPost, false},
		{"put-platform", http.MethodPut, true},
		{"post-platform", http.MethodPost, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "")
			f := cvBNewHTTPFixture(t)
			for _, login := range []string{"r173-owner", "r173-admin"} {
				if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
					t.Fatal(err)
				}
			}
			owner, _ := f.s.UserByLoginName("r173-owner")
			admin, _ := f.s.UserByLoginName("r173-admin")
			if _, err := f.s.GrantPlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			if !f.s.IsPlatformAdmin(admin.LoginName) {
				t.Fatal("setup missing DB-granted platform-admin permission")
			}
			const projectID, skillID = "r173-foreign-project", "r173-skill"
			if err := f.s.PutProject(domain.Project{ID: projectID, Name: "foreign", OwnerID: owner.ID}); err != nil {
				t.Fatal(err)
			}
			skill := domain.SkillDefinition{ID: skillID, Name: "revocable admin"}
			if !tc.platformSkill {
				skill.ProjectID = projectID
			}
			original := []byte("# original skill")
			sibling := []byte("preserve sibling")
			if err := f.s.PutSkillSnapshot(skill, []repo.SkillFileInput{
				{Path: "SKILL.md", Content: original, Mode: 0o644},
				{Path: "references/untouched.txt", Content: sibling, Mode: 0o444},
			}, true); err != nil {
				t.Fatal(err)
			}

			var upload []byte
			var mimeType string
			if tc.method == http.MethodPut {
				upload = []byte("# forbidden replacement")
			} else {
				var payload bytes.Buffer
				multipartForm := multipart.NewWriter(&payload)
				part, err := multipartForm.CreateFormFile("files", "SKILL.md")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write([]byte("# forbidden replacement")); err != nil {
					t.Fatal(err)
				}
				if err := multipartForm.Close(); err != nil {
					t.Fatal(err)
				}
				upload = append([]byte(nil), payload.Bytes()...)
				mimeType = multipartForm.FormDataContentType()
			}
			started, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			body := &heldSkillFileBody{Reader: bytes.NewReader(upload), readStarted: started, resume: resume}
			target := "/api/skills/" + skillID + "/files"
			if tc.method == http.MethodPut {
				target += "/SKILL.md"
			}
			req := httptest.NewRequest(tc.method, target, body)
			if tc.method == http.MethodPut {
				req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
			} else {
				req.Header.Set("Content-Type", mimeType)
			}
			req = authedRequest(t, req, admin)
			rec, completed := httptest.NewRecorder(), make(chan struct{})
			go func() { defer close(completed); f.h.ServeHTTP(rec, req) }()
			t.Cleanup(func() {
				unblock()
				select {
				case <-completed:
				case <-time.After(5 * time.Second):
					t.Error("admin upload handler did not finish")
				}
			})
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("admin request never reached guarded body read")
			}
			if err := f.s.RevokePlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			if f.s.IsPlatformAdmin(admin.LoginName) {
				t.Fatal("test administrator role was not revoked")
			}
			unblock()
			select {
			case <-completed:
			case <-time.After(5 * time.Second):
				t.Fatal("revoked admin upload did not finish")
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("revoked DB-admin %s status=%d, want 403: %s", tc.method, rec.Code, rec.Body.String())
			}
			if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, original) {
				t.Fatal("revoked DB-admin overwrote SKILL.md")
			}
			if got, ok := f.s.SkillFileContent(skillID, "references/untouched.txt"); !ok || !bytes.Equal(got, sibling) {
				t.Fatal("revoked DB-admin changed unrelated bytes")
			}
		})
	}
}

// DELETE has no request body. Interleave admin revocation immediately after
// the real global auth/asset middleware, before the file handler executes.
func TestSkillFileDeleteDBPlatformAdminRevokedAfterMiddleware(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"r173-delete-owner", "r173-delete-admin"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("r173-delete-owner")
	admin, _ := f.s.UserByLoginName("r173-delete-admin")
	if _, err := f.s.GrantPlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}
	const projectID, skillID = "r173-delete-private", "r173-delete-skill"
	if err := f.s.PutProject(domain.Project{ID: projectID, Name: "foreign", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	original := []byte("# retain this file")
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{
		ID: skillID, Name: "delete privilege", ProjectID: projectID,
	}, []repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
		t.Fatal(err)
	}
	d := &deps{repo: f.s}
	passed, resume := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	var once sync.Once
	router := gin.New()
	router.Use((&tokenHandlers{deps: d}).userAccessAuth())
	router.Use(d.assetWriteGuard())
	router.Use(func(c *gin.Context) {
		once.Do(func() { close(passed) })
		<-resume
		c.Next()
	})
	router.DELETE("/api/skills/:id/files/*path", (&catalogHandlers{deps: d}).skillFile)
	req := authedRequest(t, httptest.NewRequest(http.MethodDelete,
		"/api/skills/"+skillID+"/files/SKILL.md", nil), admin)
	rec, completed := httptest.NewRecorder(), make(chan struct{})
	go func() { defer close(completed); router.ServeHTTP(rec, req) }()
	t.Cleanup(func() {
		unblock()
		select {
		case <-completed:
		case <-time.After(5 * time.Second):
			t.Error("DELETE did not finish")
		}
	})
	select {
	case <-passed:
	case <-time.After(5 * time.Second):
		t.Fatal("admin DELETE did not pass middleware")
	}
	if err := f.s.RevokePlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}
	unblock()
	select {
	case <-completed:
	case <-time.After(5 * time.Second):
		t.Fatal("DELETE did not finish after revoked admin resumed")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked DB-admin DELETE status=%d, want403: %s", rec.Code, rec.Body.String())
	}
	if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, original) {
		t.Fatal("revoked DB-admin DELETE removed protected bytes")
	}
}

// Losing DB-admin status must not remove independent project membership.
func TestSkillFileRevokedAdminRetainsProjectMemberWrite(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"r173-member-owner", "r173-member-admin"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("r173-member-owner")
	admin, _ := f.s.UserByLoginName("r173-member-admin")
	if _, err := f.s.GrantPlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}
	const projectID, skillID = "r173-member-project", "r173-member-skill"
	if err := f.s.PutProject(domain.Project{
		ID: projectID, Name: "private", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: admin.ID, Role: domain.ProjectRoleMember}},
	}); err != nil {
		t.Fatal(err)
	}
	original := []byte("# before member edit")
	next := []byte("# permitted member edit")
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: skillID, Name: "member fallback", ProjectID: projectID},
		[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
		t.Fatal(err)
	}
	started, resume := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	body := &heldSkillFileBody{Reader: bytes.NewReader(next), readStarted: started, resume: resume}
	req := httptest.NewRequest(http.MethodPut, "/api/skills/"+skillID+"/files/SKILL.md", body)
	req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
	req = authedRequest(t, req, admin)
	rec, done := httptest.NewRecorder(), make(chan struct{})
	go func() { defer close(done); f.h.ServeHTTP(rec, req) }()
	t.Cleanup(func() {
		unblock()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("member fallback PUT stayed blocked")
		}
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("member fallback PUT never reached body read")
	}
	if err := f.s.RevokePlatformAdmin(admin.LoginName); err != nil {
		t.Fatal(err)
	}
	unblock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("member fallback PUT did not finish")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("member after DB-admin revoke status=%d, want200: %s", rec.Code, rec.Body.String())
	}
	if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, next) {
		t.Fatal("legitimate member lost write access")
	}
}

// Static/environment admin grants are not revocable by platform-admin API.
func TestSkillFileEnvAllowlistedAdminStillWrites(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "r173-allowlisted-admin")
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutUser(domain.User{LoginName: "r173-allowlisted-admin"}); err != nil {
		t.Fatal(err)
	}
	admin, _ := f.s.UserByLoginName("r173-allowlisted-admin")
	if err := f.s.RevokePlatformAdmin(admin.LoginName); err == nil {
		t.Fatal("env allowlisted platform-admin must not be revocable through API")
	}
	const skillID = "r173-allowlisted-skill"
	original := []byte("# original")
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: skillID, Name: "platform"},
		[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
		t.Fatal(err)
	}
	next := []byte("# allowlisted write")
	req := authedRequest(t, httptest.NewRequest(http.MethodPut,
		"/api/skills/"+skillID+"/files/SKILL.md", bytes.NewReader(next)), admin)
	req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("allowlisted admin PUT=%d, want200: %s", rec.Code, rec.Body.String())
	}
	if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, next) {
		t.Fatal("allowlisted admin PUT failed to update the binary file")
	}
	delReq := authedRequest(t, httptest.NewRequest(http.MethodDelete,
		"/api/skills/"+skillID+"/files/SKILL.md", nil), admin)
	delRec := httptest.NewRecorder()
	f.h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("allowlisted admin DELETE=%d, want200", delRec.Code)
	}
	if _, ok := f.s.SkillFileContent(skillID, "SKILL.md"); ok {
		t.Fatal("allowlisted admin DELETE did not remove file")
	}
}

// A protected Skill route cannot use the repository's trusted no-user API
// path if an authenticated identity is unavailable, even for an open project.
func TestSkillFileAuthenticatedWritesMissingActorNeverUseTrustedPath(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	const skillID = "r173-anonymous-skill"
	if err := f.s.PutProject(domain.Project{ID: "r173-open-project", Name: "open project"}); err != nil {
		t.Fatal(err)
	}
	original := []byte("# untouched")
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{
		ID: skillID, Name: "open Skill", ProjectID: "r173-open-project",
	}, []repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	d := &deps{repo: f.s}
	handler := &catalogHandlers{deps: d}
	router.POST("/api/skills/:id/files", handler.skillFiles)
	router.PUT("/api/skills/:id/files/*path", handler.skillFile)
	router.DELETE("/api/skills/:id/files/*path", handler.skillFile)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			target := "/api/skills/" + skillID + "/files"
			var body []byte
			var mimeType string
			if method == http.MethodPost {
				var payload bytes.Buffer
				form := multipart.NewWriter(&payload)
				part, err := form.CreateFormFile("files", "SKILL.md")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write([]byte("# no identity")); err != nil {
					t.Fatal(err)
				}
				if err := form.Close(); err != nil {
					t.Fatal(err)
				}
				body, mimeType = payload.Bytes(), form.FormDataContentType()
			} else {
				target += "/SKILL.md"
				if method == http.MethodPut {
					body = []byte("# no identity")
				}
			}
			req := httptest.NewRequest(method, target, bytes.NewReader(body))
			if method == http.MethodPut {
				req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
			}
			if mimeType != "" {
				req.Header.Set("Content-Type", mimeType)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("missing actor %s status=%d, want 401: %s", method, rec.Code, rec.Body.String())
			}
			if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, original) {
				t.Fatalf("missing actor %s modified Skill file", method)
			}
		})
	}
}
