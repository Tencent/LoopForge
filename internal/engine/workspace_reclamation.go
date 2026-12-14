package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"context"
	"errors"
	"fmt"
	"time"
)

// reclaimClaimedWorkspace is the only physical removal path after an idle or
// manual claim. Never hold a DB transaction during filesystem or Runner I/O.
// Failed teardown must leave the same generation eligible for another pass.
func (e *Engine) reclaimClaimedWorkspace(run domain.Run, checkpointClaimed bool) (err error) {
	defer func() {
		if err != nil {
			err = errors.Join(err, e.repo.ResetWorkspaceClaim(run.ID, run.Revision))
		}
	}()
	runnerID := e.defaultExecutionRunner(run)
	if runnerID == "" && !sharesWorkspace(run) && e.foreignWorkspaceBind(run) {
		if !checkpointClaimed {
			return fmt.Errorf("workspace belongs to %s:%s", run.WorkspaceHost, run.WorkspaceRoot)
		}
		meta, ok, err := e.repo.ReadWorkspaceCheckpoint(run.ID)
		if err != nil {
			return err
		}
		if !ok || meta.LeaseToken == "" {
			return repo.ErrWorkspaceInUse
		}
		ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		response, err := e.requestWorkspaceCheckpoint(ctx, run, domain.RunnerWorkspaceRequest{RunID: run.ID, Operation: domain.RunnerWorkspaceOperationReclaim, CheckpointLease: meta.LeaseToken})
		if err == nil {
			err = workspaceCheckpointResponseError(response)
		}
		// The Worker may have removed the checkout before the reply failed.
		if err != nil && !e.workerWorkspaceMissing(context.Background(), run, meta.LeaseToken) {
			return err
		}
	} else {
		retainCache := checkpointClaimed && run.Status != "succeeded" && run.Status != "cancelled"
		if err := e.reclaimLocalRunWorkspace(run, retainCache); err != nil {
			return err
		}
		if runnerID != "" {
			if err := e.queueRunnerRunCleanup(run); err != nil {
				return err
			}
		}
	}
	return nil
}
