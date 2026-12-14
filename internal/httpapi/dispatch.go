package httpapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/application/delivery"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

type dispatchRequest struct {
	previewDraft                                      *domain.WorkflowDefinition
	Language                                          string
	IssueID, WorkflowID, ScheduleJobID, TriggerOrigin string
	WorkspaceRunID                                    string
	Rerun                                             bool
	TriggerUserID                                     int64
	// ChatOrigin is the IM conversation the start was requested in; the
	// run's progress goes back there.
	ChatOrigin *domain.BotChatOrigin
	// Clarification is what the user and the assistant settled in a
	// conversation before dispatching.
	Clarification       string
	plannedRepositories *[]string
	approval            *delivery.Approval
}

type botStartOriginKey struct{}

// withBotStartOrigin marks the LOOP starts made with ctx as requested in an
// IM conversation.
func withBotStartOrigin(ctx context.Context, origin domain.BotChatOrigin) context.Context {
	return context.WithValue(ctx, botStartOriginKey{}, origin)
}

func botStartOriginFrom(ctx context.Context) (domain.BotChatOrigin, bool) {
	origin, ok := ctx.Value(botStartOriginKey{}).(domain.BotChatOrigin)
	return origin, ok
}

type issueDispatchPlan struct {
	project      domain.Project
	workflowID   string
	repositories []domain.RepositoryContext
	execution    domain.TelemetryContext
}

func loadIssueForDispatch(d *deps, issueID string, afterReopen bool, lang locale.Language) (domain.Issue, int64, error) {
	issue, ok := d.repo.Issue(issueID)
	if !ok {
		return domain.Issue{}, 0, HTTPError{http.StatusNotFound, "issue not found"}
	}
	if reason := issue.ExecutionBlockedReason(); reason != "" &&
		!(afterReopen && issue.DeliveryLocked() && !issue.ManuallyClosed() && !issue.TrackerClosed() && issue.CloseSource != "external") {
		return domain.Issue{}, 0, HTTPError{http.StatusConflict, reason}
	}
	if reason := domain.IssuePrerequisitesBlockedReason(d.repo.UnmetIssuePrerequisites(issue), lang); reason != "" {
		return domain.Issue{}, 0, HTTPError{http.StatusConflict, reason}
	}
	responsible, err := d.repo.ResponsibleUser(issue)
	if err != nil {
		return domain.Issue{}, 0, HTTPError{http.StatusConflict, err.Error()}
	}
	return issue, responsible.ID, nil
}

