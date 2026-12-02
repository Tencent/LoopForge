package httpapi

import (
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
	return true
}
