package engine

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type SOPRunPreflight struct {
	WorkflowID   string                   `json:"workflowId"`
	Steps        []SOPPreflightStep       `json:"steps,omitempty"`
	Edges        []SOPPreflightEdge       `json:"edges,omitempty"`
	Target       string                   `json:"target,omitempty"`
	Machine      string                   `json:"machine,omitempty"`
	Sandbox      string                   `json:"sandbox,omitempty"`
	AutoSandbox  bool                     `json:"autoSandbox,omitempty"`
	Executors    []SOPExecutorRequirement `json:"executors,omitempty"`
	Repositories []string                 `json:"repositories"`
	Warnings     []string                 `json:"warnings,omitempty"`
	Blocker      string                   `json:"blocker,omitempty"`
}

type SOPPreflightStep struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type SOPPreflightEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

func (e *Engine) prepareWorkflowForRun(wf domain.WorkflowDefinition) (domain.WorkflowDefinition, error) {
	wf = defaultWorkflowSandboxProfile(wf)
	wf, err := configureBaselineAlignCLI(wf)
	if err != nil {
		return wf, err
	}
	wf, err = domain.AttachPreviewBuild(wf)
	if err != nil {
		return wf, err
	}
	return wf, validateWithStore(e.repo, wf)
}

func (e *Engine) bindSOPConversationWorkspace(ec *domain.TelemetryContext, repositories []domain.RepositoryContext) (string, error) {
	owner, err := e.sopConversationWorkspace(*ec)
	if err != nil {
		return "", err
	}
	if domain.TerminalRunStatus(owner.Status) || owner.CancelRequested {
		return "", fmt.Errorf("对话工作区已结束")
	}
	ec.ExecutionRunnerID = e.defaultExecutionRunner(owner)
	if ec.ExecutionRunnerID != "" {
		runner, ok := e.repo.Runner(ec.ExecutionRunnerID)
		if !ok || !runner.SupportsWorkspaceOwnerPreparation() || owner.ExecutionContext.RunnerWorkspaceLayout != domain.RunnerWorkspaceLayoutShared {
			return "", fmt.Errorf("原执行机器或工作区不支持共享检出目录，请更新执行机器并重新打开工作区")
		}
		if runner.OwnerUserID > 0 && !e.repo.CanUseRunner(runner, ec.ProjectID, ec.ResponsibleUserID) {
			return "", apperr.New(apperr.Forbidden, repo.ErrRunnerProjectDenied.Error())
		}
		if len(repositories) > 0 && !runner.SupportsConversationSOPWorkspace() {
			return "", fmt.Errorf("复用对话中的仓库检出需要执行机器升级至 %s", domain.RunnerVersionConversationSOPWorkspace)
		}
	}
	ec.ExecutionPinned = true
	ec.ExecutionPool = ""
	return owner.WorkflowSnapshot.SandboxProfileID, nil
}

