package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func (e *Engine) RunWorkspace(runID string) string {
	if e.sandboxes == nil {
		return ""
	}
	if run, ok := e.repo.RunState(runID); ok {
		return e.sandboxes.RunWorkspace(workspaceRunID(run))
	}
	return e.sandboxes.RunWorkspace(runID)
}

// WorkspaceRunID returns the run whose workspace directory run works in; a
// child LOOP shares the checkout of the run that started its LOOP chain.
func WorkspaceRunID(run domain.Run) string {
	return workspaceRunID(run)
}

// RunWorkspaceFacts returns the workspace facts last reported by the run's
// execution machine; ok is false when the engine has none and must inspect
// RunWorkspace itself.
func (e *Engine) RunWorkspaceFacts(runID string) (domain.RunnerWorkspaceFacts, bool) {
	e.runEnvMu.Lock()
	defer e.runEnvMu.Unlock()
	facts, ok := e.workspaceFacts[runID]
	return facts, ok
}

func (e *Engine) recordWorkspaceFacts(runID string, outputs *domain.RunnerTaskOutputs) {
	if outputs == nil || outputs.Facts == nil {
		return
	}
	e.runEnvMu.Lock()
	e.workspaceFacts[runID] = *outputs.Facts
	e.runEnvMu.Unlock()
}

func (e *Engine) QueuePreviewArchive(run domain.Run, spec domain.RunnerPreviewArchiveSpec) error {
	return e.queueRunnerPreviewArchive(run, spec)
}

func (e *Engine) CancelPreviewArchive(runID string) {
	tasks, err := e.repo.ActiveRunnerTasksForRun(runID)
	if err != nil {
		log.Printf("list preview archive tasks %s: %v", runID, err)
		return
	}
	now := time.Now().UTC()
	for _, task := range tasks {
		if task.Action != domain.RunnerTaskActionArchivePreview {
			continue
		}
		if err := e.repo.CancelRunnerTask(task.ID, now); err != nil {
			log.Printf("cancel preview archive %s: %v", task.ID, err)
			continue
		}
		e.NotifyRunnerTaskChanged(task.ID)
		if updated, ok := e.repo.RunnerTask(task.ID); ok {
			e.notifyRunnerControl(updated.LeaseOwner, updated.ID, updated.DesiredState)
		}
	}
}

func (e *Engine) ReleaseWorkspace(runID string) {
	e.cleanupRunWorkspace(runID)
}

func (e *Engine) sandboxSweep(ctx context.Context, interval time.Duration) {
	// Archiving can block on a workspace or a remote worker. Keep the
	// container-only sweep running while those files wait for a checkpoint.
	var idle sync.WaitGroup
	if e.executes() && e.sandboxes != nil {
		idle.Go(func() { e.sweepIdleRunContainers(ctx, interval) })
	}
	defer idle.Wait()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			e.checkpointTransfers.Close()
			return
		case <-ticker.C:
			e.checkpointTransfers.Sweep(time.Now())
			if e.preview != nil {
				e.recoverBuiltPreviewArchives()
				e.recoverMissingPreviewFinalizers()
				e.preview.Reconcile()
			}
			e.reconcileTerminalWorkspaceCleanup()
			e.reclaimSandboxes()
		}
	}
}

func (e *Engine) reconcileTerminalWorkspaceCleanup() {
	now := time.Now().UTC()
	seen := map[string]bool{}
	visit := func(run domain.Run) {
		if seen[run.ID] {
			return
		}
		seen[run.ID] = true
		if run.WorkspaceCleanedAt.IsZero() {
			var err error
			run, err = e.repo.RunWithNodes(run.ID)
			if err != nil || run.ID == "" {
				return
			}
		}
		e.cleanupWorkspace(run, now)
	}
	for _, run := range e.repo.TerminalWorkspaceCleanupRuns() {
		visit(run)
	}
	for _, id := range e.repo.CheckpointWorkspaceRunIDs() {
		visit(domain.Run{ID: id})
	}
	for _, run := range e.repo.IdleReclaimableSOPRuns(now.Add(-ConversationWorkspaceIdleTimeout())) {
		visit(run)
	}
	for _, run := range e.repo.CleanedSOPRunsHoldingAdmission() {
		visit(run)
	}
	// A failed LOOP whose workspace a preview hold keeps is in neither list above
	// while the hold runs: the idle sweep skips it and it still holds its slot.
	for _, run := range e.repo.HeldSlotReleaseRuns() {
		visit(run)
	}
}

