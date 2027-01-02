package engine

import (
	"context"
	"errors"
	"os"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

const (
	conversationSaveTimeout     = 5 * time.Minute
	conversationSaveBusyRetries = 10
)

func (e *Engine) saveConversationWorkspaceAfterUse(ctx context.Context, id, token string) error {
	run, ok := e.repo.RunState(id)
	if !ok || !run.WorkspaceCleanedAt.IsZero() || !e.conversationWorkspaceIdle(run) {
		return nil
	}
	ctx = WithConversationWorkspaceToken(ctx, token, id)
	err := e.saveConversationWorkspace(ctx, run, token, nil)
	if os.IsNotExist(err) {
		return nil // a fresh task may not have materialized files yet
	}
	return err
}

// EndConversationWorkspaceUseAsync only transfers the lease on the foreground
// path. Compression, upload and publication run independently of the turn.
// Foreground use can supersede this lease, even from another API instance.
func (e *Engine) EndConversationWorkspaceUseAsync(ctx context.Context, id, token string) (<-chan error, error) {
	usedAt := time.Now().UTC()
	saveToken, err := e.repo.HandoffWorkspaceUseToSave(id, token, usedAt)
	if err != nil {
		return nil, err
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conversationSaveTimeout)
	saveCtx = WithConversationWorkspaceToken(saveCtx, saveToken, id)
	e.conversationSaves.Store(saveToken, context.CancelFunc(cancel))
	done := make(chan error, 1)
	go func() {
		defer close(done)
		defer cancel()
		defer e.conversationSaves.Delete(saveToken)
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-saveCtx.Done():
					return
				case <-ticker.C:
					if _, checkErr := e.repo.WorkspaceSaveLeaseUntil(id, saveToken); errors.Is(checkErr, repo.ErrWorkspaceInUse) {
						cancel()
						return
					}
				}
			}
		}()
		// A prior export may still be releasing the Runner gate. Limit
		// expensive export requests independently of the transfer timeout.
		delay := 100 * time.Millisecond
		var saveErr error
		for attempt := 0; ; attempt++ {
			saveErr = e.saveConversationWorkspaceAfterUse(saveCtx, id, saveToken)
			if !errors.Is(saveErr, repo.ErrWorkspaceInUse) || attempt >= conversationSaveBusyRetries || saveCtx.Err() != nil {
				break
			}
			select {
			case <-saveCtx.Done():
				saveErr = saveCtx.Err()
			case <-time.After(delay):
				delay = min(2*delay, 500*time.Millisecond)
				continue
			}
			break
		}
		// Finish checks the token under the run lock. A new foreground
		// owner wins even if it arrived after the last watcher tick.
		finishErr := e.repo.FinishBackgroundWorkspaceSave(id, saveToken, usedAt, saveErr)
		if errors.Is(finishErr, repo.ErrWorkspaceInUse) {
			saveErr = nil
		} else {
			saveErr = errors.Join(saveErr, finishErr)
		}
		cancel()
		<-watchDone
		done <- saveErr
	}()
	return done, nil
}

func (e *Engine) waitForBackgroundWorkspaceSave(id string) error {
	run, ok := e.repo.RunState(id)
	if !ok || e.defaultExecutionRunner(run) == "" && !e.foreignWorkspaceBind(run) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		response, err := e.requestWorkspaceCheckpoint(ctx, run, domain.RunnerWorkspaceRequest{RunID: id, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout, Operation: domain.RunnerWorkspaceOperationCheckpointStatus})
		if err != nil || !runnerWorkspaceBusy(response) {
			return nil // ordinary execution preflight handles missing/offline owners
		}
		select {
		case <-ctx.Done():
			return repo.ErrWorkspaceInUse
		case <-time.After(25 * time.Millisecond):
		}
	}
}
