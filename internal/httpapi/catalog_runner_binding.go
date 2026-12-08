package httpapi

import (
	"net/http"
	"strings"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

// requireRunnerBinding accepts a machine shared with the project. Keeping the
// stored binding unchanged never blocks a save; the run checks it at start.
func (h *catalogHandlers) requireRunnerBinding(c *gin.Context, projectID, runnerID, stored string) bool {
	runnerID = strings.TrimSpace(runnerID)
	if runnerID == "" || runnerID == strings.TrimSpace(stored) {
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

func (h *catalogHandlers) validateWorkflowRunnerBindings(c *gin.Context, wf domain.WorkflowDefinition, bindingChanged bool) bool {
	if _, generic := h.repo.GenericTemplateByWorkflow(wf.ID); generic {
		wf.Generic = true
	}
	previous, _ := h.repo.Workflow(wf.ID)
	// Older clients omit projectId on update; the save keeps the stored project.
	if strings.TrimSpace(wf.ProjectID) == "" {
		wf.ProjectID = previous.ProjectID
	}
	if err := domain.ValidateWorkflowRunnerBindings(wf); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	stored := make(map[string]string, len(previous.Nodes))
	if previous.ProjectID == wf.ProjectID {
		for _, node := range previous.Nodes {
			stored[node.ID] = node.ExecutionRunnerID
		}
	}
	for _, node := range wf.Nodes {
		if !h.requireRunnerBinding(c, wf.ProjectID, node.ExecutionRunnerID, stored[node.ID]) {
			return false
		}
	}
	// An archived LOOP does not run; restoring it saves again and re-checks.
	if h.engine != nil && !wf.Generic && wf.Status != "archived" {
		if err := h.engine.ValidateWorkflowRunnerBindings(wf, previous, bindingChanged && previous.ID != ""); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return false
		}
	}
	return true
}

// validateRoleRunnerBinding checks the machine against the project and the
// role's CLI.
func (h *catalogHandlers) validateRoleRunnerBinding(c *gin.Context, role domain.AgentDefinition, checkCLI bool) bool {
	var stored string
	if previous, found := h.repo.Agent(role.ID); found && previous.ProjectID == role.ProjectID {
		stored = strings.TrimSpace(previous.ExecutionRunnerID)
		// Keeping the stored machine leaves the CLI check to the LOOP start.
		checkCLI = checkCLI && stored != role.ExecutionRunnerID
	}
	if !h.requireRunnerBinding(c, role.ProjectID, role.ExecutionRunnerID, stored) {
		return false
	}
	// The role's CLI only matters when its machine binding is new or changed;
	// editing unrelated fields keeps saving after the machine drops the CLI.
	if h.engine == nil || !checkCLI {
		return true
	}
	if err := h.engine.ValidateRoleRunnerBinding(role); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}
