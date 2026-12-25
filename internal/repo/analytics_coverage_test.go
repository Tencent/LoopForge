package repo

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
	"github.com/go-sql-driver/mysql"
)

func TestMissingCoverageColumn(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&mysql.MySQLError{Number: 1054, Message: "Unknown column 'adapter' in 'field list'"}, "run_telemetry.adapter"},
		{fmt.Errorf("coverage: %w", &mysql.MySQLError{Number: 1054, Message: "Unknown column 'level' in 'field list'"}), "run_logs.level"},
		{&mysql.MySQLError{Number: 1054, Message: "Unknown column 'run_id' in 'where clause'"}, ""},
		{&mysql.MySQLError{Number: 1054, Message: "Unknown column 'adapter_id' in 'field list'"}, ""},
		{&mysql.MySQLError{Number: 1142, Message: "Access denied for 'adapter'"}, ""},
		{errors.New("Unknown column 'adapter'"), ""},
	} {
		if got := missingCoverageColumn(tc.err); got != tc.want {
			t.Errorf("missingCoverageColumn(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestMySQLAnalyticsMissingGeneratedColumns(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Keep parallel queries on the same pooled connection so temporary tables
	// shadow the real ones even on a database that already has migration 001.
	pool, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	exec := func(sql string) {
		t.Helper()
		if err := s.DB.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	runs := []domain.Run{{ID: "coverage-test", Status: "succeeded", CreatedAt: time.Now()}}
	check := func(want string) domain.AnalyticsCoverage {
		t.Helper()
		got := s.analyticsWithRuns(domain.AnalyticsFilter{Origin: "internal"}, runs)
		if len(got.DataErrors) != 0 || got.Summary.TotalRuns != 1 || got.Coverage.MissingGeneratedColumn != want {
			t.Fatalf("want missing column %q, got coverage=%+v runs=%d errors=%v", want, got.Coverage, got.Summary.TotalRuns, got.DataErrors)
		}
		return got.Coverage
	}
	exec("CREATE TEMPORARY TABLE run_telemetry (run_id VARCHAR(64), payload JSON)")
	exec("CREATE TEMPORARY TABLE run_logs (run_id VARCHAR(64), payload JSON)")
	check("run_telemetry.adapter")
	exec("DROP TEMPORARY TABLE run_telemetry")
	exec("CREATE TEMPORARY TABLE run_telemetry AS SELECT 'coverage-test' AS run_id, '{}' AS payload, 'live' AS adapter")
	check("run_logs.level")
	exec("DROP TEMPORARY TABLE run_logs")
	exec("CREATE TEMPORARY TABLE run_logs AS SELECT 'coverage-test' AS run_id, 'warn' AS level")
	if got := check(""); got.AdapterEvents["live"] != 1 || got.LogLevels["warn"] != 1 {
		t.Fatalf("coverage did not recover: %+v", got)
	}
}
