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

	// Auto assignment still chooses among machines instead of failing early.
	if err := store.SetProjectRunnerPreference(execution.ResponsibleUserID, project.ID, "", domain.RunnerSelectionModeAuto); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PreflightSOPDefinition(t.Context(), workflow(role.ID, ""), nil, execution); err != nil && strings.Contains(err.Error(), "未启用该 CLI") {
		t.Fatalf("auto assignment rejected by the bound-machine check: %v", err)
	}
}
