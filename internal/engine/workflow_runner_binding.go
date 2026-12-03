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

// A node override takes precedence over its role. The parent and any nested
// LOOPs share one checkout, so all bindings in the graph must agree.
func (e *Engine) workflowRunnerBinding(wf domain.WorkflowDefinition, projectID string) (workflowRunnerBinding, error) {
	var binding workflowRunnerBinding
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
			var runnerID string
			if wf.ProjectID == projectID {
				runnerID = strings.TrimSpace(node.ExecutionRunnerID)
			}
			if runnerID == "" && node.Type == "agent" {
				if role, ok := workflowAgent(e.repo, wf, node.AgentID); ok && role.ProjectID == projectID {
					runnerID = strings.TrimSpace(role.ExecutionRunnerID)
				}
			}
			if runnerID != "" {
				step := cmp.Or(wf.Name, wf.ID) + " / " + cmp.Or(node.Name, node.ID)
				if binding.runnerID != "" && binding.runnerID != runnerID {
					return apperr.New(apperr.Conflict, fmt.Sprintf("「%s」与「%s」绑定了不同的执行机器。共享工作区的步骤必须使用同一台机器", binding.step, step))
				}
				binding = workflowRunnerBinding{runnerID: runnerID, step: step}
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
	err := visit(wf, 0)
	return binding, err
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
