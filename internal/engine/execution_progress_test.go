package engine

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func observationEngine(t *testing.T) (*Engine, *repo.Store, domain.Run) {
	t.Helper()
	e, s := newRecoveryEngine(t)
	r := domain.Run{ID: "burst", Status: "running", WorkflowID: "wf", Generation: 3, Nodes: map[string]*domain.NodeRun{
		"a": {NodeID: "a", Status: "running", Attempt: 2, SandboxID: "one"},
		"b": {NodeID: "b", Status: "running", Attempt: 1, SandboxID: "two"},
	}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	return e, s, r
}

func TestExecutionProgressBatch(t *testing.T) {
	t.Parallel()
	e, s, r := observationEngine(t)
	for _, task := range []domain.Task{{ID: "old", RunID: r.ID}, {ID: "current", RunID: r.ID}, {ID: "other", RunID: "other"}} {
		if err := s.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	// Give timestamps that differ only inside a storage second.
	for id, stamp := range map[string]string{"old": "2020-01-01T00:00:00.000001Z", "current": "2020-01-01T00:00:00.000002Z"} {
		if err := s.DB.Exec("UPDATE tasks SET payload=json_set(payload,'$.createdAt',?) WHERE id=?", stamp, id).Error; err != nil {
			t.Fatal(err)
		}
	}
	reads, writes := map[string]int{}, map[string]int{}
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:reads", func(tx *gorm.DB) {
		reads[tx.Statement.Table]++
		if tx.Statement.Table == "tasks" && !strings.Contains(tx.Statement.SQL.String(), "run_id") {
			t.Error("loaded unrelated tasks")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Callback().Create().After("gorm:create").Register("test:writes", func(tx *gorm.DB) { writes[tx.Statement.Table]++ }); err != nil {
		t.Fatal(err)
	}
	sink := e.executionSink(r.ID, "a", r.Generation, 2)
	for i := range 201 {
		sink(domain.TelemetryEvent{Category: "process", Name: "process.stdout", Message: fmt.Sprint(i), SessionID: fmt.Sprint("session-", i), ParentID: fmt.Sprint("parent-", i)})
	}
	if reads["runs"] != 0 || reads["tasks"] != 0 {
		t.Fatalf("per-event lookup: %v", reads)
	}
	e.flushAllObservations()
	if reads["run_events"] != 0 || reads["run_artifacts"] != 0 || writes["run_nodes"] != 1 {
		t.Fatalf("observation flush touched unrelated history or nodes: reads %v, writes %v", reads, writes)
	}
	if reads["tasks"] != 1 || reads["run_logs"] != 0 || reads["run_telemetry"] != 0 || writes["run_logs"] != 3 || writes["run_telemetry"] != 3 {
		t.Fatalf("reads %v, writes %v", reads, writes)
	}
	logs, err := s.DumpRunLogs(r.ID, "a")
	if err != nil || len(logs) != 201 {
		t.Fatalf("got %d logs: %v", len(logs), err)
	}
	for i, record := range logs {
		ctx := record.Context
		if record.Sequence != int64(i+1) || record.Body != fmt.Sprint(i) || ctx.TaskID != "current" || ctx.Attempt != 2 || ctx.SandboxID != "one" || ctx.SessionID != fmt.Sprint("session-", i) || ctx.ParentSpanID != fmt.Sprint("parent-", i) {
			t.Fatalf("bad log at %d: %+v", i, record)
		}
	}
}

func TestExecutionProgressRejectsStaleAttemptAndGeneration(t *testing.T) {
	t.Parallel()
	e, s, r := observationEngine(t)
	ghost := domain.TelemetryEvent{Category: "tool", Name: "tool.call", Phase: "finish", Message: "stale", SessionID: "stale"}
	before, _ := s.Run(r.ID)
	e.executionSink(r.ID, "a", r.Generation-1, 2)(ghost)
	e.executionSink(r.ID, "a", r.Generation, 1)(ghost)
	e.executionSink(r.ID, "missing", r.Generation, 1)(ghost)
	e.flushAllObservations()
	if got, _ := s.Run(r.ID); got.Revision != before.Revision || got.ToolCalls != 0 || got.TelemetrySequence != 0 || got.Nodes["a"].SessionID != "" {
		t.Fatalf("stale progress updated revision %d", got.Revision)
	}
	current := e.executionSink(r.ID, "a", r.Generation, 2)
	current(ghost)
	before.Status = "failed"
	if err := s.PutRun(before); err != nil {
		t.Fatal(err)
	}
	e.observe(r.ID, "a", domain.TelemetryEvent{Name: "sandbox.closed", Message: "done"})
	e.flushAllObservations()
	got, _ := s.Run(r.ID)
	if got.Status != "failed" || got.ToolCalls != 0 || len(got.Telemetry) != 1 || got.Telemetry[0].Name != "sandbox.closed" {
		t.Fatalf("terminal events %+v", got.Telemetry)
	}
}

func TestExecutionProgressRollbackAndReplay(t *testing.T) {
	t.Parallel()
	e, s, r := observationEngine(t)
	fail := true
	if err := s.DB.Callback().Create().Before("gorm:create").Register("test:rollback-progress", func(tx *gorm.DB) {
		if tx.Statement.Table == "run_logs" && fail {
			tx.AddError(&mysql.MySQLError{Number: 1213, Message: "injected"})
		}
	}); err != nil {
		t.Fatal(err)
	}
	a, b := e.executionSink(r.ID, "a", r.Generation, 2), e.executionSink(r.ID, "b", r.Generation, 1)
	event := domain.TelemetryEvent{ID: "stable", Category: "process", Name: "process.stdout", Message: "one"}
	a(event)
	if err := e.updateRunErr(r.ID, nil); runWriteLockErrorCode(err) != 1213 {
		t.Fatalf("expected deadlock, got %v", err)
	}
	fail = false
	if got, _ := s.Run(r.ID); got.LogSequence != 0 || len(got.Telemetry) != 0 || e.obsLoad[r.ID].count != 1 {
		t.Fatal("lost or partially committed batch")
	}
	b(domain.TelemetryEvent{Category: "process", Name: "process.stdout", Message: "two"})
	e.flushAllObservations()
	a(event)
	e.flushAllObservations()
	got, _ := s.Run(r.ID)
	if got.LogSequence != 2 || len(got.Telemetry) != 2 || got.Telemetry[0].ID != "stable" || got.Telemetry[1].Context.SandboxID != "two" || len(e.obsLoad) != 0 {
		t.Fatalf("incorrect replay: %+v", got.Telemetry)
	}
}

func TestExecutionProgressConcurrentBurstAndSubscription(t *testing.T) {
	t.Parallel()
	e, s, r := observationEngine(t)
	a := e.executionSink(r.ID, "a", r.Generation, 2)
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Go(func() {
			for i := range 300 {
				a(domain.TelemetryEvent{Category: "process", Name: "process.stdout", Message: fmt.Sprint(worker, "/", i)})
			}
		})
	}
	wg.Wait()
	if pending := len(e.obsPending); pending >= 512 {
		t.Fatalf("backlog=%d", pending)
	}
	e.flushAllObservations()
	logs, err := s.DumpRunLogs(r.ID, "a")
	if err != nil || len(logs) != 1200 {
		t.Fatalf("logs=%d err=%v", len(logs), err)
	}
	seen := make(map[string]bool)
	for i, l := range logs {
		if seen[l.Body] || l.Sequence != int64(i+1) {
			t.Fatalf("bad log at %d", i)
		}
		seen[l.Body] = true
	}
	updates, cancel, err := e.Subscribe(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if got := <-updates; got.LogSequence != 1200 || len(got.Logs) != 80 {
		t.Fatal("initial subscription lost history")
	}
	a(domain.TelemetryEvent{Category: "process", Name: "process.stdout", Message: "last"})
	e.flushAllObservations()
	select {
	case got := <-updates:
		if got.LogSequence != 1201 || len(got.Logs) != 80 || got.Logs[79].Body != "last" {
			t.Fatal("missing final event")
		}
	case <-time.After(time.Second):
		t.Fatal("no subscription update")
	}
}

func TestObservationReadFailureRestoresFrozenBatch(t *testing.T) {
	t.Parallel()
	e, s, r := observationEngine(t)
	r.Events = []domain.RunEvent{{ID: "history", Type: "run.started", Message: "keep"}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	a := e.executionSink(r.ID, "a", r.Generation, 2)
	b := e.executionSink(r.ID, "b", r.Generation, 1)
	first := true
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:fail-node-read", func(tx *gorm.DB) {
		if first && tx.Statement.Table == "run_nodes" {
			first = false
			b(domain.TelemetryEvent{Category: "process", Name: "process.stdout", Message: "two"})
			tx.AddError(fmt.Errorf("read failed"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	a(domain.TelemetryEvent{Category: "process", Name: "process.stdout", Message: "one"})
	e.flushRunObservations(r.ID)
	if first || e.obsLoad[r.ID].count != 2 {
		t.Fatal("lost pending data on a failed read")
	}
	e.flushRunObservations(r.ID)
	got, ok := s.Run(r.ID)
	if !ok || len(got.Logs) != 2 || got.Logs[0].Body != "one" || got.Logs[1].Body != "two" ||
		got.Logs[1].Context.SandboxID != "two" || len(got.Events) != 1 || got.Events[0].Message != "keep" {
		t.Fatal("flush lost history or changed batch order")
	}
}
