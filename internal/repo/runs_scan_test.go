package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestRecoverableRunsFiltersAndAvoidsNPlusOne(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Now().UTC()
	alignWF := domain.WorkflowDefinition{
		ID:    domain.BaselineAlignWorkflowID,
		Nodes: []domain.WorkflowNode{{ID: "approve", Type: "approval"}},
	}
	normalWF := domain.WorkflowDefinition{
		ID:    "wf-normal",
		Nodes: []domain.WorkflowNode{{ID: "work", Type: "agent"}},
	}
	groupWF := domain.WorkflowDefinition{
		ID:                "wf-group",
		CollaborationMode: "group",
	}

	seed := []domain.Run{
		{
			ID: "run-running", WorkflowID: normalWF.ID, WorkflowSnapshot: normalWF, Status: "running",
			CreatedAt: now.Add(-5 * time.Minute), UpdatedAt: now,
			Nodes:     map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "running"}},
			Artifacts: []domain.Artifact{{ID: "art-1", Name: "report", Path: "report.md", Content: "body"}},
		},
		{
			ID: "run-waiting-normal", WorkflowID: normalWF.ID, WorkflowSnapshot: normalWF, Status: "waiting",
			CreatedAt: now.Add(-4 * time.Minute), UpdatedAt: now,
			Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "waiting_approval"}},
		},
		{
			ID: "run-waiting-align", WorkflowID: alignWF.ID, WorkflowSnapshot: alignWF, Status: "waiting",
			CreatedAt: now.Add(-3 * time.Minute), UpdatedAt: now,
			Nodes: map[string]*domain.NodeRun{"approve": {NodeID: "approve", Status: "waiting_approval"}},
		},
		{
			ID: "run-workspace", Kind: domain.RunKindWorkspace, WorkflowID: domain.ConversationWorkspaceWorkflowID, Status: "running",
			CreatedAt: now.Add(-2 * time.Minute), UpdatedAt: now,
			Nodes: map[string]*domain.NodeRun{},
		},
		{
			ID: "run-group", WorkflowID: groupWF.ID, WorkflowSnapshot: groupWF, Status: "running",
			CreatedAt: now.Add(-time.Minute), UpdatedAt: now,
			Nodes: map[string]*domain.NodeRun{},
		},
		{ID: "run-queued", WorkflowID: normalWF.ID, WorkflowSnapshot: normalWF, Status: "queued", CreatedAt: now, UpdatedAt: now},
		{ID: "run-succeeded", WorkflowID: normalWF.ID, WorkflowSnapshot: normalWF, Status: "succeeded", CreatedAt: now, UpdatedAt: now},
		{ID: "run-failed", WorkflowID: normalWF.ID, WorkflowSnapshot: normalWF, Status: "failed", CreatedAt: now, UpdatedAt: now},
		{ID: "run-cancelled", WorkflowID: normalWF.ID, WorkflowSnapshot: normalWF, Status: "cancelled", CreatedAt: now, UpdatedAt: now},
	}
	for _, run := range seed {
		if err := s.PutRun(run); err != nil {
			t.Fatalf("PutRun %s: %v", run.ID, err)
		}
	}

	var queries []string
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:count_recoverable_queries", func(tx *gorm.DB) {
		queries = append(queries, tx.Statement.Table)
	}); err != nil {
		t.Fatal(err)
	}

	got := s.RecoverableRuns()
	byID := make(map[string]domain.Run, len(got))
	for _, r := range got {
		byID[r.ID] = r
	}
	if len(got) != 3 {
		t.Fatalf("RecoverableRuns len = %d, want 3 (%v)", len(got), got)
	}
	for _, expected := range []string{"run-running", "run-waiting-normal", "run-waiting-align"} {
		if _, ok := byID[expected]; !ok {
			t.Fatalf("missing expected run %s in %v", expected, byID)
		}
	}
	if alignNode := byID["run-waiting-align"].Nodes["approve"]; alignNode == nil || alignNode.Status != "waiting_approval" {
		t.Fatalf("align waiting run did not hydrate approval node status: %+v", byID["run-waiting-align"].Nodes)
	}
	if len(byID["run-running"].Artifacts) != 0 {
		t.Fatalf("RecoverableRuns should not hydrate artifacts: %+v", byID["run-running"].Artifacts)
	}
	// Expect exactly 1 query on runs and 1 batched query on run_nodes (zero on run_artifacts).
	if len(queries) != 2 {
		t.Fatalf("expected 2 batched queries (runs + run_nodes), got %d: %v", len(queries), queries)
	}
	for _, table := range queries {
		if table == "run_artifacts" {
			t.Fatalf("unexpected query on run_artifacts: %v", queries)
		}
	}
}

