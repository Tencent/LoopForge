package repo

import (
	"fmt"
	"os"
	"testing"
)

// Exercise missing, partially migrated and fully migrated schemas without
// changing the database's real tables, even if migration 001 is installed.
func TestMySQLObservationColumns(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("local MySQL DSN not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pool, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	exec := func(query string) {
		t.Helper()
		if err := s.DB.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMPORARY TABLE runs (id VARCHAR(64),telemetry_sequence BIGINT)")
	exec("INSERT INTO runs VALUES ('r0',3)")
	exec("CREATE TEMPORARY TABLE run_telemetry (run_id VARCHAR(64),seq BIGINT,payload JSON)")
	exec("CREATE TEMPORARY TABLE run_logs (run_id VARCHAR(64),seq BIGINT,payload JSON)")
	exec(`INSERT INTO run_telemetry VALUES
 ('r0',1,'{"sequence":1,"nodeId":"a","source":{"adapter":"codebuddy-hooks-v1"}}'),
 ('r0',2,'{"sequence":2,"nodeId":"b","source":{"adapter":"codebuddy-hooks-v1"}}'),
 ('r0',3,'{"sequence":3,"nodeId":"a","source":{"adapter":"cli"}}'),
 ('r500',1,'{}'),('other',1,'{}')`)
	exec(`INSERT INTO run_logs VALUES ('r0',1,'{"level":"warn"}'),('r500',1,'{"level":"warn"}'),('r500',2,'{}')`)
	var ids []string
	for i := 0; i <= 500; i++ {
		ids = append(ids, fmt.Sprintf("r%d", i))
	}
	check := func(stage string) {
		t.Helper()
		page, err := s.QueryRunTelemetry("r0", "a", "hooks", 0, 0, false, false, 10)
		if err != nil || len(page.Events) != 1 || page.Events[0].Sequence != 1 {
			t.Errorf("%s: hooks=%v err=%v", stage, page, err)
		}
		adapters, levels, err := queryAnalyticsCoverage(s.DB, ids)
		if err != nil || adapters["codebuddy-hooks-v1"] != 2 || adapters["unknown"] != 1 || adapters["cli"] != 1 || levels["warn"] != 2 || levels["info"] != 1 {
			t.Errorf("%s: adapters=%v levels=%v err=%v", stage, adapters, levels, err)
		}
	}
	check("missing both")
	exec(`ALTER TABLE run_telemetry ADD COLUMN adapter VARCHAR(255) GENERATED ALWAYS AS (COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.source.adapter')),''),'unknown')) STORED`)
	check("missing level")
	exec(`ALTER TABLE run_logs ADD COLUMN level VARCHAR(32) GENERATED ALWAYS AS (COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.level')),''),'info')) STORED`)
	check("both installed")
}
