package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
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

func (e *Engine) sandboxSweep(ctx context.Context) {
	ticker := time.NewTicker(20 * time.Second)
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
	for _, id := range e.repo.FailedRunnerCleanupRunIDs() {
		visit(domain.Run{ID: id})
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

func (e *Engine) cleanupWorkspace(run domain.Run, now time.Time) {
	if run.Status == "running" || run.Status == "queued" {
		return
	}
	runnerID := e.defaultExecutionRunner(run)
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
			// The checkout may disappear before the next idle sweep. Include
			// children and containers inherited from a previous process.
			if runnerID == "" && e.executes() && !e.foreignWorkspaceBind(run) {
				if err := e.discardBorrowedRunContainers(workspaceRunID(run), now); err != nil && !errors.Is(err, repo.ErrWorkspaceInUse) {
					log.Printf("discard borrowed LOOP sandboxes %s: %v", run.ID, err)
				}
			}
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
		e.releaseFailedCheckpointRunAdmission(run, now)
		return
	}
	if managed && !checkpointClaimed {
		e.releaseFailedCheckpointRunAdmission(run, now)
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
		// The Worker may have removed the checkout before the reply failed.
		if err != nil && !e.workerWorkspaceMissing(context.Background(), run, meta.LeaseToken) {
			reset(err)
			return
		}
	} else {
		retainCache := checkpointClaimed && run.Status != "succeeded" && run.Status != "cancelled"
		if err := e.reclaimLocalWorkspace(run, retainCache); err != nil {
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
	message := ""
	if idleSOPStatus(run) {
		message = "工作区已达到空闲时限，已归档回收并释放运行名额"
	}
	e.releaseCleanedRunAdmission(run, message)
	log.Printf("cleaned workspace %s", run.ID)
}

// Cancellation can precede the first task claim. Neither a branch name nor
// the intent to create one proves that this run created a remote ref or that
// its tip still belongs to us. Leave remote refs to explicit Git operations.
func (e *Engine) cleanupCancelledRunBranches(run domain.Run) {
	if !sharesWorkspace(run) || len(domain.ResolveRunDeliveryMRs(run, nil)) > 0 {
		return
	}
	ownerRoot := ""
	if e.sandboxes != nil {
		ownerRoot = e.sandboxes.RunWorkspace(workspaceRunID(run))
	}
	if ownerRoot == "" {
		_, ownerRoot = e.workspaceBind(run)
	}
	if ownerRoot == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, rc := range run.RepositoryContexts() {
		branch := strings.TrimSpace(rc.WorkBranch)
		base := repositoryBaseBranch(rc)
		if branch == "" || !rc.CreateNewWorkBranch || rc.ReadOnly || rc.RequireExistingWorkBranch || branch == base {
			continue
		}
		dir, ok := workspaceRepoDir(ownerRoot, rc.WorkspaceDir)
		if !ok {
			log.Printf("skip cancelled local branch cleanup %s: invalid workspace dir %q", branch, rc.WorkspaceDir)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		if deleted, err := gitwork.CleanupLocalSOPBranch(ctx, dir, branch, base); err != nil {
			log.Printf("cleanup cancelled local branch %s in %s: %v", branch, dir, err)
		} else if deleted {
			log.Printf("cleaned cancelled local branch %s in %s", branch, dir)
		}
	}
}

// workspaceRepoDir resolves a repository checkout below ownerRoot. It rejects
// traversal, absolute paths and symlinks that escape the shared workspace.
func workspaceRepoDir(ownerRoot, sub string) (string, bool) {
	ownerRoot = strings.TrimSpace(ownerRoot)
	if ownerRoot == "" {
		return "", false
	}
	dir := ownerRoot
	if sub = strings.TrimSpace(sub); sub != "" {
		clean := filepath.Clean(filepath.FromSlash(sub))
		if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return "", false
		}
		dir = filepath.Join(ownerRoot, clean)
		rel, err := filepath.Rel(ownerRoot, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return "", false
		}
	}
	realRoot, err := filepath.EvalSymlinks(ownerRoot)
	if err != nil {
		return "", false
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(realRoot, realDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return dir, true
}

func (e *Engine) reclaimLocalWorkspace(run domain.Run, retainCache bool) error {
	// The instance releasing the borrower may not execute on this host.
	// Retire its local mounts before unlinking the checkout, even if the
	// owner is restored and the LOOP resumes before the next worker sweep.
	if run.IsWorkspace() {
		if err := e.discardBorrowedRunContainers(run.ID, time.Now().UTC()); err != nil {
			return err
		}
	}
	return e.reclaimLocalRunWorkspace(run.ID, retainCache)
}

func (e *Engine) reclaimLocalRunWorkspace(runID string, retainCache bool) error {
	removeWorkspace := func(env *runEnvironment) error {
		if env != nil && env.nativeOnly {
			return e.sandboxes.ReclaimNativeRun(runID, retainCache)
		}
		if retainCache {
			return e.sandboxes.RecycleRun(runID)
		}
		return e.sandboxes.DestroyRun(runID)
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

// failedCheckpointAdmissionReleaseFailures bounds how many consecutive
// transient checkpoint save failures a stopped top-level LOOP can hold its
// concurrency slot across (5m + 10m backoff before the third failure).
const failedCheckpointAdmissionReleaseFailures = 3

func isActiveWorkspaceCheckpointError(message string) bool {
	return strings.Contains(message, repo.ErrWorkspaceInUse.Error()) ||
		strings.Contains(message, errWorkspaceTerminalActive.Error()) ||
		strings.Contains(message, legacyCheckpointTerminalActive)
}

func shouldReleaseFailedCheckpointAdmission(meta repo.WorkspaceCheckpoint) bool {
	if meta.Error == "" || isActiveWorkspaceCheckpointError(meta.Error) {
		return false
	}
	return runtime.IsPermanentWorkspaceCheckpointError(meta.Error) ||
		meta.SaveFailures >= failedCheckpointAdmissionReleaseFailures
}

// releaseFailedCheckpointRunAdmission decouples concurrency slot release from
// uncheckpointable or persistently failing workspace saves. Unsaved files stay
// protected on disk (workspace_cleaned_at remains zero) while queued runs can
// proceed and a later retry still re-enters admission.
func (e *Engine) releaseFailedCheckpointRunAdmission(run domain.Run, now time.Time) {
	if sharesWorkspace(run) || run.IsWorkspace() || run.WorkflowID == domain.FreeCollaborationWorkflowID ||
		run.ExecutionContext.ParentRunID != "" ||
		(run.Status != "cancelled" && run.Status != "failed" && run.Status != "waiting") ||
		run.AdmissionState == "released" || run.AdmissionState == "unstarted" ||
		!run.WorkspaceCleanedAt.IsZero() || now.Before(run.WorkspaceCleanupNotBefore) {
		return
	}
	meta, exists := e.repo.WorkspaceCheckpoint(run.ID)
	if !exists || !shouldReleaseFailedCheckpointAdmission(meta) {
		return
	}
	if meta.LeaseUntil != nil && meta.LeaseUntil.After(now) {
		return
	}
	idleTimeout := ConversationWorkspaceIdleTimeout()
	if idleSOPStatus(run) {
		idleSince := run.UpdatedAt
		if meta.LastUsedAt.After(idleSince) {
			idleSince = meta.LastUsedAt
		}
		if idleSince.IsZero() || now.Before(idleSince.Add(idleTimeout)) {
			return
		}
	}
	if !e.conversationWorkspaceIdle(run) || e.conversationGenerationRunning(run) {
		return
	}
	message := ""
	if idleSOPStatus(run) {
		message = "工作区已达到空闲时限但快照暂无法保存，已保留原工作区并释放运行名额"
	} else if run.Status == "cancelled" {
		message = "运行已取消，工作区快照暂无法保存，已保留原工作区并释放运行名额"
	}
	released, err := e.repo.ReleaseFailedCheckpointRunAdmission(run.ID, run.Revision, now, idleTimeout, message)
	if err != nil {
		log.Printf("release failed-checkpoint run admission %s: %v", run.ID, err)
	} else if released {
		e.publish(run.ID)
		e.wakeRunClaimLoop()
	}
}

func (e *Engine) liveSandboxRunIDs() []string {
	// The repository already covers every uncleaned run, including shared
	// sessions and failed saves, plus active leases during restoration.
	return e.repo.LiveSandboxRunIDs()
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
	if live == nil {
		log.Printf("skip sandbox reclamation: live workspace lookup failed")
		return
	}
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
	if idle := e.discardIdleRunContainers(context.Background(), time.Now().UTC()); idle > 0 {
		log.Printf("discarded %d idle run environment(s)", idle)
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
	n, err := e.discardIdleRunCandidates(ctx, now, candidates)
	if err != nil {
		log.Printf("list idle run sandboxes: %v", err)
	}
	return n
}

// A passive child may never have acquired a sandbox. An older run with
// an actual binding but no frozen driver may have left a Docker mount.
func borrowerMayHaveDockerMount(run domain.Run) bool {
	if spec := run.WorkflowSnapshot.SandboxSnapshot; spec != nil {
		if spec.Profile.Driver == domain.SandboxDriverDocker || spec.Dockerfile != nil ||
			spec.Profile.Dockerfile != nil || spec.Profile.DockerfileID != "" {
			return true
		}
		if runtime.NativeSandboxDriver(spec.Profile.Driver) {
			return false
		}
	}
	return run.WorkspaceRoot != "" || run.SandboxID != ""
}

func (e *Engine) discardBorrowedRunContainers(owner string, now time.Time) error {
	runs, err := e.repo.IdleBorrowedSandboxRuns(owner)
	if err != nil {
		return err
	}
	ctx := context.Background()
	var inspect []string
	for _, run := range runs {
		e.runEnvMu.Lock()
		env := e.runEnvs[run.ID]
		e.runEnvMu.Unlock()
		if env != nil && !e.discardIdleRunContainer(ctx, run.ID, now) {
			return repo.ErrWorkspaceInUse
		}
		// A sibling process may still hold a child lock. Check even for
		// native sandboxes because the checkout owner's flock is separate.
		if e.sandboxes.RunSandboxInUse(run.ID) {
			return repo.ErrWorkspaceInUse
		}
		if borrowerMayHaveDockerMount(run) || env != nil && env.Driver() == domain.SandboxDriverDocker {
			inspect = append(inspect, run.ID)
		}
	}
	// A failed Docker inventory must protect a possible mount, but a
	// native-only checkout does not require a running Docker daemon.
	withContainer, err := e.sandboxes.RunsWithIdleDockerSandbox(ctx, inspect)
	if err != nil {
		return err
	}
	for _, id := range withContainer {
		if !e.discardIdleRunContainer(ctx, id, now) {
			return repo.ErrWorkspaceInUse
		}
	}
	return nil
}

func (e *Engine) discardIdleRunCandidates(ctx context.Context, now time.Time, candidates []string) (int, error) {
	if len(candidates) == 0 {
		return 0, nil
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
	if len(discarded) == len(candidates) {
		return len(discarded), nil
	}
	withContainer, err := e.sandboxes.RunsWithIdleDockerSandbox(ctx, candidates)
	for _, runID := range withContainer {
		if _, done := discarded[runID]; done {
			continue
		}
		if e.discardIdleRunContainer(ctx, runID, now) {
			discarded[runID] = struct{}{}
		}
	}
	return len(discarded), err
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
	// Keep the idle recheck and teardown together under the state lock.
	// Approvals must acquire this lock even when using a per-run writer.
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	run, err := e.repo.RunWithNodes(runID)
	if err != nil || run.ID == "" || !runContainerIdle(run, now) && !e.releasedBorrowerChild(run, now) {
		return false
	}
	if e.foreignWorkspaceBind(run) {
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

// A child has no admission slot of its own. Only accelerate its teardown
// while the same checkout's top-level borrower is still released.
func (e *Engine) releasedBorrowerChild(run domain.Run, now time.Time) bool {
	if run.ExecutionContext.ParentRunID == "" {
		return false
	}
	owner := workspaceRunID(run)
	seen := map[string]bool{}
	for {
		if seen[run.ID] || !run.UsesConversationWorkspace() || !sharesWorkspace(run) || workspaceRunID(run) != owner {
			return false
		}
		if (run.Status != "waiting" && run.Status != "failed") || !run.WorkspaceCleanedAt.IsZero() ||
			now.Before(run.WorkspaceCleanupNotBefore) || run.HasActiveNode() {
			return false
		}
		parent := run.ExecutionContext.ParentRunID
		if parent == "" {
			return run.AdmissionState == "released" && idleSOPStatus(run)
		}
		seen[run.ID] = true
		var err error
		run, err = e.repo.RunWithNodes(parent)
		if err != nil || run.ID == "" {
			return false
		}
	}
}

func runContainerIdle(run domain.Run, now time.Time) bool {
	if !run.WorkspaceCleanedAt.IsZero() || now.Before(run.WorkspaceCleanupNotBefore) || run.HasActiveNode() {
		return false
	}
	if run.AdmissionState == "released" && borrowsConversationWorkspace(run) && sharesWorkspace(run) && idleSOPStatus(run) {
		return true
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