func planIssueDispatch(d *deps, req dispatchRequest, issue domain.Issue, responsibleUserID int64) (issueDispatchPlan, error) {
	runUserID := responsibleUserID
	if req.TriggerUserID > 0 {
		if user, ok := d.repo.User(req.TriggerUserID); ok && user.ID > 0 {
			runUserID = user.ID
		}
	}
	scheduled := strings.TrimSpace(req.ScheduleJobID) != ""
	if issue.WithoutSOP() {
		if scheduled {
			return issueDispatchPlan{}, HTTPError{http.StatusConflict, "该需求不使用 LOOP"}
		}
		if strings.TrimSpace(req.WorkflowID) == "" {
			return issueDispatchPlan{}, HTTPError{http.StatusBadRequest, "该需求不使用 LOOP，请先选择要运行的 LOOP"}
		}
	}
	project, _ := d.repo.Project(issue.ProjectID)
	workflowID := strings.TrimSpace(req.WorkflowID)
	if workflowID == "" {
		workflowID = issue.WorkflowID
	}
	if workflowID == "" {
		if playbook := domain.ResolveSOPBindings(issue, project); len(playbook) > 0 {
			workflowID = playbook[0].WorkflowID
		}
	}
	if workflowID == "" {
		if wf, ok := d.repo.Workflow(repo.ProjectIssueWorkflowID(issue.ProjectID)); ok && wf.ID != "" {
			workflowID = wf.ID
		}
	}
	if workflowID == "" {
		workflowID = repo.DefaultWorkflowID(issue.Source, issue.Kind)
	}
	if workflowID == "" {
		workflowID = project.WorkflowID
	}
	if workflowID == "" {
		return issueDispatchPlan{}, HTTPError{http.StatusBadRequest, "issue requires a workflow (bind to LOOP first)"}
	}
	var wf domain.WorkflowDefinition
	if draft := req.previewDraft; draft != nil {
		if draft.ID != workflowID || draft.ProjectID != issue.ProjectID {
			return issueDispatchPlan{}, HTTPError{http.StatusBadRequest, "请重新规划当前项目的流程"}
		}
		wf = *draft
	} else if stored, ok := d.repo.Workflow(workflowID); ok {
		wf = stored
	} else {
		return issueDispatchPlan{}, HTTPError{http.StatusBadRequest, fmt.Sprintf("LOOP %s 不存在或已被删除，请重新选择", workflowID)}
	}
	if !wf.Generic && !wf.Shared && wf.ProjectID != "" && wf.ProjectID != issue.ProjectID {
		return issueDispatchPlan{}, HTTPError{http.StatusForbidden, "不能运行其他项目的私有 LOOP"}
	}
	if wf.Status == "archived" {
		return issueDispatchPlan{}, HTTPError{http.StatusConflict, "该 LOOP 已归档，请先恢复或选择其他流程"}
	}
	if issue.SOPBindings != nil {
		if binding, ok := domain.ResolveSOPBinding(issue, project, workflowID); ok && binding.AssigneeUserID > 0 {
			if user, found := d.repo.User(binding.AssigneeUserID); found && user.ID > 0 {
				runUserID = user.ID
			}
		}
	}
	hasSameSOP := d.repo.IssueHasTaskForWorkflow(issue.ID, workflowID)
	// A schedule only picks up untouched issues; another LOOP lane is a human decision.
	if scheduled && d.repo.IssueHasTask(issue.ID) {
		return issueDispatchPlan{}, HTTPError{http.StatusConflict, "该需求已经跑过 LOOP"}
	}
	if !scheduled && !req.Rerun && hasSameSOP {
		return issueDispatchPlan{}, HTTPError{http.StatusConflict, "该需求的这条 LOOP 已经跑过，如需重新执行请明确选择重新运行"}
	}
	if req.Rerun && !hasSameSOP {
		return issueDispatchPlan{}, HTTPError{http.StatusBadRequest, "该需求尚未运行这条 LOOP，不能使用重新运行"}
	}
	if req.plannedRepositories != nil {
		scoped, err := delivery.ScopeRepositories(issue, d.repo.IssueRepositoryIDs(issue), *req.plannedRepositories)
		if err != nil {
			return issueDispatchPlan{}, err
		}
		issue = scoped
	}
	repositories, err := issueRunRepositories(d, issue, scheduled)
	if err != nil {
		return issueDispatchPlan{}, err
	}
	execution := domain.TelemetryContext{
		Language:  req.Language,
		ProjectID: issue.ProjectID, IssueID: issue.ID, TAPDID: issue.RequirementTAPDID(), ResponsibleUserID: runUserID, IssueNumber: issue.Number,
		ScheduleJobID: strings.TrimSpace(req.ScheduleJobID), WorkspaceRunID: req.WorkspaceRunID,
		IssueRunnerID: strings.TrimSpace(issue.ExecutionRunnerID),
	}
	return issueDispatchPlan{
		project: project, workflowID: workflowID, repositories: repositories, execution: execution,
	}, nil
}

