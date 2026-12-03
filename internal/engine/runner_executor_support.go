package engine

import (
	"cmp"
	"fmt"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// RunnerEnabledCLIs lists the built-in CLIs a machine reports as enabled.
func RunnerEnabledCLIs(runner domain.Runner) []domain.ExecutorDefinition {
	var out []domain.ExecutorDefinition
	for _, ex := range repo.BuiltInExecutors() {
		if runner.SupportsProvider(ex.Kind) {
			out = append(out, ex)
		}
	}
	return out
}

// RunnerExecutorMismatch explains why step cannot run ex on runner, or returns
// nil when the machine enables that CLI.
func RunnerExecutorMismatch(runner domain.Runner, ex domain.ExecutorDefinition, step string) error {
	if ex.Kind == "" || ex.Kind == "mock" || runner.SupportsProvider(ex.Kind) {
		return nil
	}
	return apperr.New(apperr.Conflict, fmt.Sprintf("「%s」使用 %s，但执行机器「%s」未启用该 CLI。%s",
		step, cmp.Or(ex.Name, ex.Kind), cmp.Or(runner.Name, runner.ID), runnerCLIHint(runner)))
}

func runnerCLIHint(runner domain.Runner) string {
	enabled := RunnerEnabledCLIs(runner)
	if len(enabled) == 0 {
		return "这台机器没有启用任何 CLI，请先在执行机器上安装并启用，或改用其他执行机器"
	}
	names := make([]string, 0, len(enabled))
	for _, ex := range enabled {
		names = append(names, ex.Name)
	}
	return "这台机器已启用：" + strings.Join(names, "、") + "。请在机器上启用所需 CLI，或为角色改选已启用的 CLI"
}

func runnerWithoutCLIError(step string, runner domain.Runner) error {
	return apperr.New(apperr.Conflict, fmt.Sprintf("「%s」跟随责任人的默认执行器，但执行机器「%s」没有启用任何 CLI。请先在执行机器上安装并启用 CLI，或改用其他执行机器",
		step, cmp.Or(runner.Name, runner.ID)))
}

// requireRunnerExecutors rejects a run whose fixed machine cannot run one of
// its agent steps, including steps of nested LOOPs that share its checkout.
// Pool and auto-assigned runs may still move to another machine, and a
// missing credential can be added before the step starts, so both stay
// preflight warnings.
func (e *Engine) requireRunnerExecutors(wf domain.WorkflowDefinition, ec domain.TelemetryContext) error {
	if ec.ExecutionRunnerID == "" || ec.ExecutionPool == domain.ExecutionModeCloud || ec.ExecutionPool == domain.ExecutionPoolProjectAuto {
		return nil
	}
	runner, ok := e.repo.Runner(ec.ExecutionRunnerID)
	// Until a machine reports its runtimes, dispatch performs the check.
	if !ok || len(runner.Runtimes) == 0 {
		return nil
	}
	view := e.storedGraph()
	roleIDs := make(map[string]map[string]bool)
	var defaults *domain.AssistantDefaults
	return e.walkWorkflowGraph(wf, cmp.Or(ec.ProjectID, wf.ProjectID), view, func(current domain.WorkflowDefinition, node domain.WorkflowNode) error {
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
			if defaults == nil {
				d := e.sopExecutorAccess(ec).defaults()
				defaults = &d
			}
			if defaults.Executor == "" && len(RunnerEnabledCLIs(runner)) == 0 {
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
