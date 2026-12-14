package repo

import (
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// TestMySQLAnalyticsCountsExplicitToolSuccess reproduces the MySQL/MariaDB
// behaviour where a CASE expression returning a JSON boolean is materialised
// as the string "true"/"false" and SUM() casts it to 0. Every tool result that
// carried an explicit tool.success=true was therefore reported as a failure:
// the observability dashboard showed a ~52% (or 0%) tool success rate for runs
// whose tools all succeeded. It runs on the disposable local MySQL from
// `make test-mysql` through AGENTFLOW_TEST_MYSQL_DSN.
func TestMySQLAnalyticsCountsExplicitToolSuccess(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	store, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const (
		projectID = "mysql-tool-ok-project"
		issueID   = "mysql-tool-ok-issue"
		runID     = "mysql-tool-ok-run"
	)
	t.Cleanup(func() {
		store.DB.Exec("DELETE FROM run_telemetry WHERE run_id = ?", runID)
		store.DB.Exec("DELETE FROM runs WHERE id = ?", runID)
		_ = store.DeleteIssue(issueID)
	})

	if err := store.PutIssue(domain.Issue{ID: issueID, ProjectID: projectID, Title: "tool success", Status: "done"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	ok := true
	workflow := domain.WorkflowDefinition{ID: "mysql-tool-ok-workflow", Name: "tool success", Nodes: []domain.WorkflowNode{{ID: "work", Name: "work"}}}
	run := domain.Run{
		ID: runID, WorkflowID: workflow.ID, WorkflowSnapshot: workflow, Status: "succeeded",
		ExecutionContext: domain.TelemetryContext{ProjectID: projectID, IssueID: issueID, TaskID: "mysql-tool-ok-task"},
		Nodes:            map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "succeeded", StartedAt: now, FinishedAt: now.Add(time.Minute)}},
		CreatedAt:        now, UpdatedAt: now.Add(time.Minute),
		Telemetry: []domain.TelemetryEvent{
			// Hooks report a finish without an explicit success flag; the level
			// decides the outcome.
			{ID: "mysql-tool-hook", RunID: runID, NodeID: "work", Sequence: 1, Category: "tool", Name: "tool.call", Phase: "finish", Level: "info"},
			// Stream adapters report the explicit JSON boolean.
			{ID: "mysql-tool-stream", RunID: runID, NodeID: "work", Sequence: 2, Category: "tool", Name: "tool.call", Phase: "finish", Tool: &domain.ToolObservation{Success: &ok}},
		},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}

	got := store.Analytics(domain.AnalyticsFilter{ProjectID: projectID, Scope: "overview"})
	if got.Demo.ToolCallsSucceeded != 2 || got.Demo.ToolCallsFailed != 0 {
		t.Fatalf("tool outcomes = %d succeeded / %d failed, want 2 / 0: every finish without an error level or with success=true is a success", got.Demo.ToolCallsSucceeded, got.Demo.ToolCallsFailed)
	}
	if len(got.RunTraces) != 1 {
		t.Fatalf("run traces = %d, want 1", len(got.RunTraces))
	}
	trace := got.RunTraces[0]
	if trace.ToolCallsSucceeded != 2 || trace.ToolCallsFailed != 0 {
		t.Fatalf("trace tool outcomes = %d / %d, want 2 / 0", trace.ToolCallsSucceeded, trace.ToolCallsFailed)
	}
}