// recoverBuiltPreviewArchives covers a finished preview build that never
// wrote a preview row: the run is still waiting on a later gate, or the
// process restarted before the archive was queued. It runs before the
// succeeded-run sweep so a runner workspace is not judged from the empty
// control-plane checkout and then skipped.
func (e *Engine) recoverBuiltPreviewArchives() {
	if e.preview == nil {
		return
	}
	for _, runID := range e.repo.RunsAwaitingBuiltPreview() {
		run, ok := e.repo.RunState(runID)
		if !ok || !run.WorkflowSnapshot.Preview.Static() || !run.WorkspaceCleanedAt.IsZero() {
			continue
		}
		if _, ok := e.repo.PreviewByRun(run.ID); ok {
			continue
		}
		_ = e.preview.ArchiveBuiltPreview(run)
	}
}

// recoverMissingPreviewFinalizers covers the crash window after a run is
// persisted as succeeded but before BeginFinalization wrote the preview row
// and cleanup hold. Sweep must run this before terminal workspace cleanup.
func (e *Engine) recoverMissingPreviewFinalizers() {
	if e.preview == nil {
		return
	}
	for _, run := range e.repo.TerminalWorkspaceCleanupRuns() {
		if run.Status != "succeeded" || !run.WorkspaceCleanedAt.IsZero() {
			continue
		}
		if !run.WorkflowSnapshot.Preview.Static() {
			continue
		}
		if _, ok := e.repo.PreviewByRun(run.ID); ok {
			continue
		}
		_ = e.preview.BeginFinalization(run)
	}
}

func (e *Engine) cleanupRunWorkspace(runID string) {
	run, ok := e.repo.RunState(runID)
	if !ok {
		return
	}
	e.cleanupWorkspace(run, time.Now().UTC())
}

// admissionHoldBlocksQueue reports a failed top-level LOOP that still holds its
// slot. The idle sweep selects the same runs, but claimIdleConversationWorkspace
// answers "nothing to reclaim" for a failure that never wrote a checkpoint row
// (it failed before its first checkpoint) and "busy" while its metadata row is
// mid-save, so cleanupWorkspace returns without a workspace_cleaned_at and the
// slot is never handed back. Releasing a failed run's workspace is safe: a retry
// restores it from the checkpoint and a continue without one rebuilds it. A
// waiting run, a shared workspace and a running node keep theirs until they are
// continued; cleanup already frees cancelled and succeeded runs.
func admissionHoldBlocksQueue(run domain.Run) bool {
	if run.WorkflowID == domain.FreeCollaborationWorkflowID || run.AdmissionState == "released" || run.AdmissionState == "unstarted" {
		return false
	}
	if !run.WorkspaceCleanedAt.IsZero() || run.IsWorkspace() || sharesWorkspace(run) {
		return false
	}
	return run.Status == "failed"
}

// heldCleanupRun reports a top-level failed LOOP whose workspace a preview hold
// keeps: neither the idle sweep nor the cleaned-slot sweep lists it while the
// hold runs, so the slot-release pull handles it directly.
func heldCleanupRun(run domain.Run) bool {
	return !run.WorkspaceCleanupNotBefore.IsZero() && !run.IsWorkspace() && !sharesWorkspace(run) &&
		run.WorkflowID != domain.FreeCollaborationWorkflowID && run.ExecutionContext.ParentRunID == ""
}

