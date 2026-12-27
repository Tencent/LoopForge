package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"agentflow/internal/domain"
)

func bareRemoteWithExistingWorkBranch(t *testing.T, workBranch string, fileCount int) string {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "source")
	bare := filepath.Join(root, "remote.git")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("baseline\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitT(t, source, "init", "-q", "-b", "master")
	runGitT(t, source, "-c", "user.name=t", "-c", "user.email=t@t", "add", "README.md")
	runGitT(t, source, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "baseline")

	runGitT(t, source, "checkout", "-q", "-b", workBranch)
	filesDir := filepath.Join(source, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range fileCount {
		name := filepath.Join(filesDir, fmt.Sprintf("f%03d.txt", i))
		if err := os.WriteFile(name, []byte(fmt.Sprintf("file %d\n", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitT(t, source, "add", "files")
	runGitT(t, source, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "existing work branch")
	runGitT(t, source, "checkout", "-q", "master")
	runGitT(t, root, "clone", "-q", "--bare", source, bare)
	return bare
}

// Regression test for #2280: parallel nodes sharing one workspace and existing
// work branch after a prior step detached HEAD must not race on .git/index.lock
// (or .git/config.lock) during repository preparation.
func TestCheckoutInvocationRepositoriesSerializesConcurrentDetachedExistingBranch(t *testing.T) {
	const (
		workBranch = "feature/existing"
		workers    = 4
		rounds     = 3
		gitName    = "Runner Bot"
		gitEmail   = "runner@example.invalid"
	)
	remote := bareRemoteWithExistingWorkBranch(t, workBranch, 200)
	workspace := t.TempDir()
	inv := &domain.RunnerInvocation{
		GitUserName:  gitName,
		GitUserEmail: gitEmail,
		Repositories: []domain.RunnerRepository{{
			RepositoryID:              "repo",
			Name:                      "app",
			Dir:                       "app",
			CloneURL:                  remote,
			Ref:                       "master",
			WorkBranch:                workBranch,
			RequireExistingWorkBranch: true,
		}},
	}
	if err := checkoutInvocationRepositories(context.Background(), workspace, inv); err != nil {
		t.Fatalf("initial checkout: %v", err)
	}
	repoDir := filepath.Join(workspace, "app")
	if branch := runGitT(t, repoDir, "branch", "--show-current"); branch != workBranch {
		t.Fatalf("initial branch = %q, want %q", branch, workBranch)
	}

	for round := range rounds {
		runGitT(t, repoDir, "checkout", "--quiet", "--detach", "HEAD")
		if branch := runGitT(t, repoDir, "branch", "--show-current"); branch != "" {
			t.Fatalf("round %d: expected detached HEAD, got branch %q", round, branch)
		}

		var ready sync.WaitGroup
		ready.Add(workers)
		start := make(chan struct{})
		errs := make([]error, workers)
		var done sync.WaitGroup
		done.Add(workers)

		for i := range workers {
			go func(idx int) {
				defer done.Done()
				ready.Done()
				<-start
				errs[idx] = checkoutInvocationRepositories(context.Background(), workspace, inv)
			}(i)
		}
		ready.Wait()
		close(start)
		done.Wait()

		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d worker %d failed: %v", round, i, err)
			}
		}
		if branch := runGitT(t, repoDir, "branch", "--show-current"); branch != workBranch {
			t.Fatalf("round %d: final branch = %q, want %q", round, branch, workBranch)
		}
		if got := runGitT(t, repoDir, "config", "--local", "user.name"); got != gitName {
			t.Fatalf("round %d: user.name = %q, want %q", round, got, gitName)
		}
		if got := runGitT(t, repoDir, "config", "--local", "user.email"); got != gitEmail {
			t.Fatalf("round %d: user.email = %q, want %q", round, got, gitEmail)
		}
		if _, err := os.Stat(filepath.Join(repoDir, ".git", "index.lock")); !os.IsNotExist(err) {
			t.Fatalf("round %d: leftover index.lock: %v", round, err)
		}
	}
}

func TestCheckoutRepositorySerializesConcurrentDetachedExistingBranchViaSymlinkAlias(t *testing.T) {
	const (
		workBranch = "feature/existing"
		workers    = 4
		rounds     = 2
	)
	remote := bareRemoteWithExistingWorkBranch(t, workBranch, 100)
	parent := t.TempDir()
	realDir := filepath.Join(parent, "real-repo")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(parent, "alias-repo")
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Fatal(err)
	}
	repo := &domain.RunnerRepository{
		RepositoryID:              "repo",
		Name:                      "app",
		CloneURL:                  remote,
		Ref:                       "master",
		WorkBranch:                workBranch,
		RequireExistingWorkBranch: true,
	}
	if err := checkoutRepository(context.Background(), realDir, repo); err != nil {
		t.Fatalf("initial checkout: %v", err)
	}

	for round := range rounds {
		runGitT(t, realDir, "checkout", "--quiet", "--detach", "HEAD")

		var ready sync.WaitGroup
		ready.Add(workers)
		start := make(chan struct{})
		errs := make([]error, workers)
		var done sync.WaitGroup
		done.Add(workers)

		for i := range workers {
			target := realDir
			if i%2 == 1 {
				target = aliasDir
			}
			go func(idx int, dir string) {
				defer done.Done()
				ready.Done()
				<-start
				errs[idx] = checkoutRepository(context.Background(), dir, repo)
			}(i, target)
		}
		ready.Wait()
		close(start)
		done.Wait()

		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d worker %d failed: %v", round, i, err)
			}
		}
		if branch := runGitT(t, realDir, "branch", "--show-current"); branch != workBranch {
			t.Fatalf("round %d: final branch = %q, want %q", round, branch, workBranch)
		}
	}
}
