package engine

import (
	"context"
	"fmt"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// ConversationGitReadContext inspects checkouts created during a conversation
// in its own environment, without taking the exclusive CLI execution fence.
func (e *Engine) ConversationGitReadContext(ctx context.Context, run domain.Run) (context.Context, error) {
	env, err := e.acquireConversationEnvironment(ctx, run)
	if err != nil {
		return nil, err
	}
	return runtime.WithSandboxGit(ctx, env.sandbox, runtime.RunCredentials{}), nil
}

// BindConversationGitRead supplies the assigned runner with only the frozen
// environment needed for read-only Git commands.
func (e *Engine) BindConversationGitRead(run domain.Run, request *domain.RunnerWorkspaceRequest) error {
	spec, err := e.runnerSandboxSpec(run)
	if err != nil {
		return err
	}
	request.RunKind = run.Kind
	request.Sandbox = spec
	request.Workflow = &domain.WorkflowDefinition{ID: run.WorkflowID}
	return nil
}

// AcquireConversationCLI uses the workspace's own environment, including its
// preparation scripts and browser. The caller also owns the durable workspace
// lease; this local fence excludes scheduler execution and terminal takeover.
func (e *Engine) AcquireConversationCLI(ctx context.Context, id, root string) (runtime.Sandbox, func(), error) {
	run, ok := e.repo.RunState(id)
	if !ok {
		return nil, nil, fmt.Errorf("工作区不存在")
	}
	env, err := e.acquireConversationEnvironment(ctx, run)
	if err != nil {
		return nil, nil, err
	}
	env.nodeMu.Lock()
	if env.activeExecutions.Load() > 0 || run.HasActiveNode() || e.workspaceTerminals.HasRunScope(id) {
		env.nodeMu.Unlock()
		return nil, nil, fmt.Errorf("工作区仍有执行或终端占用，请结束后重试")
	}
	if err = runtime.ConfigureConversationSandbox(ctx, env.sandbox, root); err == nil {
		_, err = e.prepareLocalEnvironment(ctx, run, env)
	}
	if err != nil {
		env.nodeMu.Unlock()
		return nil, nil, err
	}
	env.activeExecutions.Add(1)
	env.nodeMu.Unlock()
	return env.sandbox, func() { env.activeExecutions.Add(-1) }, nil
}
