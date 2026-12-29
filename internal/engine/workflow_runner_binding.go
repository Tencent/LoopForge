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

// graphView resolves the roles and nested LOOPs of a run graph.
type graphView struct {
	roles     func(wf domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool)
	workflows func(id string) (domain.WorkflowDefinition, bool)
}

func (e *Engine) storedGraph() graphView {
	return graphView{
		roles: func(wf domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool) {
			return workflowAgent(e.repo, wf, id)
		},
		workflows: e.repo.Workflow,
	}
}

// nestedLOOPVisible follows the project catalog: a LOOP node may run its own
// project's LOOPs, shared LOOPs and generic templates.
func nestedLOOPVisible(wf domain.WorkflowDefinition, projectID string) bool {
	return wf.Generic || wf.Shared || strings.TrimSpace(wf.ProjectID) == strings.TrimSpace(projectID)
}

// nestedLOOPVisibleFor keeps legacy unscoped LOOPs (empty projectId on both
// parent and child) working without treating every empty-project LOOP as
// globally visible to normal projects.
func nestedLOOPVisibleFor(child, parent domain.WorkflowDefinition, projectID string) bool {
	if nestedLOOPVisible(child, projectID) {
		return true
	}
	return strings.TrimSpace(child.ProjectID) == "" && strings.TrimSpace(parent.ProjectID) == ""
}

