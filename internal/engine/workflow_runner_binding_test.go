package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestBoundRunnerMustEnableStepCLI(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	project := domain.Project{ID: "cli-machine-project", OwnerID: 601, Members: []domain.ProjectMember{{UserID: 602, Role: domain.ProjectRoleMember}}}
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(domain.User{ID: 602, LoginName: "cli-member"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateUserCredentials(602, repo.UserCredentialUpdate{CodexAPIKey: "codex-key", ClaudeCodeAPIKey: "claude-key"}); err != nil {
		t.Fatal(err)
	}
	machines := map[string][]string{"codex-machine": {"codex"}, "terminal-machine": {"terminal"}}
	for id, providers := range machines {
		machine := domain.Runner{
			ID: id, Name: id, OwnerUserID: project.OwnerID, OS: "linux",
			Status: domain.RunnerStatusOnline, NativeSandboxAvailable: true, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings,
		}
		for _, provider := range providers {
			machine.Runtimes = append(machine.Runtimes, domain.RunnerRuntime{Provider: provider, Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthPersonal})
		}
		if err := store.PutRunner(machine); err != nil {
			t.Fatal(err)
		}
		if err := store.SetRunnerSharedProjects(id, project.OwnerID, []string{project.ID}); err != nil {
			t.Fatal(err)
		}
	}
	role := domain.AgentDefinition{ID: "cli-claude-role", Name: "Claude role", ProjectID: project.ID, ExecutorID: "claude"}
	inherit := domain.AgentDefinition{ID: "cli-default-role", Name: "Default role", ProjectID: project.ID}
	for _, agent := range []domain.AgentDefinition{role, inherit} {
		if err := store.PutAgent(agent); err != nil {
			t.Fatal(err)
		}
	}
	e := New(store, nil)
	e.ConfigureExecution("", "", 0, false)
	execution := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: 602}
	workflow := func(agentID, runnerID string) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: "cli-workflow", Name: "CLI workflow", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
			Nodes: []domain.WorkflowNode{{ID: "dev", Name: "Develop", Type: "agent", AgentID: agentID, ExecutionRunnerID: runnerID}},
		}
	}

	wf := workflow(role.ID, "codex-machine")
	if _, err := e.PreflightSOPDefinition(t.Context(), wf, nil, execution); err == nil || !strings.Contains(err.Error(), "未启用该 CLI") || !strings.Contains(err.Error(), "已启用：Codex") {
		t.Fatalf("explicit CLI missing on the bound machine passed preflight: %v", err)
	}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if _, err := e.StartWithRepositories(t.Context(), wf.ID, "", nil, execution); err == nil || !strings.Contains(err.Error(), "未启用该 CLI") {
		t.Fatalf("explicit CLI missing on the bound machine started: %v", err)
	}

	// A role following the default picks a CLI the machine enables.
	if check, err := e.PreflightSOPDefinition(t.Context(), workflow(inherit.ID, "codex-machine"), nil, execution); err != nil || check.Machine != "codex-machine" {
		t.Fatalf("default executor on a Codex machine: %+v, %v", check, err)
	}
	if _, err := e.PreflightSOPDefinition(t.Context(), workflow(inherit.ID, "terminal-machine"), nil, execution); err == nil || !strings.Contains(err.Error(), "没有启用任何 CLI") {
		t.Fatalf("default executor on a machine without CLIs passed preflight: %v", err)
	}

	// A nested LOOP runs in the parent's checkout on the same machine.
	child := domain.WorkflowDefinition{
		ID: "cli-child", Name: "Child LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "review", Name: "Review", Type: "agent", AgentID: role.ID}},
	}
	if err := store.PutWorkflow(child); err != nil {
		t.Fatal(err)
	}
	parent := domain.WorkflowDefinition{
		ID: "cli-parent", Name: "Parent LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: "codex-machine"},
			{ID: "child", Name: "Run child", Type: "sop", SOPWorkflowID: child.ID},
		},
		Edges: []domain.WorkflowEdge{{Source: "build", Target: "child"}},
	}
	if err := store.PutWorkflow(parent); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PreflightSOPDefinition(t.Context(), parent, nil, execution); err == nil || !strings.Contains(err.Error(), "Child LOOP / Review") || !strings.Contains(err.Error(), "未启用该 CLI") {
		t.Fatalf("nested LOOP CLI missing on the parent's machine passed preflight: %v", err)
	}
	before := len(store.Runs())
	if _, err := e.StartWithRepositories(t.Context(), parent.ID, "", nil, execution); err == nil || !strings.Contains(err.Error(), "Child LOOP / Review") {
		t.Fatalf("nested LOOP CLI missing on the parent's machine started: %v", err)
	}
	if after := len(store.Runs()); after != before {
		t.Fatalf("a rejected parent created %d runs", after-before)
	}

	// Nested LOOPs the project cannot see do not take part in the check.
	if err := store.PutProject(domain.Project{ID: "cli-other-project", OwnerID: 601}); err != nil {
		t.Fatal(err)
	}
	private := child
	private.ID, private.Name, private.ProjectID = "cli-private-child", "Private child", "cli-other-project"
	if err := store.PutWorkflow(private); err != nil {
		t.Fatal(err)
	}
	parent.Nodes[1].SOPWorkflowID = private.ID
	if _, err := e.PreflightSOPDefinition(t.Context(), parent, nil, execution); err != nil && strings.Contains(err.Error(), "Private child") {
		t.Fatalf("an invisible nested LOOP was checked: %v", err)
	}

	// Auto assignment still chooses among machines instead of failing early.
	if err := store.SetProjectRunnerPreference(execution.ResponsibleUserID, project.ID, "", domain.RunnerSelectionModeAuto); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PreflightSOPDefinition(t.Context(), workflow(role.ID, ""), nil, execution); err != nil && strings.Contains(err.Error(), "未启用该 CLI") {
		t.Fatalf("auto assignment rejected by the bound-machine check: %v", err)
	}
}

