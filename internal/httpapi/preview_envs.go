package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

// previewEnvHandlers owns compose preview environments: listing them per run
// or requirement, minting the one-time ticket that opens one, and manual
// teardown (docs/proposals/compose-preview-environments.md §7). Any
// signed-in user may list environments; the admin password and tickets are
// limited to readers of the owning project (owner, members including
// viewers, platform administrators).
type previewEnvHandlers struct {
	*deps
	// assistant resolves conversation access and lists workspace checkouts
	// for conversation deploys; runs holds the conversation workspace lease
	// while a deploy reads, commits and pushes the workspace.
	assistant *assistantHandlers
	runs      *runsHandlers
}

// previewEnvOutsiderErrorRunes caps lastError for callers who are not
// readers of the environment's project; readers get the full error.
const previewEnvOutsiderErrorRunes = 800

// redactForOutsider removes what only project readers may see.
func (h *previewEnvHandlers) redactForOutsider(c *gin.Context, env *domain.PreviewEnvironment) {
	if h.envReader(c, *env) {
		return
	}
	env.AdminPassword = ""
	if runes := []rune(env.LastError); len(runes) > previewEnvOutsiderErrorRunes {
		env.LastError = string(runes[:previewEnvOutsiderErrorRunes]) + "…"
	}
}

// envReader decides who may see an environment's admin password and open it:
// readers of its project (owner, members including viewers, platform
// administrators). An environment whose project is gone is refused; one
// without a project is limited to platform administrators and the
// responsible user of its last run. Unauthenticated deployments and service
// tokens are allowed, as in requireProjectWriter.
func (h *previewEnvHandlers) envReader(c *gin.Context, env domain.PreviewEnvironment) bool {
	if !authRequired() {
		return true
	}
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		return true
	}
	admin := h.isPlatformAdmin(c.Request)
	if env.ProjectID == "" {
		if admin {
			return true
		}
		run, err := h.repo.RunHeader(env.LastRunID)
		return err == nil && run.ID != "" && user.ID > 0 && run.ExecutionContext.ResponsibleUserID == user.ID
	}
	p, found := h.repo.Project(env.ProjectID)
	return found && workbenchProjectAllowsUser(p, user.ID, admin)
}

type previewEnvList struct {
	Enabled   bool                        `json:"enabled"`
	Reason    string                      `json:"reason,omitempty"`
	AdminUser string                      `json:"adminUser"`
	Items     []domain.PreviewEnvironment `json:"items"`
}

func (h *previewEnvHandlers) list(c *gin.Context, items []domain.PreviewEnvironment) {
	if items == nil {
		items = []domain.PreviewEnvironment{}
	}
	for i := range items {
		h.redactForOutsider(c, &items[i])
	}
	reason := h.engine.ComposePreview().Problem()
	c.JSON(http.StatusOK, previewEnvList{Enabled: reason == "", Reason: reason, AdminUser: engine.PreviewAdminUser, Items: items})
}

// runEnvs lists the environments a run deployed: those it deployed last,
// plus, for a compose-preview SOP, the environment ids it deploys to (one
// per repository, keyed by its requirement), which a later run or a
// conversation of the same requirement may have redeployed since. The card
// tells those apart by lastRunId and conversationId.
func (h *previewEnvHandlers) runEnvs(c *gin.Context) {
	runID := c.Param("id")
	run, ok := h.repo.RunState(runID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "run not found"})
		return
	}
	items := h.repo.PreviewEnvironmentsByRun(runID)
	if preview := run.WorkflowSnapshot.Preview; preview != nil && preview.Enabled && preview.Kind == domain.PreviewKindCompose {
		owner := strings.TrimSpace(run.ExecutionContext.IssueID)
		if owner == "" {
			owner = run.ID
		}
		seen := map[string]bool{}
		for _, env := range items {
			seen[env.ID] = true
		}
		for _, rc := range run.RepositoryContexts() {
			id := domain.PreviewEnvID(owner, rc.RepositoryID)
			if env, found := h.repo.PreviewEnvironment(id); found && !seen[id] {
				seen[id] = true
				items = append(items, env)
			}
		}
	}
	h.list(c, items)
}

