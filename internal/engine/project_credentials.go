package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"agentflow/internal/domain"
)

func (e *Engine) ResolveRunProjectCredentialEnv(ctx context.Context, run domain.Run) (map[string]string, error) {
	wf := run.WorkflowSnapshot
	if !wf.HasRunCredentials() {
		return nil, nil
	}
	projectID := run.ExecutionContext.ProjectID
	if wf.Generic || projectID == "" || projectID != wf.ProjectID {
		return nil, fmt.Errorf("请将 LOOP 复制到当前项目后重新绑定凭据")
	}
	project, found := e.repo.Project(projectID)
	user, signedIn := e.repo.User(run.ExecutionContext.ResponsibleUserID)
	if !found || project.ID != projectID || !signedIn {
		return nil, fmt.Errorf("运行责任人无权使用项目凭据")
	}
	use, _ := domain.ProjectCredentialAccess(project, user.ID, e.repo.IsPlatformAdmin(user.LoginName))
	if !use {
		return nil, fmt.Errorf("运行责任人无权使用项目凭据")
	}
	env, err := e.repo.ResolveProjectCredentialEnv(ctx, projectID, wf.ProjectCredentialIDs)
	if err != nil || len(wf.PersonalCredentialEnv) == 0 {
		return env, err
	}
	if user.Disabled() || run.ExecutionContext.IsEvolutionReplay() {
		return nil, fmt.Errorf("本次运行无法使用个人凭据")
	}
	if err := wf.ValidatePersonalCredentials(slices.Collect(maps.Keys(env))); err != nil {
		return nil, err
	}
	personal, err := e.repo.ResolvePersonalCredentialEnv(ctx, user.ID, wf)
	if err != nil {
		return nil, err
	}
	maps.Copy(personal, env)
	size := 0
	for name, value := range personal {
		size += len(name) + len(value) + 2
	}
	if size > domain.ProjectCredentialEnvLimit {
		return nil, fmt.Errorf("凭据变量合计不能超过 64 KiB")
	}
	return personal, nil
}

func (e *Engine) requireProjectCredentialRunner(workflow domain.WorkflowDefinition, runnerID string) error {
	if !workflow.HasRunCredentials() || runnerID == "" {
		return nil
	}
	runner, ok := e.repo.Runner(runnerID)
	if !ok || !runner.SupportsProjectCredentials() {
		return fmt.Errorf("执行机器需升级至 %s 才能使用项目凭据", domain.RunnerVersionProjectCredentials)
	}
	return nil
}
