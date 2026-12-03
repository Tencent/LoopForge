package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestCatalogRunnerBindingsRequireEnabledCLI(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "runner-cli", Name: "Runner CLI", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := func(id, name string, providers ...string) domain.Runner {
		runner := domain.Runner{ID: id, Name: name, OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline}
		for _, provider := range providers {
			runner.Runtimes = append(runner.Runtimes, domain.RunnerRuntime{Provider: provider, Status: domain.RuntimeStatusOnline})
		}
		if err := f.s.PutRunner(runner); err != nil {
			t.Fatal(err)
		}
		if err := f.s.SetRunnerSharedProjects(id, f.user.ID, []string{project.ID}); err != nil {
			t.Fatal(err)
		}
		return runner
	}
	codexOnly := machine("cli-codex", "Codex box", "codex")
	terminalOnly := machine("cli-terminal", "Terminal box", "terminal")
	otherCodex := machine("cli-codex-2", "Second Codex box", "codex")

	put := func(path string, body any, status int) string {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPut, path, body, true)
		if rec.Code != status {
			t.Fatalf("PUT %s = %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.String()
	}
	saveWorkflow := func(wf *domain.WorkflowDefinition) {
		t.Helper()
		var saved domain.WorkflowDefinition
		if err := json.Unmarshal([]byte(put("/api/workflows", *wf, http.StatusOK)), &saved); err != nil {
			t.Fatal(err)
		}
		wf.Revision = saved.Revision
	}

	role := domain.AgentDefinition{ID: "cli-role", Name: "Developer", ProjectID: project.ID, ExecutorID: "claude", ExecutionRunnerID: codexOnly.ID}
	if body := put("/api/agents", role, http.StatusBadRequest); !strings.Contains(body, "未启用该 CLI") || !strings.Contains(body, "Codex") {
		t.Fatalf("mismatched role error = %s", body)
	}
	// An explicit CodeBuddy choice without a model is still a CodeBuddy step.
	codeBuddy := domain.AgentDefinition{ID: "cli-codebuddy-role", Name: "CodeBuddy role", ProjectID: project.ID, ExecutorID: "codebuddy", ExecutionRunnerID: codexOnly.ID}
	if body := put("/api/agents", codeBuddy, http.StatusBadRequest); !strings.Contains(body, "CodeBuddy") || !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("explicit CodeBuddy on the Codex machine = %s", body)
	}
	role.ExecutorID = "codex"
	put("/api/agents", role, http.StatusOK)

	workflow := domain.WorkflowDefinition{
		ID: "cli-workflow", Name: "CLI LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "dev", Name: "Develop", Type: "agent", AgentID: role.ID}},
	}
	saveWorkflow(&workflow)

	workflow.Nodes[0].ExecutionRunnerID = terminalOnly.ID
	if body := put("/api/workflows", workflow, http.StatusBadRequest); !strings.Contains(body, "Terminal box") || !strings.Contains(body, "没有启用任何 CLI") {
		t.Fatalf("node bound to a machine without the CLI = %s", body)
	}

	workflow.Nodes[0].ExecutionRunnerID = ""
	workflow.Nodes = append(workflow.Nodes, domain.WorkflowNode{ID: "check", Name: "Check", Type: "script", Script: "true", ExecutionRunnerID: otherCodex.ID})
	if body := put("/api/workflows", workflow, http.StatusBadRequest); !strings.Contains(body, "绑定了不同的执行机器") {
		t.Fatalf("conflicting bindings = %s", body)
	}
	workflow.Nodes[1].ExecutionRunnerID = ""
	saveWorkflow(&workflow)

	// The preview step is added at run time, so the save checks it too.
	preview := domain.WorkflowDefinition{
		ID: "cli-preview", Name: "Preview LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:   []domain.WorkflowNode{{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: codexOnly.ID}},
		Preview: &domain.PreviewContract{Enabled: true, ExecutorID: "claude"},
	}
	if body := put("/api/workflows", preview, http.StatusBadRequest); !strings.Contains(body, "Claude Code") || !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("preview CLI missing on the bound machine = %s", body)
	}
	preview.Preview.ExecutorID = "codex"
	saveWorkflow(&preview)

	// Saving the role re-checks the LOOPs that use it.
	other := domain.WorkflowDefinition{
		ID: "cli-workflow-2", Name: "Pinned LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "dev", Name: "Develop", Type: "agent", AgentID: role.ID},
			{ID: "check", Name: "Check", Type: "script", Script: "true", ExecutionRunnerID: codexOnly.ID},
		},
	}
	saveWorkflow(&other)
	role.ExecutionRunnerID = otherCodex.ID
	if body := put("/api/agents", role, http.StatusBadRequest); !strings.Contains(body, "Pinned LOOP") || !strings.Contains(body, "绑定了不同的执行机器") {
		t.Fatalf("role edit conflicting with a LOOP = %s", body)
	}
	role.ExecutionRunnerID = ""
	role.ExecutorID = "claude"
	if body := put("/api/agents", role, http.StatusBadRequest); !strings.Contains(body, "Pinned LOOP") || !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("role CLI change on a pinned LOOP = %s", body)
	}
}

func TestExecutorModelsFollowRequestedRunner(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "runner-models", Name: "Runner models", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	runner := domain.Runner{ID: "models-codex", Name: "Codex box", OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline,
		Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthPersonal}}}
	if err := f.s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetRunnerSharedProjects(runner.ID, f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateUserCredentials(f.user.ID, repo.UserCredentialUpdate{CodexAPIKey: "codex-key", ClaudeCodeAPIKey: "claude-key"}); err != nil {
		t.Fatal(err)
	}
	rec := cvBRequest(t, f, http.MethodGet, "/api/executor-models?projectId="+project.ID+"&runnerId="+runner.ID, nil, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("executor models = %d: %s", rec.Code, rec.Body)
	}
	var catalogs map[string]executorModelCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &catalogs); err != nil {
		t.Fatal(err)
	}
	if !catalogs["codex"].Configured || catalogs["codex"].RunnerDisabled {
		t.Fatalf("codex on its machine = %+v", catalogs["codex"])
	}
	if catalogs["claude"].Configured || !catalogs["claude"].RunnerDisabled {
		t.Fatalf("claude with a personal key but no CLI on the machine = %+v", catalogs["claude"])
	}
}