// claimHeldFailedRunSlot releases the slot of a failed run whose workspace a
// preview hold keeps. The hold can outlast the idle grace by hours, and the
// save backoff keeps the slot out of reach there, so the queue behind it would
// wait for the whole preview. Only the slot moves: the workspace, its hold and
// its checkpoint stay as the preview left them, the claim marker keeps every
// later sweep off the files until the hold expires, and the ordinary path then
// reclaims them.
func (e *Engine) claimHeldFailedRunSlot(run domain.Run, now time.Time) error {
	if e.conversationGenerationRunning(run) {
		return nil
	}
	if meta, exists := e.repo.WorkspaceCheckpoint(run.ID); exists && meta.LeaseUntil != nil && meta.LeaseUntil.After(now) {
		return nil
	}
	// A pending save backoff postpones the archive, not the slot.
	lease, err := e.repo.BeginWorkspaceSlotReleaseUse(run.ID, now)
	if err != nil {
		if errors.Is(err, repo.ErrWorkspaceCheckpointBackoff) || errors.Is(err, repo.ErrWorkspaceInUse) {
			return nil
		}
		return err
	}
	claimed, err := e.repo.ClaimFailedRunWorkspaceCleanup(run.ID, now)
	if err != nil || !claimed {
		_ = e.repo.FinishWorkspaceUse(run.ID, lease, now, nil, "")
		return err
	}
	if err := e.repo.FinishWorkspaceUse(run.ID, lease, now, nil, ""); err != nil {
		log.Printf("finish held workspace use %s: %v", run.ID, err)
	}
	e.releaseCleanedRunAdmission(run, "已释放运行名额，工作区在预览占用结束后回收")
	log.Printf("released the slot of held workspace %s", run.ID)
	return nil
}

