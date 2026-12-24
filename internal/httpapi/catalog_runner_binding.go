package httpapi

import (
	"cmp"
	"fmt"
	"net/http"
	"reflect"
	"slices"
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

func (h *catalogHandlers) validateWorkflowRunnerBindings(c *gin.Context, wf domain.WorkflowDefinition) bool {
	if _, generic := h.repo.GenericTemplateByWorkflow(wf.ID); generic {
		wf.Generic = true
	}
	previous, found := h.repo.Workflow(wf.ID)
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
	if err := h.validateWorkflowNestedLOOPs(wf); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	for _, node := range wf.Nodes {
		if !h.requireRunnerBinding(c, wf.ProjectID, node.ExecutionRunnerID, stored[node.ID]) {
			return false
		}
	}
	// An archived LOOP does not run; restoring it saves again and re-checks.
	if h.engine != nil && !wf.Generic && wf.Status != "archived" && (!found || workflowRunnerRequirementChanged(previous, wf)) {
		if err := h.engine.ValidateWorkflowRunnerBinding(wf); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return false
		}
	}
	return true
}

// validateWorkflowNestedLOOPs rejects a save whose LOOP graph references
// another project's private LOOP at any nesting depth.
func (h *catalogHandlers) validateWorkflowNestedLOOPs(wf domain.WorkflowDefinition) error {
	projectID := strings.TrimSpace(wf.ProjectID)
	seen := map[string]bool{}
	var visit func(domain.WorkflowDefinition, int) error
	visit = func(parent domain.WorkflowDefinition, depth int) error {
		if depth > 8 || seen[parent.ID] {
			return nil
		}
		seen[parent.ID] = true
		for _, node := range parent.Nodes {
			if node.Type != "sop" {
				continue
			}
			childID := strings.TrimSpace(node.SOPWorkflowID)
			if childID == "" {
				continue
			}
			child, ok := h.repo.Workflow(childID)
			if !ok {
				continue
			}
			if !workflowNestedLOOPVisible(child, parent, projectID) {
				return fmt.Errorf("LOOP 节点不能引用其他项目的私有 LOOP %q", childID)
			}
			if err := visit(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(wf, 0)
}

func workflowNestedLOOPVisible(child, parent domain.WorkflowDefinition, projectID string) bool {
	if child.Generic || child.Shared {
		return true
	}
	childOwner := strings.TrimSpace(child.ProjectID)
	if childOwner == strings.TrimSpace(projectID) {
		return true
	}
	return childOwner == "" && strings.TrimSpace(parent.ProjectID) == ""
}

// workflowRunnerRequirementChanged reports whether a LOOP save changes which
// machine a step runs on or which CLI it needs there. A save that keeps both
// is not blocked by a machine that has since stopped offering a CLI; the run
// checks that at start.
func workflowRunnerRequirementChanged(previous, wf domain.WorkflowDefinition) bool {
	if previous.ProjectID != wf.ProjectID || previous.Status == "archived" || !slices.Equal(previous.Tags, wf.Tags) ||
		!reflect.DeepEqual(previous.Preview, wf.Preview) || len(previous.Nodes) != len(wf.Nodes) {
		return true
	}
	for i, node := range wf.Nodes {
		old := previous.Nodes[i]
		if old.ID != node.ID || old.Type != node.Type || old.AgentID != node.AgentID || old.ExecutorID != node.ExecutorID ||
			old.SOPWorkflowID != node.SOPWorkflowID || strings.TrimSpace(old.ExecutionRunnerID) != strings.TrimSpace(node.ExecutionRunnerID) {
			return true
		}
	}
	return false
}

// roleRunnerRequirementChanged is workflowRunnerRequirementChanged for a
// role's own machine and the CLI the role names.
func roleRunnerRequirementChanged(previous, role domain.AgentDefinition) bool {
	return previous.ProjectID != role.ProjectID || strings.TrimSpace(previous.ExecutionRunnerID) != strings.TrimSpace(role.ExecutionRunnerID) ||
		previous.ExecutorID != role.ExecutorID || strings.TrimSpace(previous.Model) != strings.TrimSpace(role.Model) ||
		strings.TrimSpace(previous.Effort) != strings.TrimSpace(role.Effort)
}

// validateRoleRunnerBinding checks the machine against the project and the
// role's CLI.
func (h *catalogHandlers) validateRoleRunnerBinding(c *gin.Context, role domain.AgentDefinition) bool {
	var stored string
	previous, found := h.repo.Agent(role.ID)
	if found && previous.ProjectID == role.ProjectID {
		stored = previous.ExecutionRunnerID
	}
	if !h.requireRunnerBinding(c, role.ProjectID, role.ExecutionRunnerID, stored) {
		return false
	}
	if h.engine == nil || (found && !roleRunnerRequirementChanged(previous, role)) {
		return true
	}
	if err := h.engine.ValidateRoleRunnerBinding(role); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}
