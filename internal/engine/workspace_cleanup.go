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
			e.kickCancelledBranchRetries(time.Now().UTC())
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
	for _, id := range e.repo.PendingWorkspaceCleanupIDs() {
		visit(domain.Run{ID: id})
	}
	for _, run := range e.repo.FailedRunnerCleanupRuns() {
		visit(run)
	}
	for _, run := range e.repo.IdleReclaimableSOPRuns(now.Add(-ConversationWorkspaceIdleTimeout())) {
		visit(run)
	}
	for _, run := range e.repo.CleanedSOPRunsHoldingAdmission() {
		visit(run)
	}
	// Recheck a page of older claims for missing Runner tasks and leftover
	// caches. Newly finished runs, unreleased slots and failed cleanup tasks
	// above take priority regardless of the size of the historical backlog.
	for _, run := range e.nextCleanupAuditPage() {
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

func (e *Engine) nextCleanupAuditPage() []domain.Run {
	e.cleanupAuditMu.Lock()
	defer e.cleanupAuditMu.Unlock()
	page, next, err := e.repo.CleanupAuditPage(e.cleanupAuditAfter)
	if err != nil {
		log.Printf("workspace cleanup audit: %v", err)
		return nil
	}
	e.cleanupAuditAfter = next
	return page
}

// recoverMissingPreviewFinalizers covers the crash window after a run is
// persisted as succeeded but before BeginFinalization wrote the preview row
// and cleanup hold. Sweep must run this before terminal workspace cleanup.
func (e *Engine) recoverMissingPreviewFinalizers() {
	if e.preview == nil {
		return
	}
	for _, run := range e.repo.UnclaimedSuccessfulRuns() {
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

// The checkpoint lease still protects the retained checkout. Trim only
// disposable caches when this run would otherwise be eligible for removal.
func (e *Engine) pruneBuildCachesAfterCheckpointFailure(run domain.Run, token string, now time.Time, idleTimeout time.Duration) {
	if e.sandboxes == nil || run.IsWorkspace() || run.Status != "succeeded" && run.Status != "cancelled" ||
		e.defaultExecutionRunner(run) != "" || e.foreignWorkspaceBind(run) {
		return
	}
	// The durable checkpoint lease and checkout lock protect the files.
	// Do not hold the process-wide scheduler lock across filesystem I/O.
	current, err := e.repo.RunWithNodes(run.ID)
	// Terminal bookkeeping can change Revision while the checkpoint is
	// streaming. Re-read the run and require the same execution and owner.
	if err != nil || current.ID == "" || current.Generation != run.Generation || current.Status != run.Status ||
		!current.WorkspaceCleanedAt.IsZero() || e.defaultExecutionRunner(current) != "" || e.foreignWorkspaceBind(current) ||
		now.Before(current.WorkspaceCleanupNotBefore) || !e.leasedCheckpointIdle(current, token) {
		return
	}
	meta, ok := e.repo.WorkspaceCheckpoint(run.ID)
	if !ok || meta.LeaseToken != token || meta.LeaseUntil == nil || !meta.LeaseUntil.After(time.Now().UTC()) ||
		meta.FollowUp && !meta.Released() && now.Before(meta.LastUsedAt.Add(idleTimeout)) {
		return
	}
	checkouts := []string{}
	for _, rc := range current.RepositoryContexts() {
		if rc.WorkspaceDir != "" {
			checkouts = append(checkouts, rc.WorkspaceDir)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e.runEnvMu.Lock()
	env := e.runEnvs[run.ID]
	e.runEnvMu.Unlock()
	if env == nil {
		err = e.sandboxes.PruneRunBuildCaches(ctx, run.ID, checkouts)
	} else if env.nodeMu.TryLock() {
		defer env.nodeMu.Unlock()
		if !env.preparing.Load() && env.activeExecutions.Load() == 0 {
			err = runtime.PruneWorkspaceBuildCaches(ctx, env.Workspace(), checkouts)
		}
	}
	if err != nil {
		log.Printf("prune retained workspace caches %s: %v", run.ID, err)
	}
}

func (e *Engine) cleanupWorkspace(run domain.Run, now time.Time) {
	if run.Status == "running" || run.Status == "queued" {
		return
	}
	runnerID := e.defaultExecutionRunner(run)
	if !run.WorkspaceCleanedAt.IsZero() {
		// A checkpoint claim marks the workspace before its files are removed.
		// Only its lease holder may release the slot while cleanup is in flight.
		if meta, _, err := e.repo.ReadWorkspaceCheckpoint(run.ID); err != nil || meta.LeaseUntil != nil && meta.LeaseUntil.After(now) {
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
		e.releaseIdleSOPAdmission(run, now)
		return
	}
	managed, checkpointClaimed, releaseCheckpoint, checkpointErr := e.claimIdleConversationWorkspace(run, now)
	if releaseCheckpoint != nil {
		defer releaseCheckpoint()
	}
	if checkpointErr != nil {
		log.Printf("preserve workspace %s: %v", run.ID, checkpointErr)
		e.releaseIdleSOPAdmission(run, now)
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
	if err := e.reclaimClaimedWorkspace(run, checkpointClaimed); err != nil {
		log.Printf("cleanup workspace %s: %v", run.ID, err)
		return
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

// cleanupCancelledRunBranches deletes the remote work branches a cancelled run
// leaves without an MR/PR. A branch whose review state the code host could
// not report this time is kept and checked again by the background sweep; see
// cancelled_branch_retry.go.
func (e *Engine) cleanupCancelledRunBranches(run domain.Run) {
	run, pass := e.deleteCancelledRunBranches(run, false)
	e.settleCancelledBranchRetry(run, pass, time.Now().UTC())
}

// deleteCancelledRunBranches returns the stored run and what the pass left.
// A retry skips the local branch of a shared checkout: it runs long after the
// cancel, when that checkout belongs to the runs still using it.
func (e *Engine) deleteCancelledRunBranches(run domain.Run, retry bool) (domain.Run, cancelledBranchPass) {
	var pass cancelledBranchPass
	// The terminal sweep passes a row-and-nodes snapshot without artifacts;
	// MR links live in the MR-bearing artifacts' bodies.
	if stored, ok := e.repo.RunProgress(run.ID); ok {
		run = stored
	}
	if len(domain.ResolveRunDeliveryMRs(e.withMRArtifactBodies(run), nil)) > 0 {
		if retry {
			pass.outcomes = append(pass.outcomes, "运行产物里已有 MR/PR 链接，工作分支保留")
		}
		return run, pass
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	shared := sharesWorkspace(run) && !retry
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
		remote := repositoryCheckoutRemote(rc)
		if remote == "" {
			continue
		}
		label := strings.TrimSpace(rc.Name)
		if label == "" {
			label = rc.RepositoryID
		}
		mr, hasReview, err := e.workBranchReview(ctx, run, rc, branch)
		if err != nil {
			// An unknown review state is not "no review": deleting the branch
			// would close a review that cannot be reopened without it.
			if errors.Is(err, domain.ErrMRLookupUnavailable) {
				e.noteCancelledBranchKept(run.ID, label, branch, fmt.Sprintf("无法确认它是否已有 MR/PR（%v）", err))
			} else {
				pass.failures = append(pass.failures, cancelledBranchLookupFailure{repository: label, branch: branch, err: err})
			}
			continue
		}
		if hasReview {
			if retry {
				pass.outcomes = append(pass.outcomes, fmt.Sprintf("工作分支 %s（%s）已有 MR/PR %s，已保留", branch, label, mr.URL))
			}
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
		gitCtx := e.gitContextForRepository(ctx, e.runRequesterID(run), rc, remote)
		deleted, err := gitwork.DeleteRemoteWorkBranch(gitCtx, remote, branch)
		switch {
		case err != nil:
			log.Printf("cleanup cancelled remote branch %s on %s: %v", branch, rc.Name, err)
			if retry {
				pass.outcomes = append(pass.outcomes, fmt.Sprintf("确认工作分支 %s（%s）没有 MR/PR，但删除失败：%v", branch, label, err))
			}
		case deleted:
			log.Printf("cleaned cancelled remote branch %s on %s", branch, rc.Name)
			if retry {
				pass.outcomes = append(pass.outcomes, fmt.Sprintf("已确认工作分支 %s（%s）没有 MR/PR，已删除", branch, label))
			}
		case retry:
			pass.outcomes = append(pass.outcomes, fmt.Sprintf("工作分支 %s（%s）已不在远端", branch, label))
		}
	}
	return run, pass
}

// workBranchReview asks the code host whether branch already backs an MR/PR.
// Deleting such a branch closes the review, and an MR opened by a custom node,
// a person, or an agent cancelled before writing its artifact is not quoted by
// any artifact. It reads as the run did (its project and the responsible
// user's token), so a project Owner without a token does not hide the PR.
func (e *Engine) workBranchReview(ctx context.Context, run domain.Run, rc domain.RepositoryContext, branch string) (domain.DeliveryMR, bool, error) {
	project := strings.TrimSpace(rc.GongfengProjectID)
	if project == "" {
		// A filesystem-only bare remote has no hosting service. For a network
		// remote, a missing project binding cannot establish the absence of a PR.
		remote := repositoryCheckoutRemote(rc)
		if filepath.IsAbs(remote) || strings.HasPrefix(remote, "file://") {
			return domain.DeliveryMR{}, false, nil
		}
		return domain.DeliveryMR{}, false, domain.ErrMRLookupUnavailable
	}
	var (
		mr    domain.DeliveryMR
		found bool
		err   error
	)
	if e.FindRunBranchMR == nil && e.FindBranchMR == nil && e.FindBranchMRAsRun == nil {
		return domain.DeliveryMR{}, false, domain.ErrMRLookupUnavailable
	}
	query := domain.BranchMRQuery{ProjectID: run.ExecutionContext.ProjectID, RemoteProject: project, SourceBranch: branch, ResponsibleUserID: e.runRequesterID(run)}
	if strings.HasPrefix(project, "github:") && query.ResponsibleUserID > 0 {
		if credential, ok := e.repo.GitHTTPCredentialForHost(ctx, query.ResponsibleUserID, "github.com"); ok {
			query.GitToken = credential.Token
		}
	}
	if e.FindRunBranchMR != nil {
		mr, found, err = e.FindRunBranchMR(query)
	} else {
		if e.FindBranchMRAsRun != nil {
			mr, found, err = e.FindBranchMRAsRun(repositoryForContext(rc), branch, e.runRequesterID(run))
		} else {
			mr, found, err = e.FindBranchMR(project, branch)
		}
	}
	if err != nil {
		log.Printf("keep cancelled run %s branch %s on %s: MR lookup failed: %v", run.ID, branch, rc.Name, err)
		return domain.DeliveryMR{}, false, err
	}
	if found {
		log.Printf("keep cancelled run %s branch %s on %s: it backs %s", run.ID, branch, rc.Name, mr.URL)
	}
	return mr, found, nil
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

func (e *Engine) reclaimLocalRunWorkspace(run domain.Run, retainCache bool) error {
	runID := run.ID
	removeWorkspace := func(id string) error {
		return e.sandboxes.ReclaimRunWorkspace(id, run.WorkflowSnapshot.SandboxSnapshot, retainCache)
	}
	if err := e.closeRunEnvironment(context.Background(), runID, removeWorkspace); err != nil {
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

func (e *Engine) releaseIdleSOPAdmission(run domain.Run, now time.Time) {
	if run.IsWorkspace() || run.HistoricalGroup() || run.ExecutionContext.ParentRunID != "" ||
		run.AdmissionState == "released" || run.AdmissionState == "unstarted" ||
		(!idleSOPStatus(run) && run.Status != "cancelled") || now.Before(run.WorkspaceCleanupNotBefore) ||
		!e.sopWorkspaceTreeIdle(run) {
		return
	}
	released, err := e.repo.ReleaseIdleSOPAdmission(run.ID, run.Revision, now, ConversationWorkspaceIdleTimeout())
	if err != nil {
		log.Printf("release idle LOOP admission %s: %v", run.ID, err)
	} else if released {
		e.publish(run.ID)
		e.wakeRunClaimLoop()
	}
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
		if runtime.MayHaveRunContainer(run.WorkflowSnapshot.SandboxSnapshot) {
			e.sandboxes.DiscardRunContainer(context.Background(), runID)
		}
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
	if !e.sopWorkspaceTreeIdle(run) {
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
	// This one projection includes every unclaimed workspace (including
	// shared conversations and failed checkpoint saves) and active restores.
	live, err := e.repo.LiveSandboxRunIDs()
	if err != nil {
		log.Printf("keep workspace files, dependency caches and containers: live run lookup failed: %v", err)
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
	return e.reclaimRunContainer(ctx, runID, now, nil)
}

// reclaimRunContainer tears down an idle local sandbox. expectedRevision is set when
// a machine administrator explicitly releases the run from the resource console:
// the revision, edit-window, lease and active-node guards still apply, but the
// automatic terminal/waiting TTL that protects follow-up runs does not.
func (e *Engine) reclaimRunContainer(ctx context.Context, runID string, now time.Time, expectedRevision *int) bool {
	// Retry and Approve take this lock before resuming a run.
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	run, err := e.repo.RunWithNodes(runID)
	adminRelease := expectedRevision != nil
	if ctx.Err() != nil || err != nil || run.ID == "" || adminRelease && (run.Revision != *expectedRevision || e.defaultExecutionRunner(run) != "") || !runContainerReclaimable(run, now, adminRelease) || e.foreignWorkspaceBind(run) {
		return false
	}
	// Checkpoint errors and backoff govern file reclamation. An active lease
	// or follow-up window also protects the environment from idle teardown; an
	// explicit administrator release skips only the automatic idle windows.
	if meta, managed, err := e.repo.ReadWorkspaceCheckpoint(runID); err != nil || managed &&
		(meta.LeaseUntil != nil && meta.LeaseUntil.After(now) || !adminRelease && meta.FollowUp && now.Before(meta.LastUsedAt.Add(ConversationWorkspaceIdleTimeout()))) {
		return false
	}
	if !e.sopWorkspaceTreeIdle(run) {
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
	if err := e.closeRunEnvironment(ctx, runID, nil); err != nil {
		log.Printf("release idle run sandbox %s: %v", runID, err)
		return false
	}
	return true
}

func runContainerIdle(run domain.Run, now time.Time) bool {
	return runContainerReclaimable(run, now, false)
}

// runContainerReclaimable reports whether a run's containers may be torn down.
// adminRelease keeps every protection except the automatic idle TTL, so a
// machine administrator can reclaim a container right after a run ends.
func runContainerReclaimable(run domain.Run, now time.Time, adminRelease bool) bool {
	if !run.WorkspaceCleanedAt.IsZero() || now.Before(run.WorkspaceCleanupNotBefore) || now.Before(run.WorkspaceEditUntil) || run.HasActiveNode() {
		return false
	}
	switch run.Status {
	case "succeeded", "failed", "cancelled":
		return adminRelease || !run.UpdatedAt.After(now.Add(-idleTerminalRunContainerTTL))
	case "waiting":
		return adminRelease || !run.UpdatedAt.After(now.Add(-idleWaitingRunContainerTTL))
	default:
		return false
	}
}

// settleOrphan marks an unowned run and its in-flight nodes as failed.
// Only release or rebind its workspace after the status is durable.
func (e *Engine) settleOrphan(runID, reason string) bool {
	e.stopRunScheduler(runID)
	status := orphanSettleStatus(reason)
	stored := e.updateRunAt(runID, false, func(r *domain.Run) {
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
	if stored && status == "cancelled" {
		e.cleanupRunWorkspace(runID)
	}
	return stored
}

func isLiveStatus(status string) bool {
	return status == "running" || status == "waiting"
}
