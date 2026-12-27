package gitwork

import (
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"agentflow/internal/procwatch"
)

func cacheObjectBytes(t *testing.T, dir string) (size, allocated int64) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(dir, "objects"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		allocated += int64(info.Sys().(*syscall.Stat_t).Blocks) * 512
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return size, allocated
}

func TestRepositoryCacheShallowScopeAndPromotion(t *testing.T) {
	origin, root, ctx := t.TempDir(), t.TempDir(), t.Context()
	remote := "file://" + origin
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	// Deterministic, poorly compressible historical and unrelated payloads.
	random := rand.NewChaCha8([32]byte{42})
	addBlob := func(name string) {
		data := make([]byte, 2<<20)
		random.Read(data)
		if err := os.WriteFile(filepath.Join(origin, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
		cacheTestGit(t, origin, "add", name)
		cacheTestGit(t, origin, "commit", "-q", "-m", name)
	}
	addBlob("old.bin")
	cacheTestGit(t, origin, "rm", "-q", "old.bin")
	head := cacheTestCommit(t, origin, "current.txt")
	cacheTestGit(t, origin, "checkout", "-q", "-b", "unused")
	addBlob("unused.bin")
	cacheTestGit(t, origin, "tag", "other-release")
	cacheTestGit(t, origin, "checkout", "-q", "main")

	clone := func(shallow bool) string {
		t.Helper()
		dir := t.TempDir()
		if err := CloneFromRepositoryCache(ctx, root, "repo", remote, "main", dir, CloneOptions{Shallow: shallow, SingleBranch: true}, procwatch.Options{}); err != nil {
			t.Fatal(err)
		}
		if got := cacheTestGit(t, dir, "rev-parse", "HEAD"); got != head {
			t.Fatalf("workspace has commit %s instead of %s", got, head)
		}
		return dir
	}
	cache := RepositoryCachePath(root, "repo")
	first := clone(true)
	size, blocks := cacheObjectBytes(t, cache)
	if refs := cacheTestGit(t, cache, "--git-dir=.", "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main" {
		t.Fatalf("cache includes unrelated refs: %s", refs)
	}
	if n := cacheTestGit(t, cache, "--git-dir=.", "rev-list", "--count", "HEAD"); n != "1" {
		t.Fatalf("shallow cache contains %s commits", n)
	}
	// A later request must be able to recover ancestry while leaving the
	// original workspace, including any unpublished work, fully independent.
	local := cacheTestCommit(t, first, "unpublished.txt")
	full := clone(false)
	fullSize, fullBlocks := cacheObjectBytes(t, cache)
	t.Logf("bare cache objects, same fixture: full %d bytes (%d allocated), depth one %d bytes (%d allocated)", fullSize, fullBlocks, size, blocks)
	if fullSize < 4<<20 || size >= 1<<20 {
		t.Fatalf("cold shallow cache retained an unrelated blob: full=%d shallow=%d", fullSize, size)
	}
	if n := cacheTestGit(t, full, "rev-list", "--count", "HEAD"); n != "2" {
		t.Fatalf("promoted checkout missing history: %s", n)
	}
	if got := cacheTestGit(t, first, "rev-parse", "HEAD"); got != local {
		t.Fatalf("unpublished commit changed on cache replacement: %s", got)
	}
	if _, err := os.Stat(filepath.Join(first, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
		t.Fatalf("shallow checkout depends on host cache: %v", err)
	}
	cacheTestGit(t, first, "fsck", "--full")
	cacheTestGit(t, first, "fetch", "--unshallow", "origin")
	if n := cacheTestGit(t, first, "rev-list", "--count", "HEAD"); n != "3" {
		t.Fatalf("shallow checkout failed to recover ancestry: %s", n)
	}
}

func TestRepositoryCacheShallowRefresh(t *testing.T) {
	origin, root := t.TempDir(), t.TempDir()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	main := cacheTestCommit(t, origin, "initial.txt")
	cacheTestGit(t, origin, "checkout", "-q", "-b", "other")
	cacheTestCommit(t, origin, "other.txt")
	cacheTestGit(t, origin, "checkout", "-q", "main")
	remote := "file://" + origin
	clone := func(branch string) (string, error) {
		dir := t.TempDir()
		return dir, CloneFromRepositoryCache(t.Context(), root, "repo", remote, branch, dir, CloneOptions{Shallow: true}, procwatch.Options{})
	}
	check := func(branch, commit string) string {
		t.Helper()
		dir, err := clone(branch)
		if err != nil {
			t.Fatal(err)
		}
		if got := cacheTestGit(t, dir, "rev-parse", "HEAD"); got != commit {
			t.Fatalf("stale %s tip: %s want %s", branch, got, commit)
		}
		if n := cacheTestGit(t, dir, "rev-list", "--count", "HEAD"); n != "1" {
			t.Fatalf("shallow checkout has %s commits", n)
		}
		return dir
	}
	// Runners use Shallow without an explicit SingleBranch flag.
	check("main", main)
	cacheTestGit(t, origin, "checkout", "-q", "other")
	updated := cacheTestCommit(t, origin, "update.txt")
	cacheTestGit(t, origin, "checkout", "-q", "main")
	other := check("other", updated)
	if refs := cacheTestGit(t, other, "show-ref"); strings.Contains(refs, "refs/remotes/origin/HEAD") {
		t.Fatalf("fabricated origin/HEAD when cloning nondefault branch: %s", refs)
	}
	cacheTestGit(t, origin, "checkout", "-q", "other")
	updated = cacheTestCommit(t, origin, "latest.txt")
	cacheTestGit(t, origin, "tag", "release")
	dir := check("other", updated)
	if got := cacheTestGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD"); got != "refs/remotes/origin/other" {
		t.Fatalf("new default not reflected: %s", got)
	}
	// Reproduce clients which omit the symbolic ref after a single-branch clone.
	cacheTestGit(t, dir, "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
	if err := alignShallowOriginHEAD(t.Context(), RepositoryCachePath(root, "repo"), dir, "other"); err != nil {
		t.Fatal(err)
	}
	if got := cacheTestGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD"); got != "refs/remotes/origin/other" {
		t.Fatalf("repaired HEAD: %s", got)
	}
	if got := cacheTestGit(t, dir, "tag"); got != "release" {
		t.Fatalf("missing new tag: %s", got)
	}
	cache := RepositoryCachePath(root, "repo")
	before, err := os.Stat(cache)
	if err != nil {
		t.Fatal(err)
	}
	cacheTestGit(t, origin, "tag", "-d", "release")
	cacheTestGit(t, origin, "tag", "-a", "new-tag", "-m", "new tag")
	if got := cacheTestGit(t, check("other", updated), "tag"); got != "new-tag" {
		t.Fatalf("stale or missing tag: %s", got)
	}
	after, err := os.Stat(cache)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("tag changes replaced a warm cache: %v", err)
	}
	cacheTestGit(t, origin, "checkout", "-q", "main")
	cacheTestGit(t, origin, "branch", "-D", "other")
	if _, err := clone("other"); err == nil {
		t.Fatal("served a deleted branch from the shallow cache")
	}
	check("main", main)
}

func TestRepositoryCacheShallowUnsupported(t *testing.T) {
	origin, root := t.TempDir(), t.TempDir()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	cacheTestCommit(t, origin, "first")
	cacheTestCommit(t, origin, "last")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	marker := filepath.Join(bin, "unsupported")
	// Only the remote transport rejects depth. The local transport from
	// the full bare cache can still build a depth-one working tree.
	script := `#!/bin/sh
case "$*" in
  *"clone --bare "*"--depth=1"*) touch "$CACHE_TEST_MARKER"; echo 'fatal: dumb http transport does not support shallow capabilities' >&2; exit 128 ;;
esac
exec "$CACHE_TEST_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CACHE_TEST_MARKER", marker)
	t.Setenv("CACHE_TEST_GIT", real)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	if err := CloneFromRepositoryCache(t.Context(), root, "repo", "file://"+origin, "main", dir, CloneOptions{Shallow: true}, procwatch.Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("remote shallow clone was not attempted")
	}
	if n := cacheTestGit(t, RepositoryCachePath(root, "repo"), "--git-dir=.", "rev-list", "--count", "HEAD"); n != "2" {
		t.Fatalf("cache history after fallback: %s", n)
	}
	if n := cacheTestGit(t, dir, "rev-list", "--count", "HEAD"); n != "1" {
		t.Fatalf("workspace history after fallback: %s", n)
	}
}

// A first checkout should spend the shared clone budget on the transfer.
// Once the cache exists we must still verify its origin before every fetch.
func TestRepositoryCacheColdStartSkipsOnlyMissingConfig(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	origin, root := t.TempDir(), t.TempDir()
	cacheTestGit(t, origin, "init", "-q", "-b", "main")
	cacheTestCommit(t, origin, "one")
	bin, calls := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	script := `#!/bin/sh
case "$*" in
  *"config --local --get remote.origin.url"*) echo probe >> "$LF_PROBES" ;;
esac
exec "$LF_REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LF_PROBES", calls)
	t.Setenv("LF_REAL_GIT", git)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for i := range 2 {
		err := CloneFromRepositoryCache(t.Context(), root, "app", "file://"+origin, "main", t.TempDir(), CloneOptions{}, procwatch.Options{})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(calls)
		if i == 0 && !os.IsNotExist(err) {
			t.Fatalf("cold config probes %q, %v", data, err)
		}
		if i == 1 && (err != nil || string(data) != "probe\n") {
			t.Fatalf("warm config probes %q, %v", data, err)
		}
	}
}
