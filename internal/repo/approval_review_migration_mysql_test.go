package repo

import (
	"context"
	"os"
	"strings"
	"testing"
)

// Upstream v0.4.2 migration 040 adds the "帮我批准" review columns. The MySQL
// script must be repeatable: it runs twice on a table without the columns
// and once more on the AutoMigrate schema that already has them.
func TestMySQLApprovalReviewMigrationIsIdempotent(t *testing.T) {
	if os.Getenv("AGENTFLOW_TEST_MYSQL_DSN") == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN not set")
	}
	s := serverTestStore(t)
	db, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	// Session variables (@lf_sql) and prepared statements live on one connection.
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	exec := func(query string) {
		t.Helper()
		if _, err := conn.ExecContext(context.Background(), query); err != nil {
			t.Fatalf("%v\n%.200s", err, query)
		}
	}
	raw, err := os.ReadFile("../../migrations/040_assistant_approval_review_model.sql")
	if err != nil {
		t.Fatal(err)
	}
	run := func() {
		for _, stmt := range strings.Split(string(raw), ";\n") {
			var lines []string
			for _, line := range strings.Split(stmt, "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "--") {
					lines = append(lines, line)
				}
			}
			if q := strings.TrimSpace(strings.Join(lines, "\n")); q != "" {
				exec(q)
			}
		}
	}
	columns := func() int {
		t.Helper()
		var n int
		if err := conn.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'assistant_preferences' AND COLUMN_NAME IN ('approval_review_mode','approval_review_model','approval_review_api_json')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	run() // AutoMigrate schema already has the columns: a no-op.
	exec(`ALTER TABLE assistant_preferences DROP COLUMN approval_review_mode, DROP COLUMN approval_review_model, DROP COLUMN approval_review_api_json`)
	if columns() != 0 {
		t.Fatal("columns not dropped")
	}
	run()
	run()
	if got := columns(); got != 3 {
		t.Fatalf("columns after 040 = %d, want 3", got)
	}
}
