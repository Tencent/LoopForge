package repo

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestWorkspaceSweepKeepsHotSetIndependentOfHistory(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	now := time.Now().UTC()
	for i := 0; i < 2*cleanupAuditPageSize+1; i++ {
		row := runRow{ID: fmt.Sprintf("history-%03d", i), Status: "succeeded", WorkspaceCleaned: &now, AdmissionState: "released", Input: strings.Repeat("x", 8192), ExecutionContext: []byte(`{"executionRunnerId":"worker"}`)}
		if err := s.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []runRow{{ID: "new", Status: "succeeded"}, {ID: "cancel", Status: "cancelled"}, {ID: "idle", Status: "waiting"}, {ID: "active", Status: "running"}, {ID: "retry", Status: "failed"}} {
		if err := s.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"idle", "history-001"} {
		if err := s.DB.Create(&WorkspaceCheckpoint{RunID: id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if !s.DB.Migrator().HasIndex(&runRow{}, "idx_runs_cleanup_status") {
		t.Fatal("missing workspace cleanup index")
	}
	pending := s.PendingWorkspaceCleanupIDs()
	slices.Sort(pending)
	if !slices.Equal(pending, []string{"cancel", "idle", "new"}) {
		t.Fatalf("pending=%v", pending)
	}
	if rows := s.UnclaimedSuccessfulRuns(); len(rows) != 1 || rows[0].ID != "new" {
		t.Fatal("preview recovery revisited settled runs")
	}
	seen := map[string]bool{}
	cursor := ""
	for i := 0; i < 4; i++ {
		page, next, err := s.CleanupAuditPage(cursor)
		if err != nil || len(page) == 0 || len(page) > cleanupAuditPageSize {
			t.Fatalf("page %d: %d rows %v", i, len(page), err)
		}
		for _, r := range page {
			if seen[r.ID] || r.WorkspaceCleanedAt.IsZero() || r.Input != "" || r.ExecutionContext.ExecutionRunnerID != "worker" {
				t.Fatalf("invalid history projection for %s", r.ID)
			}
			seen[r.ID] = true
		}
		cursor = next
		if next == "" {
			break
		}
	}
	if cursor != "" || len(seen) != 65 {
		t.Fatalf("cursor %s, history rows %d", cursor, len(seen))
	}
	for _, id := range []string{"history-064", "retry"} {
		if err := s.PutRunnerTask(domain.RunnerTask{ID: "rt-cleanup-" + id, RunID: id, RunnerID: "worker", Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, Status: domain.RunnerTaskFailed}); err != nil {
			t.Fatal(err)
		}
	}
	failed := s.FailedRunnerCleanupRuns()
	if len(failed) != 1 || failed[0].ID != "history-064" {
		t.Fatalf("failed cleanup tasks did not bypass audit pagination: %+v", failed)
	}
}
