package engine

import (
	"context"
	"errors"
	"time"

	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func (e *Engine) LocalResourceRoots() runtime.ResourceRoots {
	if e.sandboxes == nil || e.sandboxes.Root() == "" {
		return runtime.ResourceRoots{}
	}
	return runtime.ResourceRoots{Roots: []string{e.sandboxes.Root()}}
}

func (e *Engine) ReleaseLocalContainers(ctx context.Context, id string, ids []string) error {
	roots := e.LocalResourceRoots()
	if _, err := roots.CheckGroup(ctx, id, ids); err != nil {
		return repo.ErrWorkspaceInUse
	}
	// The resource console only calls this after an administrator picked the
	// exact run/revision and confirmed the action, so the automatic idle TTL
	// does not apply; revision, edit-window, lease and active-node guards stay.
	if !e.reclaimRunContainer(ctx, id, time.Now().UTC(), true) {
		return repo.ErrWorkspaceInUse
	}
	return nil
}

// ReclaimResourceWorkspace is only called after a machine administrator
// confirms the exact run and revision. Use the ordinary checkpoint lease and
// claim, including the check for shared worktrees and outstanding previews.
func (e *Engine) ReclaimResourceWorkspace(ctx context.Context, runner, id string, revision int, discard bool) error {
	run, err := e.repo.RunWithNodes(id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if run.ID == "" || run.Revision != revision || run.ExecutionContext.ExecutionRunnerID != runner || e.defaultExecutionRunner(run) != runner ||
		runner == "" && (e.foreignWorkspaceBind(run) || e.sandboxes == nil) ||
		!run.WorkspaceCleanedAt.IsZero() || run.WorkspaceEditUntil.After(now) || run.WorkspaceCleanupNotBefore.After(now) ||
		!e.conversationWorkspaceIdle(run) || e.conversationGenerationRunning(run) {
		return repo.ErrWorkspaceInUse
	}
	if runner != "" {
		if _, ok := e.repo.Runner(runner); !ok {
			return repo.ErrWorkspaceInUse
		}
	}
	token, err := e.repo.BeginManualCheckpointSave(id, now)
	if err != nil {
		return err
	}
	last := run.UpdatedAt
	var failure string
	defer func() { _ = e.repo.FinishWorkspaceCheckpointSave(id, token, last, time.Now().UTC(), failure) }()
	meta, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || meta.LeaseToken != token {
		return repo.ErrWorkspaceInUse
	}
	if meta.LastUsedAt.After(last) {
		last = meta.LastUsedAt
	}
	if discard {
		if meta.Error == "" || meta.SaveFailures == 0 || last.After(now.Add(-ConversationWorkspaceIdleTimeout())) {
			return repo.ErrWorkspaceInUse
		}
	} else {
		if err := e.saveConversationWorkspace(WithConversationWorkspaceToken(ctx, token, id), run, token, nil); err != nil {
			failure = err.Error()
			return errors.New("工作区归档失败，已保留原文件")
		}
	}
	if ctx.Err() != nil || !e.conversationWorkspaceIdle(run) || e.conversationGenerationRunning(run) {
		return repo.ErrWorkspaceInUse
	}
	claim := e.repo.ClaimCheckpointWorkspaceCleanup
	if discard {
		claim = e.repo.ClaimFailedArchiveCleanup
	}
	claimed, err := claim(id, token, revision, time.Now().UTC())
	if err != nil {
		return err
	}
	if !claimed {
		return repo.ErrWorkspaceInUse
	}
	if err = e.reclaimLocalRunWorkspace(id, run.Status != "succeeded" && run.Status != "cancelled"); err == nil && runner != "" {
		err = e.queueRunnerRunCleanup(run)
	}
	if err != nil {
		_ = e.repo.ResetRunWorkspaceCleanup(id)
		return err
	}
	e.releaseCleanedRunAdmission(run, "")
	return nil
}