// issueRunRepositories is shared by dispatched LOOPs and explicit squad assignments.
// Chat-only questions never call it or create a branch.
func issueRunRepositories(d *deps, issue domain.Issue, scheduled bool) ([]domain.RepositoryContext, error) {
	repositoryIDs := d.repo.IssueRepositoryIDs(issue)
	var boundRepositories []domain.Repository
	for _, id := range repositoryIDs {
		repository, found := d.repo.Repository(id)
		if !found || repository.ProjectID != issue.ProjectID {
			return nil, HTTPError{http.StatusBadRequest, "bound repository is invalid"}
		}
		boundRepositories = append(boundRepositories, repository)
	}
	branchSelection := issue
	if len(boundRepositories) > 0 && legacyIssueDefaultBranch(branchSelection.BaseBranch, boundRepositories[0]) {
		branchSelection.BaseBranch = ""
	}
	if err := normalizeIssueRepositoryBranches(&branchSelection, boundRepositories); err != nil {
		return nil, HTTPError{http.StatusBadRequest, err.Error()}
	}
	var repositories []domain.RepositoryContext
	for _, repo := range boundRepositories {
		rc := repositoryRunContext(repo)
		if selectedWorkBranch := branchSelection.WorkBranchForRepository(repo.ID); selectedWorkBranch != "" {
			rc.WorkBranch = selectedWorkBranch
			rc.RequireExistingWorkBranch = true
		}
		if scheduled && !rc.RequireExistingWorkBranch {
			if integ := domain.NormalizeIntegrateBranch(repo.IntegrateBranch); integ != "" {
				rc.IntegrateBranch = integ
				rc.BaseBranch = integ
			}
		}
		repositories = append(repositories, rc)
	}
	references, err := issueReferenceRepositories(d.repo, issue, repositoryIDs)
	if err != nil {
		return nil, HTTPError{http.StatusBadRequest, err.Error()}
	}
	for _, ref := range references {
		rc := repositoryRunContext(ref)
		rc.ReadOnly, rc.ReferenceOnly = true, true
		rc.PipelineProjectID, rc.PipelineDefID, rc.PipelineURLPattern = 0, 0, ""
		repositories = append(repositories, rc)
	}
	return repositories, nil
}

// maxDispatchClarificationBytes bounds the conversation clarification a
// dispatch freezes into the run input.
const maxDispatchClarificationBytes = 16 << 10

// issueRunInput freezes the requirement for a run. agreed is the
// clarification settled in a conversation; the issue does not store it, so
// without it the run only sees the saved summary.
func issueRunInput(issue domain.Issue, agreed string, languages ...locale.Language) (string, domain.ClarificationInput) {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	description, embedded := splitClarificationDescription(issue.Description)
	input := issue.Title + "\n\n" + description
	if block := issue.IdentityBlockFor(lang); block != "" {
		input += "\n\n" + block
	}
	status := issue.Clarification.Status
	ready := status == domain.ClarificationReady || status == ""
	clarified := ""
	if ready {
		summary := strings.TrimSpace(issue.Clarification.Summary)
		if summary == "" {
			summary = embedded // Older issues may only have a conclusion in the description.
		}
		if summary != "" {
			clarified = "\n\nClarification summary:\n" + summary
		}
	}
	agreed = strings.TrimSpace(agreed)
	if agreed != "" {
		clarified += "\n\nClarification agreed with the user in the AI workspace conversation (the user's answers are part of the requirement; do not ask them again):\n" + agreed
	}
	switch {
	case clarified != "":
	case !ready:
		return input, domain.ClarificationInput{Status: "not_ready"}
	default:
		return input, domain.ClarificationInput{Status: "missing"}
	}
	revision := sha256.Sum256([]byte(clarified))
	out := domain.ClarificationInput{Status: "included", Revision: fmt.Sprintf("%x", revision[:6])}
	if agreed != "" {
		out.Source = "conversation"
	}
	return input + clarified, out
}

