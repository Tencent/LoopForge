package engine

import (
	"cmp"
	"fmt"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

type workflowRunnerBinding struct {
	runnerID string
	step     string
}

type roleLookup func(wf domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool)

func (e *Engine) storedRoles() roleLookup {
	return func(wf domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool) {
		return workflowAgent(e.repo, wf, id)
	}
}

// walkWorkflowGraph visits wf and each nested LOOP once, in node order.
func (e *Engine) walkWorkflowGraph(wf domain.WorkflowDefinition, visitNode func(domain.WorkflowDefinition, domain.WorkflowNode) error) error {
	seen := make(map[string]bool)
	var visit func(domain.WorkflowDefinition, int) error
	visit = func(wf domain.WorkflowDefinition, depth int) error {
		if depth > maxSOPNesting || seen[wf.ID] {
			return nil
		}
		seen[wf.ID] = true
		if err := domain.ValidateWorkflowRunnerBindings(wf); err != nil {
			return err
		}
		for _, node := range wf.Nodes {
			if err := visitNode(wf, node); err != nil {
				return err
			}
			if node.Type == "sop" {
				childID := strings.TrimSpace(node.SOPWorkflowID)
				if !seen[childID] {
					if child, ok := e.repo.Workflow(childID); ok {
						if err := visit(child, depth+1); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil
	}
	return visit(wf, 0)
}

// A node override takes precedence over its role. The parent and any nested
// LOOPs share one checkout, so all bindings in the graph must agree.
func (e *Engine) workflowRunnerBinding(wf domain.WorkflowDefinition, projectID string) (workflowRunnerBinding, error) {
	return e.workflowRunnerBindingWith(wf, projectID, e.storedRoles())
}

func (e *Engine) workflowRunnerBindingWith(wf domain.WorkflowDefinition, projectID string, roles roleLookup) (workflowRunnerBinding, error) {
	var binding workflowRunnerBinding
	err := e.walkWorkflowGraph(wf, func(wf domain.WorkflowDefinition, node domain.WorkflowNode) error {
		var runnerID string
		if wf.ProjectID == projectID {
			runnerID = strings.TrimSpace(node.ExecutionRunnerID)
		}
		if runnerID == "" && node.Type == "agent" {
			if role, ok := roles(wf, node.AgentID); ok && role.ProjectID == projectID {
				runnerID = strings.TrimSpace(role.ExecutionRunnerID)
			}
		}
		if runnerID == "" {
			return nil
		}
		step := workflowStepLabel(wf, node)
		if binding.runnerID != "" && binding.runnerID != runnerID {
			return apperr.New(apperr.Conflict, fmt.Sprintf("「%s」与「%s」绑定了不同的执行机器。共享工作区的步骤必须使用同一台机器", binding.step, step))
		}
		binding = workflowRunnerBinding{runnerID: runnerID, step: step}
		return nil
	})
	return binding, err
}

func workflowStepLabel(wf domain.WorkflowDefinition, node domain.WorkflowNode) string {
	return cmp.Or(wf.Name, wf.ID) + " / " + cmp.Or(node.Name, node.ID)
}

// ValidateWorkflowRunnerBinding is the save-time check for a project LOOP:
// its bindings must agree, and every step that names a CLI must find it on
// the bound machine.
func (e *Engine) ValidateWorkflowRunnerBinding(wf domain.WorkflowDefinition) error {
	return e.validateRunnerBindingWith(wf, e.storedRoles())
}

// ValidateRoleRunnerBinding checks the project's LOOPs as if role were already
// saved. Only problems the edit introduces are reported.
func (e *Engine) ValidateRoleRunnerBinding(role domain.AgentDefinition) error {
	if strings.TrimSpace(role.ProjectID) == "" {
		return nil
	}
	if runner, ok := e.repo.Runner(strings.TrimSpace(role.ExecutionRunnerID)); ok && len(runner.Runtimes) > 0 {
		node := domain.WorkflowNode{Type: "agent", AgentID: role.ID}
		if !usesSOPExecutorDefault(nil, domain.WorkflowDefinition{}, node, role) {
			if ex, err := resolveNodeExecutor(e.repo, node, role); err == nil {
				if err := RunnerExecutorMismatch(runner, ex, "角色「"+cmp.Or(role.Name, role.ID)+"」"); err != nil {
					return err
				}
			}
		}
	}
	stored := e.storedRoles()
	edited := func(wf domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool) {
		if id == role.ID && !wf.Generic && !domain.IsPreviewBuildAgent(id) {
			return role, true
		}
		return stored(wf, id)
	}
	for _, wf := range e.repo.Workflows() {
		if wf.ProjectID != role.ProjectID || wf.Generic {
			continue
		}
		err := e.validateRunnerBindingWith(wf, edited)
		if err != nil && e.validateRunnerBindingWith(wf, stored) == nil {
			return fmt.Errorf("LOOP「%s」：%w", cmp.Or(wf.Name, wf.ID), err)
		}
	}
	return nil
}

func (e *Engine) validateRunnerBindingWith(wf domain.WorkflowDefinition, roles roleLookup) error {
	if strings.TrimSpace(wf.ProjectID) == "" {
		return nil
	}
	binding, err := e.workflowRunnerBindingWith(wf, wf.ProjectID, roles)
	if err != nil || binding.runnerID == "" {
		return err
	}
	runner, ok := e.repo.Runner(binding.runnerID)
	// A machine that never reported its CLIs is checked again at start.
	if !ok || len(runner.Runtimes) == 0 {
		return nil
	}
	// Saved LOOPs omit the preview step that runs add, so check it as a run would.
	if attached, err := domain.AttachPreviewBuild(wf); err == nil {
		wf = attached
	}
	roleIDs := make(map[string]map[string]bool)
	return e.walkWorkflowGraph(wf, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
		if node.Type != "agent" {
			return nil
		}
		role, found := roles(current, node.AgentID)
		if !found {
			return nil
		}
		if roleIDs[current.ID] == nil {
			roleIDs[current.ID] = templateSOPRoleIDs(e.repo, current)
		}
		if usesSOPExecutorDefault(roleIDs[current.ID], current, node, role) {
			return nil
		}
		ex, err := resolveNodeExecutor(e.repo, node, role)
		if err != nil {
			return nil
		}
		return RunnerExecutorMismatch(runner, ex, workflowStepLabel(current, node))
	})
}

// applyWorkflowRunnerBinding runs before selecting the normal project default
// and auto-assignment. A borrowed or existing workspace keeps its machine.
func (e *Engine) applyWorkflowRunnerBinding(wf domain.WorkflowDefinition, execution *domain.TelemetryContext) error {
	projectID := cmp.Or(execution.ProjectID, wf.ProjectID)
	if projectID == "" || execution.IsEvolutionReplay() {
		return nil
	}
	binding, err := e.workflowRunnerBinding(wf, projectID)
	if err != nil || binding.runnerID == "" {
		return err
	}
	if execution.ExecutionPinned || execution.WorkflowRunnerPinned || execution.ParentRunID != "" || execution.WorkspaceRunID != "" {
		if execution.ExecutionRunnerID != binding.runnerID {
			return apperr.New(apperr.Conflict, fmt.Sprintf("「%s」绑定的执行机器与现有工作区不同。请使用工作区所在机器，或从新的工作区启动 LOOP", binding.step))
		}
	}
	if err := e.requireWorkflowRunner(projectID, execution.ResponsibleUserID, binding.runnerID); err != nil {
		return fmt.Errorf("「%s」%w", binding.step, err)
	}
	execution.ProjectID = projectID
	execution.ExecutionRunnerID = binding.runnerID
	execution.WorkflowRunnerPinned = true
	execution.ExecutionPool = ""
	return nil
}

func (e *Engine) requireWorkflowRunner(projectID string, userID int64, runnerID string) error {
	runner, found := e.repo.Runner(runnerID)
	if !found || !e.repo.CanUseRunner(runner, projectID, userID) {
		return apperr.New(apperr.Forbidden, "绑定的执行机器在当前项目不可用。请检查共享权限或更改绑定")
	}
	if runner.Status != domain.RunnerStatusOnline {
		return apperr.New(apperr.Conflict, "绑定的执行机器已离线。请启动执行机器服务或更改绑定")
	}
	if !runner.SupportsConversationWorkspace() {
		return apperr.Newf(apperr.Conflict, "绑定的执行机器需升级至 Runner %s 或更新版本", domain.RunnerVersionDefaultSelection)
	}
	return nil
}
