package httpapi

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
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

type heldSkillFileBody struct {
	io.Reader
	readStarted chan struct{}
	resume      <-chan struct{}
	once        sync.Once
}

func (b *heldSkillFileBody) Read(dst []byte) (int, error) {
	b.once.Do(func() {
		close(b.readStarted)
		<-b.resume
	})
	return b.Reader.Read(dst)
}

func TestSkillFileConditionalPutRevokedDuringBodyRead(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, name := range []string{"cas-race-owner", "cas-race-writer"} {
		if err := f.s.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("cas-race-owner")
	writer, _ := f.s.UserByLoginName("cas-race-writer")
	const projectID, skillID = "cas-race-project", "cas-race-skill"
	if err := f.s.PutProject(domain.Project{
		ID: projectID, Name: "Concurrent permission change", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: writer.ID, Role: domain.ProjectRoleMember}},
	}); err != nil {
		t.Fatal(err)
	}
	original := []byte("# original skill")
	sibling := []byte("keep sibling bytes")
	if err := f.s.PutSkillSnapshot(
		domain.SkillDefinition{ID: skillID, Name: "CAS revoke", ProjectID: projectID},
		[]repo.SkillFileInput{
			{Path: "SKILL.md", Content: original, Mode: 0o644},
			{Path: "references/keep.txt", Content: sibling, Mode: 0o444},
		}, true,
	); err != nil {
		t.Fatal(err)
	}

	readStarted, resume := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	body := &heldSkillFileBody{
		Reader:      bytes.NewReader([]byte("# forbidden replacement")),
		readStarted: readStarted, resume: resume,
	}
	req := httptest.NewRequest(http.MethodPut, "/api/skills/"+skillID+"/files/SKILL.md", body)
	req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
	req = authedRequest(t, req, writer)
	rec, completed := httptest.NewRecorder(), make(chan struct{})
	go func() {
		defer close(completed)
		f.h.ServeHTTP(rec, req)
	}()
	t.Cleanup(func() {
		unblock()
		select {
		case <-completed:
		case <-time.After(5 * time.Second):
			t.Error("skill PUT handler stayed blocked after test")
		}
	})
	select {
	case <-readStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("PUT did not reach the body read after initial authorization")
	}

	project, ok := f.s.Project(projectID)
	if !ok || !project.HasWritableMember(writer.ID) {
		t.Fatal("writer must have permission before revocation")
	}
	project.Members = []domain.ProjectMember{}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	unblock()
	select {
	case <-completed:
	case <-time.After(5 * time.Second):
		t.Fatal("skill PUT did not finish after revoked member resumed upload")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked member PUT status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	got, ok := f.s.SkillFileContent(skillID, "SKILL.md")
	if !ok || !bytes.Equal(got, original) {
		t.Fatalf("revoked member overwrote SKILL.md: exists=%v, content=%q", ok, got)
	}
	other, ok := f.s.SkillFileContent(skillID, "references/keep.txt")
	if !ok || !bytes.Equal(other, sibling) {
		t.Fatal("revoked PUT changed an unrelated skill file")
	}
}

// A multipart upload that passed middleware still needs live project write
// access after its body is read, before replacing every file in the skill.
func TestSkillFileMultipartPostRevokedDuringBodyRead(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, name := range []string{"post-race-owner", "post-race-writer"} {
		if err := f.s.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("post-race-owner")
	writer, _ := f.s.UserByLoginName("post-race-writer")
	const projectID, skillID = "post-race-project", "post-race-skill"
	if err := f.s.PutProject(domain.Project{
		ID: projectID, Name: "Multipart permission change", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: writer.ID, Role: domain.ProjectRoleMember}},
	}); err != nil {
		t.Fatal(err)
	}
	original := []byte("# original skill")
	sibling := []byte("keep sibling bytes")
	if err := f.s.PutSkillSnapshot(
		domain.SkillDefinition{ID: skillID, Name: "Multipart revoke", ProjectID: projectID},
		[]repo.SkillFileInput{
			{Path: "SKILL.md", Content: original},
			{Path: "references/keep.txt", Content: sibling},
		}, true,
	); err != nil {
		t.Fatal(err)
	}

	var multipartBody bytes.Buffer
	form := multipart.NewWriter(&multipartBody)
	part, err := form.CreateFormFile("files", "SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("# forbidden multipart replacement")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	readStarted, resume := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	body := &heldSkillFileBody{
		Reader: bytes.NewReader(multipartBody.Bytes()), readStarted: readStarted, resume: resume,
	}
	req := httptest.NewRequest(http.MethodPost, "/api/skills/"+skillID+"/files", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req = authedRequest(t, req, writer)
	rec, completed := httptest.NewRecorder(), make(chan struct{})
	go func() {
		defer close(completed)
		f.h.ServeHTTP(rec, req)
	}()
	t.Cleanup(func() {
		unblock()
		select {
		case <-completed:
		case <-time.After(5 * time.Second):
			t.Error("multipart POST stayed blocked after test")
		}
	})
	select {
	case <-readStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("multipart POST did not reach body read after initial authorization")
	}

	project, ok := f.s.Project(projectID)
	if !ok || !project.HasWritableMember(writer.ID) {
		t.Fatal("writer must be authorized before revocation")
	}
	project.Members = []domain.ProjectMember{}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	revoked, ok := f.s.Project(projectID)
	if !ok || revoked.HasWritableMember(writer.ID) {
		t.Fatal("writer membership was not revoked")
	}
	unblock()
	select {
	case <-completed:
	case <-time.After(5 * time.Second):
		t.Fatal("multipart POST did not finish after revocation")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked writer multipart POST status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, original) {
		t.Fatalf("revoked multipart POST replaced original SKILL.md: present=%v, bytes=%q", ok, got)
	}
	if got, ok := f.s.SkillFileContent(skillID, "references/keep.txt"); !ok || !bytes.Equal(got, sibling) {
		t.Fatal("revoked multipart POST erased a sibling skill file")
	}
}

