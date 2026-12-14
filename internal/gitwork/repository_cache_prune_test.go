package gitwork

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/procwatch"
)

func TestPruneOnlyIdleOwnedRepositoryCaches(t *testing.T) {
	ctx, root, origin := t.Context(), t.TempDir(), t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	cacheTestCommit(t, origin, "file")
	clone := func(id string) string {
		t.Helper()
		dir := t.TempDir()
		if err := CloneFromRepositoryCache(ctx, root, id, "file://"+origin, "main", dir, CloneOptions{Shallow: true, SingleBranch: true}, procwatch.Options{}); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	work := clone("dev")
	head := cacheTestCommit(t, work, "not-pushed")
	dir := RepositoryCachePath(root, "dev")
	marker := filepath.Join(dir, cacheLeaseName)
	old := time.Now().Add(-48 * time.Hour)
	age := func() {
		t.Helper()
		if err := os.Chtimes(marker, old, old); err != nil {
			t.Fatal(err)
		}
	}
	scan := func(apply bool, count int) {
		t.Helper()
		got, err := PruneRepositoryCaches(ctx, root, 24*time.Hour, apply)
		if err != nil || len(got) != count {
			t.Fatalf("apply=%t, got %+v, want %d candidates, err=%v", apply, got, count, err)
		}
		if count > 0 {
			if got[0].RepositoryID != "dev" || got[0].Bytes <= 0 {
				t.Fatalf("invalid accounting: %+v", got)
			}
			t.Logf("apply=%t, candidates=%+v", apply, got)
		}
	}
	scan(true, 0)
	age()
	clone("dev") // Reuse renews the lease.
	scan(true, 0)
	age()
	unlock, err := lockRepositoryCache(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	func() { defer unlock(); scan(true, 0) }()
	custom := filepath.Join(dir, "user-owned.txt")
	if err := os.WriteFile(custom, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	scan(true, 0)
	if err := os.Remove(custom); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	scan(true, 0) // Unmarked legacy mirror.
	if err := os.Symlink(filepath.Join(work, "not-pushed"), marker); err != nil {
		t.Fatal(err)
	}
	scan(true, 0)
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, cacheLease(dir), 0600); err != nil {
		t.Fatal(err)
	}
	age()
	if err := os.Symlink(work, filepath.Join(root, "foreign.git")); err != nil {
		t.Fatal(err)
	}
	if _, err := PruneRepositoryCaches(ctx, root, time.Minute, true); err == nil {
		t.Fatal("accepted unsafe retention")
	}
	scan(false, 1)
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("preview removed a file")
	}
	scan(true, 1)
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache remains: %v", err)
	}
	if got := cacheTestGit(t, work, "rev-parse", "HEAD"); got != head {
		t.Fatal("unpublished branch lost")
	}
	cacheTestGit(t, work, "fsck", "--full")
	if _, err := os.Stat(filepath.Join(root, "foreign.git", "not-pushed")); err != nil {
		t.Fatal(err)
	}
	scan(true, 0)
	clone("dev") // A later checkout can always rebuild the mirror.
}

func TestCacheTargetUsesOnlyOldestSafeMirrors(t *testing.T) {
	root, origin := t.TempDir(), t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	cacheTestCommit(t, origin, "file")
	work := map[string]string{}
	now := time.Now()
	for i, id := range []string{"b", "a", "z", "hardlinked", "busy"} {
		work[id] = t.TempDir()
		if err := CloneFromRepositoryCache(ctx, root, id, "file://"+origin, "main", work[id], CloneOptions{Shallow: true, SingleBranch: true}, procwatch.Options{}); err != nil {
			t.Fatal(err)
		}
		age := now.Add(-time.Duration(i+2) * 24 * time.Hour)
		marker := filepath.Join(RepositoryCachePath(root, id), cacheLeaseName)
		if err := os.Chtimes(marker, age, age); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(RepositoryCachePath(root, "hardlinked"), "config"), filepath.Join(work["hardlinked"], "keep")); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockRepositoryCache(ctx, RepositoryCachePath(root, "busy"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := PruneRepositoryCachesToTarget(ctx, root, 24*time.Hour, true, 0); err == nil {
		t.Fatal("zero target would remove all eligible entries")
	}
	scan := func(apply bool, target int64, want string) {
		t.Helper()
		cs, err := PruneRepositoryCachesToTarget(ctx, root, 24*time.Hour, apply, target)
		if err != nil {
			t.Fatal(err)
		}
		var ids string
		for _, c := range cs {
			if c.AllocatedBytes <= 0 || c.Bytes <= 0 {
				t.Fatalf("invalid accounting: %+v", c)
			}
			ids += c.RepositoryID
		}
		t.Logf("apply=%t, target=%d, candidates=%+v", apply, target, cs)
		if ids != want {
			t.Fatalf("order %q, want %q", ids, want)
		}
	}
	scan(false, 1, "z")
	scan(true, 1, "z")
	scan(false, 1<<40, "ab")
	scan(true, 1<<40, "ab")
	scan(true, 1<<40, "")
	for _, id := range []string{"busy", "hardlinked"} {
		if _, err := os.Stat(RepositoryCachePath(root, id)); err != nil {
			t.Fatalf("protected %q: %v", id, err)
		}
	}
	for _, dir := range work {
		cacheTestGit(t, dir, "fsck", "--full")
	}
}
