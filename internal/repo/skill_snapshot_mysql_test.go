package repo

import (
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"testing"
	"time"

	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
)

// The actual MySQL primary-key collation can conflate archive names that
// SQLite compares as distinct. Use only an explicitly disposable loopback DB.
func TestMySQLSkillSnapshotRejectsCollationCollision(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("disposable MySQL database required")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid test DSN")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || cfg.Net != "tcp" || (host != "localhost" && host != "127.0.0.1" && host != "::1") {
		t.Skip("loopback MySQL database required")
	}
	st, err := Open(dsn)
	if err != nil {
		t.Fatalf("open disposable MySQL failed (%T); DSN omitted", err)
	}
	t.Cleanup(st.Close)
	var collation string
	if err := st.DB.Raw("SELECT COLLATION_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='skill_files' AND COLUMN_NAME='path'").Scan(&collation).Error; err != nil {
		t.Fatal(err)
	}
	if collation != "utf8mb4_unicode_ci" {
		t.Skipf("fixture requires utf8mb4_unicode_ci, got %s", collation)
	}
	t.Logf("actual skill_files.path collation=%s", collation)
	for _, tc := range []struct{ name, first, second string }{{"case", "README.md", "readme.md"}, {"accent", "café.md", "cafe.md"}} {
		t.Run(tc.name, func(t *testing.T) {
			id := fmt.Sprintf("test-skill-collation-%d", time.Now().UnixNano())
			t.Cleanup(func() {
				if _, ok := st.Skill(id); ok {
					if err := st.DeleteSkill(id); err != nil {
						t.Errorf("cleanup: %v", err)
					}
				}
			})
			now := time.Now().UTC()
			skill := domain.SkillDefinition{ID: id, Name: "Collision", ProjectID: "test", Source: &domain.SkillSource{Provider: "skillhub", Namespace: "team", Slug: "collision", Version: "1.0.0", InstalledAt: now, UpdatedAt: now}}
			original := []SkillFileInput{{Path: "SKILL.md", Content: []byte("# old")}}
			duplicate := []SkillFileInput{{Path: tc.first, Content: []byte("a")}, {Path: tc.second, Content: []byte("b")}}
			if err := st.PutSkillSnapshot(skill, duplicate, true); !errors.Is(err, ErrSkillFileConflict) {
				t.Fatalf("colliding install error=%v", err)
			}
			if _, ok := st.Skill(id); ok || len(st.SkillFileRefs(id)) != 0 {
				t.Fatal("failed install left partial snapshot")
			}
			if err := st.PutSkillSnapshot(skill, original, true); err != nil {
				t.Fatal(err)
			}
			before, _ := st.Skill(id)
			if _, err := st.UpdateSkillSnapshot(before, "2.0.0", "new", "", duplicate); !errors.Is(err, ErrSkillFileConflict) {
				t.Fatalf("colliding update error=%v", err)
			}
			after, _ := st.Skill(id)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("failed update modified metadata")
			}
			files := st.SkillFileContents(id)
			if len(files) != 1 || string(files["SKILL.md"]) != "# old" {
				t.Fatalf("failed update modified contents: %v", files)
			}
		})
	}
}
