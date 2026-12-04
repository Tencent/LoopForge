package httpapi

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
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
