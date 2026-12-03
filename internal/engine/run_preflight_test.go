package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestSOPPreflightChecksSelectedRunnerBeforeStarting(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	workflow := domain.WorkflowDefinition{
		ID: "runner-preflight", Name: "Runner preflight", ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Confirm", Type: "approval"}},
	}
	if err := store.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	e := New(store, nil)
	runner := domain.Runner{ID: "preflight-runner", Name: "Build machine", Status: domain.RunnerStatusOffline, OS: "linux", RunnerVersion: domain.RunnerVersionGitSSH}
	project, ok := store.Project(workflow.ProjectID)
	if !ok || project.OwnerID == 0 {
		t.Fatal("test project has no owner")
	}
	execution := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: project.OwnerID, ExecutionRunnerID: runner.ID, ExecutionPinned: true}
	repositories := []domain.RepositoryContext{{
		RepositoryID: "preflight-code", Name: "Private code", Provider: domain.RepositoryProviderSSH, CloneURL: "git@git.example.test:repos/code.git",
	}}
	for _, tc := range []struct {
		status         string
		supportsNative bool
		blocker        string
	}{
		{domain.RunnerStatusOffline, false, "当前离线"},
		{domain.RunnerStatusOnline, false, "不支持沙箱"},
		{domain.RunnerStatusOnline, true, ""},
	} {
		runner.Status, runner.NativeSandboxAvailable = tc.status, tc.supportsNative
		if err := store.PutRunner(runner); err != nil {
			t.Fatal(err)
		}
		check, err := e.PreflightSOPRun(t.Context(), workflow.ID, repositories, execution)
		if tc.blocker != "" {
			if err == nil || !strings.Contains(err.Error(), tc.blocker) {
				t.Fatalf("runner status %s, native=%v: got %v, want %q", tc.status, tc.supportsNative, err, tc.blocker)
			}
			continue
		}
		if err != nil || check.Target != "runner" || check.Machine != runner.Name {
			t.Fatalf("ready runner check = %+v, err=%v", check, err)
		}
		if len(check.Warnings) != 1 || !strings.Contains(check.Warnings[0], "SSH 密钥") {
			t.Fatalf("expected an SSH credential warning, got %v", check.Warnings)
		}
	}
	if err := store.SaveGitSSHKey(project.OwnerID, "", "git.example.test", "Fixture key", "key-material-for-test"); err != nil {
		t.Fatal(err)
	}
	check, err := e.PreflightSOPRun(t.Context(), workflow.ID, repositories, execution)
	if err != nil || len(check.Warnings) != 0 {
		t.Fatalf("ready runner with a matching key = %+v, err=%v", check, err)
	}
	if len(store.Runs()) != 0 {
		t.Fatal("preflight created a run")
	}
}

func TestSOPPreflightUnconditionalRepositorySteps(t *testing.T) {
	wf := domain.WorkflowDefinition{
		Nodes: []domain.WorkflowNode{
			{ID: "route", DefaultTarget: "fallback"}, {ID: "optional"}, {ID: "fallback"},
			{ID: "always"}, {ID: "join-all"}, {ID: "join-any", JoinRule: "none_failed_min_one_success"},
		},
		Edges: []domain.WorkflowEdge{
			{Source: "route", Target: "optional", Condition: &domain.WorkflowCondition{Type: "route"}},
			{Source: "route", Target: "fallback"},
			{Source: "route", Target: "always"},
			{Source: "always", Target: "join-all"}, {Source: "optional", Target: "join-all"},
			{Source: "always", Target: "join-any"}, {Source: "optional", Target: "join-any"},
		},
	}
	results := unconditionalSOPSteps(wf)
	for _, id := range []string{"route", "always", "join-any"} {
		if !results[id] {
			t.Errorf("%s is an unconditional step", id)
		}
	}
	for _, id := range []string{"optional", "fallback", "join-all"} {
		if results[id] {
			t.Errorf("%s is a conditional step", id)
		}
	}
}

func TestWorkflowMachineBindingsAgreeAcrossNestedSteps(t *testing.T) {
	enableRunnerBindings(t)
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