func (e *Engine) cleanupWorkspace(run domain.Run, now time.Time) {
	if run.Status == "running" || run.Status == "queued" {
		return
	}
	runnerID := e.defaultExecutionRunner(run)
	// A failed LOOP whose workspace a preview hold keeps can hand back its slot
	// without waiting for the preview; neither the idle sweep nor the
	// cleaned-slot sweep reaches it while the hold runs. The hold stays, the
	// claim marker keeps every later sweep off the files, and the calls below
	// see the slot unchanged so they do not release it twice or reclaim files a
	// retry may still restore from.
	if run.Status == "failed" && heldCleanupRun(run) && run.WorkspaceCleanedAt.IsZero() && now.Before(run.WorkspaceCleanupNotBefore) {
		if run.AdmissionState != "released" && run.AdmissionState != "unstarted" {
			if err := e.claimHeldFailedRunSlot(run, now); err != nil {
				log.Printf("claim held workspace %s: %v", run.ID, err)
				return
			}
		}
		return
	}
	if !run.WorkspaceCleanedAt.IsZero() {
		// A checkpoint claim marks the workspace before its files are removed.
		// Only its lease holder may release the slot while cleanup is in flight.
		if meta, ok := e.repo.WorkspaceCheckpoint(run.ID); ok && meta.LeaseUntil != nil && meta.LeaseUntil.After(now) {
			return
		}
		if runnerID != "" {
			task, exists := e.repo.RunnerTask("rt-cleanup-" + safeRunnerPath(run.ID))
			_, runnerExists := e.repo.Runner(runnerID)
			// Deregistration removes the workspace itself. A registered Runner
			// with a missing or failed cleanup task needs another cleanup pass.
			if !exists && runnerExists || task.Status == domain.RunnerTaskFailed || task.Status == domain.RunnerTaskCanceled {
				if err := e.repo.ResetSettledRunWorkspaceCleanup(run.ID, run.WorkspaceCleanedAt, now); err != nil {
					log.Printf("reset failed Runner workspace cleanup %s: %v", run.ID, err)
				}
				return
			}
		}
		if runnerID == "" && !e.foreignWorkspaceBind(run) && (run.Status == "succeeded" || run.Status == "cancelled") {
			if err := e.sandboxes.DiscardRunDependencyCache(run.ID); err != nil {
				log.Printf("remove dependency cache for %s: %v", run.ID, err)
			}
		}
		e.releaseCleanedRunAdmission(run, "")
		return
	}
	if borrowsConversationWorkspace(run) && sharesWorkspace(run) && idleSOPStatus(run) {
		if run.AdmissionState == "released" || run.AdmissionState == "unstarted" ||
			now.Before(run.UpdatedAt.Add(ConversationWorkspaceIdleTimeout())) || now.Before(run.WorkspaceCleanupNotBefore) || !e.sopWorkspaceTreeIdle(run) {
			return
		}
		released, err := e.repo.ReleaseIdleBorrowedSOPAdmission(run.ID, run.Revision, now)
		if err != nil {
			log.Printf("release borrowed LOOP admission %s: %v", run.ID, err)
		} else if released {
			e.publish(run.ID)
			e.wakeRunClaimLoop()
		}
		return
	}
	managed, checkpointClaimed, releaseCheckpoint, checkpointErr := e.claimIdleConversationWorkspace(run, now)
	if releaseCheckpoint != nil {
		defer releaseCheckpoint()
	}
	if checkpointErr != nil {
		log.Printf("preserve workspace %s: %v", run.ID, checkpointErr)
		return
	}
	if managed && !checkpointClaimed {
		return
	}
	claimed, err := checkpointClaimed, error(nil)
	if !managed {
		claimed, err = e.repo.ClaimRunWorkspaceCleanup(run.ID, now)
	}
	if err != nil {
		log.Printf("claim workspace cleanup %s: %v", run.ID, err)
		return
	}
	if !claimed {
		return
	}
	reset := func(cleanupErr error) {
		log.Printf("cleanup workspace %s: %v", run.ID, cleanupErr)
		if resetErr := e.repo.ResetRunWorkspaceCleanup(run.ID); resetErr != nil {
			log.Printf("reset workspace cleanup %s: %v", run.ID, resetErr)
		}
	}
	if runnerID == "" && !sharesWorkspace(run) && e.foreignWorkspaceBind(run) {
		if !checkpointClaimed {
			reset(fmt.Errorf("workspace belongs to %s:%s", run.WorkspaceHost, run.WorkspaceRoot))
			return
		}
		meta, _ := e.repo.WorkspaceCheckpoint(run.ID)
		ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		response, err := e.requestWorkspaceCheckpoint(ctx, run, domain.RunnerWorkspaceRequest{RunID: run.ID, Operation: domain.RunnerWorkspaceOperationReclaim, CheckpointLease: meta.LeaseToken})
		if err == nil {
			err = workspaceCheckpointResponseError(response)
		}
		if err != nil {
			reset(err)
			return
		}
	} else {
		retainCache := checkpointClaimed && run.Status != "succeeded" && run.Status != "cancelled"
		if err := e.reclaimLocalRunWorkspace(run.ID, retainCache); err != nil {
			reset(err)
			return
		}
		if runnerID != "" {
			if err := e.queueRunnerRunCleanup(run); err != nil {
				reset(err)
				return
			}
		}
	}
	if run.Status == "cancelled" {
		e.cleanupCancelledRunBranches(run)
	}
	// Drop any checkpoint the slot-release claim started, so a later continue
	// or retry rebuilds the workspace instead of believing one is archived.
	if admissionHoldBlocksQueue(run) && !idleSOPStatus(run) {
		if err := e.repo.DiscardWorkspaceCheckpoints(run.ID); err != nil {
			log.Printf("discard workspace checkpoint %s: %v", run.ID, err)
		}
	}
	message := ""
	if idleSOPStatus(run) {
		message = "工作区已达到空闲时限，已归档回收并释放运行名额"
	} else if admissionHoldBlocksQueue(run) {
		// A failed run kept its slot past the idle grace because the idle sweep
		// found nothing it could claim. continue/retry re-acquire the slot, so
		// hand it back here or later runs queue forever.
		message = "工作区已回收，已释放运行名额"
	}
	e.releaseCleanedRunAdmission(run, message)
	log.Printf("cleaned workspace %s", run.ID)
}

