package repo

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm/logger"
)

func TestCheckpointSweepProjectsOnlyCandidates(t *testing.T) {
	s := queryTestStore(t)
	now := time.Now().UTC()
	prefix := fmt.Sprintf("sweep-%d-", now.UnixNano())
	worker := prefix + "runner"
	if err := s.PutRunner(domain.Runner{ID: worker, Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.DB.Where("id LIKE ?", "rt-cleanup-"+prefix+"%").Delete(&runnerTaskRow{})
		s.DB.Where("run_id LIKE ?", prefix+"%").Delete(&WorkspaceCheckpoint{})
		s.DB.Where("id LIKE ?", prefix+"%").Delete(&runRow{})
		s.DB.Where("id = ?", worker).Delete(&runnerRow{})
	})
	for _, name := range []string{"active", "cleaned", "missing", "done", "retry"} {
		run := domain.Run{ID: prefix + name, Status: "failed", AdmissionState: "released", WorkspaceCleanedAt: now}
		switch name {
		case "active":
			run.WorkspaceCleanedAt = time.Time{}
		case "cleaned":
			run.ExecutionContext.ExecutionMode = domain.ExecutionModeCloud
		default:
			run.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
			run.ExecutionContext.ExecutionRunnerID = worker
		}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Create(&WorkspaceCheckpoint{RunID: run.ID, LastUsedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
		if name == "done" || name == "retry" {
			status := domain.RunnerTaskSuccess
			if name == "retry" {
				status = domain.RunnerTaskCanceled
			}
			if err := s.PutRunnerTask(domain.RunnerTask{ID: "rt-cleanup-" + run.ID, RunnerID: worker, RunID: run.ID, Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, Status: status}); err != nil {
				t.Fatal(err)
			}
		}
	}
	recorder := &queryRecorder{Interface: logger.Default}
	s.DB.Logger = recorder
	ids := s.CheckpointWorkspaceRunIDs()
	if len(recorder.queries) != 1 || strings.Contains(recorder.queries[0], "SELECT *") {
		t.Fatalf("unexpected checkpoint inventory queries: %v", recorder.queries)
	}
	for _, name := range []string{"active", "cleaned", "missing", "done", "retry"} {
		if want := name != "cleaned" && name != "done"; slices.Contains(ids, prefix+name) != want {
			t.Errorf("candidate %q, want included=%t", name, want)
		}
	}
}

func TestLiveSandboxLookupDistinguishesFailureFromEmpty(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if ids := s.LiveSandboxRunIDs(); ids == nil || len(ids) != 0 {
		t.Fatalf("healthy empty lookup: %#v", ids)
	}
	if err := s.DB.Migrator().DropTable(&WorkspaceCheckpoint{}); err != nil {
		t.Fatal(err)
	}
	if ids := s.LiveSandboxRunIDs(); ids != nil {
		t.Fatalf("failed lookup: %#v", ids)
	}
}