func (h *previewEnvHandlers) issueEnvs(c *gin.Context) {
	issueID := c.Param("id")
	issue, ok := h.repo.Issue(issueID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "issue not found"})
		return
	}
	// Project content needs membership (upstream #1489), like the issue itself.
	if !h.requireProjectReader(c, issue.ProjectID) {
		return
	}
	h.list(c, h.repo.PreviewEnvironmentsByIssue(issueID))
}

// ticket returns {url}: the environment URL carrying a one-time ticket that
// the preview gateway exchanges for its cookie.
func (h *previewEnvHandlers) ticket(c *gin.Context) {
	env, ok := h.repo.PreviewEnvironment(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "preview environment not found"})
		return
	}
	if !h.envReader(c, env) {
		c.JSON(http.StatusForbidden, gin.H{"error": "只有项目成员、项目 Owner 或平台管理员可以打开该预览环境"})
		return
	}
	if env.Status != domain.PreviewEnvReady {
		c.JSON(http.StatusConflict, gin.H{"error": "预览环境当前状态为 " + env.Status + "，部署完成后才能打开"})
		return
	}
	cfg, problem := composePreviewTicketConfig(h.repo, h.engine.ComposePreview())
	if problem != "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": problem})
		return
	}
	url, err := cfg.TicketURL(env.ID, time.Now())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": url})
}

// conversationCreator reports whether the caller created the conversation
// that owns env, an environment without a requirement.
func (h *previewEnvHandlers) conversationCreator(c *gin.Context, env domain.PreviewEnvironment) bool {
	if env.IssueID != "" || env.ConversationID == "" {
		return false
	}
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		return false
	}
	s, ok := h.repo.AssistantSession(user.ID, env.ConversationID)
	return ok && s.UserID == user.ID
}

// destroy starts a teardown and answers 202 with the environment. Writers of
// its project and, for an environment of a conversation without a
// requirement, the conversation's creator may destroy it; an environment without a project follows
// envReader (platform administrators and the run's responsible user). When
// nothing was claimed it answers 409 with the reason: a deploy or a teardown
// still in progress, or already destroyed. A failed teardown and stale
// deploying/destroying claims are taken over.
func (h *previewEnvHandlers) destroy(c *gin.Context) {
	env, ok := h.repo.PreviewEnvironment(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "preview environment not found"})
		return
	}
	switch {
	case h.conversationCreator(c, env):
		// The creator of the conversation that owns an environment without a
		// requirement may destroy it, as they may publish it.
	case env.ProjectID == "":
		if !h.envReader(c, env) {
			c.JSON(http.StatusForbidden, gin.H{"error": "只有平台管理员或运行责任人可以销毁该预览环境"})
			return
		}
	case !h.requireProjectWriter(c, env.ProjectID):
		return
	}
	current, claimed, err := h.engine.StartPreviewTeardown(env.ID)
	if err != nil {
		respond(c, err)
		return
	}
	if !claimed {
		reason := map[string]string{
			domain.PreviewEnvDeploying:  "预览环境正在部署，完成后再销毁",
			domain.PreviewEnvDestroying: "预览环境正在销毁，请等待完成",
			domain.PreviewEnvDestroyed:  "预览环境已销毁",
		}[current.Status]
		if reason == "" {
			reason = "预览环境当前状态为 " + current.Status + "，无法销毁"
		}
		c.JSON(http.StatusConflict, gin.H{"error": reason, "status": current.Status})
		return
	}
	c.JSON(http.StatusAccepted, current)
}

// conversationEnvs lists a conversation's environments: those it deployed
// and, when it is bound to a requirement, the requirement's (shared with its
// SOP runs). Anyone who may read the conversation may list them; the admin
// password follows envReader.
func (h *previewEnvHandlers) conversationEnvs(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	owner, _, _, err := h.assistant.conversationReadScope(c, c.Param("id"), user.ID)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	s, ok := h.repo.AssistantSession(owner, c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在"})
		return
	}
	h.list(c, h.repo.PreviewEnvironmentsByConversation(s.ID, s.IssueID))
}

