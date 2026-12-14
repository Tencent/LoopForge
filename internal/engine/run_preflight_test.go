package engine

import (
	"context"
	goruntime "runtime"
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

// A native sandbox on a host that cannot create namespaces must be refused by
// the preflight with a reason; before the fix it passed and every node failed
// at execution with the raw bwrap error.
func TestPreflightRefusesNativeSandboxWithoutHostIsolation(t *testing.T) {
	if goruntime.GOOS != "linux" {
		t.Skip("the bwrap probe is Linux-only")
	}
	t.Setenv("PATH", t.TempDir())
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const projectID = "native-preflight-project"
	if err := store.PutProject(domain.Project{ID: projectID, Key: "NPF", Name: "Native", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutSandbox(domain.SandboxProfile{ID: "proj-native", Name: "Native", ProjectID: projectID, Driver: domain.SandboxDriverNative}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "native-preflight-wf", Name: "Native", ProjectID: projectID, Status: "published", SandboxProfileID: "proj-native",
		Nodes: []domain.WorkflowNode{{ID: "s1", Name: "echo", Type: "script", Script: "echo hi", MaxAttempts: 1}}}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(store, nil)
	e.executeRuns = true
	_, err = e.PreflightSOPRun(context.Background(), wf.ID, nil, domain.TelemetryContext{ProjectID: projectID})
	if err == nil {
		t.Fatal("preflight accepted a native sandbox the host cannot isolate")
	}
	if !strings.Contains(err.Error(), "bubblewrap") {
		t.Fatalf("preflight error does not explain host isolation: %v", err)
	}
}