func (e *Engine) cleanupCancelledRunBranches(run domain.Run) {
	if len(domain.ResolveRunDeliveryMRs(run, nil)) > 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	shared := sharesWorkspace(run)
	ownerRoot := ""
	if shared {
		if e.sandboxes != nil {
			ownerRoot = e.sandboxes.RunWorkspace(workspaceRunID(run))
		}
		if ownerRoot == "" {
			_, ownerRoot = e.workspaceBind(run)
		}
	}
	for _, rc := range run.RepositoryContexts() {
		branch := strings.TrimSpace(rc.WorkBranch)
		if branch == "" || rc.ReadOnly || rc.RequireExistingWorkBranch || branch == strings.TrimSpace(rc.BaseBranch) {
			continue
		}
		if !rc.CreateNewWorkBranch && !strings.HasPrefix(branch, domain.DefaultWorkBranchPrefix) {
			continue
		}
		if shared && ownerRoot != "" {
			dir := ownerRoot
			if sub := strings.TrimSpace(rc.WorkspaceDir); sub != "" {
				dir = filepath.Join(ownerRoot, sub)
			}
			if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
				if deleted, err := gitwork.CleanupLocalSOPBranch(ctx, dir, branch, rc.BaseBranch); err != nil {
					log.Printf("cleanup cancelled local branch %s in %s: %v", branch, dir, err)
				} else if deleted {
					log.Printf("cleaned cancelled local branch %s in %s", branch, dir)
				}
			}
		}
		remote := repositoryCheckoutRemote(rc)
		if remote == "" {
			continue
		}
		gitCtx := e.gitContextForRepository(ctx, run.ExecutionContext.ResponsibleUserID, rc, remote)
		if deleted, err := gitwork.DeleteRemoteWorkBranch(gitCtx, remote, branch); err != nil {
			log.Printf("cleanup cancelled remote branch %s on %s: %v", branch, rc.Name, err)
		} else if deleted {
			log.Printf("cleaned cancelled remote branch %s on %s", branch, rc.Name)
		}
	}
}

func (e *Engine) gitContextForRepository(ctx context.Context, userID int64, repository domain.RepositoryContext, remote string) context.Context {
	ctx = withRepositoryGit(ctx, repository)
	if gitwork.UsesSSH(ctx) {
		return gitwork.WithSSHKeys(e.withSSHKnownHosts(ctx), e.repo.GitSSHKeysForRemotes(userID, []string{remote}))
	}
	if endpoint, ok := gitwork.GitHTTPRemoteEndpoint(remote); ok {
		if endpoint.Scheme == "http" {
			if allowed, err := e.repo.PlatformGitHTTPHostAuthorized(ctx, endpoint.Authority); err != nil || !allowed {
				return ctx
			}
		}
		if credential, ok := e.repo.GitHTTPCredentialForHost(ctx, userID, endpoint.Scope()); ok {
			return gitwork.WithHTTPCredentials(ctx, map[string]gitwork.HTTPCredential{
				endpoint.Scope(): {Username: credential.GitUsername(), Token: credential.Token},
			})
		}
	}
	return ctx
}

func (e *Engine) reclaimLocalRunWorkspace(runID string, retainCache bool) error {
	removeWorkspace := e.sandboxes.DestroyRun
	if retainCache {
		removeWorkspace = e.sandboxes.RecycleRun
	}
	if err := e.closeRunEnvironment(runID, removeWorkspace); err != nil {
		return err
	}
	if e.sandboxes == nil {
		return nil
	}
	// The sandbox manager skips directories still locked by another process.
	// A skipped directory has not finished reclamation yet.
	if _, err := os.Lstat(e.sandboxes.RunWorkspace(runID)); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return repo.ErrWorkspaceInUse
	}
	return nil
}

func (e *Engine) releaseCleanedRunAdmission(run domain.Run, message string) {
	if run.IsWorkspace() || run.WorkflowID == domain.FreeCollaborationWorkflowID || run.ExecutionContext.ParentRunID != "" ||
		run.AdmissionState == "released" || run.AdmissionState == "unstarted" {
		return
	}
	released, err := e.repo.ReleaseCleanedRunAdmission(run.ID, message)
	if err != nil {
		log.Printf("release cleaned run admission %s: %v", run.ID, err)
	} else if released {
		e.publish(run.ID)
		e.wakeRunClaimLoop()
	}
}

func (e *Engine) liveSandboxRunIDs() []string {
	ids := e.repo.LiveSandboxRunIDs()
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	// A not-yet-reclaimed managed workspace, including one with a failed save,
	// stays protected from the lower-level orphan directory/container sweeps.
	for _, session := range e.repo.ListSharedAssistantSessions() {
		if seen[session.RunID] {
			continue
		}
		if run, ok := e.repo.RunState(session.RunID); ok && run.WorkspaceCleanedAt.IsZero() {
			ids = append(ids, run.ID)
			seen[run.ID] = true
		}
	}
	for _, id := range e.repo.CheckpointWorkspaceRunIDs() {
		if !seen[id] {
			if run, ok := e.repo.RunState(id); ok && run.WorkspaceCleanedAt.IsZero() {
				ids = append(ids, id)
				seen[id] = true
			}
		}
	}
	return ids
}

