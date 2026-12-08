package repo

import (
	"agentflow/internal/domain"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The PostgreSQL seed under migrations/postgres/seed is a hand-kept copy of
// the MySQL seed. These tests fail when one side changes without the other.

const (
	mysqlSeedDir = "../../migrations/seed/"
	pgMigrations = "../../migrations/postgres/"
)

var seedInsertLine = regexp.MustCompile(`^INSERT (?:IGNORE )?INTO (\w+) \(([^)]*)\) VALUES \((.*)\)(?: ON CONFLICT DO NOTHING)?;$`)

// seedRows parses the single-line INSERT ... VALUES (...) statements of a
// seed file into rows keyed "table/id". mysql selects MySQL string escapes
// (backslash sequences) over PostgreSQL standard-conforming literals.
func seedRows(t *testing.T, path string, mysql bool) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]map[string]any{}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "INSERT") {
			continue
		}
		m := seedInsertLine.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("%s: unparsed INSERT: %.120s", path, line)
		}
		cols := strings.Split(strings.ReplaceAll(m[2], "`", ""), ",")
		vals := sqlValues(t, m[3], mysql)
		if len(cols) != len(vals) {
			t.Fatalf("%s: %s has %d columns and %d values", path, m[1], len(cols), len(vals))
		}
		row := map[string]any{}
		for i, col := range cols {
			v := vals[i]
			if col == "payload" {
				var decoded any
				if err := json.Unmarshal([]byte(v.(string)), &decoded); err != nil {
					t.Fatalf("%s: %s payload is not JSON: %v", path, m[1], err)
				}
				v = decoded
			}
			row[col] = v
		}
		key := m[1] + "/" + row["id"].(string)
		if _, dup := rows[key]; dup {
			t.Fatalf("%s: duplicate row %s", path, key)
		}
		rows[key] = row
	}
	return rows
}

// sqlValues splits a VALUES tuple into string literals and bare tokens.
// Both dialects' "current time" functions become "<now>".
func sqlValues(t *testing.T, s string, mysql bool) []any {
	t.Helper()
	var out []any
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ',' || c == ' ':
			i++
		case c == '\'':
			var b strings.Builder
			for i++; ; i++ {
				if i >= len(s) {
					t.Fatalf("unterminated string literal")
				}
				if s[i] == '\'' {
					if i+1 < len(s) && s[i+1] == '\'' {
						b.WriteByte('\'')
						i++
						continue
					}
					i++
					break
				}
				if mysql && s[i] == '\\' && i+1 < len(s) {
					i++
					if r, ok := map[byte]byte{'n': '\n', 't': '\t', 'r': '\r', '0': 0}[s[i]]; ok {
						b.WriteByte(r)
					} else {
						b.WriteByte(s[i]) // \\, \', \"
					}
					continue
				}
				b.WriteByte(s[i])
			}
			out = append(out, b.String())
		default:
			end := strings.IndexByte(s[i:], ',')
			if end < 0 {
				end = len(s) - i
			}
			tok := strings.TrimSpace(s[i : i+end])
			if tok == "UTC_TIMESTAMP()" || tok == "now()" {
				tok = "<now>"
			}
			out = append(out, tok)
			i += end
		}
	}
	return out
}

