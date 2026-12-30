package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// newBranchRemote builds a bare remote whose master branch has one commit and
// that also carries feature/existing, so a create-mode workspace can be asked
// to reuse a name that is already taken.
func newBranchRemote(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	source, remote := filepath.Join(root, "source"), filepath.Join(root, "remote.git")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	mustGit(t, source, "init", "-q", "-b", "master")
	mustGit(t, source, "config", "user.email", "test@example.com")
	mustGit(t, source, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, source, "add", ".")
	mustGit(t, source, "commit", "-qm", "base")
	mustGit(t, source, "branch", "feature/existing")
	mustGit(t, source, "commit", "--allow-empty", "-qm", "next base")
	mustGit(t, "", "clone", "--bare", source, remote)
	return remote
}

func TestPrepareRepositoryCreatesCallerNamedBranchOnly(t *testing.T) {
	ctx := context.Background()
	remote := newBranchRemote(t)
	base := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master"}

	create := base
	create.WorkBranch = "feature/caller-named"
	create.CreateNewWorkBranch = true
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := prepareRepository(ctx, workspace, create); err != nil {
		t.Fatalf("create a new work branch: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != create.WorkBranch {
		t.Fatalf("work branch = %q, want %q", branch, create.WorkBranch)
	}
	if count, err := gitC(ctx, workspace, "rev-list", "--count", "HEAD"); err != nil || count != "1" {
		t.Fatalf("fresh checkout should have one commit: count=%q err=%v", count, err)
	}
	if _, ok := gitRevParse(ctx, workspace, "origin/"+create.WorkBranch); ok {
		t.Fatal("a new work branch must not be published by the checkout")
	}

	// Reusing a name that already exists remotely is an error, never a silent
	// continuation on someone else's branch.
	existing := base
	existing.WorkBranch = "feature/existing"
	existing.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "taken"), existing); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("existing remote branch accepted as new: %v", err)
	}

	// Shared baselines are never a work branch, even a freshly named one.
	shared := base
	shared.WorkBranch = "master"
	shared.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "shared"), shared); err == nil {
		t.Fatal("shared branch accepted as a new work branch")
	}

	// Continuing and creating are mutually exclusive.
	both := existing
	both.RequireExistingWorkBranch = true
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "both"), both); err == nil {
		t.Fatal("continue+create accepted")
	}

	// Reusing the checkout keeps the branch this workspace created; the remote
	// copy (if the workspace was pushed) is ours and is not treated as a clash.
	if err := prepareRepository(ctx, workspace, create); err != nil {
		t.Fatalf("resume a created work branch: %v", err)
	}
}

