package repo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// Revoke must serialize after a Skill-file replacement that already locked
// its project, so a concurrent write cannot slip past an outdated ACL.
func TestMySQLSkillFileProjectWriterLockSerializesRevocation(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("disposable MySQL required")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid disposable test DSN")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || cfg.Net != "tcp" || (host != "localhost" && host != "127.0.0.1" && host != "::1") {
		t.Skip("loopback disposable MySQL required")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatalf("open disposable MySQL failed (%T); DSN omitted", err)
	}
	t.Cleanup(s.Close)

	key := fmt.Sprintf("skill-acl-race-%d", time.Now().UnixNano())
	ownerID, writerID := int64(923401), int64(923402)
	projectID, skillID := key+"-project", key+"-skill"
	if err := s.PutProject(domain.Project{
		ID: projectID, Name: "CAS project-row lock", OwnerID: ownerID,
		Members: []domain.ProjectMember{{UserID: writerID, Role: domain.ProjectRoleMember}},
	}); err != nil {
		t.Fatal(err)
	}
	original, replacement := []byte("first"), []byte("second")
	if err := s.PutSkillSnapshot(domain.SkillDefinition{
		ID: skillID, ProjectID: projectID, Name: "CAS row lock",
	}, []SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.DeleteSkill(skillID)
		_ = s.DB.Where("project_id = ?", projectID).Delete(&projectMemberRow{}).Error
		_ = s.DB.Where("id = ?", projectID).Delete(&projectRow{}).Error
	})

	skill, ok := s.Skill(skillID)
	if !ok {
		t.Fatal("missing test skill")
	}
	p, ok := s.Project(projectID)
	if !ok || !p.HasWritableMember(writerID) {
		t.Fatal("writer must be allowed before concurrent revocation")
	}
	p.Members = []domain.ProjectMember{}
	started, gate := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	var once sync.Once
	hook := "test:skill_file_acl_row_lock"
	if err := s.DB.Callback().Update().Before("gorm:update").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table == "skill_files" {
			once.Do(func() {
				close(started)
				<-gate
			})
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.DB.Callback().Update().Remove(hook) }()

	writeDone := make(chan error, 1)
	sum := sha256.Sum256(original)
	go func() {
		_, err := s.ReplaceSkillFileWhenCurrentForUser(skill, "SKILL.md", hex.EncodeToString(sum[:]), replacement, writerID)
		writeDone <- err
	}()
	select {
	case <-started:
	case err := <-writeDone:
		t.Fatalf("skill write returned before locked update: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("skill write did not reach the locked update")
	}

	revokeDone := make(chan error, 1)
	revokeStarted := make(chan struct{})
	go func() {
		close(revokeStarted)
		revokeDone <- s.PutProject(p)
	}()
	<-revokeStarted
	select {
	case err := <-revokeDone:
		t.Fatalf("membership change bypassed project row lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("in-flight authorized write failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("authorized write blocked after release")
	}
	select {
	case err := <-revokeDone:
		if err != nil {
			t.Fatalf("membership revoke failed after release: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("membership revoke remained blocked after write commit")
	}
	got, ok := s.SkillFileContent(skillID, "SKILL.md")
	if !ok || !bytes.Equal(got, replacement) {
		t.Fatalf("serialized authorized write lost: present=%v, bytes=%q", ok, got)
	}
	after, ok := s.Project(projectID)
	if !ok || after.HasWritableMember(writerID) {
		t.Fatal("member revocation was not applied after serialized write")
	}
}