// SupersedeIssueRuns releases the sandbox containers of an issue's earlier
// settled runs once a new dispatch has replaced them.
//
// Re-dispatching from scratch is not a retry: it allocates a new run ID and a
// new container, and never touches the old one. The old run stays failed, and
// failed runs deliberately keep their workspace so they can be retried — which
// also kept their container alive indefinitely, each holding a writable layer
// that had grown to gigabytes. The workspace is left in place so the previous
// attempt can still be inspected; only the container is reclaimable.
func (e *Engine) SupersedeIssueRuns(issueID, keepRunID string) {
	if !e.executes() {
		return
	}
	kept, keptFound := e.repo.RunState(keepRunID)
	for _, runID := range e.repo.SupersededIssueRunIDs(issueID, keepRunID) {
		run, ok := e.repo.RunState(runID)
		if !ok || e.foreignWorkspaceBind(run) {
			continue
		}
		// Another LOOP of the same issue does not replace this run; it may still be retried.
		if keptFound && run.WorkflowID != kept.WorkflowID {
			continue
		}
		if err := e.releaseRunEnvironment(runID, false); err != nil {
			log.Printf("supersede run sandbox %s: %v", runID, err)
		}
		e.sandboxes.DiscardRunContainer(context.Background(), runID)
	}
}

func (e *Engine) destroySandbox(runID string) {
	if err := e.releaseRunEnvironment(runID, true); err != nil {
		log.Printf("destroy sandbox %s: %v", runID, err)
	}
}

// DeleteRun removes a settled run only after its local execution environment
// has been destroyed and any runner-owned workspace cleanup has been durably
// queued. Failed runs normally keep their workspace for retry; an explicit
// delete must therefore clean both hosts.
func (e *Engine) DeleteRun(runID string) error {
	run, ok := e.repo.RunState(runID)
	if !ok {
		return fmt.Errorf("run not found")
	}
	if run.Status == "running" || run.Status == "waiting" || run.Status == "queued" {
		return fmt.Errorf("run %s is %s: cancel it before deleting", runID, run.Status)
	}
	if run.HasActiveNode() {
		return fmt.Errorf("运行 %s 仍有未结束的节点，请先停止后再删除", runID)
	}
	if run.IsWorkspace() {
		inUse, err := e.repo.HasWorkspaceSOPRuns(run.ID)
		if err != nil {
			return err
		}
		if inUse {
			return fmt.Errorf("工作区仍有关联的 LOOP 运行：%w", repo.ErrWorkspaceInUse)
		}
	}
	token, err := e.beginWorkspaceUseAfterCleanup(context.Background(), runID)
	if err != nil {
		return err
	}
	defer func() { _ = e.repo.FinishWorkspaceUse(runID, token, time.Now().UTC(), nil, "") }()
	if e.WorkspaceActive != nil && e.WorkspaceActive(run) || e.conversationGenerationRunning(run) {
		return fmt.Errorf("工作区仍在使用，请先停止")
	}
	run, err = e.claimSettledWorkspaceDeletion(run, token)
	if err != nil {
		return err
	}
	// Preserve the terminal outcome on the durable Task before removing the
	// Run. Otherwise a later task sync can only see a dangling RunID and has no
	// way to distinguish a deleted success/failure from a deleted cancellation.
	if err := e.settleDeletedRunTasks(run); err != nil {
		return err
	}
	if e.preview != nil {
		if err := e.preview.DeleteForRun(runID); err != nil {
			return fmt.Errorf("delete run preview: %w", err)
		}
	}
	if err := e.queueRunnerRunCleanup(run); err != nil {
		return fmt.Errorf("queue runner workspace cleanup: %w", err)
	}
	if err := e.releaseRunEnvironment(runID, true); err != nil {
		return fmt.Errorf("destroy run sandbox: %w", err)
	}
	if err := e.repo.DeleteRun(runID); err != nil {
		return err
	}
	if run.AdmissionState == "held" && run.ExecutionContext.ParentRunID == "" && !run.IsWorkspace() {
		e.PromoteQueuedRunsAsync()
	}
	return nil
}

