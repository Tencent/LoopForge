package repo

import (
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
	"gorm.io/gorm/clause"
)

// The real MySQL row lock is part of Skill file ACL correctness: an admin
// revoke's UPDATE users.platform_role must serialize with the same write tx.
// NOWAIT proves a second connection cannot acquire the locked user row.
func TestMySQLSkillFileDBPlatformAdminLockSerializesRevocation(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("disposable MySQL required")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid disposable MySQL DSN")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || cfg.Net != "tcp" || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		t.Skip("loopback disposable MySQL required")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatalf("open disposable MySQL (%T); DSN omitted", err)
	}
	t.Cleanup(s.Close)
	for _, platformScope := range []bool{false, true} {
		name := "project"
		if platformScope {
			name = "platform"
		}
		t.Run(name, func(t *testing.T) {
			key := fmt.Sprintf("r173-lock-%d", time.Now().UnixNano())
			if err := s.PutUser(domain.User{LoginName: key + "-owner"}); err != nil {
				t.Fatal(err)
			}
			if err := s.PutUser(domain.User{LoginName: key + "-admin"}); err != nil {
				t.Fatal(err)
			}
			owner, _ := s.UserByLoginName(key + "-owner")
			admin, _ := s.UserByLoginName(key + "-admin")
			if _, err := s.GrantPlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			projectID, skillID := key+"-project", key+"-skill"
			if err := s.PutProject(domain.Project{ID: projectID, Name: "foreign owned", OwnerID: owner.ID}); err != nil {
				t.Fatal(err)
			}
			expected := domain.SkillDefinition{ID: skillID, Name: "revocable platform admin"}
			if !platformScope {
				expected.ProjectID = projectID
			}
			content := []byte("# original file")
			if err := s.PutSkillSnapshot(expected, []SkillFileInput{{Path: "SKILL.md", Content: content}}, true); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = s.DeleteSkill(skillID)
				_ = s.DB.Where("project_id = ?", projectID).Delete(&projectMemberRow{}).Error
				_ = s.DB.Where("id = ?", projectID).Delete(&projectRow{}).Error
				_ = s.DB.Where("id IN ?", []int64{owner.ID, admin.ID}).Delete(&userRow{}).Error
			})
			expected, _ = s.Skill(skillID)

			entered, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			t.Cleanup(unblock)
			var once sync.Once
			hook := "r173:skill_admin_row_lock"
			if err := s.DB.Callback().Query().Before("gorm:query").Register(hook, func(tx *gorm.DB) {
				// Only the conditional file transaction selects Skill FOR UPDATE.
				// Ordinary setup, auth, and revoke SELECTs are never paused.
				if tx.Statement.Table == "skills" {
					if _, locked := tx.Statement.Clauses["FOR"]; locked {
						once.Do(func() { close(entered); <-resume })
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.DB.Callback().Query().Remove(hook) })

			deleted := make(chan error, 1)
			go func() {
				deleted <- s.DeleteSkillFileWhenCurrentForUser(expected, "SKILL.md", admin.ID, admin.LoginName)
			}()
			select {
			case <-entered:
			case err := <-deleted:
				t.Fatalf("DELETE ended before locked Skill read: %v", err)
			case <-time.After(10 * time.Second):
				t.Fatal("DELETE never reached locked Skill read")
			}

			// Positive NOWAIT control: a different user's row is not accidentally locked.
			controlErr := s.DB.Transaction(func(tx *gorm.DB) error {
				var ownerRow userRow
				return tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"}).
					Where("id = ?", owner.ID).Take(&ownerRow).Error
			})
			if controlErr != nil {
				t.Fatalf("NOWAIT control failed: %v", controlErr)
			}
			lockedErr := s.DB.Transaction(func(tx *gorm.DB) error {
				var row userRow
				return tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"}).
					Where("id = ?", admin.ID).Take(&row).Error
			})
			if lockedErr == nil {
				t.Error("Skill DELETE had no actor user-row lock; role revoke could commit before file write")
			}

			// Revoke races against an in-flight DELETE; the held actor row defines order.
			revoked := make(chan error, 1)
			go func() { revoked <- s.RevokePlatformAdmin(admin.LoginName) }()
			unblock()
			select {
			case err := <-deleted:
				if err != nil {
					t.Fatalf("authorized DELETE failed: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("DELETE remained blocked")
			}
			select {
			case err := <-revoked:
				if err != nil {
					t.Fatalf("admin revoke failed: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("admin revoke remained blocked")
			}
			if s.IsPlatformAdmin(admin.LoginName) {
				t.Fatal("DB admin revoke did not stick")
			}
			if got, ok := s.SkillFileContent(skillID, "SKILL.md"); ok || len(got) != 0 {
				t.Fatalf("authorized prior DELETE did not delete file: bytes=%q present=%v", got, ok)
			}
			// A second caller with the same former admin must now fail closed.
			stale, _ := s.Skill(skillID)
			if err := s.DeleteSkillFileWhenCurrentForUser(stale, "SKILL.md", admin.ID, admin.LoginName); !errors.Is(err, ErrSkillFileAccessDenied) {
				t.Fatalf("revoked admin should get access denied, got %v", err)
			}
		})
	}
}
