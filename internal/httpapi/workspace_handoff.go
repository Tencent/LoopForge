package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"github.com/gin-gonic/gin"
)

// Apply the existing native path policy as well as write and gate permissions.
// A shared Runner's users must not reserve the owner's checkout or learn its path.
func (h *runsHandlers) handoffPlan(c *gin.Context, run domain.Run) (engine.WorkspaceHandoff, bool) {
	var empty engine.WorkspaceHandoff
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 || user.IsGuest || h.engine == nil {
		return empty, false
	}
	p := engine.WorkspaceHandoffFor(run, user.ID, time.Now())
	if p.NodeID == "" || !h.projectWriterAllowed(c, run.ExecutionContext.ProjectID, user.ID) || !h.nodeApproverAllowed(run, p.NodeID, user.ID, user.LoginName) {
		return empty, false
	}
	if _, status, _ := h.workspaceEditAccess(c.Request, run); status != 0 {
		return empty, false
	}
	loc := h.nativeWorkspaceLocation(c.Request, run, h.engine.RunExecutionRunner(run))
	if loc == nil || !loc.showHostPath {
		return empty, false
	}
	p.MachineName = loc.MachineName
	return p, true
}

func (h *runsHandlers) addWorkspaceHandoffControl(c *gin.Context, r domain.Run, payload gin.H) {
	payload["revision"] = r.Revision
	if t := r.WorkspaceTakeover; t != nil {
		payload["workspaceTakeover"] = t
		payload["waitingReason"] = "人工接管中，请先交还 LOOP"
		if !t.Protected(time.Now()) {
			payload["waitingReason"] = "工作区保护已过期，请重新接管并核对改动"
		}
		payload["allowedActions"] = []string{}
	}
	if r.Status != "waiting" && r.Status != "running" {
		return
	}
	p, _ := h.handoffPlan(c, r)
	if _, _, allowed := h.canCancelHandoff(c, r); allowed {
		p.Actions = append(p.Actions, "cancel")
		p.NodeID = r.WorkspaceTakeover.NodeID
	}
	if len(p.Actions) > 0 {
		payload["workspaceHandoff"] = p
		actions, _ := payload["allowedActions"].([]string)
		payload["allowedActions"] = append(actions, "runs_workspace_handoff")
	}
}

// Cancellation is a separate, non-executing recovery path. It must remain
// available when Runner access was revoked or its host is no longer online.
func (h *runsHandlers) canCancelHandoff(c *gin.Context, run domain.Run) (int64, bool, bool) {
	if run.WorkspaceTakeover == nil || run.Status != "waiting" {
		return 0, false, false
	}
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 || user.IsGuest {
		return 0, false, false
	}
	admin := h.isPlatformAdmin(c.Request)
	return user.ID, admin, admin || (user.ID == run.WorkspaceTakeover.OwnerID && h.projectWriterAllowed(c, run.ExecutionContext.ProjectID, user.ID))
}

// The old /workspace/takeover and /workspace/release endpoints are used by
// older IDE clients. Closing a browser tab must never end an external edit.
func (h *runsHandlers) workspaceHandoff(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	run, err := h.repo.RunWithNodes(c.Param("id"))
	if err != nil || run.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "运行不存在"})
		return
	}
	var req struct {
		Action        string `json:"action"`
		Context       string `json:"context"`
		Revision      int    `json:"revision"`
		Confirm       bool   `json:"confirm"`
		ConfirmCancel bool   `json:"confirmCancel"`
	}
	if !decodeLimit(c, &req, 32<<10) {
		return
	}
	req.Context = strings.TrimSpace(req.Context)
	if !req.Confirm || req.Revision < 1 || len(req.Context) > 7600 || req.Action == "develop" && req.Context == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请明确确认操作及运行版本。继续开发须填写要求，说明限 7600 字节"})
		return
	}
	if run.Revision != req.Revision {
		respond(c, engine.ErrNodeDecisionChanged)
		return
	}
	if req.Action == "cancel" {
		actor, admin, ok := h.canCancelHandoff(c, run)
		if !ok {
			c.JSON(403, gin.H{"error": "仅接管人或平台管理员可以结束接管并取消运行"})
			return
		}
		if !req.ConfirmCancel {
			c.JSON(400, gin.H{"error": "取消运行需要再次确认"})
			return
		}
		if err = h.engine.CancelWorkspaceTakeover(run.ID, req.Revision, actor, admin); err != nil {
			c.JSON(409, gin.H{"error": err.Error(), "code": "HANDOFF_CONFLICT"})
			return
		}
		c.JSON(200, gin.H{"ok": true, "action": req.Action})
		return
	}
	p, allowed := h.handoffPlan(c, run)
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "仅可接管有本机路径权限的原生工作区，且须为可复审的验收或已暂停的开发、测试节点"})
		return
	}
	if !slices.Contains(p.Actions, req.Action) {
		c.JSON(http.StatusConflict, gin.H{"error": "当前不可执行此接管操作，请刷新后重新确认"})
		return
	}
	if req.Action == "review" || req.Action == "develop" || req.Action == "resume" {
		if rejectBlockedIssueRun(h.deps, c, run.ID) {
			return
		}
		target := p.Targets.ReviewID
		if req.Action == "develop" {
			target = p.Targets.EditID
		}
		if target != "" && !h.requireNodeApprover(c, run, target) {
			return
		}
	}
	u, signedIn := h.requestUser(c.Request, true)
	if !signedIn || u.ID <= 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "登录身份已变化，请重新确认"})
		return
	}
	name := strings.TrimSpace(u.ChineseName)
	if name == "" {
		name = u.LoginName
	}
	if err := h.engine.HandoffWorkspace(c.Request.Context(), run.ID, req.Revision, u.ID, name, req.Action, req.Context); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "HANDOFF_CONFLICT"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "action": req.Action})
}