// PreflightSOPRun uses a read-only plan to inspect locally verifiable run
// requirements for manual starts and issue dispatches.
func (e *Engine) PreflightSOPRun(ctx context.Context, workflowID string, repositories []domain.RepositoryContext, ec domain.TelemetryContext) (SOPRunPreflight, error) {
	out := SOPRunPreflight{WorkflowID: workflowID}
	e.mu.Lock()
	draining := e.draining
	e.mu.Unlock()
	if draining {
		return out, ErrExecutionDisabled
	}
	wf, ok := e.repo.Workflow(workflowID)
	if !ok {
		return out, fmt.Errorf("LOOP 不存在")
	}
	if wf.Status == "archived" {
		return out, fmt.Errorf("该 LOOP 已归档，请先恢复或选择其他流程")
	}
	if len(wf.Nodes) == 0 {
		return out, fmt.Errorf("LOOP 还没有步骤，请先在画布上添加步骤")
	}
	if wf.Generic && strings.TrimSpace(ec.ProjectID) == "" {
		return out, fmt.Errorf("直接运行通用模板需要先选择项目")
	}
	if wf.AutoSelectSandbox && !wf.Shared && !wf.Generic && wf.ProjectID != "" {
		if ec.ProjectID == "" {
			ec.ProjectID = wf.ProjectID
		}
		if ec.ProjectID != wf.ProjectID {
			return out, fmt.Errorf("只能在当前项目运行其私有 LOOP")
		}
	}
	wf, err := e.prepareWorkflowForRun(wf)
	if err != nil {
		return out, err
	}
	for _, node := range wf.Nodes {
		out.Steps = append(out.Steps, SOPPreflightStep{ID: node.ID, Name: node.Name, Type: node.Type})
	}
	for _, edge := range wf.Edges {
		out.Edges = append(out.Edges, SOPPreflightEdge{Source: edge.Source, Target: edge.Target})
	}
	repositories = normalizeRepositories(repositories)
	out.Repositories = make([]string, 0, len(repositories))
	for _, repository := range repositories {
		out.Repositories = append(out.Repositories, cmp.Or(repository.Name, repository.RepositoryID, "代码仓库"))
	}
	if len(repositories) == 0 {
		conditional := slices.ContainsFunc(wf.Edges, func(edge domain.WorkflowEdge) bool { return edge.Condition != nil }) ||
			slices.ContainsFunc(wf.Nodes, func(node domain.WorkflowNode) bool { return node.DefaultTarget != "" })
		for _, node := range wf.Nodes {
			if node.Type != "approval" && normalizeExecutionScope(node.ExecutionScope) == domain.ExecutionScopeRepositories {
				name := cmp.Or(node.Name, node.ID)
				if !conditional {
					return out, fmt.Errorf("步骤「%s」按仓库执行，请先绑定代码仓库", name)
				}
				out.Warnings = append(out.Warnings, fmt.Sprintf("如运行到步骤「%s」，需要绑定代码仓库。", name))
			}
		}
	}
	var workspaceSandboxID string
	if ec.WorkspaceRunID != "" {
		workspaceSandboxID, err = e.bindSOPConversationWorkspace(&ec, repositories)
		if err != nil {
			return out, err
		}
	}
	autoAssign := e.selectSOPExecutionTarget(&ec, true)
	if _, err := e.ResolveRunProjectCredentialEnv(ctx, domain.Run{WorkflowSnapshot: wf, ExecutionContext: ec}); err != nil {
		return out, err
	}
	var profile domain.SandboxProfile
	var candidates []autoAssignCandidate
	switch {
	case autoAssign:
		out.Target = "automatic"
		candidates, profile, _, err = e.prepareAutoAssign(ctx, wf, ec, repositories, "", true)
	case wf.AutoSelectSandbox:
		profile, _, err = e.selectSOPSandbox(ctx, wf, &ec, repositories, "", workspaceSandboxID, true)
	default:
		if profile, ok = e.repo.Sandbox(wf.SandboxProfileID); !ok {
			err = fmt.Errorf("沙箱 %q 已不可用，请在流程设置中选择可用沙箱", wf.SandboxProfileID)
		}
	}
	if err != nil {
		return out, err
	}
	out.AutoSandbox = wf.AutoSelectSandbox
	out.Sandbox = cmp.Or(profile.Name, profile.ID)
	if _, err := resolveSandbox(profile); err != nil {
		return out, err
	}
	if autoAssign {
		ec = candidates[0].bind(ec)
	} else if ec.ExecutionPool == domain.ExecutionModeCloud {
		out.Target = "cloud_pool"
		if ec.ExecutionRunnerID == "" {
			out.Warnings = append(out.Warnings, "平台执行机器池暂无在线机器，运行可能需要等待机器上线。")
		}
	} else if ec.ExecutionRunnerID != "" {
		runner, found := e.repo.Runner(ec.ExecutionRunnerID)
		if !found || runner.Status != domain.RunnerStatusOnline {
			return out, fmt.Errorf("所选执行机器当前离线，请上线后重试或切换执行机器")
		}
		out.Target, out.Machine = "runner", cmp.Or(runner.Name, runner.ID)
		if profile.Driver != domain.SandboxDriverDocker && !runner.SupportsNativeSandbox(profile.Driver) {
			return out, fmt.Errorf("所选执行机器不支持沙箱「%s」", out.Sandbox)
		}
	} else {
		out.Target = "cloud"
		if e.executes() && profile.Driver == domain.SandboxDriverDocker && !runtime.DockerReady() {
			return out, fmt.Errorf("平台当前无法连接 Docker，请修复执行环境或选择其他沙箱")
		}
		if e.executes() && profile.Driver != domain.SandboxDriverDocker && !runtime.NativeSandboxAvailable(profile.Driver) {
			return out, fmt.Errorf("平台当前不支持沙箱「%s」", out.Sandbox)
		}
	}
	if err := e.requireRunnerSandboxVersion(ec.ExecutionRunnerID, profile); err != nil {
		return out, err
	}
	if err := e.requireProjectCredentialRunner(wf, ec.ExecutionRunnerID); err != nil {
		return out, err
	}
	if err := e.requireRunnerRepositoryCapabilities(ec.ExecutionRunnerID, repositories); err != nil {
		return out, err
	}
	_, out.Executors, err = e.planSOPExecutors(wf, ec, true)
	if err != nil {
		return out, err
	}
	for _, executor := range out.Executors {
		if !executor.Configured {
			out.Warnings = append(out.Warnings, fmt.Sprintf("执行器「%s」在当前环境不可用。运行到对应步骤时会失败，可配置后重试。", cmp.Or(executor.Name, executor.Kind, "责任人的默认执行器")))
		}
	}
	for _, repository := range repositories {
		name := cmp.Or(repository.Name, repository.RepositoryID, "代码仓库")
		remote := repositoryCheckoutRemote(repository)
		if remote == "" {
			continue
		}
		if gitwork.UsesSSH(withRepositoryGit(ctx, repository)) {
			if key := e.repo.GitSSHKeysForRemotes(ec.ResponsibleUserID, []string{remote})[remote]; strings.TrimSpace(key) == "" {
				out.Warnings = append(out.Warnings, fmt.Sprintf("仓库「%s」未找到匹配的个人 SSH 密钥，请核对检出权限。", name))
			}
		} else if endpoint, ok := gitwork.GitHTTPRemoteEndpoint(remote); ok {
			if _, configured := e.repo.GitHTTPCredentialForHost(ctx, ec.ResponsibleUserID, endpoint.Scope()); !configured {
				out.Warnings = append(out.Warnings, fmt.Sprintf("仓库「%s」未配置匹配主机的 Git 令牌。公开仓库可能可以读取，私有仓库检出和推送需要凭据。", name))
			}
		}
	}
	return out, nil
}