func dispatchIssue(d *deps, req dispatchRequest) (domain.Task, error) {
	issue, responsibleUserID, err := loadIssueForDispatch(d, req.IssueID, false, locale.Language(req.Language))
	if err != nil {
		return domain.Task{}, err
	}
	if req.approval != nil && !req.approval.MatchesIssue(issue) {
		return domain.Task{}, HTTPError{http.StatusConflict, "需求已变化，请重新规划"}
	}
	if issue.AssigneeUserID == 0 {
		issue, err = d.repo.PatchIssue(issue.ID, func(current *domain.Issue) error {
			if current.AssigneeUserID == 0 {
				current.AssigneeUserID = responsibleUserID
			}
			return nil
		})
		if err != nil {
			if errors.Is(err, repo.ErrIssueNotFound) {
				return domain.Task{}, HTTPError{http.StatusNotFound, err.Error()}
			}
			return domain.Task{}, err
		}
	}
	plan, err := planIssueDispatch(d, req, issue, responsibleUserID)
	if err != nil {
		return domain.Task{}, err
	}
	if req.approval != nil {
		wf, ok := d.repo.Workflow(plan.workflowID)
		if !ok || !req.approval.MatchesExecution(wf, plan.repositories, plan.execution) {
			return domain.Task{}, HTTPError{http.StatusConflict, "流程或执行范围已变化，请重新规划"}
		}
	}
	project, workflowID, repositories := plan.project, plan.workflowID, plan.repositories
	scheduled := plan.execution.ScheduleJobID != ""
	input, clarification := issueRunInput(issue, req.Clarification, locale.Language(req.Language))
	// Assign workspace directories before building the prompt so the Agent
	// sees the real per-repository directories. The engine re-assigns the
	// same values.
	domain.AssignRepositoryDirs(repositories)
	if len(repositories) > 0 && req.WorkspaceRunID == "" {
		if len(repositories) == 1 {
			input += "\n\nRepository context (frozen): the repository is checked out in a first-level subdirectory; LOOP deliverables stay at the workspace root"
		} else {
			input += "\n\nRepository context (frozen, multi-repository): every repository below is checked out side by side; follow each repository’s access mode"
		}
		for _, rc := range repositories {
			if rc.ReferenceOnly {
				input += fmt.Sprintf("\n- reference only: %s at ./%s (branch %s). Read for context only. Do not modify, commit, push or open a merge request.", rc.Name, rc.WorkspaceDir, rc.BaseBranch)
				continue
			}
			input += fmt.Sprintf("\n- repository: %s (%s)\n  - provider: %s\n  - base branch: %s\n  - clone URL: %s\n  - local directory: ./%s (code changes for this repository MUST be written inside this directory)", rc.Name, rc.GongfengProjectID, rc.Provider, rc.BaseBranch, domain.StripURLCredentials(rc.CloneURL), rc.WorkspaceDir)
			input += fmt.Sprintf("\n  - merge request target branch: %s", rc.BaseBranch)
			if rc.RequireExistingWorkBranch {
				input += fmt.Sprintf("\n  - existing work branch: %s (continue directly on this remote branch; do not create or rename a work branch; fail if the branch does not exist; create or update its MR targeting %s)", rc.WorkBranch, rc.BaseBranch)
			} else {
				input += " (the platform prepares the work branch from this baseline. Target the baseline when opening the MR.)"
			}
			if scheduled && strings.TrimSpace(rc.IntegrateBranch) != "" {
				input += fmt.Sprintf("\n  - scheduled integration branch: %s\n  - configured main branch: %s\n  - before this LOOP starts, AgentFlow merges the configured main branch into the integration baseline (never the other way); the workspace is checked out from that baseline. After the LOOP, only the work branch is merged back to the integration baseline. Humans merge the baseline into the configured main branch.", rc.IntegrateBranch, rc.DefaultBranch)
			}
		}
		input += "\n- LOOP deliverables (fix-plan.md and other reports not tied to one repository) go to the workspace root, never inside a repository directory\n- do not write to any host absolute path"
	}
	input = appendSOPHandoff(issue, project, workflowID, input)
	// runs.input is TEXT. A requirement whose frozen input outgrows it used to
	// reach MySQL and fail with a raw 1406 error after the task was reserved.
	if runInputTooLong(input) {
		return domain.Task{}, HTTPError{http.StatusBadRequest, locale.Language(req.Language).Text(
			"需求内容超过单次运行可接受的 256 KiB，请精简需求描述后重试",
			"This requirement is longer than the 256 KiB a single run can accept. Trim the description and try again.",
		)}
	}
	taskID, dispatchMode := primaryTaskID(issue.ID, workflowID), "primary"
	if scheduled {
		dispatchMode = "scheduled"
	}
	if req.Rerun {
		taskID, dispatchMode = fmt.Sprintf("task-%d", time.Now().UnixNano()), "rerun"
	}
	triggerOrigin := strings.TrimSpace(req.TriggerOrigin)
	if triggerOrigin == "" {
		if scheduled {
			triggerOrigin = "timer"
		} else {
			triggerOrigin = "manual"
		}
	}
	var displayRepository domain.RepositoryContext
	if len(repositories) > 0 {
		displayRepository = repositories[0]
	}
	task := domain.Task{ID: taskID, IssueID: issue.ID, AgentID: issue.AssigneeID, WorkflowID: workflowID, Status: "queued", Repository: displayRepository, DispatchMode: dispatchMode, ScheduleJobID: strings.TrimSpace(req.ScheduleJobID), TriggerOrigin: triggerOrigin}
	stored, created, err := d.repo.ReserveIssueDispatch(task)
	if err != nil {
		if errors.Is(err, repo.ErrIssueNotFound) {
			return domain.Task{}, HTTPError{http.StatusNotFound, err.Error()}
		}
		return domain.Task{}, err
	}
	if !created {
		if scheduled {
			return domain.Task{}, HTTPError{http.StatusConflict, "该需求的这条 LOOP 已经跑过"}
		}
		return domain.Task{}, HTTPError{http.StatusConflict, "该需求的这条 LOOP 正在创建或已经完成首次执行，请选择重新运行"}
	}
	var previousStatus, previousTaskID string
	if req.WorkspaceRunID == "" {
		if _, err := d.repo.PatchIssue(issue.ID, func(current *domain.Issue) error {
			previousStatus, previousTaskID = current.Status, current.LatestTaskID
			current.LatestTaskID = stored.ID
			current.Status = "in_progress"
			return nil
		}); err != nil {
			if releaseErr := d.repo.ReleaseTaskReservation(stored.ID); releaseErr != nil {
				return domain.Task{}, errors.Join(err, releaseErr)
			}
			return domain.Task{}, err
		}
	}
	exec := plan.execution
	exec.TaskID = taskID
	exec.ClarificationInput = &clarification
	if req.TriggerUserID > 0 && req.TriggerUserID == exec.ResponsibleUserID {
		exec.KnowledgeUserID = req.TriggerUserID
	}
	origin := req.ChatOrigin
	if origin != nil && origin.ProjectID == issue.ProjectID {
		origin.IssueID, origin.RunID = issue.ID, ""
		if err := d.repo.RecordBotChatOrigin(*origin); err != nil {
			log.Printf("bot chat origin of issue %s not recorded: %v", issue.ID, err)
		} else {
			exec.BotOriginID = repo.BotIssueOriginID(origin.ConversationID, issue.ID)
		}
	}
	run, err := d.engine.StartWithRepositoriesContext(workflowID, input, repositories, exec)
	if err != nil {
		if req.WorkspaceRunID != "" {
			if releaseErr := d.repo.ReleaseTaskReservation(task.ID); releaseErr != nil {
				return domain.Task{}, errors.Join(err, releaseErr)
			}
			if errors.Is(err, repo.ErrWorkspaceInUse) {
				return domain.Task{}, HTTPError{http.StatusConflict, err.Error()}
			}
			return domain.Task{}, err
		}
		// No run exists, so the queued reservation and the status prepared for it
		// must not survive a failed start. Keeping them left a failed task whose
		// LOOP never ran, blocked the requirement, and made every later scheduled
		// dispatch answer "该需求已经跑过 LOOP".
		if releaseErr := d.repo.ReleaseTaskReservation(stored.ID); releaseErr != nil {
			return domain.Task{}, errors.Join(err, releaseErr)
		}
		if restoreErr := restoreIssueAfterFailedDispatch(d, issue.ID, stored.ID, previousStatus, previousTaskID); restoreErr != nil {
			return domain.Task{}, errors.Join(err, restoreErr)
		}
		return domain.Task{}, err
	}
	markIssueRunActive(d, issue.ID, stored.ID)
	if exec.BotOriginID != "" {
		origin.RunID = run.ID
		if err := d.repo.RecordBotChatOrigin(*origin); err != nil {
			log.Printf("bot chat origin of run %s not recorded: %v", run.ID, err)
		}
	}
	// Bind only after the run actually starts. A second lane keeps the LOOP
	// that already ran; a stored list of several LOOPs is left unchanged.
	// A failed start returns above and does not reach this write.
	alreadyStarted := strings.TrimSpace(issue.WorkflowID) != "" && issue.WorkflowID != workflowID && d.repo.IssueHasTaskForWorkflow(issue.ID, issue.WorkflowID)
	if _, err := d.repo.PatchIssue(issue.ID, func(current *domain.Issue) error {
		if req.WorkspaceRunID != "" {
			current.LatestTaskID = stored.ID
			current.Status = "in_progress"
		}
		if current.WithoutSOP() {
			current.SOPMode, current.AutomationState = domain.IssueSOPUse, "eligible"
		}
		if len(current.SOPBindings) > 1 {
			if strings.TrimSpace(current.WorkflowID) == "" {
				current.WorkflowID = workflowID
			}
		} else if !alreadyStarted && current.WorkflowID == issue.WorkflowID {
			current.WorkflowID = workflowID
			if len(current.SOPBindings) == 1 {
				current.SOPBindings[0].WorkflowID = workflowID
			}
		}
		return nil
	}); err != nil {
		return domain.Task{}, err
	}
	// Starting the issue over is not a retry of the previous run, so the
	// container that run was holding for a retry has no reader left.
	d.engine.SupersedeIssueRuns(issue.ID, run.ID)
	task.RunID, task.Status, task.Repository = run.ID, taskStatusFromRun(run.Status), run.Repository
	if err := d.repo.PutTask(task); err != nil {
		return domain.Task{}, err
	}
	stored, _ = d.repo.Task(task.ID)
	return stored, nil
}