func (e *Engine) claimSettledWorkspaceDeletion(run domain.Run, token string) (domain.Run, error) {
	// Cancellation may publish the terminal status before the worker's last
	// metadata write. Read the latest revision under the workspace lease, but
	// stop if a retry or another action has moved the run past this outcome.
	previousRevision := -1
	for attempt := 0; attempt < 3; attempt++ {
		current, ok := e.repo.RunState(run.ID)
		if !ok || current.Status != run.Status || current.Generation != run.Generation ||
			current.HasActiveNode() || current.Revision == previousRevision {
			break
		}
		err := e.repo.ClaimWorkspaceDeletion(run.ID, token, current.Revision, current.Generation, time.Now().UTC())
		if !errors.Is(err, repo.ErrWorkspaceInUse) {
			return current, err
		}
		previousRevision = current.Revision
	}
	return run, repo.ErrWorkspaceInUse
}

func (e *Engine) settleDeletedRunTasks(run domain.Run) error {
	status := map[string]string{"succeeded": "completed", "failed": "failed", "cancelled": "cancelled"}[run.Status]
	if status == "" {
		return nil
	}
	contextTaskID := strings.TrimSpace(run.ExecutionContext.TaskID)
	for _, task := range e.repo.Tasks() {
		if task.RunID != run.ID && (contextTaskID == "" || task.ID != contextTaskID) {
			continue
		}
		if task.Status == status {
			continue
		}
		if err := e.repo.UpdateTaskStatus(task, status); err != nil {
			return fmt.Errorf("settle task %s before deleting run %s: %w", task.ID, run.ID, err)
		}
	}
	return nil
}

func (e *Engine) reclaimSandboxes() {
	live := e.liveSandboxRunIDs()
	if err := e.sandboxes.ReclaimDependencyCaches(live, time.Now()); err != nil {
		log.Printf("reclaim sandbox dependency caches: %v", err)
	}
	n, err := e.sandboxes.ReclaimExcept(live)
	if err != nil {
		log.Printf("reclaim sandboxes: %v", err)
	} else if n > 0 {
		log.Printf("reclaimed %d finished sandbox workspace(s)", n)
	}
	// Containers outlive the directory sweep above: a run whose workspace was
	// already reclaimed, or one deleted outright, still has a container holding
	// gigabytes of writable layer that only an explicit docker rm can release.
	containers, err := e.sandboxes.ReclaimDockerSandboxes(context.Background(), live)
	if err != nil {
		log.Printf("reclaim docker sandboxes: %v", err)
		return
	}
	if containers > 0 {
		log.Printf("reclaimed %d finished sandbox container(s)", containers)
	}
	liveDockerfiles, err := e.repo.LiveSandboxDockerfiles()
	if err != nil {
		log.Printf("skip cached docker image cleanup: load run Dockerfiles: %v", err)
		return
	}
	catalogDockerfiles, err := e.repo.SandboxDockerfiles()
	if err != nil {
		log.Printf("skip cached docker image cleanup: load catalog Dockerfiles: %v", err)
		return
	}
	images, err := e.sandboxes.ReclaimCachedDockerImages(context.Background(), append(liveDockerfiles, catalogDockerfiles...))
	if err != nil {
		log.Printf("reclaim cached docker images: %v", err)
	}
	if images > 0 {
		log.Printf("reclaimed %d unused docker image cache tag(s)", images)
	}
}

