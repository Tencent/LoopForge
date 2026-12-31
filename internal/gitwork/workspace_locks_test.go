package gitwork

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkspaceLockKeyCanonicalizesSymlinksAndAncestors(t *testing.T) {
	parent := t.TempDir()
	realRoot := filepath.Join(parent, "real")
	if err := os.MkdirAll(realRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	linkRoot := filepath.Join(parent, "link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatal(err)
	}

	gotReal := workspaceLockKey(realRoot)
	gotLink := workspaceLockKey(linkRoot + string(filepath.Separator) + ".")
	if gotReal != gotLink {
		t.Fatalf("existing symlink keys differ: %q vs %q", gotReal, gotLink)
	}

	missingReal := workspaceLockKey(filepath.Join(realRoot, "nested", "repo"))
	missingLink := workspaceLockKey(filepath.Join(linkRoot, "nested", "repo"))
	if missingReal != missingLink {
		t.Fatalf("non-existent child under symlink keys differ: %q vs %q", missingReal, missingLink)
	}
}

func TestWorkspaceLockKeyCanonicalizesCaseAliasesOnCaseInsensitiveFS(t *testing.T) {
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

	gotLower := workspaceLockKey(lowerDir)
	gotUpper := workspaceLockKey(upperDir)
	if gotLower != gotUpper {
		t.Fatalf("case-alias keys differ: %q vs %q", gotLower, gotUpper)
	}

	missingLower := workspaceLockKey(filepath.Join(lowerDir, "nested", "repo"))
	missingUpper := workspaceLockKey(filepath.Join(upperDir, "NESTED", "REPO"))
	if missingLower != missingUpper {
		t.Fatalf("non-existent child under case-alias keys differ: %q vs %q", missingLower, missingUpper)
	}
}

func TestWorkspaceLockKeyCaseSensitivity(t *testing.T) {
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
	lowerCI := canonicalWorkspaceLockKey(appDir, true)
	upperCI := canonicalWorkspaceLockKey(filepath.Join(realRoot, "APP"), true)
	if lowerCI != upperCI {
		t.Fatalf("case-insensitive keys differ for existing dir: %q vs %q", lowerCI, upperCI)
	}
	linkUpperCI := canonicalWorkspaceLockKey(filepath.Join(linkRoot, "APP"), true)
	if lowerCI != linkUpperCI {
		t.Fatalf("case-insensitive keys differ across symlink + case alias: %q vs %q", lowerCI, linkUpperCI)
	}
	missingLowerCI := canonicalWorkspaceLockKey(filepath.Join(realRoot, "nested", "repo"), true)
	missingUpperCI := canonicalWorkspaceLockKey(filepath.Join(linkRoot, "NESTED", "REPO"), true)
	if missingLowerCI != missingUpperCI {
		t.Fatalf("case-insensitive keys differ for non-existent child: %q vs %q", missingLowerCI, missingUpperCI)
	}

	// Case-sensitive mode preserves distinct keys for case-variant paths while still resolving symlinks.
	lowerCS := canonicalWorkspaceLockKey(appDir, false)
	upperCS := canonicalWorkspaceLockKey(filepath.Join(realRoot, "APP"), false)
	if lowerCS == upperCS {
		t.Fatalf("case-sensitive keys unexpectedly collided: %q", lowerCS)
	}
	linkLowerCS := canonicalWorkspaceLockKey(filepath.Join(linkRoot, "app"), false)
	if lowerCS != linkLowerCS {
		t.Fatalf("case-sensitive symlink keys differ: %q vs %q", lowerCS, linkLowerCS)
	}
	missingLowerCS := canonicalWorkspaceLockKey(filepath.Join(realRoot, "nested", "repo"), false)
	missingUpperCS := canonicalWorkspaceLockKey(filepath.Join(realRoot, "NESTED", "REPO"), false)
	if missingLowerCS == missingUpperCS {
		t.Fatalf("case-sensitive non-existent child keys unexpectedly collided: %q", missingLowerCS)
	}
}

func TestWorkspaceLockAllowsDifferentRepositoriesInParallel(t *testing.T) {
	var table WorkspaceLocks
	dirA := filepath.Join(t.TempDir(), "repo-a")
	dirB := filepath.Join(t.TempDir(), "repo-b")

	unlockA, err := table.Lock(context.Background(), dirA)
	if err != nil {
		t.Fatalf("lock A: %v", err)
	}
	defer unlockA()

	acquiredB := make(chan error, 1)
	go func() {
		unlockB, err := table.Lock(context.Background(), dirB)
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

func TestWorkspaceLockWaitHonorsContextCancellationAndCleansUp(t *testing.T) {
	var table WorkspaceLocks
	dir := filepath.Join(t.TempDir(), "repo")

	unlock, err := table.Lock(context.Background(), dir)
	if err != nil {
		t.Fatalf("initial lock: %v", err)
	}

	waitCtx, cancel := context.WithCancel(context.Background())
	waitErr := make(chan error, 1)
	go func() {
		u, err := table.Lock(waitCtx, dir)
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