// validateNestedLOOPVisibility rejects a LOOP graph that references a private
// LOOP outside the running project. The same rule is checked again when a
// LOOP node starts, in case sharing changed after admission.
func (e *Engine) validateNestedLOOPVisibility(wf domain.WorkflowDefinition, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	seen := map[string]bool{}
	var visit func(domain.WorkflowDefinition, int) error
	visit = func(current domain.WorkflowDefinition, depth int) error {
		if depth > maxSOPNesting || seen[current.ID] {
			return nil
		}
		seen[current.ID] = true
		for _, node := range current.Nodes {
			if node.Type != "sop" {
				continue
			}
			childID := strings.TrimSpace(node.SOPWorkflowID)
			if childID == "" {
				continue
			}
			child, ok := e.repo.Workflow(childID)
			if !ok {
				continue
			}
			if !nestedLOOPVisibleFor(child, current, projectID) {
				return apperr.New(apperr.Forbidden, "只能在当前项目运行其私有 LOOP")
			}
			if err := visit(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(wf, 0)
}

// walkWorkflowGraph visits wf and each nested LOOP visible to projectID once,
// in node order. A nested LOOP includes the preview step its own run adds.
func (e *Engine) walkWorkflowGraph(wf domain.WorkflowDefinition, projectID string, view graphView, visitNode func(domain.WorkflowDefinition, domain.WorkflowNode) error) error {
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
			if node.Type != "sop" {
				continue
			}
			child, ok := view.workflows(strings.TrimSpace(node.SOPWorkflowID))
			if !ok || seen[child.ID] || !nestedLOOPVisible(child, projectID) {
				continue
			}
			if attached, err := domain.AttachPreviewBuild(child); err == nil {
				child = attached
			}
			if err := visit(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(wf, 0)
}

// nodeRunnerBinding returns the machine a step binds. A node override takes
// precedence over its role; bindings only count inside their own project.
func nodeRunnerBinding(wf domain.WorkflowDefinition, node domain.WorkflowNode, projectID string, view graphView) string {
	var runnerID string
	if wf.ProjectID == projectID {
		runnerID = strings.TrimSpace(node.ExecutionRunnerID)
	}
	if runnerID == "" && node.Type == "agent" {
		if role, ok := view.roles(wf, node.AgentID); ok && role.ProjectID == projectID {
			runnerID = strings.TrimSpace(role.ExecutionRunnerID)
		}
	}
	return runnerID
}

// The parent and any nested LOOPs share one checkout, so all bindings in the
// graph must agree.
func (e *Engine) workflowRunnerBinding(wf domain.WorkflowDefinition, projectID string) (workflowRunnerBinding, error) {
	view := e.storedGraph()
	var binding workflowRunnerBinding
	err := e.walkWorkflowGraph(wf, projectID, view, func(wf domain.WorkflowDefinition, node domain.WorkflowNode) error {
		runnerID := nodeRunnerBinding(wf, node, projectID, view)
		if runnerID == "" {
			return nil
		}
		step := workflowStepLabel(wf, node)
		if binding.runnerID != "" && binding.runnerID != runnerID {
			return runnerConflictError(binding.step, step)
		}
		binding = workflowRunnerBinding{runnerID: runnerID, step: step}
		return nil
	})
	return binding, err
}

func runnerConflictError(first, second string) error {
	return apperr.New(apperr.Conflict, fmt.Sprintf("「%s」与「%s」绑定了不同的执行机器。共享工作区的步骤必须使用同一台机器", first, second))
}

func workflowStepLabel(wf domain.WorkflowDefinition, node domain.WorkflowNode) string {
	return cmp.Or(wf.Name, wf.ID) + " / " + cmp.Or(node.Name, node.ID)
}

// ValidateWorkflowRunnerBinding is the save-time check for a project LOOP's
// own run graph: its bindings must agree, and every step, including those of
// visible nested LOOPs, must find its CLI on the bound machine. LOOPs that run
// this one as a nested LOOP are checked when they start. Machines that never
// reported their CLIs are checked again at start.
func (e *Engine) ValidateWorkflowRunnerBinding(wf domain.WorkflowDefinition) error {
	projectID := strings.TrimSpace(wf.ProjectID)
	if projectID == "" {
		return nil
	}
	// Saved LOOPs omit the preview step that runs add, so check it as a run would.
	if attached, err := domain.AttachPreviewBuild(wf); err == nil {
		wf = attached
	}
	binding, err := e.workflowRunnerBinding(wf, projectID)
	if err != nil || binding.runnerID == "" {
		return err
	}
	runner, ok := e.repo.Runner(binding.runnerID)
	if !ok || len(runner.Runtimes) == 0 {
		return nil
	}
	noCLI := len(RunnerEnabledCLIs(runner)) == 0
	return e.walkRunnerAgentSteps(wf, projectID, func(step string, ex domain.ExecutorDefinition, followsDefault bool) error {
		if followsDefault {
			if noCLI {
				return runnerWithoutCLIError(step, runner)
			}
			return nil
		}
		return RunnerExecutorMismatch(runner, ex, step)
	})
}

// walkRunnerAgentSteps visits each agent step of the run graph with the CLI it
// names. followsDefault reports a step that takes the responsible user's
// default executor instead; ex is empty for it.
func (e *Engine) walkRunnerAgentSteps(wf domain.WorkflowDefinition, projectID string, visit func(step string, ex domain.ExecutorDefinition, followsDefault bool) error) error {
	view := e.storedGraph()
	roleIDs := make(map[string]map[string]bool)
	return e.walkWorkflowGraph(wf, projectID, view, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
		if node.Type != "agent" {
			return nil
		}
		role, found := view.roles(current, node.AgentID)
		if !found {
			return nil
		}
		if roleIDs[current.ID] == nil {
			roleIDs[current.ID] = templateSOPRoleIDs(e.repo, current)
		}
		step := cmp.Or(node.Name, node.ID)
		if current.ID != wf.ID {
			step = workflowStepLabel(current, node)
		}
		if usesSOPExecutorDefault(roleIDs[current.ID], current, node, role) {
			return visit(step, domain.ExecutorDefinition{}, true)
		}
		ex, err := resolveNodeExecutor(e.repo, node, role)
		if err != nil {
			return nil
		}
		return visit(step, ex, false)
	})
}

// ValidateRoleRunnerBinding checks a role's own machine against the CLI it
// names. LOOPs that use the role are checked when they are saved or started.
func (e *Engine) ValidateRoleRunnerBinding(role domain.AgentDefinition) error {
	if strings.TrimSpace(role.ProjectID) == "" {
		return nil
	}
	runner, ok := e.repo.Runner(strings.TrimSpace(role.ExecutionRunnerID))
	if !ok || len(runner.Runtimes) == 0 {
		return nil
	}
	node := domain.WorkflowNode{Type: "agent", AgentID: role.ID}
	if usesSOPExecutorDefault(nil, domain.WorkflowDefinition{}, node, role) {
		return nil
	}
	ex, err := resolveNodeExecutor(e.repo, node, role)
	if err != nil {
		return nil
	}
	return RunnerExecutorMismatch(runner, ex, cmp.Or(role.Name, role.ID))
}

// applyWorkflowRunnerBinding runs before selecting the normal project default
// and auto-assignment. The requirement's machine wins over step and role
// bindings. A borrowed or existing workspace keeps its machine.
func (e *Engine) applyWorkflowRunnerBinding(wf domain.WorkflowDefinition, execution *domain.TelemetryContext) error {
	projectID := cmp.Or(execution.ProjectID, wf.ProjectID)
	if projectID == "" || execution.IsEvolutionReplay() {
		return nil
	}
	runnerID, source := strings.TrimSpace(execution.IssueRunnerID), "需求指定的执行机器"
	if runnerID == "" {
		binding, err := e.workflowRunnerBinding(wf, projectID)
		if err != nil {
			return err
		}
		// A one-off request can narrow automatic/default selection, but it
		// cannot redirect a workflow already bound to a different runner.
		if requested := execution.RequestedRunnerID; requested != "" {
			if binding.runnerID != "" && binding.runnerID != requested {
				return runnerConflictError("本次运行", binding.step)
			}
			runnerID, source = requested, "本次运行指定的执行机器"
		} else if binding.runnerID != "" {
			runnerID, source = binding.runnerID, "「"+binding.step+"」绑定的执行机器"
		} else {
			return nil
		}
	}
	if execution.ExecutionPinned || execution.WorkflowRunnerPinned || execution.ParentRunID != "" || execution.WorkspaceRunID != "" {
		if execution.ExecutionRunnerID != runnerID {
			return apperr.New(apperr.Conflict, source+"与现有工作区所在机器不同。请使用工作区所在机器，或从新的工作区启动 LOOP")
		}
	}
	if err := e.requireWorkflowRunner(projectID, execution.ResponsibleUserID, runnerID); err != nil {
		return fmt.Errorf("%s%w", source, err)
	}
	execution.ProjectID = projectID
	execution.ExecutionRunnerID = runnerID
	execution.WorkflowRunnerPinned = true
	execution.ExecutionPool = ""
	return nil
}

func (e *Engine) requireWorkflowRunner(projectID string, userID int64, runnerID string) error {
	runner, found := e.repo.Runner(runnerID)
	if !found || !e.repo.CanUseRunner(runner, projectID, userID) {
		return apperr.New(apperr.Forbidden, "在当前项目不可用。请检查机器是否共享给本项目，或更改绑定")
	}
	if runner.Status != domain.RunnerStatusOnline {
		return apperr.New(apperr.Conflict, "已离线。请启动执行机器服务或更改绑定")
	}
	if !runner.SupportsConversationWorkspace() {
		return apperr.Newf(apperr.Conflict, "需升级至 Runner %s 或更新版本", domain.RunnerVersionDefaultSelection)
	}
	return nil
}