// deployConversation publishes the conversation workspace's pushed branches
// as compose previews. It claims the environments, answers 202 with them as
// deploying and finishes the deploys in the background (2–7 minutes). Project
// writers and the conversation's creator may deploy; it runs with the
// requester's Git credentials. 409 when another deploy or teardown of the
// same environment is in progress, 422 when nothing could be deployed.
func (h *previewEnvHandlers) deployConversation(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	owner, _, err := h.assistant.conversationScope(c, c.Param("id"), "", "", user.ID)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	s, ok := h.repo.AssistantSession(owner, c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在"})
		return
	}
	if s.Shared || s.RunID != "" {
		c.JSON(http.StatusConflict, gin.H{"error": "LOOP 任务会话由 LOOP 的「部署预览环境」节点发布预览"})
		return
	}
	if s.UserID != user.ID && !h.projectWriterAllowed(c, s.ProjectID, user.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "只有项目 Owner、维护者、成员或对话发起人可以发布预览"})
		return
	}
	if problem := h.engine.ComposePreview().Problem(); problem != "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": problem})
		return
	}
	run, ok := h.repo.RunState(s.WorkspaceRunID)
	if s.WorkspaceRunID == "" || !ok || domain.TerminalRunStatus(run.Status) {
		c.JSON(http.StatusConflict, gin.H{"error": "对话还没有可用的工作区，请先让助手打开工作区、提交并推送代码"})
		return
	}
	// Pushing a borrowed SOP workspace writes the SOP's work branch.
	if !run.IsWorkspace() && !h.projectWriterAllowed(c, s.ProjectID, user.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "对话借用了 LOOP 工作区，发布预览会推送 LOOP 的工作分支，需要项目写权限"})
		return
	}
	var body struct {
		Branch string `json:"branch"`
		// Branches picks the branch per repository id (several ambiguous
		// repositories); branch still applies to the others.
		Branches map[string]string `json:"branches"`
	}
	if c.Request.ContentLength > 0 && !decode(c, &body) {
		return
	}
	var repos []domain.RepositoryContext
	if s.ProjectID != "" {
		for _, r := range projectRepositories(h.repo.Repositories(), s.ProjectID) {
			repos = append(repos, repositoryRunContext(r))
		}
	}
	// The scan, commit, push and claims run under the conversation workspace
	// lease, reusing the caller's (a Main Bot turn) or taking one, so a turn
	// editing the workspace or the idle sweep cannot interleave. The lease is
	// released before the 202; the background deploy only talks to the
	// preview runner. The push and claims finish even if the client leaves.
	var result engine.ConversationPreviewResult
	err = h.runs.withPreparedWorkspace(c, s.WorkspaceRunID, func(runtime.WorkspacePreparationStatus) error {
		var startErr error
		result, startErr = h.engine.StartConversationPreview(context.WithoutCancel(c.Request.Context()), engine.ConversationPreviewRequest{
			ConversationID: s.ID, ProjectID: s.ProjectID, IssueID: s.IssueID, WorkspaceRunID: s.WorkspaceRunID,
			RequesterID: user.ID, Repositories: repos, Branch: body.Branch, Branches: body.Branches, Checkouts: h.assistant.workspaceCheckouts,
		})
		return startErr
	})
	if errors.Is(err, repo.ErrWorkspaceInUse) {
		c.Header("Retry-After", "2")
		c.JSON(http.StatusConflict, gin.H{"error": "工作区正在被对话或其他操作使用（例如助手正在改代码或保存快照），稍后再发布", "code": "workspace_busy"})
		return
	}
	if err != nil {
		status := http.StatusUnprocessableEntity
		if errors.As(err, new(engine.PreviewEnvBusyError)) {
			status = http.StatusConflict
		}
		response := gin.H{"error": err.Error(), "skipped": result.Skipped, "errors": result.Errors}
		// Several pushed branches fit: the client picks one and resends
		// with body.branch.
		var choice engine.PreviewBranchChoiceError
		if errors.As(err, &choice) {
			response["code"], response["choices"] = "branch_choice", choice.Choices
		}
		c.JSON(status, response)
		return
	}
	for i := range result.Items {
		h.redactForOutsider(c, &result.Items[i])
	}
	c.JSON(http.StatusAccepted, gin.H{"enabled": true, "adminUser": engine.PreviewAdminUser, "items": result.Items, "skipped": result.Skipped, "errors": result.Errors})
}
