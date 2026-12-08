package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestCatalogRunnerBindingsRequireProjectSharing(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "runner-bindings", Name: "Runner bindings", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "catalog-binding-machine", OwnerUserID: f.user.ID}
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	role := domain.AgentDefinition{ID: "runner-binding-role", Name: "Build role", ProjectID: project.ID, ExecutionRunnerID: machine.ID}
	workflow := domain.WorkflowDefinition{
		ID: "runner-binding-workflow", Name: "Runner workflow", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: machine.ID}},
	}
	put := func(path string, body any, status int) []byte {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPut, path, body, true)
		if rec.Code != status {
			t.Fatalf("PUT %s = %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.Bytes()
	}
	if body := string(put("/api/agents", role, http.StatusForbidden)); !strings.Contains(body, "「"+machine.ID+"」还没有共享给这个项目") {
		t.Fatalf("the owner is not told which machine to share: %s", body)
	}
	put("/api/workflows", workflow, http.StatusForbidden)
	if err := f.s.SetRunnerSharedProjects(machine.ID, f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	var savedRole domain.AgentDefinition
	if err := json.Unmarshal(put("/api/agents", role, http.StatusOK), &savedRole); err != nil || savedRole.ExecutionRunnerID != machine.ID {
		t.Fatalf("saved role = %+v, error = %v", savedRole, err)
	}
	var savedWorkflow domain.WorkflowDefinition
	if err := json.Unmarshal(put("/api/workflows", workflow, http.StatusOK), &savedWorkflow); err != nil || len(savedWorkflow.Nodes) != 1 || savedWorkflow.Nodes[0].ExecutionRunnerID != machine.ID {
		t.Fatalf("saved workflow = %+v, error = %v", savedWorkflow, err)
	}
	// Unsharing the machine does not block edits that keep the stored binding.
	if err := f.s.SetRunnerSharedProjects(machine.ID, f.user.ID, nil); err != nil {
		t.Fatal(err)
	}
	role.Prompt = "edited"
	put("/api/agents", role, http.StatusOK)
	workflow.Revision = savedWorkflow.Revision
	workflow.Nodes[0].Type = "approval"
	put("/api/workflows", workflow, http.StatusBadRequest)
}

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
	role.ExecutorID = "codex"
	put("/api/agents", role, http.StatusOK)

	workflow := domain.WorkflowDefinition{
		ID: "cli-workflow", Name: "CLI LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "dev", Name: "Develop", Type: "agent", AgentID: role.ID}},
	}
	saveWorkflow(&workflow)

	// The step's machine overrides the role's, so the step's machine is checked.
	workflow.Nodes[0].ExecutionRunnerID = terminalOnly.ID
	if body := put("/api/workflows", workflow, http.StatusBadRequest); !strings.Contains(body, "Terminal box") || !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("node bound to a machine without the CLI = %s", body)
	}
	workflow.Nodes[0].ExecutionRunnerID = otherCodex.ID
	saveWorkflow(&workflow)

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
}

