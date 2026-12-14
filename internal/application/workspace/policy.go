// Package workspace defines the decisions shared by inventory, operator actions
// and the scheduler. A decision is a precondition, never a deletion capability.
// The storage transaction must check the current revision and its lease again.
package workspace

import (
	"time"

	"agentflow/internal/domain"
)

type Window struct {
	LastUsed                   time.Time
	FollowUp, Released, Failed bool
}

func (w Window) IdleSince(run domain.Run) time.Time {
	if w.LastUsed.After(run.UpdatedAt) {
		return w.LastUsed
	}
	return run.UpdatedAt
}

func (w Window) Idle(run domain.Run, now time.Time, ttl time.Duration) bool {
	last := w.IdleSince(run)
	return !last.IsZero() && !now.Before(last.Add(ttl))
}

// CanArchive applies only to the owner of a checkout. Children and borrowed
// checkouts may release execution capacity without removing the owner's files.
func (w Window) CanArchive(run domain.Run, now time.Time, ttl time.Duration) bool {
	ec := run.ExecutionContext
	if ec.ParentRunID != "" || (ec.WorkspaceRunID != "" && ec.WorkspaceRunID != run.ID) ||
		run.WorkspaceEditUntil.After(now) || run.WorkspaceCleanupNotBefore.After(now) ||
		!run.WorkspaceCleanedAt.IsZero() || run.HasActiveNode() || run.Status == "queued" || run.Status == "running" {
		return false
	}
	if !run.IsWorkspace() && (run.Status == "failed" || run.Status == "waiting") {
		return run.WorkflowID != domain.FreeCollaborationWorkflowID && w.Idle(run, now, ttl)
	}
	return !w.FollowUp || w.Released || w.Idle(run, now, ttl)
}

type Actions struct{ Release, Archive, Discard bool }

// Only an explicit, confirmed discard can remove a failed checkpoint. Even
// a completed run must pass the full idle window for this destructive action.
func (w Window) Actions(run domain.Run, now time.Time, ttl time.Duration, admin, leased, remote bool, task string) Actions {
	if leased || run.WorkspaceEditUntil.After(now) || run.WorkspaceCleanupNotBefore.After(now) ||
		!run.WorkspaceCleanedAt.IsZero() || run.HasActiveNode() {
		return Actions{}
	}
	inactive := run.Status != "running" && run.Status != "queued"
	archive := admin && task == "" && w.CanArchive(run, now, ttl)
	return Actions{
		Release: inactive && task == "" || remote && task == domain.RunnerTaskQueued,
		Archive: archive,
		Discard: archive && w.Failed && w.Idle(run, now, ttl),
	}
}
