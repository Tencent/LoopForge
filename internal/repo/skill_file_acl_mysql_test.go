package repo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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

// A committed revocation must win when it acquired the MySQL project row
// lock before a signed-user mutation. All four mutators share the same lock.
func TestMySQLSkillMutationsRevocationWinsProjectLock(t *testing.T) {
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
	for _, action := range []string{"delete-file", "multipart", "delete-skill", "metadata", "create-empty", "create-file"} {
		t.Run(action, func(t *testing.T) {
			key := fmt.Sprintf("skill-race-%s-%d", action, time.Now().UnixNano())
			const ownerID, writerID int64 = 914501, 914502
			projectID, skillID := key+"-project", key+"-skill"
			if err := s.PutProject(domain.Project{
				ID: projectID, Name: "MySQL lock before writer", OwnerID: ownerID,
				Members: []domain.ProjectMember{{UserID: writerID, Role: domain.ProjectRoleMember}},
			}); err != nil {
				t.Fatal(err)
			}
			original := []byte("original")
			if err := s.PutSkillSnapshot(domain.SkillDefinition{
				ID: skillID, ProjectID: projectID, Name: "MySQL race",
			}, []SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = s.DeleteSkill(skillID)
				_ = s.DeleteSkill(skillID + "-new")
				_ = s.DB.Where("project_id = ?", projectID).Delete(&projectMemberRow{}).Error
				_ = s.DB.Where("id = ?", projectID).Delete(&projectRow{}).Error
			})
			expected, ok := s.Skill(skillID)
			if !ok {
				t.Fatal("missing Skill")
			}
			attempt := func(userID int64) error {
				switch action {
				case "delete-file":
					return s.DeleteSkillFileWhenCurrentForUser(expected, "SKILL.md", userID)
				case "multipart":
					return s.PutSkillFilesWhenCurrentForUser(expected, []SkillFileInput{{Path: "SKILL.md", Content: []byte("replacement")}}, userID)
				case "delete-skill":
					return s.DeleteSkillWhenCurrentForUser(expected, userID)
				case "metadata":
					next := expected
					next.Name = "Changed"
					return s.UpdateSkillMetadataForUser(expected, next, userID)
				case "create-empty":
					return s.CreateSkillForUser(domain.SkillDefinition{
						ID: skillID + "-new", ProjectID: projectID, Name: "New",
					}, userID)
				case "create-file":
					return s.CreateSkillForUser(domain.SkillDefinition{
						ID: skillID + "-new", ProjectID: projectID, Name: "New", Content: "# new",
					}, userID)
				}
				return fmt.Errorf("unknown action %s", action)
			}

			locked, release := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			revokeDone := make(chan error, 1)
			go func() {
				revokeDone <- s.DB.Transaction(func(tx *gorm.DB) error {
					if err := s.ProjectsRepo.lockProjectInTx(tx, projectID); err != nil {
						return err
					}
					if err := tx.Where("project_id = ?", projectID).Delete(&projectMemberRow{}).Error; err != nil {
						return err
					}
					close(locked)
					<-release
					return nil
				})
			}()
			select {
			case <-locked:
			case err := <-revokeDone:
				t.Fatalf("revoke transaction returned before lock: %v", err)
			case <-time.After(10 * time.Second):
				t.Fatal("revoke could not acquire project lock")
			}
			writeDone := make(chan error, 1)
			go func() { writeDone <- attempt(writerID) }()
			select {
			case err := <-writeDone:
				t.Fatalf("writer mutation bypassed held project lock: %v", err)
			case <-time.After(120 * time.Millisecond):
			}
			unblock()
			select {
			case err := <-revokeDone:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("revoke did not commit after releasing project lock")
			}
			select {
			case err := <-writeDone:
				if !errors.Is(err, ErrSkillFileAccessDenied) {
					t.Fatalf("revoked writer mutation = %v, want access denied", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("writer remained blocked after revocation commit")
			}
			skill, ok := s.Skill(skillID)
			if !ok || skill.Name != "MySQL race" {
				t.Fatal("revoked mutation changed Skill")
			}
			if content, ok := s.SkillFileContent(skillID, "SKILL.md"); !ok || !bytes.Equal(content, original) {
				t.Fatalf("revoked mutation changed bytes: present=%v bytes=%q", ok, content)
			}
			if _, ok := s.Skill(skillID + "-new"); ok {
				t.Fatal("revoked mutation created a new Skill")
			}
		})
	}
}
