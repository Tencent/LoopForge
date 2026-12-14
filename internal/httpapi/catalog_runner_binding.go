package httpapi

import (
	"cmp"
	"net/http"
	"strings"

	"agentflow/internal/auth"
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
		c.JSON(http.StatusForbidden, gin.H{"error": "只能绑定已共享给当前项目的执行机器" + unsharedRunnerName(runner, found, user, signedIn)})
		return false
	}
	return true
}

// unsharedRunnerName names the refused machine to its owner, who can share it.
// Other users only learn that the machine is unavailable.
func unsharedRunnerName(runner domain.Runner, found bool, user *auth.User, signedIn bool) string {
	if !found || !signedIn || user == nil || runner.OwnerUserID != user.ID {
		return ""
	}
	return "。「" + cmp.Or(strings.TrimSpace(runner.Name), runner.ID) + "」还没有共享给这个项目"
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
		// Keeping the stored machine and the CLI it asks for leaves the CLI
		// check to the LOOP start; a changed machine or a changed CLI ask is
		// checked below.
		checkCLI = checkCLI && (stored != strings.TrimSpace(role.ExecutionRunnerID) || roleRunnerCLIChanged(previous, role))
	}
	if !h.requireRunnerBinding(c, role.ProjectID, role.ExecutionRunnerID, stored) {
		return false
	}
	// The role's CLI only matters when its machine binding or its CLI ask is
	// new or changed; editing unrelated fields keeps saving after the machine
	// drops the CLI.
	if h.engine == nil || !checkCLI {
		return true
	}
	if err := h.engine.ValidateRoleRunnerBinding(role); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

// roleRunnerCLIChanged reports whether a role save changes which CLI it asks
// of its machine. The executor, the model and the effort decide that; prompts,
// names and other edits leave the machine's CLI list out of it.
func roleRunnerCLIChanged(previous, role domain.AgentDefinition) bool {
	return strings.TrimSpace(previous.ExecutorID) != strings.TrimSpace(role.ExecutorID) ||
		strings.TrimSpace(previous.Model) != strings.TrimSpace(role.Model) ||
		strings.TrimSpace(previous.Effort) != strings.TrimSpace(role.Effort)
}
