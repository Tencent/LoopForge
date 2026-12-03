package engine

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

type workflowRunnerBinding struct {
	runnerID string
	step     string
}

// graphView resolves roles and nested LOOPs, so a save can be checked as if
// the edited role or LOOP were already stored.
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

func (v graphView) withRole(role domain.AgentDefinition) graphView {
	roles := v.roles
	v.roles = func(wf domain.WorkflowDefinition, id string) (domain.AgentDefinition, bool) {
		if id == role.ID && !wf.Generic && !domain.IsPreviewBuildAgent(id) {
			return role, true
		}
		return roles(wf, id)
	}
	return v
}

func (v graphView) withWorkflow(edited domain.WorkflowDefinition) graphView {
	workflows := v.workflows
	v.workflows = func(id string) (domain.WorkflowDefinition, bool) {
		if id == edited.ID {
			return edited, true
		}
		return workflows(id)
	}
	return v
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

// bindingProblem is one reason a LOOP cannot run on its bound machine. The
// key identifies it across edits, so a save reports only what it adds.
type bindingProblem struct {
	key     string
	message string
}

// runnerBindingProblems lists conflicting bindings, or else every step whose
// CLI the bound machine does not enable. Machines that never reported their
// CLIs are checked again at start.
func (e *Engine) runnerBindingProblems(wf domain.WorkflowDefinition, view graphView) ([]bindingProblem, error) {
	projectID := strings.TrimSpace(wf.ProjectID)
	if projectID == "" {
		return nil, nil
	}
	// Saved LOOPs omit the preview step that runs add, so check it as a run would.
	if attached, err := domain.AttachPreviewBuild(wf); err == nil {
		wf = attached
	}
	var bindings []workflowRunnerBinding
	err := e.walkWorkflowGraph(wf, projectID, view, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
		runnerID := nodeRunnerBinding(current, node, projectID, view)
		if runnerID != "" && !slices.ContainsFunc(bindings, func(b workflowRunnerBinding) bool { return b.runnerID == runnerID }) {
			bindings = append(bindings, workflowRunnerBinding{runnerID: runnerID, step: workflowStepLabel(current, node)})
		}
		return nil
	})
	if err != nil || len(bindings) == 0 {
		return nil, err
	}
	if len(bindings) > 1 {
		ids := make([]string, 0, len(bindings))
		for _, binding := range bindings {
			ids = append(ids, binding.runnerID)
		}
		slices.Sort(ids)
		return []bindingProblem{{key: "conflict:" + strings.Join(ids, ","), message: runnerConflictError(bindings[0].step, bindings[1].step).Error()}}, nil
	}
	runner, ok := e.repo.Runner(bindings[0].runnerID)
	if !ok || len(runner.Runtimes) == 0 {
		return nil, nil
	}
	noCLI := len(RunnerEnabledCLIs(runner)) == 0
	var problems []bindingProblem
	roleIDs := make(map[string]map[string]bool)
	err = e.walkWorkflowGraph(wf, projectID, view, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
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
		step := workflowStepLabel(current, node)
		at := current.ID + "/" + node.ID + "@" + runner.ID
		if usesSOPExecutorDefault(roleIDs[current.ID], current, node, role) {
			if noCLI {
				problems = append(problems, bindingProblem{key: "default:" + at, message: runnerWithoutCLIError(step, runner).Error()})
			}
			return nil
		}
		ex, err := resolveNodeExecutor(e.repo, node, role)
		if err != nil {
			return nil
		}
		if mismatch := RunnerExecutorMismatch(runner, ex, step); mismatch != nil {
			problems = append(problems, bindingProblem{key: "cli:" + ex.Kind + ":" + at, message: mismatch.Error()})
		}
		return nil
	})
	return problems, err
}

// ValidateWorkflowRunnerBinding is the save-time check for a project LOOP:
// its bindings must agree, every step must find its CLI on the bound machine,
// and the project's LOOPs that run it as a nested LOOP must not break.
func (e *Engine) ValidateWorkflowRunnerBinding(wf domain.WorkflowDefinition) error {
	stored := e.storedGraph()
	edited := stored.withWorkflow(wf)
	problems, err := e.runnerBindingProblems(wf, edited)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return apperr.New(apperr.Conflict, problems[0].message)
	}
	return e.addedProjectProblems(wf.ProjectID, wf.ID, stored, edited, func(node domain.WorkflowNode) bool {
		return node.Type == "sop" && strings.TrimSpace(node.SOPWorkflowID) == wf.ID
	})
}

// addedProjectProblems checks the project's LOOPs whose graph contains a
// node matching uses, and reports the first problem after has and before
// did not.
func (e *Engine) addedProjectProblems(projectID, skipID string, before, after graphView, uses func(domain.WorkflowNode) bool) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil
	}
	for _, wf := range e.repo.Workflows() {
		if wf.ProjectID != projectID || wf.Generic || wf.ID == skipID {
			continue
		}
		found := false
		_ = e.walkWorkflowGraph(wf, projectID, after, func(_ domain.WorkflowDefinition, node domain.WorkflowNode) error {
			found = found || uses(node)
			return nil
		})
		if !found {
			continue
		}
		added, _ := e.runnerBindingProblems(wf, after)
		if len(added) == 0 {
			continue
		}
		existing, _ := e.runnerBindingProblems(wf, before)
		for _, problem := range added {
			if !slices.ContainsFunc(existing, func(old bindingProblem) bool { return old.key == problem.key }) {
				return fmt.Errorf("LOOP「%s」：%s", cmp.Or(wf.Name, wf.ID), problem.message)
			}
		}
	}
	return nil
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
	stored := e.storedGraph()
	return e.addedProjectProblems(role.ProjectID, "", stored, stored.withRole(role), func(node domain.WorkflowNode) bool {
		return node.Type == "agent" && node.AgentID == role.ID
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
