package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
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

func TestDescribeSOPRepositoryBranchWithConversationCheckout(t *testing.T) {
	repository := domain.RepositoryContext{DefaultBranch: "master"}
	branch := DescribeSOPRepositoryBranch(repository, true, locale.Chinese)
	if !branch.ReuseCheckout || branch.Continue || branch.StartBranch != "master" || branch.TargetBranch != "master" {
		t.Fatalf("conversation HEAD with a master fallback and MR target: %+v", branch)
	}
	repository.RequireExistingWorkBranch = true
	repository.WorkBranch = "feature/continue"
	branch = DescribeSOPRepositoryBranch(repository, true, locale.Chinese)
	if branch.ReuseCheckout || !branch.Continue || branch.StartBranch != repository.WorkBranch || branch.TargetBranch != "master" {
		t.Fatalf("explicit continuation branch: %+v", branch)
	}
}
