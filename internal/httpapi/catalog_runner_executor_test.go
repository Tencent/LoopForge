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
	enableRunnerBindings(t)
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

	// A role edit checks only the role; the LOOPs using it are checked when
	// they are saved or started.
	pinned := domain.WorkflowDefinition{
		ID: "cli-workflow-2", Name: "Pinned LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "dev", Name: "Develop", Type: "agent", AgentID: role.ID},
			{ID: "check", Name: "Check", Type: "script", Script: "true", ExecutionRunnerID: codexOnly.ID},
		},
	}
	saveWorkflow(&pinned)
	role.ExecutionRunnerID, role.ExecutorID = "", "claude"
	put("/api/agents", role, http.StatusOK)
	if body := put("/api/workflows", pinned, http.StatusBadRequest); !strings.Contains(body, "Pinned LOOP / Develop") || !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("saving a LOOP whose role CLI the machine lacks = %s", body)
	}

	// Archiving does not run the LOOP, so it is allowed; restoring re-checks.
	pinned.Status = "archived"
	saveWorkflow(&pinned)
	pinned.Status = "draft"
	if body := put("/api/workflows", pinned, http.StatusBadRequest); !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("restoring an incompatible LOOP = %s", body)
	}
	role.ExecutorID = "codex"
	put("/api/agents", role, http.StatusOK)

	// A step's own CLI applies when its role names none, as at run time.
	plain := domain.AgentDefinition{ID: "cli-plain-role", Name: "Plain role", ProjectID: project.ID, Prompt: "x"}
	put("/api/agents", plain, http.StatusOK)
	nodeCLI := domain.WorkflowDefinition{
		ID: "cli-node-executor", Name: "Node CLI LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "dev", Name: "Develop", Type: "agent", AgentID: plain.ID, ExecutorID: "claude", ExecutionRunnerID: codexOnly.ID}},
	}
	if body := put("/api/workflows", nodeCLI, http.StatusBadRequest); !strings.Contains(body, "Claude Code") || !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("step CLI missing on the bound machine = %s", body)
	}
	// The role's CLI takes precedence over the step's, so it is the one checked.
	nodeCLI.Nodes[0].AgentID = role.ID
	saveWorkflow(&nodeCLI)

	// Older clients omit projectId on update; the stored project still applies.
	nodeCLI.ProjectID = ""
	nodeCLI.Nodes[0].AgentID = plain.ID
	if body := put("/api/workflows", nodeCLI, http.StatusBadRequest); !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("update without projectId skipped the check = %s", body)
	}
	nodeCLI.ProjectID = project.ID

	// Saving a LOOP checks the visible nested LOOPs that share its machine.
	claudeRole := domain.AgentDefinition{ID: "cli-claude-step", Name: "Claude step", ProjectID: project.ID, ExecutorID: "claude", Prompt: "x"}
	put("/api/agents", claudeRole, http.StatusOK)
	child := domain.WorkflowDefinition{
		ID: "cli-child", Name: "Child LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "review", Name: "Review", Type: "agent", AgentID: claudeRole.ID}},
	}
	saveWorkflow(&child)
	parent := domain.WorkflowDefinition{
		ID: "cli-parent", Name: "Parent LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: codexOnly.ID},
			{ID: "child", Name: "Run child", Type: "sop", SOPWorkflowID: child.ID},
		},
		Edges: []domain.WorkflowEdge{{Source: "build", Target: "child"}},
	}
	if body := put("/api/workflows", parent, http.StatusBadRequest); !strings.Contains(body, "Child LOOP / Review") {
		t.Fatalf("parent whose nested LOOP lacks a CLI on its machine = %s", body)
	}

	// A nested LOOP the project cannot see is neither checked nor described.
	if err := f.s.PutProject(domain.Project{ID: "runner-cli-other", Name: "Other", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	private := domain.WorkflowDefinition{
		ID: "cli-private-child", Name: "Private child", ProjectID: "runner-cli-other", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "secret", Name: "Secret step", Type: "agent", AgentID: claudeRole.ID}},
	}
	if err := f.s.PutWorkflow(private); err != nil {
		t.Fatal(err)
	}
	parent.Nodes[1].SOPWorkflowID = private.ID
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", parent, true); strings.Contains(rec.Body.String(), "Secret step") || strings.Contains(rec.Body.String(), "Private child") {
		t.Fatalf("saving a parent described an invisible nested LOOP: %d %s", rec.Code, rec.Body)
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

// enableRunnerBindings turns on role and step machine bindings for one test.
func enableRunnerBindings(t *testing.T) {
	t.Helper()
	previous := domain.RunnerBindingsEnabled
	domain.RunnerBindingsEnabled = true
	t.Cleanup(func() { domain.RunnerBindingsEnabled = previous })
}

func TestCatalogSavesIgnoreRunnerBindingsWhileOff(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "bindings-off", Name: "Bindings off", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	// An unshared machine without the role's CLI would be rejected with bindings on.
	machine := domain.Runner{ID: "bindings-off-machine", Name: "Codex box", OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline,
		Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline}}}
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	role := domain.AgentDefinition{ID: "bindings-off-role", Name: "Role", ProjectID: project.ID, Prompt: "x", ExecutorID: "claude", ExecutionRunnerID: machine.ID}
	if rec := cvBRequest(t, f, http.MethodPut, "/api/agents", role, true); rec.Code != http.StatusOK {
		t.Fatalf("role with a stored binding = %d %s", rec.Code, rec.Body)
	}
	wf := domain.WorkflowDefinition{
		ID: "bindings-off-loop", Name: "LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: "another-machine"},
			{ID: "dev", Name: "Develop", Type: "agent", AgentID: role.ID},
		},
		Edges: []domain.WorkflowEdge{{Source: "build", Target: "dev"}},
	}
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", wf, true); rec.Code != http.StatusOK {
		t.Fatalf("LOOP with stored bindings = %d %s", rec.Code, rec.Body)
	}
	stored, _ := f.s.Agent(role.ID)
	if stored.ExecutionRunnerID != machine.ID {
		t.Fatalf("stored binding was dropped: %+v", stored)
	}
}