func primaryTaskID(issueID, workflowID string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(issueID) + "\n" + strings.TrimSpace(workflowID)))
	return fmt.Sprintf("task-primary-%x", sum[:12])
}

func appendSOPHandoff(issue domain.Issue, project domain.Project, workflowID, input string) string {
	bindings := domain.ResolveSOPBindings(issue, project)
	index := -1
	var current domain.IssueSOPBinding
	for i, binding := range bindings {
		if binding.WorkflowID == workflowID {
			index = i
			current = binding
			break
		}
	}
	if index < 0 {
		return input
	}
	prev := make([]domain.IssueSOPBinding, 0, len(current.DependsOn)+1)
	if len(current.DependsOn) > 0 {
		want := map[string]bool{}
		for _, id := range current.DependsOn {
			want[id] = true
		}
		for _, binding := range bindings {
			if want[binding.ID] {
				prev = append(prev, binding)
			}
		}
	} else if index > 0 {
		prev = append(prev, bindings[index-1])
	}
	if len(prev) == 0 {
		return input
	}
	input += "\n\nHandoff from previous LOOP steps on this requirement:"
	for _, binding := range prev {
		input += "\n- " + binding.WorkflowID
		if len(current.Handoff) > 0 {
			input += " → expected artifacts: " + strings.Join(current.Handoff, ", ")
		}
	}
	input += "\nContinue from those deliverables; do not redo the previous LOOP."
	return input
}

// restoreIssueAfterFailedDispatch undoes the status and latest-task write made
// for a reservation whose run never started. PatchIssue re-reads the row under
// the same lock as edits, and the task-id guard keeps a concurrent successful
// dispatch (which already moved latestTaskId on) intact.
func restoreIssueAfterFailedDispatch(d *deps, issueID, taskID, status, latestTaskID string) error {
	_, err := d.repo.PatchIssue(issueID, func(current *domain.Issue) error {
		if current.LatestTaskID != taskID {
			return nil
		}
		current.LatestTaskID = latestTaskID
		if current.Status == "in_progress" {
			current.Status = status
		}
		return nil
	})
	if errors.Is(err, repo.ErrIssueNotFound) {
		return nil
	}
	return err
}
