package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type SOPRunPreflight struct {
	WorkflowID        string                   `json:"workflowId"`
	ResponsibleUser   string                   `json:"responsibleUser,omitempty"`
	Steps             []SOPPreflightStep       `json:"steps,omitempty"`
	Edges             []SOPPreflightEdge       `json:"edges,omitempty"`
	Target            string                   `json:"target,omitempty"`
	Machine           string                   `json:"machine,omitempty"`
	Sandbox           string                   `json:"sandbox,omitempty"`
	AutoSandbox       bool                     `json:"autoSandbox,omitempty"`
	Executors         []SOPExecutorRequirement `json:"executors,omitempty"`
	Repositories      []string                 `json:"repositories"`
	RequirementChecks []SOPRequirementCheck    `json:"requirementChecks,omitempty"`
	Warnings          []string                 `json:"warnings,omitempty"`
	Blocker           string                   `json:"blocker,omitempty"`
}

type SOPPreflightStep struct {
	ID       string                  `json:"id"`
	Name     string                  `json:"name"`
	Type     string                  `json:"type"`
	Role     string                  `json:"role,omitempty"`
	Executor *SOPExecutorRequirement `json:"executor,omitempty"`
}

type SOPPreflightEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type SOPRequirementCheck struct {
	Key    string `json:"key"`
	NodeID string `json:"nodeId,omitempty"`
	Status string `json:"status"` // configured, missing, pending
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

func (e *Engine) bindSOPConversationWorkspace(lang locale.Language, ec *domain.TelemetryContext, repositories []domain.RepositoryContext) (string, error) {
	owner, err := e.sopConversationWorkspace(*ec)
	if err != nil {
		return "", err
	}
	if domain.TerminalRunStatus(owner.Status) || owner.CancelRequested {
		return "", errors.New(lang.Text("对话工作区已结束", "The conversation workspace has already ended."))
	}
	ec.ExecutionRunnerID = e.defaultExecutionRunner(owner)
	if ec.ExecutionRunnerID != "" {
		runner, ok := e.repo.Runner(ec.ExecutionRunnerID)
		if !ok || !runner.SupportsWorkspaceOwnerPreparation() || owner.ExecutionContext.RunnerWorkspaceLayout != domain.RunnerWorkspaceLayoutShared {
			return "", errors.New(lang.Text("原执行机器或工作区不支持共享检出目录，请更新执行机器并重新打开工作区", "The original runner or workspace does not support a shared checkout directory. Update the runner and reopen the workspace."))
		}
		if runner.OwnerUserID > 0 && !e.repo.CanUseRunner(runner, ec.ProjectID, ec.ResponsibleUserID) {
			return "", apperr.New(apperr.Forbidden, repo.ErrRunnerProjectDenied.Error())
		}
		if len(repositories) > 0 && !runner.SupportsConversationSOPWorkspace() {
			return "", fmt.Errorf(lang.Text("复用对话中的仓库检出需要执行机器升级至 %s", "Reusing the conversation repository checkout requires upgrading the runner to %s."), domain.RunnerVersionConversationSOPWorkspace)
		}
	}
	ec.ExecutionPinned = true
	ec.ExecutionPool = ""
	return owner.WorkflowSnapshot.SandboxProfileID, nil
}

// PreflightSOPRun uses a read-only plan to inspect locally verifiable run
// requirements for manual starts and issue dispatches.
func (e *Engine) PreflightSOPRun(ctx context.Context, workflowID string, repositories []domain.RepositoryContext, ec domain.TelemetryContext) (SOPRunPreflight, error) {
	wf, ok := e.repo.Workflow(workflowID)
	if !ok {
		return SOPRunPreflight{WorkflowID: workflowID}, errors.New(locale.FromContext(ctx).Text("LOOP 不存在", "LOOP not found.", "Không tìm thấy LOOP."))
	}
	return e.PreflightSOPDefinition(ctx, wf, repositories, ec)
}

// PreflightSOPDefinition evaluates a caller-authorized in-memory draft without saving it.
func (e *Engine) PreflightSOPDefinition(ctx context.Context, wf domain.WorkflowDefinition, repositories []domain.RepositoryContext, ec domain.TelemetryContext) (SOPRunPreflight, error) {
	lang := locale.FromContext(ctx)
	out := SOPRunPreflight{WorkflowID: wf.ID}
	if user, ok := e.repo.User(ec.ResponsibleUserID); ok {
		out.ResponsibleUser = cmp.Or(user.ChineseName, user.LoginName)
	}
	e.mu.Lock()
	draining := e.draining
	e.mu.Unlock()
	if draining {
		return out, ErrExecutionDisabled
	}
	if wf.Status == "archived" {
		return out, errors.New(lang.Text("该 LOOP 已归档，请先恢复或选择其他流程", "This LOOP is archived. Restore it or select another LOOP.", "LOOP này đã được lưu trữ. Hãy khôi phục hoặc chọn LOOP khác."))
	}
	if len(wf.Nodes) == 0 {
		return out, errors.New(lang.Text("LOOP 还没有步骤，请先在画布上添加步骤", "This LOOP has no steps. Add a step in the designer first.", "LOOP này chưa có bước nào. Hãy thêm bước trong trình thiết kế trước."))
	}
	if wf.Generic && strings.TrimSpace(ec.ProjectID) == "" {
		return out, errors.New(lang.Text("直接运行通用模板需要先选择项目", "Select a project to run a built-in template.", "Hãy chọn một dự án trước khi chạy mẫu tích hợp."))
	}
	if wf.AutoSelectSandbox && !wf.Shared && !wf.Generic && wf.ProjectID != "" {
		if ec.ProjectID == "" {
			ec.ProjectID = wf.ProjectID
		}
		if ec.ProjectID != wf.ProjectID {
			return out, errors.New(lang.Text("只能在当前项目运行其私有 LOOP", "Run this private LOOP in its own project.", "Chỉ có thể chạy LOOP riêng tư này trong chính dự án của nó."))
		}
	}
	wf, err := e.prepareWorkflowForRun(wf)
	if err != nil {
		return out, err
	}
	wf = wf.LocalizedTemplate(lang)
	for _, node := range wf.Nodes {
		out.Steps = append(out.Steps, SOPPreflightStep{ID: node.ID, Name: node.Name, Type: node.Type})
	}
	for _, edge := range wf.Edges {
		out.Edges = append(out.Edges, SOPPreflightEdge{Source: edge.Source, Target: edge.Target})
	}
	repositories = normalizeRepositories(repositories)
	out.Repositories = make([]string, 0, len(repositories))
	for _, repository := range repositories {
		out.Repositories = append(out.Repositories, cmp.Or(repository.Name, repository.RepositoryID, lang.Text("代码仓库", "Repository", "Kho mã nguồn")))
	}
	if len(repositories) == 0 {
		unconditional := unconditionalSOPSteps(wf)
		for _, node := range wf.Nodes {
			if node.Type != "approval" && normalizeExecutionScope(node.ExecutionScope) == domain.ExecutionScopeRepositories {
				name := cmp.Or(node.Name, node.ID)
				if unconditional[node.ID] {
					return out, fmt.Errorf(lang.Text("步骤「%s」按仓库执行，请先绑定代码仓库", "Step %q runs per repository. Link a repository first.", "Bước %q chạy theo từng kho mã. Hãy liên kết kho mã trước."), name)
				}
				out.Warnings = append(out.Warnings, fmt.Sprintf(lang.Text("如运行到步骤「%s」，需要绑定代码仓库。", "Step %q requires a linked repository if it runs.", "Nếu quy trình chạy tới bước %q, cần phải liên kết kho mã."), name))
			}
		}
	}
	var workspaceSandboxID string
	if ec.WorkspaceRunID != "" {
		workspaceSandboxID, err = e.bindSOPConversationWorkspace(lang, &ec, repositories)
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
		var found bool
		if profile, found = e.repo.WorkflowSandbox(wf.SandboxProfileID); !found {
			err = fmt.Errorf(lang.Text("沙箱 %q 已不可用，请在流程设置中选择可用沙箱", "Sandbox %q is unavailable. Select an available sandbox in the LOOP settings.", "Sandbox %q không còn khả dụng. Hãy chọn sandbox khả dụng trong cài đặt LOOP."), wf.SandboxProfileID)
		}
	}
	if err != nil {
		return out, err
	}
	out.AutoSandbox = wf.AutoSelectSandbox
	out.Sandbox = cmp.Or(profile.Name, profile.ID)
	if profile.ID == repo.GenericDockerSandboxID {
		out.Sandbox = lang.Message(out.Sandbox)
	}
	if _, err := resolveSandbox(profile); err != nil {
		return out, err
	}
	if autoAssign {
		out.Machine = cmp.Or(candidates[0].runner.Name, candidates[0].runner.ID, lang.Text("平台服务端", "Platform server", "Máy chủ nền tảng"))
		ec = candidates[0].bind(ec)
	} else if ec.ExecutionPool == domain.ExecutionModeCloud {
		out.Target = "cloud_pool"
		if ec.ExecutionRunnerID == "" {
			out.Warnings = append(out.Warnings, lang.Text("平台执行机器池暂无在线机器，运行可能需要等待机器上线。", "The platform runner pool has no online machines. Runs may wait for a machine to come online.", "Nhóm máy thực thi của nền tảng hiện chưa có máy trực tuyến; lượt chạy có thể phải chờ máy trực tuyến."))
		} else if machine, found := e.repo.Runner(ec.ExecutionRunnerID); found {
			out.Machine = cmp.Or(machine.Name, machine.ID)
		}
	} else if ec.ExecutionRunnerID != "" {
		runner, found := e.repo.Runner(ec.ExecutionRunnerID)
		if found {
			out.Target, out.Machine = "runner", cmp.Or(runner.Name, runner.ID)
		}
		if !found || runner.Status != domain.RunnerStatusOnline {
			return out, errors.New(lang.Text("所选执行机器当前离线，请上线后重试或切换执行机器", "The selected runner is offline. Start it before retrying or select another runner.", "Máy thực thi đã chọn đang ngoại tuyến. Hãy bật máy rồi thử lại hoặc đổi máy khác."))
		}
		if profile.Driver != domain.SandboxDriverDocker && !runner.SupportsNativeSandbox(profile.Driver) {
			return out, fmt.Errorf(lang.Text("所选执行机器不支持沙箱「%s」", "The selected runner does not support sandbox %q.", "Máy thực thi đã chọn không hỗ trợ sandbox %q."), out.Sandbox)
		}
	} else {
		out.Target = "cloud"
		if e.executes() && profile.Driver == domain.SandboxDriverDocker && !runtime.DockerReady() {
			return out, errors.New(lang.Text("平台当前无法连接 Docker，请修复执行环境或选择其他沙箱", "The platform cannot connect to Docker. Repair the execution environment or select another sandbox.", "Nền tảng hiện không thể kết nối Docker. Hãy sửa môi trường thực thi hoặc chọn sandbox khác."))
		}
		if e.executes() && profile.Driver != domain.SandboxDriverDocker && !runtime.NativeSandboxAvailable(profile.Driver) {
			return out, fmt.Errorf(lang.Text("平台当前不支持沙箱「%s」", "The platform does not support sandbox %q.", "Nền tảng hiện không hỗ trợ sandbox %q."), out.Sandbox)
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
	_, out.Executors, err = e.planSOPExecutorSteps(wf, ec, true, out.Steps, lang)
	if err != nil {
		return out, err
	}
	for _, executor := range out.Executors {
		if !executor.Configured {
			name := cmp.Or(executor.Name, executor.Kind, lang.Text("责任人的默认执行器", "the responsible user's default executor", "trình thực thi mặc định của người phụ trách"))
			out.Warnings = append(out.Warnings, fmt.Sprintf(lang.Text("执行器「%s」在当前环境不可用。运行到对应步骤时会失败，可配置后重试。", "Executor %q is unavailable in this environment. Configure it before running the affected step.", "Trình thực thi %q không khả dụng trong môi trường này. Hãy cấu hình trước khi chạy bước tương ứng."), name))
		}
	}
	gitTokenStatus := "pending"
	checkedHTTPS, missingHTTPS := 0, false
	var configuredHTTP map[string]string
	if len(repositories) > 0 {
		configuredHTTP = e.repo.GitHTTPWorkspaceHosts(ec.ResponsibleUserID)
	}
	for _, repository := range repositories {
		name := cmp.Or(repository.Name, repository.RepositoryID, lang.Text("代码仓库", "Repository", "Kho mã nguồn"))
		remote := repositoryCheckoutRemote(repository)
		if remote == "" {
			continue
		}
		if gitwork.UsesSSH(withRepositoryGit(ctx, repository)) {
			if key := e.repo.GitSSHKeysForRemotes(ec.ResponsibleUserID, []string{remote})[remote]; strings.TrimSpace(key) == "" {
				out.Warnings = append(out.Warnings, fmt.Sprintf(lang.Text("仓库「%s」未找到匹配的个人 SSH 密钥，请核对检出权限。", "Repository %q has no matching personal SSH key. Check the checkout credentials.", "Kho mã %q chưa có khóa SSH cá nhân phù hợp. Hãy kiểm tra thông tin xác thực checkout."), name))
			}
		} else if endpoint, ok := gitwork.GitHTTPRemoteEndpoint(remote); ok {
			checkedHTTPS++
			if _, configured := configuredHTTP[endpoint.Scope()]; !configured {
				missingHTTPS = true
				out.Warnings = append(out.Warnings, fmt.Sprintf(lang.Text("仓库「%s」未配置匹配主机的 Git 令牌。公开仓库可能可以读取，私有仓库检出和推送需要凭据。", "Repository %q has no Git token for its host. Public repositories may allow reads. Checking out or pushing to a private repository requires credentials.", "Kho mã %q chưa cấu hình Git token cho máy chủ tương ứng. Kho công khai vẫn có thể đọc, nhưng checkout hoặc push kho riêng tư sẽ cần thông tin xác thực."), name))
			}
		}
	}
	if missingHTTPS {
		gitTokenStatus = "missing"
	} else if checkedHTTPS > 0 && checkedHTTPS == len(repositories) {
		gitTokenStatus = "configured"
	}
	out.RequirementChecks = e.preflightSOPRequirements(wf, ec, gitTokenStatus)
	return out, nil
}

func (e *Engine) preflightSOPRequirements(wf domain.WorkflowDefinition, ec domain.TelemetryContext, gitTokenStatus string) []SOPRequirementCheck {
	nodes := nodesByID(wf)
	checks := make([]SOPRequirementCheck, 0, len(wf.Requirements))
	for _, requirement := range wf.Requirements {
		check := SOPRequirementCheck{Key: requirement.Key, NodeID: requirement.NodeID, Status: "pending"}
		switch check.Key {
		case repo.RequirementGongfengGitToken:
			check.Status = gitTokenStatus
		case repo.RequirementGongfengMCP, repo.RequirementTAPDMCP:
			agent, ok := workflowAgent(e.repo, wf, nodes[check.NodeID].AgentID)
			if ok {
				check.Status = "missing"
				for _, id := range agent.MCPServers {
					server, found := e.repo.MCPServer(id)
					if found {
						found = roleMCPServerVisible(server, ec.ProjectID, ec.ResponsibleUserID)
					} else {
						server, found = e.projectMarketMCP(id, ec.ProjectID)
					}
					identity := strings.ToLower(strings.Join([]string{id, server.Name, server.MarketID, server.URL}, " "))
					alias := strings.TrimSuffix(check.Key, "-mcp")
					if found && (strings.Contains(identity, alias) || (alias == "gongfeng" && strings.Contains(identity, "工蜂"))) {
						check.Status = "configured"
						break
					}
				}
			}
		}
		checks = append(checks, check)
	}
	return checks
}

// A step is unconditional when successful upstream steps always select the
// inputs its join rule needs. Runtime failures and approvals are checked separately.
func unconditionalSOPSteps(wf domain.WorkflowDefinition) map[string]bool {
	nodes := nodesByID(wf)
	incoming := make(map[string][]domain.WorkflowEdge, len(nodes))
	for _, edge := range wf.Edges {
		incoming[edge.Target] = append(incoming[edge.Target], edge)
	}
	cache := make(map[string]bool, len(nodes))
	var reaches func(string) bool
	reaches = func(id string) bool {
		if result, checked := cache[id]; checked {
			return result
		}
		edges := incoming[id]
		matched := 0
		for _, edge := range edges {
			if edge.Condition == nil && nodes[edge.Source].DefaultTarget != id && reaches(edge.Source) {
				matched++
			}
		}
		result := matched == len(edges) || (matched > 0 && nodes[id].JoinRule == "none_failed_min_one_success")
		cache[id] = result
		return result
	}
	for _, node := range wf.Nodes {
		reaches(node.ID)
	}
	return cache
}