// A request that passed the real global auth + project ACL middleware may not
// delete a private Skill file after its project membership is revoked.
func TestSkillFileDeleteRevokedAfterAssetMiddleware(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"delete-race-owner", "delete-race-writer", "delete-race-outsider"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("delete-race-owner")
	writer, _ := f.s.UserByLoginName("delete-race-writer")
	outsider, _ := f.s.UserByLoginName("delete-race-outsider")
	const projectID, skillID = "delete-race-project", "delete-race-skill"
	if err := f.s.PutProject(domain.Project{
		ID: projectID, Name: "Delete revocation race", OwnerID: owner.ID,
		Members: []domain.ProjectMember{{UserID: writer.ID, Role: domain.ProjectRoleMember}},
	}); err != nil {
		t.Fatal(err)
	}
	original := []byte("# original skill")
	if err := f.s.PutSkillSnapshot(
		domain.SkillDefinition{ID: skillID, Name: "Revocable private Skill", ProjectID: projectID},
		[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true,
	); err != nil {
		t.Fatal(err)
	}

	// Match the production order: authentication -> stored-asset write guard
	// -> file handler. The extra gate only pauses after both checks succeed.
	d := &deps{repo: f.s}
	gatePassed, resume := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	var gateOnce sync.Once
	router := gin.New()
	router.Use((&tokenHandlers{deps: d}).userAccessAuth())
	router.Use(d.assetWriteGuard())
	router.Use(func(c *gin.Context) {
		gateOnce.Do(func() { close(gatePassed) })
		<-resume
		c.Next()
	})
	router.DELETE("/api/skills/:id/files/*path", (&catalogHandlers{deps: d}).skillFile)

	// An outsider with a guessed private file path must never reach DELETE.
	outsideReq := authedRequest(t, httptest.NewRequest(http.MethodDelete, "/api/skills/"+skillID+"/files/SKILL.md", nil), outsider)
	outsideRec := httptest.NewRecorder()
	router.ServeHTTP(outsideRec, outsideReq)
	if outsideRec.Code != http.StatusForbidden && outsideRec.Code != http.StatusNotFound {
		t.Fatalf("outsider DELETE status = %d, want 403/404", outsideRec.Code)
	}
	if content, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(content, original) {
		t.Fatal("outsider DELETE mutated private Skill file")
	}

	req := authedRequest(t, httptest.NewRequest(http.MethodDelete, "/api/skills/"+skillID+"/files/SKILL.md", nil), writer)
	rec, completed := httptest.NewRecorder(), make(chan struct{})
	go func() {
		defer close(completed)
		router.ServeHTTP(rec, req)
	}()
	t.Cleanup(func() {
		unblock()
		select {
		case <-completed:
		case <-time.After(5 * time.Second):
			t.Error("DELETE handler did not finish after release")
		}
	})
	select {
	case <-gatePassed:
	case <-time.After(5 * time.Second):
		t.Fatal("DELETE did not pass middleware while writer was allowed")
	}
	project, ok := f.s.Project(projectID)
	if !ok || !project.HasWritableMember(writer.ID) {
		t.Fatal("writer must be authorized before the revoke")
	}
	project.Members = []domain.ProjectMember{}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	revoked, _ := f.s.Project(projectID)
	if revoked.HasWritableMember(writer.ID) {
		t.Fatal("writer membership was not revoked")
	}
	unblock()
	select {
	case <-completed:
	case <-time.After(5 * time.Second):
		t.Fatal("DELETE did not complete after revocation")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked writer DELETE status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	got, ok := f.s.SkillFileContent(skillID, "SKILL.md")
	if !ok || !bytes.Equal(got, original) {
		t.Fatalf("revoked writer deleted private file: exists=%v, content=%q", ok, got)
	}

	// Revocation must not interfere with an owner deleting their own file.
	ownerReq := authedRequest(t, httptest.NewRequest(http.MethodDelete, "/api/skills/"+skillID+"/files/SKILL.md", nil), owner)
	ownerRec := httptest.NewRecorder()
	router.ServeHTTP(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner DELETE status = %d, want 200: %s", ownerRec.Code, ownerRec.Body.String())
	}
	if _, ok := f.s.SkillFileContent(skillID, "SKILL.md"); ok {
		t.Fatal("owner DELETE did not remove file")
	}
}

// DELETE of the whole Skill and PUT of its metadata must revalidate a writer
// that lost membership after the real asset-write middleware completed.
func TestSkillAssetRevokedAfterAssetMiddleware(t *testing.T) {
	for _, action := range []string{"delete", "metadata"} {
		t.Run(action, func(t *testing.T) {
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			f := cvBNewHTTPFixture(t)
			for _, login := range []string{"asset-race-owner", "asset-race-writer"} {
				if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
					t.Fatal(err)
				}
			}
			owner, _ := f.s.UserByLoginName("asset-race-owner")
			writer, _ := f.s.UserByLoginName("asset-race-writer")
			const projectID, skillID = "asset-race-project", "asset-race-skill"
			if err := f.s.PutProject(domain.Project{
				ID: projectID, Name: "Asset mutation race", OwnerID: owner.ID,
				Members: []domain.ProjectMember{{UserID: writer.ID, Role: domain.ProjectRoleMember}},
			}); err != nil {
				t.Fatal(err)
			}
			original := []byte("# original skill")
			if err := f.s.PutSkillSnapshot(
				domain.SkillDefinition{ID: skillID, Name: "Original", ProjectID: projectID},
				[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true,
			); err != nil {
				t.Fatal(err)
			}

			d := &deps{repo: f.s}
			gatePassed, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			router := gin.New()
			router.Use((&tokenHandlers{deps: d}).userAccessAuth())
			router.Use(d.assetWriteGuard())
			router.Use(func(c *gin.Context) {
				close(gatePassed)
				<-resume
				c.Next()
			})
			handlers := &catalogHandlers{deps: d}
			var req *http.Request
			switch action {
			case "delete":
				router.DELETE("/api/skills", handlers.skills)
				req = httptest.NewRequest(http.MethodDelete, "/api/skills?id="+skillID, nil)
			case "metadata":
				router.PUT("/api/skills", handlers.skills)
				body := []byte(`{"id":"asset-race-skill","projectId":"asset-race-project","name":"Forbidden edit"}`)
				req = httptest.NewRequest(http.MethodPut, "/api/skills", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
			}
			req = authedRequest(t, req, writer)
			rec, completed := httptest.NewRecorder(), make(chan struct{})
			go func() {
				defer close(completed)
				router.ServeHTTP(rec, req)
			}()
			t.Cleanup(func() {
				unblock()
				select {
				case <-completed:
				case <-time.After(5 * time.Second):
					t.Error("Skill asset mutation did not complete after test")
				}
			})
			select {
			case <-gatePassed:
			case <-time.After(5 * time.Second):
				t.Fatal("Skill asset mutation did not pass middleware while authorized")
			}
			p, ok := f.s.Project(projectID)
			if !ok || !p.HasWritableMember(writer.ID) {
				t.Fatal("writer must be authorized before revocation")
			}
			p.Members = []domain.ProjectMember{}
			if err := f.s.PutProject(p); err != nil {
				t.Fatal(err)
			}
			revoked, _ := f.s.Project(projectID)
			if revoked.HasWritableMember(writer.ID) {
				t.Fatal("writer membership was not revoked")
			}
			unblock()
			select {
			case <-completed:
			case <-time.After(5 * time.Second):
				t.Fatal("Skill asset mutation did not finish after revocation")
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("revoked writer %s status = %d, want 403: %s", action, rec.Code, rec.Body.String())
			}
			skill, ok := f.s.Skill(skillID)
			if !ok || skill.Name != "Original" {
				t.Fatalf("revoked writer mutated Skill: present=%v name=%q", ok, skill.Name)
			}
			if got, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(got, original) {
				t.Fatalf("revoked writer changed Skill bytes: present=%v bytes=%q", ok, got)
			}
		})
	}
}

// A newly created Skill also needs project ACL revalidation under the project
// lock: there is no existing Skill row to serve as a stale-write guard.
func TestSkillCreateRevokedAfterAssetMiddleware(t *testing.T) {
	for _, withBody := range []bool{false, true} {
		name := "no-content"
		if withBody {
			name = "with-content"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			f := cvBNewHTTPFixture(t)
			for _, login := range []string{"create-race-owner", "create-race-writer"} {
				if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
					t.Fatal(err)
				}
			}
			owner, _ := f.s.UserByLoginName("create-race-owner")
			writer, _ := f.s.UserByLoginName("create-race-writer")
			const projectID, skillID = "create-race-project", "create-race-skill"
			if err := f.s.PutProject(domain.Project{
				ID: projectID, Name: "Create revocation race", OwnerID: owner.ID,
				Members: []domain.ProjectMember{{UserID: writer.ID, Role: domain.ProjectRoleMember}},
			}); err != nil {
				t.Fatal(err)
			}
			body := []byte(`{"id":"create-race-skill","projectId":"create-race-project","name":"New Skill"}`)
			if withBody {
				body = []byte(`{"id":"create-race-skill","projectId":"create-race-project","name":"New Skill","content":"# created"}`)
			}
			d := &deps{repo: f.s}
			gatePassed, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			var gateOnce sync.Once
			router := gin.New()
			router.Use((&tokenHandlers{deps: d}).userAccessAuth())
			router.Use(d.assetWriteGuard())
			router.Use(func(c *gin.Context) {
				gateOnce.Do(func() { close(gatePassed) })
				<-resume
				c.Next()
			})
			router.PUT("/api/skills", (&catalogHandlers{deps: d}).skills)
			request := func(user domain.User) *http.Request {
				req := httptest.NewRequest(http.MethodPut, "/api/skills", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				return authedRequest(t, req, user)
			}

			rec, completed := httptest.NewRecorder(), make(chan struct{})
			go func() {
				defer close(completed)
				router.ServeHTTP(rec, request(writer))
			}()
			t.Cleanup(func() {
				unblock()
				select {
				case <-completed:
				case <-time.After(5 * time.Second):
					t.Error("Skill create handler did not complete after test")
				}
			})
			select {
			case <-gatePassed:
			case <-time.After(5 * time.Second):
				t.Fatal("Skill create did not pass middleware while authorized")
			}
			p, ok := f.s.Project(projectID)
			if !ok || !p.HasWritableMember(writer.ID) {
				t.Fatal("writer must be authorized before revocation")
			}
			p.Members = []domain.ProjectMember{}
			if err := f.s.PutProject(p); err != nil {
				t.Fatal(err)
			}
			after, _ := f.s.Project(projectID)
			if after.HasWritableMember(writer.ID) {
				t.Fatal("writer membership was not revoked")
			}
			unblock()
			select {
			case <-completed:
			case <-time.After(5 * time.Second):
				t.Fatal("Skill create did not complete after revocation")
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("revoked writer created Skill: status=%d body=%s", rec.Code, rec.Body.String())
			}
			if _, exists := f.s.Skill(skillID); exists {
				t.Fatal("revoked writer created Skill after ACL revoke")
			}

			ownerRec := httptest.NewRecorder()
			router.ServeHTTP(ownerRec, request(owner))
			if ownerRec.Code != http.StatusOK {
				t.Fatalf("owner Skill create status=%d body=%s", ownerRec.Code, ownerRec.Body.String())
			}
			created, ok := f.s.Skill(skillID)
			if !ok || created.Name != "New Skill" {
				t.Fatal("owner could not create Skill")
			}
			if withBody {
				if stored, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || string(stored) != "# created" {
					t.Fatal("owner Skill creation lost SKILL.md content")
				}
			}
			// PUT is an upsert: a repeated request updates the same Skill.
			repeatRec := httptest.NewRecorder()
			router.ServeHTTP(repeatRec, request(owner))
			if repeatRec.Code != http.StatusOK {
				t.Fatalf("repeated owner PUT status=%d want200", repeatRec.Code)
			}
			if withBody {
				if stored, ok := f.s.SkillFileContent(skillID, "SKILL.md"); !ok || string(stored) != "# created" {
					t.Fatal("repeated PUT changed the existing binary Skill body")
				}
			}
		})
	}
}