func TestCatalogRunnerBindingEditsKeepStoredMachineAfterCLIChange(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "runner-cli-edit", Name: "Runner CLI edit", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "cli-edit-box", Name: "Edit box", OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline,
		Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline}}}
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetRunnerSharedProjects(machine.ID, f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	put := func(path string, body any, status int) string {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPut, path, body, true)
		if rec.Code != status {
			t.Fatalf("PUT %s = %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
		return rec.Body.String()
	}
	role := domain.AgentDefinition{ID: "cli-edit-role", Name: "Codex role", ProjectID: project.ID, ExecutorID: "codex", ExecutionRunnerID: machine.ID, Prompt: "x"}
	var saved domain.AgentDefinition
	if err := json.Unmarshal([]byte(put("/api/agents", role, http.StatusOK)), &saved); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "cli-edit-loop", Name: "Role LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "dev", Name: "Develop", Type: "agent", AgentID: role.ID}},
	}
	var savedWorkflow domain.WorkflowDefinition
	if err := json.Unmarshal([]byte(put("/api/workflows", workflow, http.StatusOK)), &savedWorkflow); err != nil {
		t.Fatal(err)
	}
	// The machine now only reports Claude Code; stored bindings stay valid.
	machine.Runtimes = []domain.RunnerRuntime{{Provider: "claude", Status: domain.RuntimeStatusOnline}}
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	saved.Prompt = "edited prompt only"
	put("/api/agents", saved, http.StatusOK)
	// A role that keeps its machine but changes the CLI it asks for is still
	// checked: the save changed the ask, not the machine's CLI list.
	askChanged := saved
	askChanged.Model = "gpt-5.1-codex"
	if body := put("/api/agents", askChanged, http.StatusBadRequest); !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("changing what the role asks of the stored machine = %s", body)
	}
	// A LOOP that keeps its steps' bindings and CLI asks still saves after the
	// machine dropped the CLI; the run checks it at start.
	savedWorkflow.Name = "Renamed role LOOP"
	var renamed domain.WorkflowDefinition
	if err := json.Unmarshal([]byte(put("/api/workflows", savedWorkflow, http.StatusOK)), &renamed); err != nil {
		t.Fatal(err)
	}
	// A step that keeps its machine but changes the CLI it asks for is still
	// checked against that machine.
	switchCLI := renamed
	switchCLI.Name = "Switched CLI LOOP"
	switchCLI.Nodes = append([]domain.WorkflowNode(nil), renamed.Nodes...)
	switchCLI.Nodes[0].ExecutorID = "claude"
	if body := put("/api/workflows", switchCLI, http.StatusBadRequest); !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("a step that switches its CLI on the stored machine = %s", body)
	}
	var restored domain.WorkflowDefinition
	if err := json.Unmarshal([]byte(put("/api/workflows", renamed, http.StatusOK)), &restored); err != nil {
		t.Fatal(err)
	}
	// A changed binding is still checked against the machine's CLIs.
	moved := saved
	moved.ExecutionRunnerID = ""
	put("/api/agents", moved, http.StatusOK)
	moved.ExecutionRunnerID = machine.ID
	moved.Prompt = "edited again"
	if body := put("/api/agents", moved, http.StatusBadRequest); !strings.Contains(body, "未启用该 CLI") {
		t.Fatalf("re-binding a role to a machine without its CLI = %s", body)
	}
	rename := restored
	rename.Name = "Renamed again"
	rename.Nodes[0].ExecutionRunnerID = "cli-edit-other"
	if body := put("/api/workflows", rename, http.StatusForbidden); !strings.Contains(body, "只能绑定已共享给当前项目的执行机器") {
		t.Fatalf("step bound to an unknown machine = %s", body)
	}
}

