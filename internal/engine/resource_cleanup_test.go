package engine

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestResourceCleanupRetry(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	e := New(store, runtime.NewManager(t.TempDir()))
	r := domain.Runner{ID: "runner-test", Status: domain.RunnerStatusOnline}
	if err = store.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: "run-retry-archive", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: r.ID}}
	if err = store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	run, _ = store.RunState(run.ID)
	attempt := func(revision int, force bool) error {
		return e.ReclaimResourceWorkspace(t.Context(), r.ID, run.ID, revision, force)
	}
	if attempt(run.Revision+1, false) == nil || attempt(run.Revision, true) == nil {
		t.Fatal("accepted stale revision or discard without a failed archive")
	}
	e.WorkspaceCheckpointTransport = func(context.Context, domain.Run, domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		return domain.RunnerWorkspaceResponse{}, errors.New("failed to save")
	}
	if attempt(run.Revision, false) == nil {
		t.Fatal("failed checkpoint accepted")
	}
	if _, ok := store.RunnerTask("rt-cleanup-" + run.ID); ok {
		t.Fatal("removed workspace after failed snapshot")
	}
	if meta, ok := store.WorkspaceCheckpoint(run.ID); !ok || meta.SaveRetryAt == nil {
		t.Fatal("missing checkpoint failure")
	}
	e.WorkspaceCheckpointTransport = func(context.Context, domain.Run, domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		payload, _ := json.Marshal(map[string]any{"checkpoint": runtime.EmptyWorkspaceCheckpoint()})
		return domain.RunnerWorkspaceResponse{Payload: payload}, nil
	}
	if err = attempt(run.Revision, false); err != nil {
		t.Fatal(err)
	}
	if task, ok := store.RunnerTask("rt-cleanup-" + run.ID); !ok || task.Action != domain.RunnerTaskActionCleanupRun || task.RunnerID != r.ID {
		t.Fatal("missing cleanup")
	}
}
