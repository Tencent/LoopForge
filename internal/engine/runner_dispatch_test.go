package engine

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestResolveRunnerResumeSessionIDPrefersEngineOption(t *testing.T) {
	t.Parallel()
	run := domain.Run{Nodes: map[string]*domain.NodeRun{
		"review": {NodeID: "review", ResumeSessionID: "node-session", SessionID: "observed-session"},
	}}
	// The missing-submit recovery path puts the just-observed SessionID into
	// options while nr.ResumeSessionID may already be cleared by telemetry.
	got := resolveRunnerResumeSessionID(run, "review", runtime.InvocationOptions{ResumeSessionID: "recovery-session"})
	if got != "recovery-session" {
		t.Fatalf("engine option must win, got %q", got)
	}
	// Without an option, the durable node field is the fallback.
	got = resolveRunnerResumeSessionID(run, "review", runtime.InvocationOptions{})
	if got != "node-session" {
		t.Fatalf("node field fallback, got %q", got)
	}
	// Unknown node and no option → empty (fresh session).
	got = resolveRunnerResumeSessionID(run, "missing", runtime.InvocationOptions{})
	if got != "" {
		t.Fatalf("expected empty resume id, got %q", got)
	}
	// Blank option must not shadow a usable node field.
	got = resolveRunnerResumeSessionID(run, "review", runtime.InvocationOptions{ResumeSessionID: "   "})
	if got != "node-session" {
		t.Fatalf("blank option should fall through to node field, got %q", got)
	}
}

func TestGateCommandInvocationCarriesResponsibleCredentialReference(t *testing.T) {
	t.Parallel()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutUser(domain.User{ID: 3, LoginName: "private", GitToken: "tok_gate"}); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID: "run-gate",
		ExecutionContext: domain.TelemetryContext{
			ProjectID:         "skillhub",
			ResponsibleUserID: 3,
		},
		Repositories: []domain.RepositoryContext{{
			RepositoryID: "skillhub",
			Name:         "skillhub",
			CloneURL:     "https://git.example.com/example/team-project.git",
			BaseBranch:   "agentflow/integration",
			WorkBranch:   "feature/fix-issue-67",
			WorkspaceDir: "skillhub",
		}},
	}
	invocation := (&Engine{repo: s}).gateCommandInvocation(run, "fix")
	if invocation == nil || len(invocation.Repositories) != 1 {
		t.Fatalf("invocation = %+v", invocation)
	}
	got := invocation.Repositories[0]
	if got.GitToken != "" || got.Dir != "skillhub" || got.WorkBranch != "feature/fix-issue-67" {
		t.Fatalf("repository = %+v", got)
	}
	if invocation.GitUserName != "private" || invocation.GitUserEmail != "private@users.noreply.loopforge.invalid" {
		t.Fatalf("git identity = %q <%s>", invocation.GitUserName, invocation.GitUserEmail)
	}
}

func TestBindRunnerRepositoriesUsesConfiguredMainBranchWhenBaseIsEmpty(t *testing.T) {
	t.Parallel()
	repository := domain.RepositoryContext{RepositoryID: "repo", Name: "Service", CloneURL: "https://example.test/service.git", DefaultBranch: "release/configured-main", WorkBranch: "feature/work", RequireExistingWorkBranch: true}
	for _, run := range []domain.Run{
		{Repository: repository},
		{Repositories: []domain.RepositoryContext{repository}},
	} {
		invocation := &domain.RunnerInvocation{}
		bindRunnerRepositories(invocation, run, "", "")
		if len(invocation.Repositories) != 1 || invocation.Repositories[0].Ref != repository.DefaultBranch {
			t.Fatalf("runner must receive the configured main branch: %+v", invocation)
		}
		if invocation.Repository != nil && invocation.Repository.Ref != repository.DefaultBranch {
			t.Fatalf("legacy runner binding lost the configured main branch: %+v", invocation.Repository)
		}
		if !invocation.Repositories[0].RequireExistingWorkBranch || (invocation.Repository != nil && !invocation.Repository.RequireExistingWorkBranch) {
			t.Fatal("runner invocation lost the existing-branch requirement")
		}
	}
}

func TestBindRunnerRepositoriesCarriesShallowCloneDecision(t *testing.T) {
	for _, tt := range []struct {
		name, branch                         string
		readOnly, alignOnly, requireExisting bool
		shallow                              bool
	}{
		{name: "new work branch", branch: "feature/work", shallow: true},
		{name: "base", branch: "release"},
		{name: "configured default", branch: "trunk"},
		{name: "integration", branch: "integration"},
		{name: "main", branch: "main"},
		{name: "master", branch: "master"},
		{name: "no work branch"},
		{name: "read only", branch: "feature/work", readOnly: true},
		{name: "align only", branch: "feature/work", alignOnly: true},
		{name: "existing work branch", branch: "feature/work", requireExisting: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := domain.RepositoryContext{
				RepositoryID: "repo", CloneURL: "https://example.test/service.git",
				BaseBranch: "release", DefaultBranch: "trunk", IntegrateBranch: "integration",
				WorkBranch: tt.branch, ReadOnly: tt.readOnly, AlignOnly: tt.alignOnly,
				RequireExistingWorkBranch: tt.requireExisting,
			}
			invocation := &domain.RunnerInvocation{}
			bindRunnerRepositories(invocation, domain.Run{Repository: repository}, "", "")
			if len(invocation.Repositories) != 1 || invocation.Repositories[0].ShallowClone != tt.shallow {
				t.Fatalf("runner repository should use shallow = %t: %+v", tt.shallow, invocation.Repositories)
			}
			if invocation.Repository == nil || invocation.Repository.ShallowClone != tt.shallow {
				t.Fatalf("legacy binding should use shallow = %t: %+v", tt.shallow, invocation.Repository)
			}
			for _, target := range []domain.RunnerRepository{*invocation.Repository, invocation.Repositories[0]} {
				if target.IntegrateBranch != repository.IntegrateBranch || target.PushIntegrate {
					t.Fatalf("missing or writable inventory upstream: %+v", target)
				}
			}
		})
	}
}
