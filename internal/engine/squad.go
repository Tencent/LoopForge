package engine

import (
	"context"
	"errors"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// StartSquadAgent freezes a single role in a run snapshot. It uses normal
// project sandbox selection, user credentials, quota, leases, interventions
// and artifact collection. Never register a throwaway LOOP in the catalog.
//
// The squad owns its issue linkage. Passing an IssueID here would turn the
// role's answer into an issue-wide delivery event before its peers approve it.
func (e *Engine) StartSquadAgent(ctx context.Context, task domain.SquadTask, input string, repositories []domain.RepositoryContext, ec domain.TelemetryContext) (domain.Run, error) {
	if ec.ProjectID == "" || ec.ResponsibleUserID <= 0 || ec.IssueID != "" || task.Status != "running" || !strings.HasPrefix(task.AttemptID, "squad-") || task.RunID != "" {
		return domain.Run{}, errors.New("无效的小队执行请求")
	}
	if task.Question {
		return domain.Run{}, errors.New("群聊提问不创建代码工作区")
	}
	role, ok := e.repo.Agent(task.AgentID)
	if !ok {
		return domain.Run{}, errors.New("小队角色已不可用")
	}
	wf := domain.WorkflowDefinition{
		ID: task.AttemptID, Name: "小队 · " + domain.SquadExcerpt(task.Title, 64),
		ProjectID: ec.ProjectID, Version: 1, Status: "published", AutoSelectSandbox: true,
		Nodes: []domain.WorkflowNode{{ID: "agent", Type: "agent", Name: role.Name, AgentID: role.ID, MaxAttempts: 1}},
	}
	if err := e.repo.ValidateWorkflowAgentScopes(wf); err != nil {
		return domain.Run{}, err
	}
	return e.startWorkflowDefinition(ctx, wf, input, repositories, ec, false)
}

// SquadQuestionDefaults follows the caller's permitted conversation runner.
// Only these providers have a tool-free invocation in the assistant adapter.
// No sandbox selection, role hooks, MCPs or workflow preparation is involved.
func (e *Engine) SquadQuestionDefaults(ec domain.TelemetryContext, role domain.AgentDefinition) domain.AssistantDefaults {
	access := e.sopExecutorAccess(ec)
	available := func(kind string) bool {
		switch kind {
		case "codebuddy", "codex", "claude-code":
			return access.configured(kind)
		}
		return false
	}
	if ex, ok := e.repo.Executor(role.ExecutorID); ok && available(ex.Kind) {
		builtin, _ := repo.BuiltInExecutorForKind(ex.Kind)
		return access.defaultsFor(builtin, role.Model, role.Effort)
	}
	if preferred := access.defaults(); available(preferred.Executor) {
		return preferred
	}
	for _, kind := range []string{"codebuddy", "codex", "claude-code"} {
		if available(kind) {
			ex, _ := repo.BuiltInExecutorForKind(kind)
			return access.defaultsFor(ex, "", "")
		}
	}
	return domain.AssistantDefaults{}
}