func TestPostgresSeedMatchesMySQLSeed(t *testing.T) {
	mysql := seedRows(t, mysqlSeedDir+"001_public_catalog.sql", true)
	pg := seedRows(t, pgMigrations+"seed/001_public_catalog.sql", false)
	if len(mysql) == 0 {
		t.Fatal("MySQL seed has no rows")
	}
	keys := func(m map[string]map[string]any) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	if !reflect.DeepEqual(keys(mysql), keys(pg)) {
		t.Fatalf("seed rows differ:\nmysql %v\npg    %v", keys(mysql), keys(pg))
	}
	for key, want := range mysql {
		if got := pg[key]; !reflect.DeepEqual(want, got) {
			t.Errorf("%s differs between the MySQL and PostgreSQL seed", key)
		}
	}
	// The parser decodes MySQL escapes; prove it on a value that has them.
	dockerfile, _ := pg["sandboxes/generic-docker"]["payload"].(map[string]any)["dockerfile"].(map[string]any)
	content, _ := dockerfile["content"].(string)
	if !strings.Contains(content, "\nWORKDIR /workspace\n") {
		t.Errorf("generic-docker Dockerfile lost its newlines: %q", content)
	}

	welcome := regexp.MustCompile(`'(\{"id": "welcome"[^']*)'`)
	project := func(path string) any {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m := welcome.FindSubmatch(raw)
		if m == nil {
			t.Fatalf("%s: welcome project payload missing", path)
		}
		var v any
		if err := json.Unmarshal(m[1], &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if want, got := project(mysqlSeedDir+"002_welcome_project.sql"), project(pgMigrations+"seed/002_welcome_project.sql"); !reflect.DeepEqual(want, got) {
		t.Errorf("welcome project differs:\nmysql %v\npg    %v", want, got)
	}
}

// TestPostgresBaselineAndSeed applies migrations/postgres in README order on
// a gorm-built schema, twice, and checks what the scripts promise.
func TestPostgresBaselineAndSeed(t *testing.T) {
	baseDSN := strings.TrimSpace(os.Getenv("AGENTFLOW_TEST_PG_DSN"))
	if baseDSN == "" {
		t.Skip("AGENTFLOW_TEST_PG_DSN not set")
	}
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("%v\n%.200s", err, query)
		}
	}
	count := func(query string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
		return n
	}
	file := func(name string) string {
		raw, err := os.ReadFile(pgMigrations + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	// OpenTest writes its own catalog defaults; start from the empty tables
	// a fresh install has.
	want := map[string]int{"projects": 1}
	for key := range seedRows(t, mysqlSeedDir+"001_public_catalog.sql", true) {
		want[strings.SplitN(key, "/", 2)[0]]++
	}
	for table := range want {
		exec("DELETE FROM " + table)
	}
	exec("DELETE FROM project_members; DELETE FROM users")

	for round := 1; round <= 2; round++ {
		for _, name := range []string{"001_baseline_extensions.sql", "seed/001_public_catalog.sql", "seed/002_welcome_project.sql"} {
			exec(file(name))
		}
		for table, n := range want {
			if got := count("SELECT count(*) FROM " + table); got != n {
				t.Errorf("round %d: %s has %d rows, want %d", round, table, got, n)
			}
			if got := count("SELECT count(*) FROM " + table + " WHERE jsonb_typeof(payload::jsonb) = 'object'"); got != n {
				t.Errorf("round %d: %s payloads that jsonb accepts as objects: %d, want %d", round, table, got, n)
			}
		}
	}

	var owner sql.NullInt64
	var payload string
	if err := db.QueryRow("SELECT owner_user_id, payload::text FROM projects WHERE id='welcome'").Scan(&owner, &payload); err != nil {
		t.Fatal(err)
	}
	var project domain.Project
	if err := json.Unmarshal([]byte(payload), &project); err != nil {
		t.Fatal(err)
	}
	if owner.Valid || project.OwnerID != 0 || len(project.Members) != 0 || project.WorkflowID != "welcome-workflow" {
		t.Errorf("welcome project without admin: owner=%v payload=%s", owner, payload)
	}
	// With an admin account (matched case-insensitively, as MySQL does) the
	// project is owned by it.
	exec("DELETE FROM projects; INSERT INTO users (login_name) VALUES ('Admin')")
	exec(file("seed/002_welcome_project.sql"))
	adminID := count("SELECT id FROM users WHERE login_name='Admin'")
	if err := db.QueryRow("SELECT owner_user_id, payload::text FROM projects WHERE id='welcome'").Scan(&owner, &payload); err != nil {
		t.Fatal(err)
	}
	project = domain.Project{}
	if err := json.Unmarshal([]byte(payload), &project); err != nil {
		t.Fatal(err)
	}
	if !owner.Valid || owner.Int64 != int64(adminID) || project.OwnerID != int64(adminID) || len(project.Members) != 1 || project.Members[0].UserID != int64(adminID) {
		t.Errorf("welcome project with admin %d: owner=%v payload=%s", adminID, owner, payload)
	}
	if got := count("SELECT count(*) FROM project_members WHERE project_id='welcome' AND role='maintainer'"); got != 1 {
		t.Errorf("welcome maintainers = %d, want 1", got)
	}

	checkGeneratedColumns(t, db)

	// A restart after the baseline runs production Open's incremental DDL,
	// which must accept the extra columns and indexes.
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	reopened, err := Open(u.String())
	if err != nil {
		t.Fatalf("Open after baseline: %v", err)
	}
	reopened.Close()

	// PG-1 stores payload as jsonb; the baseline must build on either type.
	t.Run("payload jsonb", func(t *testing.T) {
		s, err := OpenTest()
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		db, err := s.DB.DB()
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"run_telemetry", "run_logs"} {
			if _, err := db.Exec("ALTER TABLE " + table + " ALTER COLUMN payload TYPE jsonb USING payload::jsonb"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.Exec(file("001_baseline_extensions.sql")); err != nil {
			t.Fatalf("baseline on jsonb payload: %v", err)
		}
		checkGeneratedColumns(t, db)
	})
}

// checkGeneratedColumns asserts the 001 generated columns and their indexes,
// with the same defaults as MySQL migration 001.
func checkGeneratedColumns(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO run_telemetry (run_id, seq, payload) VALUES ('r', 1, '{"source":{"adapter":"otel"}}'), ('r', 2, '{"source":{"adapter":""}}');
	      INSERT INTO run_logs (run_id, seq, payload) VALUES ('r', 1, '{"level":"error"}'), ('r', 2, '{}')`); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{
		"SELECT count(*) FROM run_telemetry WHERE (seq, adapter) IN ((1, 'otel'), (2, 'unknown'))":                                                         2,
		"SELECT count(*) FROM run_logs WHERE (seq, level) IN ((1, 'error'), (2, 'info'))":                                                                  2,
		"SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname IN ('idx_run_telemetry_run_adapter', 'idx_run_logs_run_level')": 2,
	} {
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
		if n != want {
			t.Errorf("%s = %d, want %d", query, n, want)
		}
	}
}

// Upstream migrations 034 and 035 are DDL only; on PostgreSQL gorm has to
// build the same tables, indexes and column (see migrations/postgres/README.md).
func TestPostgresGormBuildsUpstream034And035(t *testing.T) {
	if strings.TrimSpace(os.Getenv("AGENTFLOW_TEST_PG_DSN")) == "" {
		t.Skip("AGENTFLOW_TEST_PG_DSN not set")
	}
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for query, want := range map[string]int{
		`SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname IN ('idx_schedule_job_executions_job', 'idx_schedule_job_executions_project', 'idx_schedule_job_executions_trace', 'idx_schedule_job_executions_started', 'idx_schedule_job_execution_stats_project')`:                                          5,
		`SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'schedule_job_executions' AND column_name = 'payload' AND data_type = 'jsonb'`:                                                                                                                                             1,
		`SELECT count(*) FROM information_schema.key_column_usage k JOIN information_schema.table_constraints c USING (constraint_schema, constraint_name) WHERE c.table_schema = current_schema() AND c.table_name = 'schedule_job_execution_stats' AND c.constraint_type = 'PRIMARY KEY' AND k.column_name IN ('job_id', 'bucket_hour')`: 2,
		`SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'user_configs' AND column_name = 'codebuddy_models' AND data_type = 'text'`:                                                                                                                                                1,
	} {
		var n int
		if err := s.DB.Raw(query).Row().Scan(&n); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
		if n != want {
			t.Errorf("%s = %d, want %d", query, n, want)
		}
	}
}

// The PostgreSQL counterparts of upstream v0.4.1 migrations 036–039 run twice
// on the AutoMigrate schema: 036 backfills plain GitHub tokens with the same
// host id the platform computes, 037 then clears only identical copies, and
// the others are no-ops the second time.
func TestPostgresUpstream041Migrations(t *testing.T) {
	if strings.TrimSpace(os.Getenv("AGENTFLOW_TEST_PG_DSN")) == "" {
		t.Skip("AGENTFLOW_TEST_PG_DSN not set")
	}
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("%v\n%.200s", err, query)
		}
	}
	exec(`DELETE FROM user_git_http_credentials; DELETE FROM user_configs WHERE user_id BETWEEN 9101 AND 9104;
INSERT INTO users (id, login_name) VALUES (9101,'pg-plain'),(9102,'pg-oauth'),(9103,'pg-rotated'),(9104,'pg-gongfeng') ON CONFLICT DO NOTHING;
INSERT INTO user_configs (user_id, git_token, gongfeng_refresh_token) VALUES (9101,' ghp_Plain ',NULL),(9102,'oauth2:x',NULL),(9103,'ghp_Old',NULL),(9104,'gf','refresh')`)
	run := func(name string) {
		t.Helper()
		raw, err := os.ReadFile(pgMigrations + name)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			exec(string(raw))
		}
	}
	run("036_assistant_steer_on_send.sql")
	run("036_git_http_credentials.sql")
	if secret, ok := s.GitHTTPCredentialForHost(t.Context(), 9101, "github.com"); !ok || secret.Token != "ghp_Plain" {
		t.Fatalf("036 backfill = %+v %v", secret, ok)
	}
	for _, id := range []int64{9102, 9104} {
		if _, ok := s.GitHTTPCredentialForHost(t.Context(), id, "github.com"); ok {
			t.Fatalf("managed token of %d copied", id)
		}
	}
	exec(`UPDATE user_git_http_credentials SET token='ghp_New' WHERE user_id=9103`)
	run("037_retire_plain_git_token.sql")
	tokens := map[int64]sql.NullString{}
	rows, err := db.Query(`SELECT user_id, git_token FROM user_configs WHERE user_id BETWEEN 9101 AND 9104`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var token sql.NullString
		if err := rows.Scan(&id, &token); err != nil {
			t.Fatal(err)
		}
		tokens[id] = token
	}
	rows.Close()
	if tokens[9101].Valid || tokens[9102].String != "oauth2:x" || tokens[9103].String != "ghp_Old" || tokens[9104].String != "gf" {
		t.Fatalf("037 cleared the wrong tokens: %+v", tokens)
	}
	run("038_generic_sop_host_credentials.sql")
	run("039_platform_git_ssh_hosts.sql")
	run("039_schedule_execution_legacy_stats.sql")
	run("040_assistant_approval_review_model.sql")
}

// The PostgreSQL ports of upstream v0.4.3's data migrations (fork 048–058)
// run twice on the AutoMigrate schema and give the MySQL scripts' results.
// 050 recreates the legacy sandbox tables, so it runs on a schema that still
// has the rows a fork 0.9.0 installation holds.
func TestPostgresUpstreamV043Migrations(t *testing.T) {
	if strings.TrimSpace(os.Getenv("AGENTFLOW_TEST_PG_DSN")) == "" {
		t.Skip("AGENTFLOW_TEST_PG_DSN not set")
	}
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("%v\n%.200s", err, query)
		}
	}
	run := func(name string) {
		t.Helper()
		raw, err := os.ReadFile(pgMigrations + name)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			exec(string(raw))
		}
	}
	one := func(query string, args ...any) string {
		t.Helper()
		var out sql.NullString
		if err := db.QueryRow(query, args...).Scan(&out); err != nil {
			t.Fatalf("%v: %s", err, query)
		}
		return out.String
	}

	exec(`CREATE TABLE IF NOT EXISTS dockerfiles (id varchar(64) PRIMARY KEY, name varchar(255), payload jsonb, updated_at timestamptz);
CREATE TABLE IF NOT EXISTS environments (id varchar(64) PRIMARY KEY, name varchar(255), payload jsonb, updated_at timestamptz);
DELETE FROM sandboxes WHERE id LIKE 'v043-%' OR id IN ('local', 'v043-orphan');
INSERT INTO dockerfiles (id, name, payload) VALUES
 ('v043-df', 'Team', '{"content":"FROM node:22\n","files":{"a.sh":"echo"},"projectId":"p"}'),
 ('v043-orphan', 'Orphan', '{"content":"FROM alpine\n","shared":true}');
INSERT INTO environments (id, name, payload) VALUES
 ('v043-env', 'Env', '{"installScript":"pip install x","variables":{"KEEP":"1","PATH":"/x:$PATH","ROOT":"$PREFIX/lib"}}');
INSERT INTO sandboxes (id, name, payload) VALUES
 ('v043-docker', 'Docker', '{"id":"v043-docker","driver":"docker","dockerfileId":"v043-df"}'),
 ('v043-local', 'Local', '{"id":"v043-local","driver":"local","projectId":"agenzo","shared":true,"environmentId":"v043-env","runnerId":"r","baseDir":"/b","environment":{"KEEP":"inline"},"install":"make"}'),
 ('local', 'Local default', '{"id":"local","name":"Local default","driver":"local"}');
INSERT INTO workflows (id, name, payload) VALUES ('v043-wf', 'W', '{"id":"v043-wf","sandboxProfileId":"local","nodes":[{"id":"a"}]}')
 ON CONFLICT (id) DO UPDATE SET payload = EXCLUDED.payload`)
	run("050_native_sandbox_inline_assets.sql")
	if got := one(`SELECT payload->'dockerfile'->>'content' FROM sandboxes WHERE id = 'v043-docker'`); got != "FROM node:22\n" {
		t.Fatalf("referenced Dockerfile not inlined: %q", got)
	}
	if got := one(`SELECT payload->'dockerfile'->'files'->>'a.sh' FROM sandboxes WHERE id = 'v043-docker'`); got != "echo" {
		t.Fatalf("build context files not inlined: %q", got)
	}
	if got := one(`SELECT payload::text FROM sandboxes WHERE id = 'v043-orphan'`); !strings.Contains(got, `"shared": true`) || !strings.Contains(got, `"driver": "docker"`) {
		t.Fatalf("unused Dockerfile not wrapped as a sandbox: %s", got)
	}
	// Fork: a configured local sandbox runs in Docker like 0.9.0 Compose did
	// (AGENTFLOW_LOCAL_SANDBOX=docker): driver docker with the generic-docker
	// Dockerfile, same id, project, sharing and ordinary variables.
	local := one(`SELECT (payload - 'dockerfile')::text FROM sandboxes WHERE id = 'v043-local'`)
	if !strings.Contains(local, `"driver": "docker"`) || !strings.Contains(local, `"KEEP": "inline"`) ||
		!strings.Contains(local, `"projectId": "agenzo"`) || !strings.Contains(local, `"shared": true`) ||
		strings.Contains(local, "runnerId") || strings.Contains(local, "install") || strings.Contains(local, "PATH") || strings.Contains(local, "ROOT") {
		t.Fatalf("local sandbox not converted to docker: %s", local)
	}
	if got, want := one(`SELECT payload->'dockerfile'->>'content' FROM sandboxes WHERE id = 'v043-local'`), one(`SELECT payload->'dockerfile'->>'content' FROM sandboxes WHERE id = 'generic-docker'`); got == "" || got != want {
		t.Fatalf("converted local sandbox Dockerfile = %q, want generic-docker's %q", got, want)
	}
	// The stock default stays native; its LOOPs move to generic-docker below.
	if got := one(`SELECT payload->>'driver' FROM sandboxes WHERE id = 'local'`); got != "native" {
		t.Fatalf("stock local default driver = %q, want native", got)
	}
	if got := one(`SELECT payload->>'sandboxProfileId' FROM workflows WHERE id = 'v043-wf'`); got != "generic-docker" {
		t.Fatalf("old default not moved to generic-docker: %q", got)
	}
	if got := one(`SELECT COUNT(*)::text FROM information_schema.tables WHERE table_schema = current_schema() AND table_name IN ('dockerfiles', 'environments')`); got != "0" {
		t.Fatalf("legacy tables left: %s", got)
	}
	// Fork: nothing the new model drops is lost from the database.
	if got := one(`SELECT payload->>'install' FROM sandboxes_pre050 WHERE id = 'v043-local'`); got != "make" {
		t.Fatalf("original sandbox not kept: %q", got)
	}
	if got := one(`SELECT payload->>'installScript' FROM environments_pre050 WHERE id = 'v043-env'`); got != "pip install x" {
		t.Fatalf("environment not kept: %q", got)
	}
	if got := one(`SELECT payload->>'content' FROM dockerfiles_pre050 WHERE id = 'v043-df'`); got != "FROM node:22\n" {
		t.Fatalf("Dockerfile not kept: %q", got)
	}

	exec(`DELETE FROM skills WHERE id LIKE 'v043-%'; DELETE FROM skill_files WHERE skill_id LIKE 'v043-%';
INSERT INTO skills (id, name, payload) VALUES ('v043-skill', 'S', '{"id":"v043-skill","content":"# body\n"}')`)
	run("055_skill_bodies_to_files.sql")
	if got := one(`SELECT convert_from(content, 'UTF8') FROM skill_files WHERE skill_id = 'v043-skill' AND path = 'SKILL.md'`); got != "# body\n" {
		t.Fatalf("skill body not moved: %q", got)
	}
	if got := one(`SELECT (payload ? 'content')::text || jsonb_array_length(payload->'fileRefs')::text FROM skills WHERE id = 'v043-skill'`); got != "false1" {
		t.Fatalf("skill manifest = %s", got)
	}

	exec(`INSERT INTO generic_templates (id, name, payload) VALUES
 ('generic-backend-delivery', '通用后端交付 SOP', '{"Workflow":{"name":"通用后端交付 SOP"},"Agents":[]}'),
 ('generic-product-delivery', '通用产品方案 SOP', '{"Workflow":{"name":"通用产品方案 SOP","nodes":[{"id":"clarify"},{"id":"design"},{"id":"review","agentId":"generic-product-delivery-review"}]},"Agents":[]}')
 ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, payload = EXCLUDED.payload;
INSERT INTO projects (id, name, payload) VALUES ('welcome', 'W', '{"id":"welcome","description":"从创建需求、选择 SOP 到查看运行与审批，体验完整交付流程。"}')
 ON CONFLICT (id) DO UPDATE SET payload = EXCLUDED.payload`)
	run("057_loop_terminology.sql")
	if got := one(`SELECT name || '|' || (payload #>> '{Workflow,name}') FROM generic_templates WHERE id = 'generic-backend-delivery'`); got != "通用后端交付 LOOP|通用后端交付 LOOP" {
		t.Fatalf("template name = %q", got)
	}
	if got := one(`SELECT payload->>'description' FROM projects WHERE id = 'welcome'`); !strings.Contains(got, "选择 LOOP") {
		t.Fatalf("welcome description = %q", got)
	}
	run("058_product_delivery_review_rework.sql")
	if got := one(`SELECT (payload #>> '{Workflow,nodes,2,rejectTo}') || (payload #>> '{Workflow,nodes,2,maxReworks}') FROM generic_templates WHERE id = 'generic-product-delivery'`); got != "design2" {
		t.Fatalf("product review rework = %q", got)
	}

	exec(`DELETE FROM notification_bots WHERE id = 'v043-bot';
INSERT INTO notification_bots (id, project_id, payload) VALUES ('v043-bot', 'p', '{"channel":"wecom","botId":"wx-1","enabled":true,"interactionEnabled":true}')`)
	run("048_enterprise_im_channels.sql")
	run("049_bot_binding_ownership.sql")
	if got := one(`SELECT channel || '|' || external_app_id || '|' || config_version::text || '|' || (receive_slot IS NOT NULL)::text FROM notification_bots WHERE id = 'v043-bot'`); got != "wecom|wx-1|1|true" {
		t.Fatalf("bot backfill = %q", got)
	}
}

// The PostgreSQL DDL counterparts of upstream main's 047–050 (fork 061–064)
// run twice on the AutoMigrate schema: every statement is a no-op there, so
// the scripts and the gorm models describe the same tables.
func TestPostgresUpstreamMainDDLMigrations(t *testing.T) {
	if strings.TrimSpace(os.Getenv("AGENTFLOW_TEST_PG_DSN")) == "" {
		t.Skip("AGENTFLOW_TEST_PG_DSN not set")
	}
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"061_knowledge_connectors.sql", "062_knowledge_usage_counts.sql", "063_knowledge_usage_events.sql", "064_user_disabled.sql",
		"065_api_tokens_sealed_token.sql", "066_preview_site_backends.sql", "067_runner_display_name.sql"} {
		raw, err := os.ReadFile(pgMigrations + name)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := db.Exec(string(raw)); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
	}
	var n int
	if err := s.DB.Raw(`SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND ((table_name = 'users' AND column_name IN ('disabled_at', 'disabled_by')) OR (table_name = 'knowledge_document_usage_counts' AND column_name = 'cited_count') OR (table_name = 'knowledge_connectors' AND column_name = 'config_json' AND data_type = 'jsonb') OR (table_name = 'api_tokens' AND column_name = 'sealed_token') OR (table_name = 'run_previews' AND column_name = 'site_backends') OR (table_name = 'runners' AND column_name = 'display_name'))`).Row().Scan(&n); err != nil || n != 7 {
		t.Fatalf("columns = %d, %v; want 7", n, err)
	}
}
