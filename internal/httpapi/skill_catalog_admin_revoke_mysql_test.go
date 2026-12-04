package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// Hold the authenticated user lookup *after* MySQL has produced its
// pre-revocation result but *before* the HTTP handler enters its write transaction.
// The revoked principal must be rechecked by the eventual write transaction.
func TestMySQLSkillCatalogDBAdminRevokedAfterPermissionQuery(t *testing.T) {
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
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "r173-mysql-catalog-test-secret")
	s, err := repo.Open(dsn)
	if err != nil {
		t.Fatalf("open disposable MySQL (%T), DSN omitted", err)
	}
	t.Cleanup(s.Close)
	for _, action := range []string{"create", "metadata", "delete"} {
		t.Run(action, func(t *testing.T) {
			key := fmt.Sprintf("r173-catalog-%d", time.Now().UnixNano())
			for _, login := range []string{key + "-owner", key + "-admin"} {
				if err := s.PutUser(domain.User{LoginName: login}); err != nil {
					t.Fatal(err)
				}
			}
			owner, _ := s.UserByLoginName(key + "-owner")
			admin, _ := s.UserByLoginName(key + "-admin")
			if _, err := s.GrantPlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			if !s.IsPlatformAdmin(admin.LoginName) {
				t.Fatal("setup missing DB admin")
			}
			projectID, skillID := key+"-project", key+"-skill"
			if err := s.PutProject(domain.Project{ID: projectID, Name: "foreign private project", OwnerID: owner.ID}); err != nil {
				t.Fatal(err)
			}
			original := []byte("# original SKILL.md")
			if action != "create" {
				if err := s.PutSkillSnapshot(domain.SkillDefinition{ID: skillID, Name: "original", ProjectID: projectID},
					[]repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				_ = s.DeleteSkill(skillID)
				_ = s.DB.Exec("DELETE FROM project_members WHERE project_id = ?", projectID).Error
				_ = s.DB.Exec("DELETE FROM projects WHERE id = ?", projectID).Error
				_ = s.DB.Exec("DELETE FROM users WHERE id IN ?", []int64{owner.ID, admin.ID}).Error
			})

			var payload []byte
			method, path := http.MethodPut, "/api/skills"
			switch action {
			case "create":
				payload, _ = json.Marshal(domain.SkillDefinition{ID: skillID, Name: "new skill", ProjectID: projectID, Content: "# embedded SKILL.md"})
			case "metadata":
				payload, _ = json.Marshal(domain.SkillDefinition{ID: skillID, Name: "changed despite revoke", ProjectID: projectID, Description: "changed"})
			case "delete":
				method, path = http.MethodDelete, "/api/skills?id="+skillID
			}
			req := httptest.NewRequest(method, path, bytes.NewReader(payload))
			if method == http.MethodPut {
				req.Header.Set("Content-Type", "application/json")
			}
			req = authedRequest(t, req, admin)
			router := gin.New()
			d := &deps{repo: s}
			handler := &catalogHandlers{deps: d}
			router.PUT("/api/skills", handler.skills)
			router.DELETE("/api/skills", handler.skills)

			seen, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			t.Cleanup(unblock)
			var count atomic.Int32
			hook := "r173:catalog_admin_select"
			if err := s.DB.Callback().Row().After("gorm:row").Register(hook, func(tx *gorm.DB) {
				sql := tx.Statement.SQL.String()
				if !strings.Contains(sql, "FROM users u LEFT JOIN user_configs c") {
					return
				}
				// Pause the requestUser lookup after it read the old admin
				// role; the write transaction must read the current row.
				if count.Add(1) == 1 {
					close(seen)
					<-resume
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.DB.Callback().Row().Remove(hook) })

			rec, done := httptest.NewRecorder(), make(chan struct{})
			go func() { defer close(done); router.ServeHTTP(rec, req) }()
			t.Cleanup(func() {
				unblock()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Error("catalog handler remained blocked")
				}
			})
			select {
			case <-seen:
			case <-done:
				t.Fatalf("handler finished before role gate, status=%d: %s", rec.Code, rec.Body.String())
			case <-time.After(10 * time.Second):
				t.Fatal("catalog handler did not reach role SELECT gate")
			}
			if err := s.RevokePlatformAdmin(admin.LoginName); err != nil {
				t.Fatal(err)
			}
			if s.IsPlatformAdmin(admin.LoginName) {
				t.Fatal("test role revoke did not stick")
			}
			unblock()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("catalog handler did not finish after role revoke")
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("revoked DB-admin %s returned %d instead of403: %s", action, rec.Code, rec.Body.String())
			}
			skill, exists := s.Skill(skillID)
			if action == "create" {
				if exists {
					t.Fatalf("revoked admin created Skill %+v", skill)
				}
			} else {
				if !exists || skill.Name != "original" || skill.ProjectID != projectID {
					t.Fatalf("revoked admin modified/deleted Skill: present=%v %+v", exists, skill)
				}
				got, ok := s.SkillFileContent(skillID, "SKILL.md")
				if !ok || !bytes.Equal(got, original) {
					t.Fatal("revoked admin modified/deleted embedded SKILL.md")
				}
			}
		})
	}
}
