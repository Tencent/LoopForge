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
	return wf.Generic || wf.Shared || wf.ProjectID == projectID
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
	return e.ValidateWorkflowRunnerBindings(wf, domain.WorkflowDefinition{}, false)
}

// ValidateWorkflowRunnerBindings is the save-time check for a project LOOP.
// With known false it checks every step of the graph. With known true,
// previous is the stored LOOP and only the steps this save changes are
// checked: a step the save adds, a step whose machine binding the save adds or
// moves, and a step of the saved LOOP itself whose CLI ask the save changes.
// When the save moves the whole graph onto another machine (including the
// first machine it gets), every step now runs there, so the whole graph is
// checked as well. A save that keeps the machine and asks never blocks an edit
// after the machine drops a CLI (the run checks it at start), while a changed
// binding or a changed CLI ask is checked as fully as before.
func (e *Engine) ValidateWorkflowRunnerBindings(wf, previous domain.WorkflowDefinition, known bool) error {
	projectID := strings.TrimSpace(wf.ProjectID)
	if projectID == "" {
		return nil
	}
	// Saved LOOPs omit the preview step that runs add, so check it as a run would.
	root := strings.TrimSpace(wf.ID)
	if attached, err := domain.AttachPreviewBuild(wf); err == nil {
		wf = attached
	}
	prev := previous
	if !known || prev.ProjectID != projectID || strings.TrimSpace(prev.ID) == "" {
		known = false
	} else if attached, err := domain.AttachPreviewBuild(prev); err == nil {
		prev = attached
	}
	binding, err := e.workflowRunnerBinding(wf, projectID)
	if err != nil || binding.runnerID == "" {
		return err
	}
	runner, ok := e.repo.Runner(binding.runnerID)
	if !ok || len(runner.Runtimes) == 0 {
		return nil
	}
	changed := map[string]string{}
	if known {
		// Moving the graph onto another machine (or giving it one for the first
		// time) puts every step on that machine, so check the whole graph.
		prevBinding, prevErr := e.workflowRunnerBinding(prev, projectID)
		if prevErr != nil || prevBinding.runnerID != binding.runnerID {
			known = false
		} else {
			before := e.storedWorkflowGraph(prev, projectID)
			after := e.storedWorkflowGraph(wf, projectID)
			for key, runnerID := range after {
				// A key missing before is a step or nested LOOP this save adds.
				if old, existed := before[key]; !existed || old != runnerID {
					changed[key] = runnerID
				}
			}
		}
	}
	view := e.storedGraph()
	return e.walkWorkflowGraph(wf, projectID, view, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
		if node.Type != "agent" {
			return nil
		}
		if known {
			if _, rebound := changed[graphPathFrom(root, current.ID, node.ID)]; !rebound {
				// The step keeps its machine. A save that also keeps the CLI it
				// asks for is not blocked by a machine that has since dropped
				// that CLI (the run checks it at start); a save that changes
				// what the step asks of the machine is checked below. A step
				// of a nested LOOP is read from the repository, so only the
				// saved LOOP's own steps can change with this save.
				if current.ID != wf.ID || e.nodeCLIUnchanged(prev, current, node) {
					return nil
				}
			}
		}
		role, found := view.roles(current, node.AgentID)
		if !found {
			return nil
		}
		step := workflowStepLabel(current, node)
		if usesSOPExecutorDefault(templateSOPRoleIDs(e.repo, current), current, node, role) {
			if len(RunnerEnabledCLIs(runner)) == 0 {
				return runnerWithoutCLIError(step, runner)
			}
			return nil
		}
		ex, err := resolveNodeExecutor(e.repo, node, role)
		if err != nil {
			return nil
		}
		return RunnerExecutorMismatch(runner, ex, step)
	})
}

// graphPathFrom names one node of a LOOP graph for change detection. A
// nested LOOP's steps are keyed by their LOOP and node IDs, so a step added
// to a nested LOOP inside this graph is not mistaken for an unchanged one
// when the parent's stored binding already counts that LOOP. The root's own
// ID is dropped: re-creating a LOOP under a new ID still checks its steps.
func graphPathFrom(root, wfID, nodeID string) string {
	if wfID == root {
		return nodeID
	}
	return wfID + "\x00" + nodeID
}

// storedWorkflowGraph maps each step of the graph to the machine it binds and
// includes steps that bind none. The saved LOOP's own definition comes from
// the save; nested LOOPs resolve from the repository, so a parent save compares
// what it stores, not its own proposal.
func (e *Engine) storedWorkflowGraph(wf domain.WorkflowDefinition, projectID string) map[string]string {
	out := make(map[string]string)
	root := strings.TrimSpace(wf.ID)
	view := graphView{
		roles: func(current domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool) {
			return workflowAgent(e.repo, current, id)
		},
		workflows: func(id string) (domain.WorkflowDefinition, bool) {
			if root != "" && id == root {
				return wf, true
			}
			return e.repo.Workflow(id)
		},
	}
	_ = e.walkWorkflowGraph(wf, projectID, view, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
		// Keep steps that bind no machine too: a key missing from the previous
		// graph then tells a step this save adds apart from one it keeps.
		out[graphPathFrom(root, current.ID, node.ID)] = nodeRunnerBinding(current, node, projectID, view)
		return nil
	})
	return out
}

// previousStep finds the stored LOOP's version of one of its own nodes.
func previousStep(previous, current domain.WorkflowDefinition, node domain.WorkflowNode) *domain.WorkflowNode {
	if current.ID != previous.ID {
		return nil
	}
	for i := range previous.Nodes {
		if previous.Nodes[i].ID == node.ID {
			return &previous.Nodes[i]
		}
	}
	return nil
}

// nodeCLIUnchanged reports a step of the saved LOOP whose ask of its machine
// did not change with this save: the type, the role and the executor it names
// (a node override or the role's own) match the stored LOOP. The role itself
// is read from the repository here, so a role edit of its own save is checked
// there, not by this save.
func (e *Engine) nodeCLIUnchanged(previous, current domain.WorkflowDefinition, node domain.WorkflowNode) bool {
	old := previousStep(previous, current, node)
	return old != nil && old.Type == node.Type && old.AgentID == node.AgentID && old.ExecutorID == node.ExecutorID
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
		if err != nil || binding.runnerID == "" {
			return err
		}
		runnerID, source = binding.runnerID, "「"+binding.step+"」绑定的执行机器"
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
