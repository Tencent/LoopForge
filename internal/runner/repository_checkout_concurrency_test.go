package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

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

func TestRepositoryCheckoutLockKeyCanonicalizesSymlinksAndAncestors(t *testing.T) {
	parent := t.TempDir()
	realRoot := filepath.Join(parent, "real")
	if err := os.MkdirAll(realRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkRoot := filepath.Join(parent, "link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatal(err)
	}

	gotReal := repositoryCheckoutLockKey(realRoot)
	gotLink := repositoryCheckoutLockKey(linkRoot + string(filepath.Separator) + ".")
	if gotReal != gotLink {
		t.Fatalf("existing symlink keys differ: %q vs %q", gotReal, gotLink)
	}

	missingReal := repositoryCheckoutLockKey(filepath.Join(realRoot, "nested", "repo"))
	missingLink := repositoryCheckoutLockKey(filepath.Join(linkRoot, "nested", "repo"))
	if missingReal != missingLink {
		t.Fatalf("non-existent child under symlink keys differ: %q vs %q", missingReal, missingLink)
	}
}

func TestRepositoryCheckoutLockKeyCanonicalizesCaseAliasesOnCaseInsensitiveFS(t *testing.T) {
	parent := t.TempDir()
	lowerDir := filepath.Join(parent, "app")
	upperDir := filepath.Join(parent, "APP")
	if err := os.MkdirAll(lowerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lowerInfo, err := os.Stat(lowerDir)
	if err != nil {
		t.Fatal(err)
	}
	upperInfo, err := os.Stat(upperDir)
	if err != nil || !os.SameFile(lowerInfo, upperInfo) {
		t.Skip("filesystem is case-sensitive")
	}

	gotLower := repositoryCheckoutLockKey(lowerDir)
	gotUpper := repositoryCheckoutLockKey(upperDir)
	if gotLower != gotUpper {
		t.Fatalf("case-alias keys differ: %q vs %q", gotLower, gotUpper)
	}

	missingLower := repositoryCheckoutLockKey(filepath.Join(lowerDir, "nested", "repo"))
	missingUpper := repositoryCheckoutLockKey(filepath.Join(upperDir, "NESTED", "REPO"))
	if missingLower != missingUpper {
		t.Fatalf("non-existent child under case-alias keys differ: %q vs %q", missingLower, missingUpper)
	}
}

func TestRepositoryCheckoutLockKeyCaseSensitivity(t *testing.T) {
	for _, tc := range []struct {
		goos string
		want bool
	}{
		{goos: "darwin", want: true},
		{goos: "windows", want: true},
		{goos: "linux", want: false},
		{goos: "freebsd", want: false},
	} {
		if got := isCaseInsensitiveOS(tc.goos); got != tc.want {
			t.Fatalf("isCaseInsensitiveOS(%q) = %v, want %v", tc.goos, got, tc.want)
		}
	}

	parent := t.TempDir()
	realRoot := filepath.Join(parent, "real")
	appDir := filepath.Join(realRoot, "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkRoot := filepath.Join(parent, "link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatal(err)
	}

	// Case-insensitive mode folds existing paths, symlink aliases, and missing descendants.
	lowerCI := canonicalRepositoryCheckoutLockKey(appDir, true)
	upperCI := canonicalRepositoryCheckoutLockKey(filepath.Join(realRoot, "APP"), true)
	if lowerCI != upperCI {
		t.Fatalf("case-insensitive keys differ for existing dir: %q vs %q", lowerCI, upperCI)
	}
	linkUpperCI := canonicalRepositoryCheckoutLockKey(filepath.Join(linkRoot, "APP"), true)
	if lowerCI != linkUpperCI {
		t.Fatalf("case-insensitive keys differ across symlink + case alias: %q vs %q", lowerCI, linkUpperCI)
	}
	missingLowerCI := canonicalRepositoryCheckoutLockKey(filepath.Join(realRoot, "nested", "repo"), true)
	missingUpperCI := canonicalRepositoryCheckoutLockKey(filepath.Join(linkRoot, "NESTED", "REPO"), true)
	if missingLowerCI != missingUpperCI {
		t.Fatalf("case-insensitive keys differ for non-existent child: %q vs %q", missingLowerCI, missingUpperCI)
	}

	// Case-sensitive mode preserves distinct keys for case-variant paths while still resolving symlinks.
	lowerCS := canonicalRepositoryCheckoutLockKey(appDir, false)
	upperCS := canonicalRepositoryCheckoutLockKey(filepath.Join(realRoot, "APP"), false)
	if lowerCS == upperCS {
		t.Fatalf("case-sensitive keys unexpectedly collided: %q", lowerCS)
	}
	linkLowerCS := canonicalRepositoryCheckoutLockKey(filepath.Join(linkRoot, "app"), false)
	if lowerCS != linkLowerCS {
		t.Fatalf("case-sensitive symlink keys differ: %q vs %q", lowerCS, linkLowerCS)
	}
	missingLowerCS := canonicalRepositoryCheckoutLockKey(filepath.Join(realRoot, "nested", "repo"), false)
	missingUpperCS := canonicalRepositoryCheckoutLockKey(filepath.Join(realRoot, "NESTED", "REPO"), false)
	if missingLowerCS == missingUpperCS {
		t.Fatalf("case-sensitive non-existent child keys unexpectedly collided: %q", missingLowerCS)
	}
}

func TestRepositoryCheckoutLockAllowsDifferentRepositoriesInParallel(t *testing.T) {
	var table repositoryCheckoutLockTable
	dirA := filepath.Join(t.TempDir(), "repo-a")
	dirB := filepath.Join(t.TempDir(), "repo-b")

	unlockA, err := table.lock(context.Background(), dirA)
	if err != nil {
		t.Fatalf("lock A: %v", err)
	}
	defer unlockA()

	acquiredB := make(chan error, 1)
	go func() {
		unlockB, err := table.lock(context.Background(), dirB)
		if err == nil {
			unlockB()
		}
		acquiredB <- err
	}()

	select {
	case err := <-acquiredB:
		if err != nil {
			t.Fatalf("lock B failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("locking repo A blocked unrelated repo B")
	}
}

func TestRepositoryCheckoutLockWaitHonorsContextCancellationAndCleansUp(t *testing.T) {
	var table repositoryCheckoutLockTable
	dir := filepath.Join(t.TempDir(), "repo")

	unlock, err := table.lock(context.Background(), dir)
	if err != nil {
		t.Fatalf("initial lock: %v", err)
	}

	waitCtx, cancel := context.WithCancel(context.Background())
	waitErr := make(chan error, 1)
	go func() {
		u, err := table.lock(waitCtx, dir)
		if u != nil {
			u()
		}
		waitErr <- err
	}()

	cancel()
	select {
	case err := <-waitErr:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled waiter err = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled waiter remained blocked on held lock")
	}

	// Double-unlock must be safe and release the entry cleanly.
	unlock()
	unlock()

	table.mu.Lock()
	remaining := len(table.entries)
	table.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("lock table retained %d idle entries, want 0", remaining)
	}
}
