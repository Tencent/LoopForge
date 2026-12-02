package repo

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"

	"agentflow/internal/domain"

	"github.com/go-sql-driver/mysql"
)

func TestMySQLSandboxMigrationAllocatesUnusedIDs(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_SANDBOX_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty, disposable MySQL database")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.MultiStatements = true
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()

	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if config.DBName == "" || tables != 0 {
		t.Fatal("requires an empty, disposable MySQL database")
	}
	if _, err := db.ExecContext(ctx, `
CREATE TABLE sandboxes (
  id VARCHAR(64) PRIMARY KEY, name VARCHAR(255), payload JSON
) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE workflows LIKE sandboxes;
CREATE TABLE dockerfiles LIKE sandboxes;
SET @legacy_id = REPEAT('a', 64);
SET @hash_id = UPPER(CONCAT('dockerfile-', LEFT(SHA2(@legacy_id, 256), 53)));
INSERT INTO sandboxes (id, name, payload) VALUES
  (@legacy_id, 'Original', JSON_OBJECT('id', @legacy_id, 'driver', 'native')),
  (@hash_id, 'Prior fallback', JSON_OBJECT('id', @hash_id, 'driver', 'native')),
  ('DOCKERFILE-1', 'Occupied number', JSON_OBJECT('id', 'DOCKERFILE-1', 'driver', 'native'));
INSERT INTO dockerfiles (id, name, payload) VALUES
  (@legacy_id, 'Legacy', JSON_OBJECT('content', 'FROM alpine:3.20', 'projectId', 'project', 'shared', CAST('true' AS JSON))),
  ('dockerfile-2', 'Keep original ID', JSON_OBJECT('content', 'FROM alpine:3.21'));
`); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/050_native_sandbox_inline_assets.sql")
	if err != nil {
		t.Fatal(err)
	}
	var migratedID string
	for attempt := 1; attempt <= 2; attempt++ {
		if _, err := db.ExecContext(ctx, string(migration)); err != nil {
			t.Fatalf("migration %d: %v", attempt, err)
		}
		var id string
		var payload []byte
		if err := db.QueryRowContext(ctx, "SELECT id, payload FROM sandboxes WHERE name = 'Legacy'").Scan(&id, &payload); err != nil {
			t.Fatal(err)
		}
		var migrated domain.SandboxProfile
		if err := json.Unmarshal(payload, &migrated); err != nil {
			t.Fatal(err)
		}
		if id == "" || id != migrated.ID || migrated.Driver != domain.SandboxDriverDocker || migrated.ProjectID != "project" ||
			!migrated.Shared || migrated.Dockerfile == nil || migrated.Dockerfile.Content != "FROM alpine:3.20" {
			t.Fatalf("migration %d: unexpected sandbox %q %s", attempt, id, payload)
		}
		if attempt == 2 && id != migratedID {
			t.Fatalf("rerun changed the allocated ID from %q to %q", migratedID, id)
		}
		migratedID = id
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sandboxes").Scan(&count); err != nil || count != 5 {
			t.Fatalf("migration %d: sandbox count %d, err=%v", attempt, count, err)
		}
		// Fork: the Dockerfile rows survive the dropped table (first run wins).
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dockerfiles_pre050").Scan(&count); err != nil || count != 2 {
			t.Fatalf("migration %d: dockerfiles_pre050 count %d, err=%v", attempt, count, err)
		}
	}
}

// Fork: a configured local sandbox becomes a docker sandbox with the
// generic-docker Dockerfile (0.9.0 Compose ran local in Docker); the stock
// "local" default stays native and its LOOPs move to generic-docker. Two runs.
func TestMySQLSandboxMigrationRunsConfiguredLocalInDocker(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_SANDBOX_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty, disposable MySQL database")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.MultiStatements = true
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if config.DBName == "" || tables != 0 {
		t.Fatal("requires an empty, disposable MySQL database")
	}
	if _, err := db.ExecContext(ctx, `
CREATE TABLE sandboxes (
  id VARCHAR(64) PRIMARY KEY, name VARCHAR(255), payload JSON
) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE workflows LIKE sandboxes;
INSERT INTO sandboxes (id, name, payload) VALUES
  ('generic-docker', 'Generic', JSON_OBJECT('id', 'generic-docker', 'driver', 'docker', 'shared', true, 'dockerfile', JSON_OBJECT('content', 'FROM node:22\n'))),
  ('local', 'Local default', JSON_OBJECT('id', 'local', 'name', 'Local default', 'driver', 'local')),
  ('agenzo-local', 'Agenzo', JSON_OBJECT('id', 'agenzo-local', 'driver', 'local', 'projectId', 'agenzo', 'runnerId', 'r', 'baseDir', '/b', 'environment', JSON_OBJECT('KEEP', '1')));
INSERT INTO workflows (id, name, payload) VALUES
  ('wf-default', 'W', JSON_OBJECT('id', 'wf-default', 'sandboxProfileId', 'local', 'nodes', JSON_ARRAY(JSON_OBJECT('id', 'a')))),
  ('wf-agenzo', 'A', JSON_OBJECT('id', 'wf-agenzo', 'sandboxProfileId', 'agenzo-local', 'nodes', JSON_ARRAY(JSON_OBJECT('id', 'a'))));
`); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/050_native_sandbox_inline_assets.sql")
	if err != nil {
		t.Fatal(err)
	}
	one := func(query string) string {
		t.Helper()
		var out sql.NullString
		if err := db.QueryRowContext(ctx, query).Scan(&out); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
		return out.String
	}
	for attempt := 1; attempt <= 2; attempt++ {
		if _, err := db.ExecContext(ctx, string(migration)); err != nil {
			t.Fatalf("migration %d: %v", attempt, err)
		}
		var migrated domain.SandboxProfile
		if err := json.Unmarshal([]byte(one("SELECT payload FROM sandboxes WHERE id = 'agenzo-local'")), &migrated); err != nil {
			t.Fatal(err)
		}
		if migrated.Driver != domain.SandboxDriverDocker || migrated.Dockerfile == nil || migrated.Dockerfile.Content != "FROM node:22\n" ||
			migrated.ProjectID != "agenzo" || migrated.Environment["KEEP"] != "1" {
			t.Fatalf("migration %d: configured local sandbox = %+v", attempt, migrated)
		}
		if got := one("SELECT JSON_UNQUOTE(JSON_EXTRACT(payload, '$.driver')) FROM sandboxes WHERE id = 'local'"); got != "native" {
			t.Fatalf("migration %d: stock local driver = %q", attempt, got)
		}
		if got := one("SELECT JSON_UNQUOTE(JSON_EXTRACT(payload, '$.sandboxProfileId')) FROM workflows WHERE id = 'wf-default'"); got != "generic-docker" {
			t.Fatalf("migration %d: stock default LOOP sandbox = %q", attempt, got)
		}
		if got := one("SELECT JSON_UNQUOTE(JSON_EXTRACT(payload, '$.sandboxProfileId')) FROM workflows WHERE id = 'wf-agenzo'"); got != "agenzo-local" {
			t.Fatalf("migration %d: configured LOOP sandbox = %q", attempt, got)
		}
		if got := one("SELECT JSON_UNQUOTE(JSON_EXTRACT(payload, '$.driver')) FROM sandboxes_pre050 WHERE id = 'agenzo-local'"); got != "local" {
			t.Fatalf("migration %d: original row = %q", attempt, got)
		}
	}
}
