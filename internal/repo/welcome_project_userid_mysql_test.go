package repo

import (
	"database/sql"
	mysqldriver "github.com/go-sql-driver/mysql"
	"os"
	"testing"

	mysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestWelcomeProjectUserIDTypeOnMySQL checks that Projects() returns the
// welcome project on a MySQL/MariaDB backend that received the seed SQL from
// 002_welcome_project.sql before the CAST(... AS SIGNED) fix.  On MariaDB,
// JSON_OBJECT('userId', @var) where @var was assigned from a BIGINT column
// emits the integer as a JSON string ("1"), causing json.Unmarshal into
// ProjectMember.UserID (int64) to fail and silently drop the row.
//
// The test inserts a project row with the broken payload ({"userId":"1"}) and
// asserts that Projects() skips it, then applies the same UPDATE that
// 050_welcome_project_member_userid_type.sql uses and asserts the project is
// now returned.
//
// Run against a real MySQL/MariaDB with:
//
//	AGENTFLOW_TEST_MYSQL_DSN="user:pass@tcp(127.0.0.1:3306)/db?parseTime=true" \
//	  go test ./internal/repo/ -run TestWelcomeProjectUserIDTypeOnMySQL
func TestWelcomeProjectUserIDTypeOnMySQL(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN not set; skipping MariaDB regression")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal("open db:", err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	// Bootstrap just enough schema for the test.
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS projects (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			project_key VARCHAR(64),
			name VARCHAR(255),
			owner_user_id BIGINT,
			business_domain_id VARCHAR(64) NOT NULL DEFAULT '',
			payload LONGTEXT,
			created_at DATETIME(3),
			updated_at DATETIME(3)
		)`,
		`CREATE TABLE IF NOT EXISTS project_members (
			project_id VARCHAR(64) NOT NULL,
			user_id    BIGINT NOT NULL,
			role       VARCHAR(32),
			created_at DATETIME(3),
			PRIMARY KEY (project_id, user_id)
		)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal("create table:", err)
		}
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM project_members WHERE project_id = 'welcome-test-uidtype'")
		db.Exec("DELETE FROM projects WHERE id = 'welcome-test-uidtype'")
	})

	// Insert a row with the broken payload (userId as string, as MariaDB
	// produced before the CAST fix).
	brokenPayload := `{"id":"welcome-test-uidtype","name":"Welcome","members":[{"userId":"1","role":"maintainer"}]}`
	if err := db.Exec(
		`INSERT INTO projects (id,project_key,name,owner_user_id,business_domain_id,payload,created_at,updated_at)
		 VALUES ('welcome-test-uidtype','WW','Welcome',1,'',?,UTC_TIMESTAMP(),UTC_TIMESTAMP())`,
		brokenPayload,
	).Error; err != nil {
		t.Fatal("insert project:", err)
	}
	if err := db.Exec(
		`INSERT IGNORE INTO project_members (project_id,user_id,role,created_at) VALUES ('welcome-test-uidtype',1,'maintainer',UTC_TIMESTAMP())`,
	).Error; err != nil {
		t.Fatal("insert member:", err)
	}

	store, err := Open(dsn)
	if err != nil {
		t.Fatal("open store:", err)
	}
	defer store.Close()

	// Before fix: Projects() must skip the broken row (json unmarshal fails).
	projects := store.Projects()
	for _, p := range projects {
		if p.ID == "welcome-test-uidtype" {
			t.Fatalf("expected broken welcome row to be skipped by Projects(), but it was returned (userId string wrongly accepted)")
		}
	}
	t.Log("PASS: broken payload is correctly skipped by Projects()")

	// Apply the repair SQL from migration 050.
	if err := db.Exec(`UPDATE projects
		SET payload = JSON_SET(payload,
			'$.members[0].userId', CAST(owner_user_id AS SIGNED))
		WHERE id = 'welcome-test-uidtype'
		  AND JSON_TYPE(JSON_EXTRACT(payload,'$.members[0].userId')) = 'STRING'`).Error; err != nil {
		t.Fatal("apply repair:", err)
	}

	// After fix: Projects() must return the row.
	projects = store.Projects()
	var found bool
	for _, p := range projects {
		if p.ID == "welcome-test-uidtype" {
			found = true
			if len(p.Members) == 0 {
				t.Fatalf("project returned but Members is empty")
			}
			if p.Members[0].UserID != 1 {
				t.Fatalf("expected member userId 1, got %d", p.Members[0].UserID)
			}
		}
	}
	if !found {
		t.Fatalf("expected repaired welcome row to appear in Projects()")
	}
	t.Log("PASS: repaired payload is returned by Projects() with numeric userId")
}

// Exercise the shipped SQL on a connection-local table with a second member.
func TestWelcomeProjectMigrationPreservesMembers(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires MySQL or MariaDB")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MultiStatements = true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	c, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.ExecContext(ctx, "CREATE TEMPORARY TABLE projects (id VARCHAR(64) PRIMARY KEY, owner_user_id BIGINT, payload LONGTEXT)"); err != nil {
		t.Fatal(err)
	}
	const original = `{"ownerId":"7","members":[{"userId":"7","role":"maintainer"},{"userId":8,"role":"viewer"}]}`
	if _, err := c.ExecContext(ctx, "INSERT INTO projects VALUES ('welcome', 7, ?)", original); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/050_welcome_project_member_userid_type.sql")
	if err != nil {
		t.Fatal(err)
	}
	for pass := 1; pass <= 2; pass++ {
		if _, err := c.ExecContext(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
		var members int
		var ownerType, firstRole, secondID, secondRole string
		err := c.QueryRowContext(ctx, `SELECT JSON_LENGTH(payload,'$.members'), JSON_TYPE(JSON_EXTRACT(payload,'$.members[0].userId')), JSON_UNQUOTE(JSON_EXTRACT(payload,'$.members[0].role')), COALESCE(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.members[1].userId')),''), COALESCE(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.members[1].role')),'') FROM projects WHERE id='welcome'`).Scan(&members, &ownerType, &firstRole, &secondID, &secondRole)
		if err != nil {
			t.Fatal(err)
		}
		if members != 2 || ownerType != "INTEGER" || firstRole != "maintainer" || secondID != "8" || secondRole != "viewer" {
			t.Fatalf("pass %d: members=%d first=%s/%s second=%s/%s", pass, members, ownerType, firstRole, secondID, secondRole)
		}
	}
}
