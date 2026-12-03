package httpapi

import (
	"cmp"
	"net/http"
	"strings"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

func (h *catalogHandlers) requireRunnerBinding(c *gin.Context, projectID, runnerID string) bool {
	if runnerID == "" {
		return true
	}
	if projectID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请在项目内绑定执行机器"})
		return false
	}
	user, signedIn := h.requestUser(c.Request, true)
	runner, found := h.repo.Runner(runnerID)
	if !signedIn || !found || !h.repo.CanUseRunner(runner, projectID, user.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "只能绑定已共享给当前项目的执行机器"})
		return false
	}
	return true
}

func (h *catalogHandlers) validateWorkflowRunnerBindings(c *gin.Context, wf domain.WorkflowDefinition) bool {
	if _, generic := h.repo.GenericTemplateByWorkflow(wf.ID); generic {
		wf.Generic = true
	}
	if err := domain.ValidateWorkflowRunnerBindings(wf); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	checked := make(map[string]bool)
	for _, node := range wf.Nodes {
		runnerID := strings.TrimSpace(node.ExecutionRunnerID)
		if runnerID == "" || checked[runnerID] {
			continue
		}
		if !h.requireRunnerBinding(c, wf.ProjectID, runnerID) {
			return false
		}
		checked[runnerID] = true
	}
	if h.engine != nil && !wf.Generic {
		if err := h.engine.ValidateWorkflowRunnerBinding(wf); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return false
		}
	}
	return true
}

// validateRoleRunnerBinding rejects a role edit whose machine lacks the role's
// CLI, or that makes a project LOOP bind two machines.
func (h *catalogHandlers) validateRoleRunnerBinding(c *gin.Context, role domain.AgentDefinition) bool {
	if h.engine == nil {
		return true
	}
	if err := h.engine.ValidateRoleRunnerBinding(role); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

// validateWorkflowApprovers keeps designated approvers to people who can
// currently approve in the project; a duty may still be assigned later.
func (h *catalogHandlers) validateWorkflowApprovers(c *gin.Context, wf domain.WorkflowDefinition) bool {
	var project domain.Project
	loaded := false
	for _, node := range wf.Nodes {
		for _, userID := range node.Approval.UserIDs {
			if !loaded {
				project, _ = h.repo.Project(wf.ProjectID)
				loaded = true
			}
			if strings.TrimSpace(wf.ProjectID) == "" || !project.HasWritableMember(userID) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "节点「" + cmp.Or(node.Name, node.ID) + "」的审批人必须是项目 Owner 或可写成员"})
				return false
			}
		}
	}
	return true
}
