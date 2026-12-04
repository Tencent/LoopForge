package repo

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

type viPublicRow struct{ table, id, name string }

var viPublicRows = []viPublicRow{
	{"sandboxes", "generic-docker", "Môi trường Docker cách ly"},
	{"rules", "public-engineering", "Quy tắc kỹ thuật và xác minh"},
	{"generic_templates", "generic-backend-delivery", "LOOP bàn giao backend chung"},
	{"generic_templates", "generic-frontend-delivery", "LOOP bàn giao frontend chung"},
	{"generic_templates", "issue-fix-production", "LOOP sửa lỗi chung"},
	{"generic_templates", "generic-product-delivery", "LOOP đề xuất sản phẩm chung"},
	{"workflows", "welcome-workflow", "Nghiệm thu nền tảng · Script và phê duyệt"},
	{"agents", "baseline-align-resolver", "Tác tử đồng bộ baseline"},
}

type viPublicSnapshot struct{ name, payload, updated string }

func TestMySQLPublicCatalogVIUpgradePreservesCustomizationOnReplay(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_PUBLIC_CATALOG_VI_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty, disposable MySQL schema")
	}
	cfg, err := mysql.ParseDSN(dsn)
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
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if cfg.DBName == "" || tables != 0 {
		t.Fatal("requires an empty, disposable MySQL schema")
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("MySQL: %v\n%s", err, q[:min(len(q), 250)])
		}
	}
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	exec(strings.Join([]string{
		"CREATE TABLE sandboxes (id VARCHAR(64) PRIMARY KEY,name VARCHAR(255),payload JSON) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
		"CREATE TABLE rules LIKE sandboxes",
		"CREATE TABLE generic_templates (id VARCHAR(64) PRIMARY KEY,name VARCHAR(255),payload JSON,updated_at DATETIME NULL) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
		"CREATE TABLE workflows (id VARCHAR(64) PRIMARY KEY,name VARCHAR(255),payload JSON,version INT,revision INT,status VARCHAR(32)) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
		"CREATE TABLE agents LIKE generic_templates",
	}, ";\n") + ";")
	fresh := read("../../migrations/seed/001_public_catalog.sql")
	prior := read("testdata/public_catalog_pre_72553.sql")
	mixed := read("testdata/public_catalog_before_vi.sql")
	historical := read("../../migrations/023_role_prompt.sql")
	migration := read("../../migrations/manual/003_public_catalog_vi_upgrade.sql")
	reset := func() {
		for _, table := range []string{"agents", "workflows", "generic_templates", "rules", "sandboxes"} {
			exec("DELETE FROM " + table)
		}
	}
	snapshot := func(row viPublicRow) viPublicSnapshot {
		t.Helper()
		var out viPublicSnapshot
		q := fmt.Sprintf("SELECT name,CAST(payload AS CHAR),COALESCE(CAST(updated_at AS CHAR),'') FROM %s WHERE id=?", row.table)
		if row.table == "sandboxes" || row.table == "rules" || row.table == "workflows" {
			q = fmt.Sprintf("SELECT name,CAST(payload AS CHAR),'' FROM %s WHERE id=?", row.table)
		}
		if err := db.QueryRowContext(ctx, q, row.id).Scan(&out.name, &out.payload, &out.updated); err != nil {
			t.Fatalf("%s/%s: %v", row.table, row.id, err)
		}
		return out
	}
	han := regexp.MustCompile("[\\p{Han}]")
	var containsHan func(any) bool
	containsHan = func(v any) bool {
		switch x := v.(type) {
		case string:
			return han.MatchString(x)
		case []any:
			for _, y := range x {
				if containsHan(y) {
					return true
				}
			}
		case map[string]any:
			for _, y := range x {
				if containsHan(y) {
					return true
				}
			}
		}
		return false
	}
	assertVI := func(sub *testing.T, except map[string]bool) {
		sub.Helper()
		for _, row := range viPublicRows {
			if except[row.id] {
				continue
			}
			got := snapshot(row)
			if got.name != row.name {
				sub.Errorf("%s/%s name=%q, want=%q", row.table, row.id, got.name, row.name)
			}
			var payload any
			if err := json.Unmarshal([]byte(got.payload), &payload); err != nil {
				sub.Fatal(err)
			}
			if containsHan(payload) {
				sub.Errorf("%s/%s retains Chinese payload", row.table, row.id)
			}
		}
	}
	assertStable := func(sub *testing.T) {
		sub.Helper()
		before := map[string]viPublicSnapshot{}
		for _, row := range viPublicRows {
			before[row.id] = snapshot(row)
		}
		exec(migration)
		for _, row := range viPublicRows {
			if snapshot(row) != before[row.id] {
				sub.Errorf("migration replay mutated %s/%s", row.table, row.id)
			}
		}
	}
	t.Run("fresh install", func(t *testing.T) {
		reset()
		exec(fresh)
		assertVI(t, nil)
		assertStable(t)
	})
	for _, tc := range []struct{ name, seed, afterward string }{
		{"old upstream seed", prior, fresh},
		{"mixed translated prompt seed", mixed, fresh},
		{"historical role prompt 023", prior, historical},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reset()
			exec(tc.seed)
			exec(tc.afterward)
			if got := snapshot(viPublicRows[0]).name; got != "Docker 隔离沙箱" {
				t.Fatalf("INSERT IGNORE replaced old sandbox: %q", got)
			}
			exec(migration)
			assertVI(t, nil)
			assertStable(t)
		})
	}

	t.Run("workflow status version revision changes block upgrade", func(t *testing.T) {
		for _, tc := range []struct{ name, mutation string }{
			{"status", "UPDATE workflows SET status='draft' WHERE id='welcome-workflow'"},
			{"version", "UPDATE workflows SET version=2 WHERE id='welcome-workflow'"},
			{"revision", "UPDATE workflows SET revision=2 WHERE id='welcome-workflow'"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				reset()
				exec(prior)
				exec(tc.mutation)
				row := viPublicRows[6]
				before := snapshot(row)
				var beforeStatus string
				var beforeVersion, beforeRevision int
				if err := db.QueryRowContext(ctx, "SELECT status,version,revision FROM workflows WHERE id=?", row.id).Scan(&beforeStatus, &beforeVersion, &beforeRevision); err != nil {
					t.Fatal(err)
				}
				exec(migration)
				if after := snapshot(row); after != before {
					t.Fatalf("changed workflow metadata must block upgrade: before=%q after=%q", before.name, after.name)
				}
				var afterStatus string
				var afterVersion, afterRevision int
				if err := db.QueryRowContext(ctx, "SELECT status,version,revision FROM workflows WHERE id=?", row.id).Scan(&afterStatus, &afterVersion, &afterRevision); err != nil {
					t.Fatal(err)
				}
				if beforeStatus != afterStatus || beforeVersion != afterVersion || beforeRevision != afterRevision {
					t.Fatal("migration unexpectedly rewrote separately stored workflow metadata")
				}
			})
		}
	})

	t.Run("customized rows remain byte-for-byte unchanged", func(t *testing.T) {
		reset()
		exec(prior)
		exec(strings.Join([]string{
			"UPDATE generic_templates SET payload=JSON_SET(payload,'$.Workflow.description','Mô tả riêng') WHERE id='generic-backend-delivery'",
			"UPDATE generic_templates SET id='GENERIC-FRONTEND-DELIVERY' WHERE id='generic-frontend-delivery'",
			"UPDATE rules SET payload=JSON_SET(payload,'$.content','Quy tắc riêng') WHERE id='public-engineering'",
			"UPDATE sandboxes SET name='Tên sandbox riêng' WHERE id='generic-docker'",
			"UPDATE agents SET payload=JSON_SET(payload,'$.prompt','Prompt riêng') WHERE id='baseline-align-resolver'",
			"UPDATE workflows SET name='Tên workflow riêng' WHERE id='welcome-workflow'",
		}, ";\n") + ";")
		custom := map[string]bool{"generic-backend-delivery": true, "generic-frontend-delivery": true, "public-engineering": true, "generic-docker": true, "baseline-align-resolver": true, "welcome-workflow": true}
		before := map[string]viPublicSnapshot{}
		for _, row := range viPublicRows {
			if custom[row.id] {
				before[row.id] = snapshot(row)
			}
		}
		exec(fresh)
		exec(migration)
		for _, row := range viPublicRows {
			if custom[row.id] && snapshot(row) != before[row.id] {
				t.Errorf("overwrote custom %s/%s", row.table, row.id)
			}
		}
		var physicalID string
		if err := db.QueryRowContext(ctx, "SELECT id FROM generic_templates WHERE id='generic-frontend-delivery'").Scan(&physicalID); err != nil {
			t.Fatal(err)
		}
		if physicalID != "GENERIC-FRONTEND-DELIVERY" {
			t.Fatalf("case-variant custom ID unexpectedly changed: %q", physicalID)
		}
		assertVI(t, custom)
		assertStable(t)
	})
}