// A parent LOOP saves with a nested LOOP inside it. Renaming the parent keeps
// the stored binding of the step that runs the nested LOOP, so it must not be
// refused after the machine drops the CLI the nested LOOP's role names.
func TestWorkflowSaveKeepsStoredNestedBindingAfterCLIDrop(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "runner-nested", Name: "Runner nested", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "nested-box", Name: "Nested box", OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline,
		Runtimes: []domain.RunnerRuntime{{Provider: "claude-code", Status: domain.RuntimeStatusOnline}}}
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetRunnerSharedProjects(machine.ID, f.user.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	put := func(path string, body any, status int) {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPut, path, body, true)
		if rec.Code != status {
			t.Fatalf("PUT %s = %d, want %d: %s", path, rec.Code, status, rec.Body)
		}
	}
	role := domain.AgentDefinition{ID: "nested-role", Name: "Claude role", ProjectID: project.ID, ExecutorID: "claude", Model: "claude-sonnet-5", ExecutionRunnerID: machine.ID, Prompt: "x"}
	put("/api/agents", role, http.StatusOK)
	child := domain.WorkflowDefinition{
		ID: "nested-child", Name: "Child LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "rev", Name: "Review", Type: "agent", AgentID: role.ID}},
	}
	put("/api/workflows", child, http.StatusOK)
	parent := domain.WorkflowDefinition{
		ID: "nested-parent", Name: "Parent LOOP", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "run-child", Name: "Run child", Type: "sop", SOPWorkflowID: child.ID, ExecutionRunnerID: machine.ID}},
	}
	put("/api/workflows", parent, http.StatusOK)
	// The machine now only reports Codex; the stored nested binding is unchanged.
	machine.Runtimes = []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline}}
	machine.Status = domain.RunnerStatusOffline
	if err := f.s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	stored, _ := f.s.Workflow(parent.ID)
	stored.Name = "Parent renamed"
	put("/api/workflows", stored, http.StatusOK)
	renamed, _ := f.s.Workflow(parent.ID)
	if renamed.Name != "Parent renamed" {
		t.Fatalf("rename not applied: %q", renamed.Name)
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

func TestIssueExecutionRunnerOverridesStepBinding(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	project := domain.Project{ID: "issue-runner", Name: "Issue runner", OwnerID: f.user.ID}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := func(id, name string, shared bool) domain.Runner {
		runner := domain.Runner{ID: id, Name: name, OwnerUserID: f.user.ID, Status: domain.RunnerStatusOnline, RunnerVersion: "99.0.0", OS: "linux"}
		if err := f.s.PutRunner(runner); err != nil {
			t.Fatal(err)
		}
		if shared {
			if err := f.s.SetRunnerSharedProjects(id, f.user.ID, []string{project.ID}); err != nil {
				t.Fatal(err)
			}
		}
		return runner
	}
	stepMachine := machine("issue-step-machine", "Step box", true)
	issueMachine := machine("issue-own-machine", "Issue box", true)
	private := machine("issue-private-machine", "Private box", false)

	workflow := domain.WorkflowDefinition{
		ID: "issue-runner-loop", Name: "Issue runner LOOP", ProjectID: project.ID, SandboxProfileID: "generic-docker",
		Nodes: []domain.WorkflowNode{{ID: "build", Name: "Build", Type: "script", Script: "true", ExecutionRunnerID: stepMachine.ID}},
	}
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", workflow, true); rec.Code != http.StatusOK {
		t.Fatalf("save LOOP = %d %s", rec.Code, rec.Body)
	}
	saveIssue := func(body map[string]any, status int) domain.Issue {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPut, "/api/issues", body, true)
		if rec.Code != status {
			t.Fatalf("PUT /api/issues %v = %d, want %d: %s", body, rec.Code, status, rec.Body)
		}
		var issue domain.Issue
		_ = json.Unmarshal(rec.Body.Bytes(), &issue)
		return issue
	}
	issue := saveIssue(map[string]any{"projectId": project.ID, "title": "Pick a machine", "workflowId": workflow.ID}, http.StatusOK)
	preflight := func() map[string]any {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/api/issues/"+issue.ID+"/dispatch-preflight", map[string]any{}, true)
		if rec.Code != http.StatusOK {
			t.Fatalf("dispatch preflight = %d %s", rec.Code, rec.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := preflight(); out["machine"] != stepMachine.Name {
		t.Fatalf("without a requirement machine, preflight = %v, want the step binding", out)
	}

	saveIssue(map[string]any{"id": issue.ID, "projectId": project.ID, "title": issue.Title, "executionRunnerId": private.ID}, http.StatusForbidden)
	saved := saveIssue(map[string]any{"id": issue.ID, "projectId": project.ID, "title": issue.Title, "executionRunnerId": issueMachine.ID}, http.StatusOK)
	if saved.ExecutionRunnerID != issueMachine.ID {
		t.Fatalf("saved issue = %+v", saved)
	}
	if out := preflight(); out["machine"] != issueMachine.Name || out["blocker"] != nil {
		t.Fatalf("requirement machine should win over the step binding: %v", out)
	}
	// Clients that omit the field keep the stored machine; an empty value clears it.
	if kept := saveIssue(map[string]any{"id": issue.ID, "projectId": project.ID, "title": "Renamed"}, http.StatusOK); kept.ExecutionRunnerID != issueMachine.ID {
		t.Fatalf("omitted field dropped the machine: %+v", kept)
	}
	stored, _ := f.s.Issue(issue.ID)
	if ops := stored.Operations; len(ops) == 0 || !strings.Contains(ops[len(ops)-2].Detail, "执行机器") {
		t.Fatalf("machine change not audited: %+v", ops)
	}

	offline := issueMachine
	offline.Status = domain.RunnerStatusOffline
	if err := f.s.PutRunner(offline); err != nil {
		t.Fatal(err)
	}
	if out := preflight(); !strings.Contains(out["blocker"].(string), "需求指定的执行机器已离线") {
		t.Fatalf("offline requirement machine = %v", out)
	}
	if cleared := saveIssue(map[string]any{"id": issue.ID, "projectId": project.ID, "title": "Renamed", "executionRunnerId": ""}, http.StatusOK); cleared.ExecutionRunnerID != "" {
		t.Fatalf("empty value kept the machine: %+v", cleared)
	}
	if out := preflight(); out["machine"] != stepMachine.Name {
		t.Fatalf("after clearing, preflight = %v, want the step binding", out)
	}
}
