package engine

import (
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"gorm.io/gorm"
)

func TestCheckpointSweepSkipsSettledHistory(t *testing.T) {
	e, s := newRecoveryEngine(t)
	now := time.Now().UTC()
	for _, id := range []string{"old", "succeeded", "cancelled", "live", "restoring"} {
		run := domain.Run{ID: id, Status: "failed", AdmissionState: "released", UpdatedAt: now, WorkspaceCleanedAt: now}
		if id == "succeeded" || id == "cancelled" {
			run.Status = id
		}
		if id == "live" {
			run.WorkspaceCleanedAt = time.Time{}
			run.Status = "running"
		}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		cp := repo.WorkspaceCheckpoint{RunID: id, LastUsedAt: now, SavedAt: &now}
		if id == "restoring" {
			until := now.Add(time.Minute)
			cp.LeaseUntil = &until
		}
		if err := s.DB.Create(&cp).Error; err != nil {
			t.Fatal(err)
		}
	}

	var nodeQueries int
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:count_checkpoint_reads", func(tx *gorm.DB) {
		if tx.Statement.Table == "run_nodes" || tx.Statement.Table == "run_events" || tx.Statement.Table == "run_artifacts" {
			nodeQueries++
		}
	}); err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	if nodeQueries != 1 {
		t.Fatalf("loaded nodes %d times, want only the live checkpoint", nodeQueries)
	}
	nodeQueries = 0
	live := e.liveSandboxRunIDs()
	if !slices.Contains(live, "live") || !slices.Contains(live, "restoring") || slices.Contains(live, "old") || slices.Contains(live, "succeeded") || slices.Contains(live, "cancelled") || nodeQueries != 0 {
		t.Fatalf("live IDs %v, node queries %d", live, nodeQueries)
	}
}

func TestCheckpointSweepRetriesMissingAndFailedRunnerCleanup(t *testing.T) {
	e, s := newRecoveryEngine(t)
	now := time.Now().UTC()
	if err := s.PutRunner(domain.Runner{ID: "worker", Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"missing", "failed", "done"} {
		run := domain.Run{ID: id, Status: "failed", UpdatedAt: now, WorkspaceCleanedAt: now, AdmissionState: "released",
			ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: "worker"}}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Create(&repo.WorkspaceCheckpoint{RunID: id, LastUsedAt: now, SavedAt: &now}).Error; err != nil {
			t.Fatal(err)
		}
		if id != "missing" {
			status := domain.RunnerTaskSuccess
			if id == "failed" {
				status = domain.RunnerTaskFailed
			}
			if err := s.PutRunnerTask(domain.RunnerTask{ID: "rt-cleanup-" + id, RunnerID: "worker", Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, RunID: id, Status: status}); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.reconcileTerminalWorkspaceCleanup()
	for _, id := range []string{"missing", "failed", "done"} {
		if run, ok := s.RunState(id); !ok || run.WorkspaceCleanedAt.IsZero() != (id != "done") {
			t.Errorf("%s cleanup marker = %v, found = %v", id, run.WorkspaceCleanedAt, ok)
		}
	}
}

func TestCleanedTerminalCheckpointsDoNotLoadNodes(t *testing.T) {
	e, s := newRecoveryEngine(t)
	now := time.Now().UTC()
	for _, status := range []string{"succeeded", "cancelled"} {
		if err := s.PutRun(domain.Run{ID: status, Status: status, WorkspaceCleanedAt: now, AdmissionState: "released"}); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Create(&repo.WorkspaceCheckpoint{RunID: status, LastUsedAt: now, SavedAt: &now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:no_terminal_detail_reads", func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "run_nodes", "run_events", "run_artifacts":
			t.Errorf("unexpected detail read: %s", tx.Statement.Table)
		}
	}); err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	if ids := e.liveSandboxRunIDs(); len(ids) != 0 {
		t.Fatalf("cleaned terminal checkpoints remain live: %v", ids)
	}
}
