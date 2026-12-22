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
	if p, ok := h.handoffPlan(c, r); ok && len(p.Actions) > 0 {
		payload["workspaceHandoff"] = p
		actions, _ := payload["allowedActions"].([]string)
		payload["allowedActions"] = append(actions, "runs_workspace_handoff")
	}
}

// The old /workspace/takeover and /workspace/release endpoints are used by
// older IDE clients. Closing a browser tab must never end an external edit.
func (h *runsHandlers) workspaceHandoff(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	run, actor, ok := h.workspaceEditActor(c)
	if !ok {
		return
	}
	var req struct {
		Action   string `json:"action"`
		Context  string `json:"context"`
		Revision int    `json:"revision"`
		Confirm  bool   `json:"confirm"`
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
	if !signedIn || u.ID != actor {
		c.JSON(http.StatusForbidden, gin.H{"error": "登录身份已变化，请重新确认"})
		return
	}
	name := strings.TrimSpace(u.ChineseName)
	if name == "" {
		name = u.LoginName
	}
	if err := h.engine.HandoffWorkspace(c.Request.Context(), run.ID, req.Revision, actor, name, req.Action, req.Context); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "HANDOFF_CONFLICT"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "action": req.Action})
}