func TestRecoverableRunsSingleQueryWithoutAlignWaiting(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	for _, id := range []string{"done-1", "done-2", "done-3"} {
		if err := s.PutRun(domain.Run{ID: id, WorkflowID: "wf", Status: "succeeded", Nodes: map[string]*domain.NodeRun{"n": {NodeID: "n", Status: "succeeded"}}}); err != nil {
			t.Fatal(err)
		}
	}
	var queryCount int
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:count_idle_queries", func(_ *gorm.DB) {
		queryCount++
	}); err != nil {
		t.Fatal(err)
	}
	got := s.RecoverableRuns()
	if len(got) != 0 {
		t.Fatalf("expected 0 recoverable runs, got %d", len(got))
	}
	if queryCount != 1 {
		t.Fatalf("expected single query when no align waiting runs exist, got %d", queryCount)
	}
}

func TestActiveWorkflowRunsAndCleanupFilters(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	cleaned := time.Now().UTC()
	runs := []domain.Run{
		{ID: "wf-a-run", CreatedAt: cleaned.Add(-time.Hour), WorkflowID: "wf-a", Status: "running"},
		{ID: "wf-a-wait", CreatedAt: cleaned, WorkflowID: "wf-a", Status: "waiting"},
		{ID: "wf-a-queued", WorkflowID: "wf-a", Status: "queued"},
		{ID: "wf-a-done", WorkflowID: "wf-a", Status: "succeeded"},
		{ID: "wf-b-run", WorkflowID: "wf-b", Status: "running"},
		{ID: "term-succ-uncleaned", WorkflowID: "wf-x", Status: "succeeded"},
		{ID: "term-succ-cleaned", WorkflowID: "wf-x", Status: "succeeded", WorkspaceCleanedAt: cleaned},
		{ID: "term-canc-uncleaned", WorkflowID: "wf-x", Status: "cancelled"},
		{ID: "term-canc-cleaned", WorkflowID: "wf-x", Status: "cancelled", WorkspaceCleanedAt: cleaned},
		{ID: "term-fail-uncleaned", WorkflowID: "wf-x", Status: "failed"},
	}
	for _, r := range runs {
		if err := s.PutRun(r); err != nil {
			t.Fatalf("PutRun %s: %v", r.ID, err)
		}
	}

	activeA := s.ActiveWorkflowRuns("wf-a")
	if len(activeA) != 2 {
		t.Fatalf("ActiveWorkflowRuns(wf-a) len = %d, want 2 (%v)", len(activeA), activeA)
	}
	if activeA[0].ID != "wf-a-wait" {
		t.Fatalf("expected newest active run first, got %s", activeA[0].ID)
	}
	gotActive := map[string]bool{}
	for _, r := range activeA {
		gotActive[r.ID] = true
	}
	if !gotActive["wf-a-run"] || !gotActive["wf-a-wait"] {
		t.Fatalf("unexpected ActiveWorkflowRuns(wf-a): %v", gotActive)
	}

	uncleaned := s.TerminalWorkspaceCleanupRuns()
	gotCleanup := map[string]bool{}
	for _, r := range uncleaned {
		gotCleanup[r.ID] = true
	}
	if len(uncleaned) != 3 || !gotCleanup["wf-a-done"] || !gotCleanup["term-succ-uncleaned"] || !gotCleanup["term-canc-uncleaned"] {
		t.Fatalf("TerminalWorkspaceCleanupRuns returned %v, want only uncleaned succeeded/cancelled", gotCleanup)
	}

	tasks := []domain.RunnerTask{
		{ID: "rt-cleanup-r1", RunnerID: "runner-1", Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, RunID: "r1", Status: domain.RunnerTaskFailed},
		{ID: "rt-cleanup-r2", RunnerID: "runner-1", Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, RunID: "r2", Status: domain.RunnerTaskCanceled},
		{ID: "rt-cleanup-r3", RunnerID: "runner-1", Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, RunID: "r3", Status: domain.RunnerTaskSuccess},
		{ID: "rt-node-r4", RunnerID: "runner-1", Provider: "codex", RunID: "r4", Status: domain.RunnerTaskFailed},
	}
	for _, task := range tasks {
		if err := s.PutRunnerTask(task); err != nil {
			t.Fatalf("PutRunnerTask %s: %v", task.ID, err)
		}
	}
	failedCleanup := s.FailedRunnerCleanupRunIDs()
	gotFailed := map[string]bool{}
	for _, id := range failedCleanup {
		gotFailed[id] = true
	}
	if len(failedCleanup) != 2 || !gotFailed["r1"] || !gotFailed["r2"] {
		t.Fatalf("FailedRunnerCleanupRunIDs = %v, want r1 and r2", failedCleanup)
	}
}

func TestRunSummariesOrderEqualTimestampsByID(t *testing.T) {
	t.Parallel()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	when := time.Now().UTC().Truncate(time.Second)
	for _, id := range []string{"first", "third", "second"} {
		if err := s.PutRun(domain.Run{ID: id, Status: "succeeded", CreatedAt: when}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.RunSummaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != "third" || got[1].ID != "second" || got[2].ID != "first" {
		t.Fatalf("wrong order for tied timestamps: %v", got)
	}
}