// #80: a cached workspace that has only checked out the base must apply the
// same new-branch contract as a fresh clone when it is resumed.
func TestResumeRejectsRemoteBranchCreatedElsewhere(t *testing.T) {
	ctx := context.Background()
	remote := newBranchRemote(t)
	base := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master"}
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := prepareRepository(ctx, workspace, base); err != nil {
		t.Fatalf("prepare base-only workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("local work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Someone else publishes the name after the workspace was cached.
	other := filepath.Join(t.TempDir(), "other")
	mustGit(t, "", "clone", "-q", remote, other)
	mustGit(t, other, "config", "user.email", "other@example.com")
	mustGit(t, other, "config", "user.name", "Other")
	mustGit(t, other, "checkout", "-q", "-b", "feature/later")
	if err := os.WriteFile(filepath.Join(other, "theirs.txt"), []byte("not ours\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, other, "add", ".")
	mustGit(t, other, "commit", "-qm", "unrelated work")
	mustGit(t, other, "push", "-q", "origin", "feature/later")

	create := base
	create.WorkBranch = "feature/later"
	create.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, workspace, create); err == nil || !strings.Contains(err.Error(), "远端已存在分支") {
		t.Fatalf("resume attached to a remote branch created elsewhere: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) == create.WorkBranch {
		t.Fatal("resume switched to the colliding branch")
	}
	if _, err := os.Stat(filepath.Join(workspace, "theirs.txt")); err == nil {
		t.Fatal("resume checked out someone else's files")
	}
	if body, err := os.ReadFile(filepath.Join(workspace, "notes.txt")); err != nil || string(body) != "local work\n" {
		t.Fatalf("resume discarded local work: %q %v", body, err)
	}

	// A fresh name still works on resume, and the branch this workspace then
	// created and pushed is resumed rather than reported as a collision.
	fresh := base
	fresh.WorkBranch = "feature/mine"
	fresh.CreateNewWorkBranch = true
	if err := prepareRepository(ctx, workspace, fresh); err != nil {
		t.Fatalf("resume creating a fresh branch: %v", err)
	}
	mustGit(t, workspace, "config", "user.email", "test@example.com")
	mustGit(t, workspace, "config", "user.name", "Test")
	mustGit(t, workspace, "add", "notes.txt")
	mustGit(t, workspace, "commit", "-qm", "mine")
	mustGit(t, workspace, "push", "-q", "origin", "feature/mine")
	if err := prepareRepository(ctx, workspace, fresh); err != nil {
		t.Fatalf("resume of the branch this workspace created: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != fresh.WorkBranch {
		t.Fatalf("work branch = %q, want %q", branch, fresh.WorkBranch)
	}

	// Continuing an existing branch is unchanged.
	continued := base
	continued.WorkBranch = "feature/later"
	continued.RequireExistingWorkBranch = true
	if err := prepareRepository(ctx, workspace, continued); err != nil {
		t.Fatalf("continue existing branch on resume: %v", err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != continued.WorkBranch {
		t.Fatalf("continued branch = %q", branch)
	}
}

// The host cache produces an independent checkout with the same branch scope
// as the normal platform clone.
func TestPrepareRepositoryClonesFromRepositoryCache(t *testing.T) {
	remote := newBranchRemote(t)
	root := t.TempDir()
	ctx := gitwork.WithRepositoryCache(context.Background(), root)
	create := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master", WorkBranch: "feature/cached", CreateNewWorkBranch: true}
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := prepareRepository(ctx, workspace, create); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "repo.git", "objects")); err != nil {
		t.Fatalf("host cache was not used: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
		t.Fatalf("checkout depends on the host cache: %v", err)
	}
	if shallow, err := gitwork.IsShallowRepository(ctx, workspace); err != nil || !shallow {
		t.Fatalf("workspace cloned from the bare cache should be shallow: shallow=%t err=%v", shallow, err)
	}
	if origin, _ := gitC(ctx, workspace, "remote", "get-url", "origin"); strings.TrimSpace(origin) != remote {
		t.Fatalf("origin = %q, want %q", origin, remote)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(branch) != create.WorkBranch {
		t.Fatalf("work branch = %q", branch)
	}
	if _, ok := gitRevParse(ctx, workspace, "origin/feature/existing"); ok {
		t.Fatal("platform checkout fetched branches outside its requested ref")
	}
}

func TestPrepareRepositoryFreshCloneUsesFetchedBaseline(t *testing.T) {
	remote := newBranchRemote(t)
	workspace := filepath.Join(t.TempDir(), "workspace")
	fetches := 0
	ctx := gitwork.WithWorkspaceExecutor(t.Context(), func(_ context.Context, dir string, command gitwork.WorkspaceCommand) (string, error) {
		if command.Args[0] == "fetch" {
			fetches++
		}
		return gitwork.RunWorkspaceCommand(t.Context(), dir, command)
	})
	repository := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master"}
	if err := prepareRepository(ctx, workspace, repository); err != nil {
		t.Fatal(err)
	}
	if fetches != 0 {
		t.Fatalf("fresh checkout fetched the baseline again %d times", fetches)
	}
	base, _ := gitRevParse(ctx, workspace, "refs/remotes/origin/master")
	head, _ := gitRevParse(ctx, workspace, "HEAD")
	baseline, err := os.ReadFile(gitwork.BaselinePath(workspace))
	if err != nil || base == "" || head != base || string(baseline) != base {
		t.Fatalf("unexpected checkout baseline: ref=%q HEAD=%q frozen=%q error=%v", base, head, baseline, err)
	}
}

func TestPrepareRepositoryResumesSameRunPushedBranchAndRejectsDivergence(t *testing.T) {
	ctx := context.Background()
	remote := newBranchRemote(t)
	base := domain.RepositoryContext{RepositoryID: "repo", Name: "app", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master", WorkBranch: "feature/run-owned", CreateNewWorkBranch: true, WorkspaceDir: "app"}

	// First checkout establishes and pushes a commit on the new branch.
	firstWS := filepath.Join(t.TempDir(), "first")
	repos := []domain.RepositoryContext{base}
	if err := prepareRepositories(ctx, firstWS, repos); err != nil {
		t.Fatalf("initial prepareRepositories: %v", err)
	}
	if !repos[0].WorkBranchEstablished {
		t.Fatal("expected prepareRepositories to mark WorkBranchEstablished")
	}
	appDir := filepath.Join(firstWS, "app")
	mustGit(t, appDir, "config", "user.email", "test@example.com")
	mustGit(t, appDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(appDir, "change.txt"), []byte("v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, appDir, "add", "change.txt")
	mustGit(t, appDir, "commit", "-qm", "v1")
	firstSHA, ok := gitRevParse(ctx, appDir, "HEAD")
	if !ok {
		t.Fatal("failed to resolve firstSHA")
	}
	mustGit(t, appDir, "push", "-u", "-q", "origin", base.WorkBranch)

	// Fresh checkout with matching provenance lands on the recorded commit.
	established := repos[0]
	established.WorkBranchHead = firstSHA
	freshWS := filepath.Join(t.TempDir(), "fresh")
	if err := prepareRepository(ctx, freshWS, established); err != nil {
		t.Fatalf("fresh prepareRepository with matching provenance: %v", err)
	}
	if head, ok := gitRevParse(ctx, freshWS, "HEAD"); !ok || head != firstSHA {
		t.Fatalf("fresh HEAD = %q, want %q", head, firstSHA)
	}

	// Cached checkout missing the local branch resumes cleanly with matching provenance.
	cachedWS := filepath.Join(t.TempDir(), "cached")
	mustGit(t, "", "clone", "-q", "--single-branch", "-b", "master", remote, cachedWS)
	if err := os.WriteFile(filepath.Join(cachedWS, "note.txt"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := prepareRepository(ctx, cachedWS, established); err != nil {
		t.Fatalf("cached prepareRepository with matching provenance: %v", err)
	}
	if head, ok := gitRevParse(ctx, cachedWS, "HEAD"); !ok || head != firstSHA {
		t.Fatalf("cached HEAD = %q, want %q", head, firstSHA)
	}

	// Empty WorkBranchHead fails closed with ErrWorkBranchExists.
	missingHead := established
	missingHead.WorkBranchHead = ""
	if err := prepareRepository(ctx, filepath.Join(t.TempDir(), "missing-head"), missingHead); !errors.Is(err, gitwork.ErrWorkBranchExists) {
		t.Fatalf("empty WorkBranchHead error = %v, want ErrWorkBranchExists", err)
	}

	// Diverged remote branch fails closed without attaching or discarding local work.
	other := filepath.Join(t.TempDir(), "other")
	mustGit(t, "", "clone", "-q", remote, other)
	mustGit(t, other, "config", "user.email", "other@example.com")
	mustGit(t, other, "config", "user.name", "Other")
	mustGit(t, other, "checkout", "-q", base.WorkBranch)
	mustGit(t, other, "commit", "--allow-empty", "-qm", "external advance")
	mustGit(t, other, "push", "-q", "origin", base.WorkBranch)

	divergedCached := filepath.Join(t.TempDir(), "diverged-cached")
	mustGit(t, "", "clone", "-q", "--single-branch", "-b", "master", remote, divergedCached)
	if err := os.WriteFile(filepath.Join(divergedCached, "local.txt"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := prepareRepository(ctx, divergedCached, established); !errors.Is(err, gitwork.ErrWorkBranchDiverged) {
		t.Fatalf("diverged prepareRepository error = %v, want ErrWorkBranchDiverged", err)
	}
	if branch, _ := gitC(ctx, divergedCached, "branch", "--show-current"); strings.TrimSpace(branch) == base.WorkBranch {
		t.Fatal("diverged prepareRepository switched to colliding branch")
	}
	if body, err := os.ReadFile(filepath.Join(divergedCached, "local.txt")); err != nil || string(body) != "keep\n" {
		t.Fatalf("diverged prepareRepository discarded local file: %q %v", body, err)
	}
}

func TestWorkBranchProvenancePersistsAcrossMRPushAndDeliverDispatch(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	eng := New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	remote := newBranchRemote(t)
	firstSHA := strings.Repeat("1", 40)
	secondSHA := strings.Repeat("2", 40)
	run := domain.Run{
		ID:     "run-provenance",
		Status: "running",
		Repository: domain.RepositoryContext{
			RepositoryID:        "repo-a",
			Name:                "app",
			CloneURL:            remote,
			BaseBranch:          "master",
			WorkBranch:          "feature/e2e",
			CreateNewWorkBranch: true,
			WorkspaceDir:        "app",
		},
		Repositories: []domain.RepositoryContext{
			{
				RepositoryID:        "repo-a",
				Name:                "app",
				CloneURL:            remote,
				BaseBranch:          "master",
				WorkBranch:          "feature/e2e",
				CreateNewWorkBranch: true,
				WorkspaceDir:        "app",
			},
			{
				RepositoryID:        "repo-b",
				Name:                "lib",
				CloneURL:            remote,
				BaseBranch:          "master",
				WorkBranch:          "feature/e2e",
				CreateNewWorkBranch: true,
				WorkspaceDir:        "lib",
			},
		},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}

	// Simulate mr failing after establishing and pushing repo-a only.
	eng.recordWorkBranchStates(run.ID, &domain.RunnerTaskOutputs{
		WorkBranches: []domain.RunnerWorkBranchState{{
			RepositoryID:          "repo-a",
			Dir:                   "app",
			WorkBranch:            "feature/e2e",
			WorkBranchEstablished: true,
			WorkBranchHead:        firstSHA,
		}},
	})
	saved, ok := store.RunProgress(run.ID)
	if !ok {
		t.Fatal("run missing after recordWorkBranchStates")
	}
	if !saved.Repositories[0].WorkBranchEstablished || saved.Repositories[0].WorkBranchHead != firstSHA {
		t.Fatalf("repo-a provenance not persisted: %+v", saved.Repositories[0])
	}
	if !saved.Repository.WorkBranchEstablished || saved.Repository.WorkBranchHead != firstSHA {
		t.Fatalf("mirrored Run.Repository not updated: %+v", saved.Repository)
	}
	if saved.Repositories[1].WorkBranchEstablished || saved.Repositories[1].WorkBranchHead != "" {
		t.Fatalf("repo-b should remain untouched: %+v", saved.Repositories[1])
	}

	// Downstream deliver invocation carries repo-a's provenance and not repo-b's.
	inv := &domain.RunnerInvocation{RunID: saved.ID, NodeID: "deliver"}
	bindRunnerRepositories(inv, saved, "Test", "test@example.com")
	if len(inv.Repositories) != 2 {
		t.Fatalf("expected 2 bound repositories, got %d", len(inv.Repositories))
	}
	if !inv.Repositories[0].WorkBranchEstablished || inv.Repositories[0].WorkBranchHead != firstSHA {
		t.Fatalf("deliver invocation lost repo-a provenance: %+v", inv.Repositories[0])
	}
	if inv.Repositories[1].WorkBranchEstablished || inv.Repositories[1].WorkBranchHead != "" {
		t.Fatalf("deliver invocation leaked provenance to repo-b: %+v", inv.Repositories[1])
	}

	// Parallel sibling A advances repo-a to secondSHA; sibling B reports empty head and must not regress it.
	eng.recordWorkBranchStates(run.ID, &domain.RunnerTaskOutputs{
		WorkBranches: []domain.RunnerWorkBranchState{{
			RepositoryID:          "repo-a",
			Dir:                   "app",
			WorkBranch:            "feature/e2e",
			WorkBranchEstablished: true,
			WorkBranchHead:        secondSHA,
		}},
	})
	eng.recordWorkBranchStates(run.ID, &domain.RunnerTaskOutputs{
		WorkBranches: []domain.RunnerWorkBranchState{{
			RepositoryID:          "repo-a",
			Dir:                   "app",
			WorkBranch:            "feature/e2e",
			WorkBranchEstablished: true,
			WorkBranchHead:        "",
		}},
	})
	saved, _ = store.RunProgress(run.ID)
	if saved.Repositories[0].WorkBranchHead != secondSHA || saved.Repository.WorkBranchHead != secondSHA {
		t.Fatalf("expected WorkBranchHead to stay at %s, got repos=%q repo=%q", secondSHA, saved.Repositories[0].WorkBranchHead, saved.Repository.WorkBranchHead)
	}
}
