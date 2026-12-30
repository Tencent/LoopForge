package gitwork

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"agentflow/internal/procwatch"
)

func TestCacheRefreshRecoversWithoutReplacingShallowCache(t *testing.T) {
	root, origin := t.TempDir(), t.TempDir()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	cacheTestCommit(t, origin, "base")
	clone := func(ctx context.Context, dir string) error {
		return CloneFromRepositoryCache(ctx, root, "app", "file://"+origin, "main", dir, CloneOptions{Shallow: true}, procwatch.Options{})
	}
	if err := clone(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	cache := RepositoryCachePath(root, "app")
	before, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	head := cacheTestCommit(t, origin, "update")
	calls := map[string]int{}
	failures := map[string]string{"fetch": "Recv failure: Connection reset by peer", "ls-remote": "Could not resolve host: git.example.invalid"}
	ctx := WithWorkspaceExecutor(t.Context(), func(ctx context.Context, dir string, cmd WorkspaceCommand) (string, error) {
		for op, msg := range failures {
			if slices.Contains(cmd.Args, op) {
				calls[op]++
				if calls[op] == 1 {
					return "", errors.New(msg)
				}
			}
		}
		return RunWorkspaceCommand(WithWorkspaceExecutor(ctx, nil), dir, cmd)
	})
	dir := t.TempDir()
	if err := clone(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if calls["fetch"] != 2 || calls["ls-remote"] != 2 {
		t.Fatalf("unexpected attempts: %v", calls)
	}
	after, err := os.Stat(cache)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("cache replaced: %v", err)
	}
	if got := cacheTestGit(t, dir, "rev-parse", "HEAD"); got != head {
		t.Fatalf("stale checkout: %s, want %s", got, head)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "shallow")); err != nil {
		t.Fatalf("lost shallow checkout: %v", err)
	}
}

func TestCacheRefreshStopsOnRemoteFailure(t *testing.T) {
	root, origin := t.TempDir(), t.TempDir()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	cacheTestCommit(t, origin, "base")
	clone := func(ctx context.Context) error {
		return CloneFromRepositoryCache(ctx, root, "app", origin, "main", t.TempDir(), CloneOptions{}, procwatch.Options{})
	}
	if err := clone(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		message  string
		attempts int
	}{
		{"The requested URL returned error: 503", 3},
		{"client_loop: send disconnect: Broken pipe", 3},
		{"fatal: the remote end hung up unexpectedly", 3},
		{"Permission denied (publickey).\nfatal: the remote end hung up unexpectedly", 1},
		{"write |1: broken pipe", 1},
		{"Authentication failed: connection reset by peer", 1},
		{"fatal: could not read Username", 1},
		{"Permission denied (publickey).", 1},
	} {
		t.Run(tc.message, func(t *testing.T) {
			n := 0
			failed := errors.New(tc.message)
			ctx := WithWorkspaceExecutor(t.Context(), func(context.Context, string, WorkspaceCommand) (string, error) {
				n++
				return "", failed
			})
			if err := clone(ctx); !errors.Is(err, failed) || n != tc.attempts {
				t.Fatalf("calls=%d want=%d, err=%v", n, tc.attempts, err)
			}
		})
	}
}

func TestSSHTransportFailures(t *testing.T) {
	for _, tc := range []struct{ msg, want string }{
		{"Connection closed by 192.0.2.1 port 22", "network"},
		{"Connection closed by 2001:db8::1 port 2222", "network"},
		{"kex_exchange_identification: Connection closed by remote host", "network"},
		{"ssh_dispatch_run_fatal: Connection to git.example port 22: Broken pipe", "network"},
		{"git@example: Permission denied (keyboard-interactive).", "auth"},
		{"Permission denied (password).", "auth"},
		{"Permission denied (gssapi-with-mic,password).\nConnection closed by remote host", "auth"},
		{"Permission denied (os error 13)", "other"},
		{"fatal: Could not read from remote repository.", "other"},
		{"kex_exchange_identification: no matching host key type found", "other"},
	} {
		err := errors.New(tc.msg)
		if got := transportFailure(err); got != tc.want || CanFallbackCheckout(t.Context(), err) != (tc.want == "other") {
			t.Errorf("%q classified as %q, want %q", tc.msg, got, tc.want)
		}
	}
}

func TestCheckoutFallbackDistinguishesRemoteAndLocalFailures(t *testing.T) {
	for _, err := range []error{
		errors.New("git clone: HTTP/2 401"), errors.New("git ls-remote: could not read Password"),
		ErrSSHKeyRequired, ErrWorkBranchExists, context.Canceled, context.DeadlineExceeded,
	} {
		if CanFallbackCheckout(t.Context(), err) {
			t.Errorf("unexpected checkout fallback for %v", err)
		}
	}
	for _, msg := range []string{"cannot open cache: permission denied", "remote branch feature/403 not found", "reference repository is not a local repository"} {
		if !CanFallbackCheckout(t.Context(), errors.New(msg)) {
			t.Errorf("disabled local recovery for %q", msg)
		}
	}
}

func TestCacheTransferHonorsCancellationDuringBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	ctx = WithWorkspaceExecutor(ctx, func(context.Context, string, WorkspaceCommand) (string, error) {
		calls++
		cancel()
		return "", errors.New("connection reset by peer")
	})
	if _, err := cacheTransfer(ctx, t.TempDir(), procwatch.Options{}, "fetch"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}
