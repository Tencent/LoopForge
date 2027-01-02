package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunClaimIntervalFromEnv(t *testing.T) {
	t.Setenv("AGENTFLOW_RUN_CLAIM_INTERVAL", "")
	if got := runClaimInterval(); got != defaultRunClaimInterval {
		t.Fatalf("default interval = %v, want %v", got, defaultRunClaimInterval)
	}

	t.Setenv("AGENTFLOW_RUN_CLAIM_INTERVAL", "15s")
	if got := runClaimInterval(); got != 15*time.Second {
		t.Fatalf("override interval = %v, want 15s", got)
	}

	for _, invalid := range []string{"bad", "0s", "50ms", "10m"} {
		t.Setenv("AGENTFLOW_RUN_CLAIM_INTERVAL", invalid)
		if got := runClaimInterval(); got != defaultRunClaimInterval {
			t.Fatalf("invalid %q returned %v, want default %v", invalid, got, defaultRunClaimInterval)
		}
	}
}

func TestReconcileTerminalWorkspaceCleanupRetriesReleasedFailedRunnerCleanup(t *testing.T) {
	t.Parallel()
	e, st := newRecoveryEngine(t)
	runner := domain.Runner{ID: "cleanup-runner", Name: "Cleanup Runner", Status: domain.RunnerStatusOnline}
	if err := st.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID:                 "released-failed-cleanup",
		Status:             "succeeded",
		AdmissionState:     "released",
		WorkspaceCleanedAt: time.Now().UTC(),
		ExecutionContext: domain.TelemetryContext{
			ExecutionMode:     domain.ExecutionModeRunner,
			ExecutionRunnerID: runner.ID,
		},
		Nodes: map[string]*domain.NodeRun{},
	}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRunnerTask(domain.RunnerTask{
		ID:       "rt-cleanup-" + run.ID,
		RunnerID: runner.ID,
		Provider: "terminal",
		Action:   domain.RunnerTaskActionCleanupRun,
		RunID:    run.ID,
		Status:   domain.RunnerTaskFailed,
	}); err != nil {
		t.Fatal(err)
	}

	e.reconcileTerminalWorkspaceCleanup()

	got, ok := st.RunState(run.ID)
	if !ok {
		t.Fatal("run missing after reconcile")
	}
	if !got.WorkspaceCleanedAt.IsZero() {
		t.Fatalf("expected WorkspaceCleanedAt reset for failed runner cleanup retry, got %v", got.WorkspaceCleanedAt)
	}
}