func TestWorkflowMachineBindingsAgreeAcrossNestedSteps(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	project := domain.Project{ID: "bound-machine-project", OwnerID: 501, Members: []domain.ProjectMember{{UserID: 502, Role: domain.ProjectRoleMember}}}
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"role-machine", "step-machine"} {
		machine := domain.Runner{
			ID: id, Name: id, OwnerUserID: project.OwnerID, OS: "linux",
			Status: domain.RunnerStatusOnline, NativeSandboxAvailable: true, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings,
		}
		if err := store.PutRunner(machine); err != nil {
			t.Fatal(err)
		}
		if err := store.SetRunnerSharedProjects(id, project.OwnerID, []string{project.ID}); err != nil {
			t.Fatal(err)
		}
	}
	role := domain.AgentDefinition{ID: "role-bound", Name: "Bound role", ProjectID: project.ID, ExecutionRunnerID: "role-machine"}
	if err := store.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	child := domain.WorkflowDefinition{
		ID: "bound-child", Name: "Bound child", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "child-script", Type: "script", Script: "true", ExecutionRunnerID: "step-machine"}},
	}
	if err := store.PutWorkflow(child); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID: "bound-workflow", Name: "Bound workflow", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "agent", Type: "agent", AgentID: role.ID, ExecutionRunnerID: "step-machine"},
			{ID: "child", Type: "sop", SOPWorkflowID: child.ID},
		},
	}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(store, nil)
	e.ConfigureExecution("", "", 0, false)
	execution := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: 502}
	if err := store.SetProjectRunnerPreference(execution.ResponsibleUserID, project.ID, "", domain.RunnerSelectionModeAuto); err != nil {
		t.Fatal(err)
	}
	check, err := e.PreflightSOPRun(t.Context(), wf.ID, nil, execution)
	if err != nil || check.Target != "runner" || check.Machine != "step-machine" {
		t.Fatalf("node override with nested binding: %+v, %v", check, err)
	}
	run, err := e.StartWithRepositories(t.Context(), wf.ID, "", nil, execution)
	if err != nil || run.ExecutionContext.ExecutionRunnerID != "step-machine" || !run.ExecutionContext.WorkflowRunnerPinned || run.ExecutionContext.ExecutionPinned || run.ExecutionContext.ExecutionPool != "" {
		t.Fatalf("frozen task runner: %+v, %v", run.ExecutionContext, err)
	}

	// The role now conflicts with the child when the node override is removed.
	wf.Nodes[0].ExecutionRunnerID = ""
	if check, err := e.PreflightSOPDefinition(t.Context(), wf, nil, execution); err == nil || !strings.Contains(err.Error(), "不同的执行机器") {
		t.Fatalf("conflicting bindings passed preflight: %+v, %v", check, err)
	}
	wf.Nodes = wf.Nodes[:1]
	if check, err := e.PreflightSOPDefinition(t.Context(), wf, nil, execution); err != nil || check.Machine != "role-machine" {
		t.Fatalf("role default: %+v, %v", check, err)
	}

	existing := execution
	existing.ExecutionPinned, existing.ExecutionRunnerID = true, "step-machine"
	if _, err := e.PreflightSOPDefinition(t.Context(), wf, nil, existing); err == nil || !strings.Contains(err.Error(), "现有工作区") {
		t.Fatalf("incompatible existing workspace: %v", err)
	}
	if err := store.SetRunnerSharedProjects("role-machine", project.OwnerID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PreflightSOPDefinition(t.Context(), wf, nil, execution); err == nil || !strings.Contains(err.Error(), "当前项目不可用") {
		t.Fatalf("revoked runner grant: %v", err)
	}
	if err := store.SetRunnerSharedProjects("step-machine", project.OwnerID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.bindPoolRunner(t.Context(), run, "agent"); err == nil || !strings.Contains(err.Error(), "当前项目不可用") {
		t.Fatalf("revoked runner grant at node start: %v", err)
	}
}

func TestIssueRunnerWinsOverStepAndRoleBindings(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	project := domain.Project{ID: "issue-machine-project", OwnerID: 801, Members: []domain.ProjectMember{{UserID: 802, Role: domain.ProjectRoleMember}}}
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"role-machine", "step-machine", "issue-machine"} {
		machine := domain.Runner{
			ID: id, Name: id, OwnerUserID: project.OwnerID, OS: "linux",
			Status: domain.RunnerStatusOnline, NativeSandboxAvailable: true, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings,
		}
		if err := store.PutRunner(machine); err != nil {
			t.Fatal(err)
		}
		if err := store.SetRunnerSharedProjects(id, project.OwnerID, []string{project.ID}); err != nil {
			t.Fatal(err)
		}
	}
	role := domain.AgentDefinition{ID: "issue-bound-role", Name: "Bound role", ProjectID: project.ID, ExecutionRunnerID: "role-machine"}
	if err := store.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID: "issue-bound-workflow", Name: "Bound workflow", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "agent", Type: "agent", AgentID: role.ID},
			{ID: "script", Type: "script", Script: "true", ExecutionRunnerID: "role-machine"},
		},
	}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(store, nil)
	e.ConfigureExecution("", "", 0, false)
	execution := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: 802, IssueRunnerID: "issue-machine"}
	if err := store.SetProjectRunnerPreference(execution.ResponsibleUserID, project.ID, "", domain.RunnerSelectionModeAuto); err != nil {
		t.Fatal(err)
	}
	check, err := e.PreflightSOPRun(t.Context(), wf.ID, nil, execution)
	if err != nil || check.Target != "runner" || check.Machine != "issue-machine" {
		t.Fatalf("requirement machine over step, role and auto assignment: %+v, %v", check, err)
	}
	run, err := e.StartWithRepositories(t.Context(), wf.ID, "", nil, execution)
	if err != nil || run.ExecutionContext.ExecutionRunnerID != "issue-machine" || !run.ExecutionContext.WorkflowRunnerPinned || run.ExecutionContext.ExecutionPool != "" {
		t.Fatalf("frozen requirement machine: %+v, %v", run.ExecutionContext, err)
	}

	// A nested LOOP inherits the parent's context and stays on its machine.
	child := run.ExecutionContext
	child.ParentRunID, child.WorkspaceRunID = run.ID, run.ID
	if err := e.applyWorkflowRunnerBinding(wf, &child); err != nil || child.ExecutionRunnerID != "issue-machine" {
		t.Fatalf("nested LOOP under a requirement machine: %+v, %v", child, err)
	}

	existing := execution
	existing.ExecutionPinned, existing.ExecutionRunnerID = true, "step-machine"
	if _, err := e.PreflightSOPDefinition(t.Context(), wf, nil, existing); err == nil || !strings.Contains(err.Error(), "需求指定的执行机器与现有工作区") {
		t.Fatalf("requirement machine against another workspace: %v", err)
	}
	if err := store.SetRunnerSharedProjects("issue-machine", project.OwnerID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PreflightSOPDefinition(t.Context(), wf, nil, execution); err == nil || !strings.Contains(err.Error(), "需求指定的执行机器在当前项目不可用") {
		t.Fatalf("unshared requirement machine: %v", err)
	}
}
