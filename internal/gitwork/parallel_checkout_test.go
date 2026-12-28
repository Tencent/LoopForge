package gitwork

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func freshRepositories(n int) []domain.RepositoryContext {
	var repos []domain.RepositoryContext
	for i := range n {
		name := fmt.Sprintf("repo-%d", i)
		repos = append(repos, domain.RepositoryContext{RepositoryID: name, WorkspaceDir: name, CloneURL: "https://git.example.invalid/team/" + name + ".git"})
	}
	return repos
}

func TestCheckoutWorkersOnlyForNewIndependentSiblings(t *testing.T) {
	root := t.TempDir()
	repos := freshRepositories(6)
	for value, want := range map[string]int{"": 2, "1": 1, "0": 1, "bad": 1, "-1": 1, "3": 3, "500": 4} {
		t.Setenv(cloneConcurrencyEnv, value)
		if n := checkoutWorkers(t.Context(), root, repos); n != want {
			t.Errorf("limit=%q got=%d want=%d", value, n, want)
		}
	}
	t.Setenv(cloneConcurrencyEnv, "2")
	sandbox := WithWorkspaceExecutor(t.Context(), func(context.Context, string, WorkspaceCommand) (string, error) { panic("must not run Git") })
	if checkoutWorkers(sandbox, root, repos) != 1 {
		t.Fatal("shared sandbox got concurrent commands")
	}
	for _, dir := range []string{"", "..", "nested/child", "REPO-0", "other.", "../sibling", root, "a\\b", "foo/bar", "foo//bar", "répo", " repo "} {
		rc := freshRepositories(2)
		rc[1].WorkspaceDir = dir
		if checkoutWorkers(t.Context(), root, rc) != 1 {
			t.Errorf("ambiguous dir %q", dir)
		}
	}
	for _, change := range []func(*domain.RepositoryContext){
		func(rc *domain.RepositoryContext) { rc.RepositoryID = repos[0].RepositoryID },
		func(rc *domain.RepositoryContext) { rc.CloneURL = repos[0].CloneURL },
		func(rc *domain.RepositoryContext) { rc.CloneURL = "file:///local" },
		func(rc *domain.RepositoryContext) { rc.LocalPath = root },
	} {
		rc := freshRepositories(2)
		change(&rc[1])
		if checkoutWorkers(t.Context(), root, rc) != 1 {
			t.Fatal("dependent source got concurrent commands")
		}
	}
	if err := os.Mkdir(filepath.Join(root, repos[0].WorkspaceDir), 0755); err != nil {
		t.Fatal(err)
	}
	if checkoutWorkers(t.Context(), root, repos) != 1 {
		t.Fatal("existing checkout")
	}
	root = t.TempDir()
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, repos[0].WorkspaceDir)); err != nil {
		t.Skip(err)
	}
	if checkoutWorkers(t.Context(), root, repos) != 1 {
		t.Fatal("dangling symlink")
	}
}

func TestCheckoutCancellationAfterLastSuccess(t *testing.T) {
	t.Setenv(cloneConcurrencyEnv, "2")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var finished atomic.Int32
	err := PrepareCheckouts(ctx, t.TempDir(), freshRepositories(2), func(context.Context, int) error {
		if finished.Add(1) == 2 {
			cancel()
		}
		return nil
	})
	if err != nil || finished.Load() != 2 {
		t.Fatalf("completed checkouts: %v", err)
	}
}

func TestCheckoutWorkersBoundAndJoin(t *testing.T) {
	t.Setenv(cloneConcurrencyEnv, "2")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	root := t.TempDir()
	started, release, done := make(chan int, 6), make(chan struct{}), make(chan error, 1)
	var active, finished atomic.Int32
	go func() {
		done <- PrepareCheckouts(ctx, root, freshRepositories(6), func(ctx context.Context, i int) error {
			if active.Add(1) > 2 {
				t.Error("checkout limit exceeded")
			}
			defer active.Add(-1)
			started <- i
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
			finished.Add(1)
			return nil
		})
	}()
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("two checkouts did not start")
		}
	}
	close(release)
	if err := <-done; err != nil || active.Load() != 0 || finished.Load() != 6 {
		t.Fatalf("err=%v active=%d finished=%d", err, active.Load(), finished.Load())
	}
}

func TestCheckoutWorkersPreventLaterPublishOnEarlierFailure(t *testing.T) {
	t.Setenv(cloneConcurrencyEnv, "2")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	sentinel := errors.New("first repository failed")
	second := make(chan struct{})
	var calls atomic.Int32
	err := PrepareCheckouts(ctx, t.TempDir(), freshRepositories(6), func(ctx context.Context, i int) error {
		calls.Add(1)
		if i == 0 {
			select {
			case <-second:
				return sentinel
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if i == 1 {
			close(second)
		}
		if err := WaitForPriorCheckouts(ctx); err != nil {
			return err
		}
		t.Error("a later repository could initialize a remote branch")
		return nil
	})
	if !errors.Is(err, sentinel) || calls.Load() != 2 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
}

func TestCheckoutWorkersCancellationReleasesWaiters(t *testing.T) {
	t.Setenv(cloneConcurrencyEnv, "2")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var active atomic.Int32
	err := PrepareCheckouts(ctx, t.TempDir(), freshRepositories(4), func(ctx context.Context, i int) error {
		active.Add(1)
		defer active.Add(-1)
		if i == 0 {
			<-ctx.Done()
			return ctx.Err()
		}
		cancel()
		return WaitForPriorCheckouts(ctx)
	})
	if !errors.Is(err, context.Canceled) || active.Load() != 0 {
		t.Fatalf("err=%v active=%d", err, active.Load())
	}
}
