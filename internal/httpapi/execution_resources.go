package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/opensandbox"
	"github.com/gin-gonic/gin"
)

func (h *runnersHandlers) resourceProject(c *gin.Context, id string, actor int64, admin bool) bool {
	p, found := h.repo.Project(id)
	if id == "" || !found || p.ArchivedAt != nil || (!admin && !p.HasMember(actor)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "项目不可用或无权查看执行资源"})
		return false
	}
	return true
}

// Short-lived operator tickets are not transferable by scoped API tokens.
func (h *runnersHandlers) canAttach(c *gin.Context) bool {
	if _, bearer := bearerToken(c.Request); bearer {
		return false
	}
	// Local preview authentication can identify a user without a cookie.
	// Enrollment still requires a live, signed administrator session.
	cookie, err := c.Request.Cookie(authCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	signed, err := h.getAuthClient().ParseSignedUser(cookie.Value)
	if err != nil || signed == nil || signed.IsGuest || authSessionExpired(signed) {
		return false
	}
	actor, ok := h.requestUser(c.Request, false)
	return ok && actor.ID > 0 && actor.LoginName == signed.LoginName && h.isPlatformAdmin(c.Request)
}

func (h *runnersHandlers) executionResources(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	project := strings.TrimSpace(c.Query("projectId"))
	if !h.resourceProject(c, project, user.ID, h.isPlatformAdmin(c.Request)) {
		return
	}
	cfg, err := opensandbox.FromEnv()
	pool := h.engine.ProjectPool(project)
	configured := err == nil && cfg.CanAttach(project) && pool.Required && pool.Label == cfg.Label()
	c.JSON(http.StatusOK, gin.H{"projectId": project, "canAttach": h.canAttach(c), "attachmentConfigured": configured, "resources": h.engine.ExecutionResources(project, user.ID)})
}

func (h *runnersHandlers) openSandboxAttachment(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user, ok := h.requestUser(c.Request, false)
	if !ok || user.ID <= 0 || !h.canAttach(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "请使用平台管理员账号登录后接入外部沙箱"})
		return
	}
	var req struct {
		ProjectID   string `json:"projectId"`
		SandboxID   string `json:"sandboxId"`
		IssueTicket bool   `json:"issueTicket"`
	}
	if !decode(c, &req) {
		return
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	req.SandboxID = strings.TrimSpace(req.SandboxID)
	if !h.resourceProject(c, req.ProjectID, user.ID, true) {
		return
	}
	cfg, err := opensandbox.FromEnv()
	pool := h.engine.ProjectPool(req.ProjectID)
	if err != nil || !cfg.CanAttach(req.ProjectID) || !pool.Required || pool.Label != cfg.Label() {
		c.JSON(http.StatusConflict, gin.H{"error": "本项目未配置外部 OpenSandbox 执行池，或云端执行策略未生效"})
		return
	}
	res, err := opensandbox.New(cfg, nil).Inspect(c.Request.Context(), req.ProjectID, req.SandboxID, req.IssueTicket)
	if err != nil {
		code := http.StatusConflict
		if errors.Is(err, opensandbox.ErrAttachmentDenied) {
			code = http.StatusForbidden
		}
		if errors.Is(err, opensandbox.ErrAttachmentProvider) {
			code = http.StatusBadGateway
		}
		c.JSON(code, gin.H{"error": err.Error()})
		return
	}
	if _, exists := h.repo.Runner(res.RunnerID); exists {
		c.JSON(http.StatusConflict, gin.H{"error": "此沙箱的接入凭证已被使用。请恢复执行机状态文件，或在停止旧执行机后更新接入代号。"})
		return
	}
	log.Printf("opensandbox attachment admin=%d project=%q runner=%q ticketIssued=%t", user.ID, req.ProjectID, res.RunnerID, req.IssueTicket)
	c.JSON(http.StatusOK, res)
}

func checkExternalLease(ctx context.Context, id string) error {
	cfg, err := opensandbox.FromEnv()
	if err != nil || !cfg.AttachmentAllowed(id) {
		return opensandbox.ErrAttachmentDenied
	}
	return opensandbox.New(cfg, nil).CheckAttachment(ctx, id)
}

func (h *runnersHandlers) checkExternalTask(ctx context.Context, runner domain.Runner, task domain.RunnerTask) error {
	if !runner.SupportsNativeSandbox(domain.SandboxDriverNative) || task.RunnerID != runner.ID {
		return opensandbox.ErrAttachmentDenied
	}
	var project string
	if task.RunID != "" {
		run, err := h.repo.RunHeader(task.RunID)
		if err != nil || run.ExecutionContext.ExecutionRunnerID != runner.ID {
			return opensandbox.ErrAttachmentDenied
		}
		project = run.ExecutionContext.ProjectID
		if task.Sandbox == nil && task.Action == "" {
			return opensandbox.ErrAttachmentDenied
		}
	} else if task.Action == domain.RunnerTaskActionAlignBaseline && task.Invocation != nil && len(task.Invocation.Repositories) == 1 {
		assignment := task.Invocation.Repositories[0]
		repository, found := h.repo.Repository(assignment.RepositoryID)
		if !found || repository.CloneURL != assignment.CloneURL {
			return opensandbox.ErrAttachmentDenied
		}
		project = repository.ProjectID
	} else {
		return opensandbox.ErrAttachmentDenied
	}
	pool := h.engine.ProjectPool(project)
	if !pool.Required || !hasRunnerLabel(runner, pool.Label) {
		return opensandbox.ErrAttachmentDenied
	}
	if p, found := h.repo.Project(project); !found || p.ArchivedAt != nil {
		return opensandbox.ErrAttachmentDenied
	}
	return checkExternalLease(ctx, runner.ID)
}

func hasRunnerLabel(r domain.Runner, label string) bool {
	return label != "" && len(r.Labels) == 1 && r.Labels[0] == label
}

// Conversations, workspace setup and interactive terminals bypass the task
// queue. Check at the point of dispatch, never per frame, poll or keystroke.
func checkExternalWorkspace(ctx context.Context, runnerID string, req domain.RunnerWorkspaceRequest) error {
	if req.Sandbox != nil {
		p := req.Sandbox.Profile
		if p.Privileged || (p.Driver != domain.SandboxDriverNative && p.Driver != domain.SandboxDriverBwrap) {
			return opensandbox.ErrAttachmentDenied
		}
	}
	switch req.Operation {
	case domain.RunnerWorkspaceOperationPrepare:
	case domain.RunnerWorkspaceOperationTerminal:
		if req.Terminal == nil || req.Terminal.Operation != "open" {
			return nil
		}
	case domain.RunnerWorkspaceOperationConversationCLI:
		var input struct {
			Operation string `json:"operation"`
		}
		if json.Unmarshal(req.Conversation, &input) != nil {
			return opensandbox.ErrAttachmentDenied
		}
		if input.Operation != "start" && input.Operation != "prepare" {
			return nil
		}
	default:
		return nil
	}
	return checkExternalLease(ctx, runnerID)
}
