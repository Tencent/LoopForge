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
	for _, id := range []string{"old", "live", "restoring"} {
		run := domain.Run{ID: id, Status: "failed", AdmissionState: "released", UpdatedAt: now, WorkspaceCleanedAt: now}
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
		if tx.Statement.Table == "run_nodes" {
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
	if !slices.Contains(live, "live") || !slices.Contains(live, "restoring") || slices.Contains(live, "old") || nodeQueries != 0 {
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
