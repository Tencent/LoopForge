package repo

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestWriteRunArtifactsNormalizesLongIDAndMetadata(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	longID := "artifact-" + strings.Repeat("x", 100)
	longName := strings.Repeat("中文产物名称", 40)
	run := domain.Run{
		ID:         "run-long-artifact",
		WorkflowID: "wf-1",
		Status:     "running",
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
		Artifacts: []domain.Artifact{
			{
				ID:        longID,
				RunID:     "run-long-artifact",
				NodeID:    "node-1",
				Attempt:   1,
				Name:      longName,
				Path:      strings.Repeat("dir/", 200) + "file.md",
				MediaType: strings.Repeat("text/plain;", 30),
				Content:   "hello 🎉",
				Size:      int64(len("hello 🎉")),
				CreatedAt: time.Now().UTC(),
			},
		},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatalf("PutRun with oversized artifact metadata failed: %v", err)
	}
	got, ok := store.Run("run-long-artifact")
	if !ok {
		t.Fatal("expected run to be stored")
	}
	if len(got.Artifacts) != 1 {
		t.Fatalf("artifacts=%d, want 1", len(got.Artifacts))
	}
	if len(got.Artifacts[0].ID) > 64 {
		t.Fatalf("normalized ID len=%d > 64", len(got.Artifacts[0].ID))
	}
	if len(got.Artifacts[0].Name) > 128 {
		t.Fatalf("clipped Name len=%d > 128", len(got.Artifacts[0].Name))
	}
	if !needsUTF8MB4Table(runArtifactRow{}) {
		t.Fatal("expected runArtifactRow to be in needsUTF8MB4Table")
	}
}

func TestExpireRunnerTasksFailsQueuedTaskWhenRunnerOffline(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UTC()
	lastSeen := now.Add(-10 * time.Minute)
	runner := domain.Runner{
		ID:         "runner-offline-1",
		Name:       "offline-runner",
		Status:     domain.RunnerStatusOffline,
		LastSeenAt: &lastSeen,
		CreatedAt:  lastSeen,
		UpdatedAt:  lastSeen,
	}
	if err := store.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	execTask := domain.RunnerTask{
		ID:          "task-queued-exec",
		RunnerID:    runner.ID,
		Provider:    "codex",
		Status:      domain.RunnerTaskQueued,
		MaxAttempts: 1,
		CreatedAt:   now.Add(-5 * time.Minute),
		UpdatedAt:   now.Add(-5 * time.Minute),
	}
	cleanupTask := domain.RunnerTask{
		ID:          "task-queued-cleanup",
		RunnerID:    runner.ID,
		Provider:    "codex",
		Action:      domain.RunnerTaskActionCleanupRun,
		Status:      domain.RunnerTaskQueued,
		MaxAttempts: 1,
		CreatedAt:   now.Add(-5 * time.Minute),
		UpdatedAt:   now.Add(-5 * time.Minute),
	}
	if err := store.PutRunnerTask(execTask); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRunnerTask(cleanupTask); err != nil {
		t.Fatal(err)
	}
	// Backdate updated_at past the 2-minute offline grace period.
	past := now.Add(-5 * time.Minute)
	if err := store.DB.Table("runner_tasks").Where("id IN ?", []string{execTask.ID, cleanupTask.ID}).Update("updated_at", past).Error; err != nil {
		t.Fatal(err)
	}

	recovered, err := store.ExpireRunnerTasks(now)
	if err != nil {
		t.Fatalf("ExpireRunnerTasks failed: %v", err)
	}
	if len(recovered) != 1 || recovered[0].ID != execTask.ID || recovered[0].Status != domain.RunnerTaskFailed {
		t.Fatalf("recovered=%+v, want only execTask failed", recovered)
	}
	gotCleanup, ok := store.RunnerTask(cleanupTask.ID)
	if !ok || gotCleanup.Status != domain.RunnerTaskQueued {
		t.Fatalf("cleanup task should remain queued, got %+v (ok=%v)", gotCleanup, ok)
	}
}
