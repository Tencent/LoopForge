package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// Use real, local-only remotes with the same checkout function called by a
// sandbox. Changing the issue after dispatch must not widen a node retry.
func TestScopedWorkspaceGitCheckouts(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	e, st := retryEngine(t)
	e.ConfigureExecution("api-only", "test", 30*time.Second, false)
	root := t.TempDir()
	wf := domain.WorkflowDefinition{ID: "scoped", Name: "Test", ProjectID: "platform", SandboxProfileID: repo.GenericDockerSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "check", Name: "Check", Type: "script", Script: "true"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	catalog := []string{"api", "web", "tools"}
	for _, id := range catalog {
		remote := setupMultiRepoRemote(t, root, id)
		if err := st.PutRepository(domain.Repository{ID: id, Name: id, ProjectID: wf.ProjectID, CloneURL: remote, DefaultBranch: "master"}); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := st.Project(wf.ProjectID)
	p.DefaultRepositoryID = "tools"
	if err := st.PutProject(p); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []struct {
		name string
		ids  []string
	}{{"none", nil}, {"one", catalog[:1]}, {"two", catalog[:2]}} {
		t.Run(scope.name, func(t *testing.T) {
			issue := domain.Issue{ID: "issue-" + scope.name, ProjectID: p.ID, Title: "test", RepositoryIDs: scope.ids, SkipDefaultRepository: len(scope.ids) == 0}
			if err := st.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			var requested []domain.RepositoryContext
			for _, id := range st.IssueRepositoryIDs(issue) {
				r, _ := st.Repository(id)
				requested = append(requested, domain.RepositoryContext{RepositoryID: r.ID, Name: r.Name, CloneURL: r.CloneURL, BaseBranch: r.DefaultBranch, DefaultBranch: r.DefaultBranch})
			}
			run, err := e.StartWithRepositoriesContext(wf.ID, issue.Title, requested, domain.TelemetryContext{ProjectID: p.ID, IssueID: issue.ID, ResponsibleUserID: 1})
			if err != nil {
				t.Fatal(err)
			}
			workspace := t.TempDir()
			check := func(run domain.Run) {
				t.Helper()
				rcs := run.RepositoryContexts()
				if len(rcs) != len(scope.ids) {
					t.Fatalf("contexts=%+v, expected %v", rcs, scope.ids)
				}
				if err := prepareRepositories(context.Background(), workspace, rcs); err != nil {
					t.Fatal(err)
				}
				for _, id := range catalog {
					dir := filepath.Join(workspace, id)
					if !slices.Contains(scope.ids, id) {
						if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
							t.Fatalf("unexpected checkout %s: %v", id, err)
						}
						continue
					}
					rc := rcs[slices.Index(scope.ids, id)]
					if rc.RepositoryID != id || rc.WorkspaceDir != id || rc.WorkBranch == "" || testGit(t, dir, "branch", "--show-current") != rc.WorkBranch {
						t.Fatalf("checkout does not match frozen repository: %+v", rc)
					}
					if _, err := os.Stat(filepath.Join(dir, id+".txt")); err != nil {
						t.Fatal(err)
					}
				}
			}
			check(run)
			issue.RepositoryIDs, issue.SkipDefaultRepository = catalog, false
			if err := st.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			run.Status, run.Nodes["check"].Status = "failed", "failed"
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if err := e.Retry(run.ID, "check", "", ""); err != nil {
				t.Fatal(err)
			}
			retried, _ := st.RunState(run.ID)
			if !slices.Equal(retried.RepositoryContexts(), run.RepositoryContexts()) {
				t.Fatal("retry lost frozen scope")
			}
			check(retried)
		})
	}
}

func TestReferenceRepositoryCheckoutAndTargets(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	remote := setupMultiRepoRemote(t, t.TempDir(), "docs")
	ctx := t.Context()
	rc := domain.RepositoryContext{RepositoryID: "docs", Name: "docs", CloneURL: remote, WorkspaceDir: "docs", BaseBranch: "master", ReferenceOnly: true, ReadOnly: true}
	root := t.TempDir()
	dir := filepath.Join(root, rc.WorkspaceDir)
	if err := prepareRepositories(ctx, root, []domain.RepositoryContext{rc}); err != nil {
		t.Fatal(err)
	}
	if testGit(t, dir, "branch", "--show-current") != "" || testGit(t, dir, "rev-parse", "--is-shallow-repository") != "true" {
		t.Fatal("expected shallow detached checkout")
	}
	if testGit(t, dir, "remote", "get-url", "--push", "origin") != "file:///dev/null" {
		t.Fatal("reference accepts pushes")
	}
	if err := os.WriteFile(filepath.Join(dir, "docs.txt"), []byte("local change"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := prepareRepositories(ctx, root, []domain.RepositoryContext{rc}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "docs.txt")); err != nil || string(data) != "local change" {
		t.Fatal("retry overwrote local changes")
	}
	run := domain.Run{Repository: rc, Repositories: []domain.RepositoryContext{rc}}
	if artifacts, err := collectArtifacts(root, run, domain.WorkflowNode{ID: "scan"}, "done"); err != nil || len(artifacts) != 1 || artifacts[0].Name != "result" {
		t.Fatalf("reference emitted a patch: %+v, err=%v", artifacts, err)
	}
	primary := domain.RepositoryContext{RepositoryID: "api", CloneURL: remote, WorkspaceDir: "api", WorkBranch: "feature/work"}
	run.Repository = primary
	run.Repositories = []domain.RepositoryContext{primary, rc}
	targets, err := executionTargets(run, domain.ExecutionScopeRepositories)
	if err != nil || len(targets) != 1 || targets[0].Repository.RepositoryID != "api" {
		t.Fatalf("reference targeted by scripts: %+v %v", targets, err)
	}
	inv := &domain.RunnerInvocation{}
	bindRunnerRepositories(inv, run, "", "")
	if len(inv.Repositories) != 2 || !inv.Repositories[1].ReferenceOnly || !inv.Repositories[1].ShallowClone || inv.Repositories[1].WorkBranch != "" {
		t.Fatalf("incorrect runner binding: %+v", inv.Repositories)
	}
	empty := t.TempDir()
	testGit(t, empty, "init", "--bare", "--initial-branch=master")
	rc.CloneURL = empty
	if err := prepareRepository(ctx, t.TempDir(), rc); err == nil {
		t.Fatal("accepted empty reference")
	}
	if testGit(t, empty, "for-each-ref") != "" {
		t.Fatal("empty reference remote was seeded")
	}
}