func (e *Engine) sweepIdleRunContainers(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if n := e.discardIdleRunContainers(ctx, time.Now().UTC()); n > 0 {
			log.Printf("discarded %d idle run environment(s)", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// A run can keep its workspace for a retry, a human decision, or another
// checkpoint attempt. Idle containers can be recreated over that checkout
// when it is next used.
const (
	idleTerminalRunContainerTTL = 30 * time.Minute
	idleWaitingRunContainerTTL  = 2 * time.Hour
)

func (e *Engine) discardIdleRunContainers(ctx context.Context, now time.Time) int {
	if !e.executes() || e.sandboxes == nil {
		return 0
	}
	candidates := e.repo.IdleSandboxRunIDs(now.Add(-idleTerminalRunContainerTTL), now.Add(-idleWaitingRunContainerTTL))
	if len(candidates) == 0 {
		return 0
	}
	discarded := map[string]struct{}{}
	// An in-process handle holds the workspace flock, which the docker scan
	// below treats as busy, so those runs are released first.
	for _, runID := range candidates {
		e.runEnvMu.Lock()
		_, held := e.runEnvs[runID]
		e.runEnvMu.Unlock()
		if held && e.discardIdleRunContainer(ctx, runID, now) {
			discarded[runID] = struct{}{}
		}
	}
	withContainer, err := e.sandboxes.RunsWithIdleDockerSandbox(ctx, candidates)
	if err != nil {
		log.Printf("list idle run sandboxes: %v", err)
	}
	for _, runID := range withContainer {
		if _, done := discarded[runID]; done {
			continue
		}
		if e.discardIdleRunContainer(ctx, runID, now) {
			discarded[runID] = struct{}{}
		}
	}
	return len(discarded)
}

// discardLocalSandbox removes this host's sandbox container after the run
// moves to a pool runner. The workspace stays for inspection.
func (e *Engine) discardLocalSandbox(runID string) {
	if err := e.releaseRunEnvironment(runID, false); err != nil {
		log.Printf("release local sandbox %s after pool bind: %v", runID, err)
	}
	if e.sandboxes != nil {
		e.sandboxes.DiscardRunContainer(context.Background(), runID)
	}
}

func (e *Engine) discardIdleRunContainer(ctx context.Context, runID string, now time.Time) bool {
	// Retry and Approve take this lock before resuming a run.
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	run, err := e.repo.RunWithNodes(runID)
	if err != nil || run.ID == "" || !runContainerIdle(run, now) || e.foreignWorkspaceBind(run) {
		return false
	}
	// Checkpoint errors and backoff govern file reclamation. An active lease
	// or follow-up window also protects the environment from idle teardown.
	if meta, managed := e.repo.WorkspaceCheckpoint(runID); managed &&
		(meta.LeaseUntil != nil && meta.LeaseUntil.After(now) || meta.FollowUp && now.Before(meta.LastUsedAt.Add(ConversationWorkspaceIdleTimeout()))) {
		return false
	}
	if e.workspaceTerminals.HasRunScope(runID) || e.WorkspaceActive != nil && e.WorkspaceActive(run) {
		return false
	}
	e.runEnvMu.Lock()
	env := e.runEnvs[runID]
	e.runEnvMu.Unlock()
	if env == nil {
		return e.sandboxes.DiscardIdleRunContainer(ctx, runID)
	}
	if env.preparing.Load() || env.activeExecutions.Load() > 0 {
		return false
	}
	if err := e.releaseRunEnvironment(runID, false); err != nil {
		log.Printf("release idle run sandbox %s: %v", runID, err)
	}
	return true
}

func runContainerIdle(run domain.Run, now time.Time) bool {
	if !run.WorkspaceCleanedAt.IsZero() || now.Before(run.WorkspaceCleanupNotBefore) || run.HasActiveNode() {
		return false
	}
	switch run.Status {
	case "succeeded", "failed", "cancelled":
		return !run.UpdatedAt.After(now.Add(-idleTerminalRunContainerTTL))
	case "waiting":
		return !run.UpdatedAt.After(now.Add(-idleWaitingRunContainerTTL))
	default:
		return false
	}
}

// settleOrphan marks an unowned run and its in-flight nodes as failed.
// updateRun already serialises on stateMu and publishes the new snapshot.
func (e *Engine) settleOrphan(runID, reason string) {
	e.stopRunScheduler(runID)
	status := orphanSettleStatus(reason)
	e.updateRun(runID, func(r *domain.Run) {
		now := time.Now().UTC()
		for _, nr := range r.Nodes {
			if nr.Status == "running" || nr.Status == "pending_input" || (status == "cancelled" && nr.Status == "waiting_approval") {
				if status == "cancelled" {
					nr.Status, nr.Error, nr.FinishedAt = "cancelled", "", now
					nr.Activity = "已由用户取消"
				} else {
					nr.Status, nr.Error, nr.FinishedAt = "failed", reason, now
				}
			}
		}
		r.Status = status
		e.event(r, "", "run."+status, reason)
	})
	if status == "cancelled" {
		e.cleanupRunWorkspace(runID)
	}
}

func isLiveStatus(status string) bool {
	return status == "running" || status == "waiting"
}
