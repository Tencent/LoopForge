package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

// TestLeaseTakeoverCancelsRunnerTasksBeforeResume verifies that runner
// tasks are canceled before the new execution starts.
func TestLeaseTakeoverCancelsRunnerTasksBeforeResume(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	e.ConfigureExecution("worker-cancel", "worker-cancel-host", time.Minute, true)

	now := time.Now().UTC()
	runner := domain.Runner{ID: "runner-cancel", Name: "runner-cancel", Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionWorkspaceOwnerPreparation}
	if err := s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}

	run := domain.Run{
		ID:               "run-cancel-tasks",
		WorkflowID:       "wf-cancel-tasks",
		Status:           "running",
		OwnerInstanceID:  "dead-instance",
		LeaseUntil:       now.Add(-time.Minute),
		Generation:       1,
		CreatedAt:        now,
		UpdatedAt:        now,
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf-cancel-tasks", Nodes: []domain.WorkflowNode{{ID: "work", Type: "agent"}}},
		Nodes:            map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "running"}},
		ExecutionContext: domain.TelemetryContext{
			ExecutionMode:         domain.ExecutionModeRunner,
			ExecutionRunnerID:     runner.ID,
			RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}

	for i, id := range []string{"rt-work-run-cancel-tasks", "rt-cleanup-run-cancel-tasks"} {
		action := ""
		if i == 1 {
			action = domain.RunnerTaskActionCleanupRun
		}
		if err := s.PutRunnerTask(domain.RunnerTask{
			ID: id, RunnerID: runner.ID, Provider: "terminal",
			Action: action, RunID: run.ID, NodeID: "work",
			Status: domain.RunnerTaskLeased, LeaseOwner: "runner-cancel",
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	resumed := e.ResumeInterruptedRuns()
	if len(resumed) != 1 || resumed[0] != run.ID {
		t.Fatalf("run was not resumed: %v", resumed)
	}

	for _, id := range []string{"rt-work-run-cancel-tasks", "rt-cleanup-run-cancel-tasks"} {
		task, ok := s.RunnerTask(id)
		if !ok {
			t.Fatalf("task %s removed", id)
		}
		if task.DesiredState != domain.RunnerTaskDesiredCancel {
			t.Fatalf("task %s not canceled: desired=%q", id, task.DesiredState)
		}
	}
}
