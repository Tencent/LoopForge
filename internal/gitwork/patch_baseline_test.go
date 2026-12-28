package gitwork

// Regression cases adapted from #1920 to use the isolated checkout reader.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// baselineGit builds fixtures without the developer's global or system Git
// configuration, so signing or hooks on the host cannot break them.
func baselineGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func baselineRepo(t *testing.T) (string, func(string) string) {
	t.Helper()
	dir := t.TempDir()
	baselineGit(t, dir, "init", "-q", "-b", "main")
	baselineGit(t, dir, "config", "user.email", "test@example.com")
	baselineGit(t, dir, "config", "user.name", "Test")
	return dir, func(message string) string {
		baselineGit(t, dir, "commit", "-q", "--allow-empty", "-m", message)
		return baselineGit(t, dir, "rev-parse", "HEAD")
	}
}

type mergedFixture struct {
	dir, recorded, old, integrate, head string
}

// A work branch that merged an integration branch, in a checkout that also
// tracks many unrelated branches and an older ancestor.
func newMergedFixture(t *testing.T) mergedFixture {
	t.Helper()
	dir, commit := baselineRepo(t)
	f := mergedFixture{dir: dir}
	f.old = commit("old")
	f.recorded = commit("checkout")
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/old", f.old)
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/main", f.recorded)
	for i := 0; i < 6; i++ {
		baselineGit(t, dir, "checkout", "-q", "--detach", f.old)
		side := commit(fmt.Sprintf("side %d", i))
		baselineGit(t, dir, "update-ref", fmt.Sprintf("refs/remotes/origin/side-%02d", i), side)
	}
	baselineGit(t, dir, "checkout", "-q", "-b", "integrate", f.recorded)
	commit("integrate one")
	f.integrate = commit("integrate two")
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/integrate", f.integrate)
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/integrate-alias", f.integrate)
	baselineGit(t, dir, "checkout", "-q", "-b", "work", f.recorded)
	commit("issue fix")
	baselineGit(t, dir, "merge", "-q", "--no-edit", "integrate")
	f.head = baselineGit(t, dir, "rev-parse", "HEAD")
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/work", f.head)
	return f
}

func baselineInspection(t *testing.T, dir string) *workspaceInspection {
	t.Helper()
	w, err := openWorkspaceInspection(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.root.Close() })
	return w
}

func TestPatchInventoryIgnoresPartialPushAndUnrelatedRefs(t *testing.T) {
	dir := t.TempDir()
	cacheTestGit(t, dir, "init", "-q", "-b", "work")
	base := cacheTestCommit(t, dir, "base.go")
	cacheTestGit(t, dir, "update-ref", "refs/remotes/origin/main", base)
	if err := RecordBaseline(dir, "main"); err != nil {
		t.Fatal(err)
	}
	first := cacheTestCommit(t, dir, "first.go")
	head := cacheTestCommit(t, dir, "second.go")
	repo := domain.RepositoryContext{BaseBranch: "main", IntegrateBranch: "rc", WorkBranch: "work"}
	inventory := func(repo domain.RepositoryContext) string {
		t.Helper()
		got, err := PatchInventoryForRepository(t.Context(), dir, repo)
		if err != nil || !strings.Contains(string(got), "first.go") || !strings.Contains(string(got), "second.go") {
			t.Fatalf("incomplete inventory %q: %v", got, err)
		}
		return string(got)
	}
	want := inventory(repo)
	for _, ref := range []struct{ name, sha string }{
		{"work", first}, {"work", head}, {"unrelated", first}, {"rc/topic", first}, {"main-copy", first},
	} {
		cacheTestGit(t, dir, "update-ref", "refs/remotes/origin/"+ref.name, ref.sha)
		if got := inventory(repo); got != want {
			t.Fatalf("inventory changed with origin/%s: %s", ref.name, got)
		}
	}
	cacheTestGit(t, dir, "update-ref", "refs/remotes/origin/work", first)
	for _, name := range []string{"work", "work~1", "*", "--all", "work\nmain", "HEAD", ""} {
		if got := inventory(domain.RepositoryContext{BaseBranch: name, WorkBranch: "work"}); got != want {
			t.Fatalf("unexpected inventory with base %q: %s", name, got)
		}
	}
	if got, err := PatchInventory(dir); err != nil || string(got) != want {
		t.Fatalf("no branch metadata: %s %v", got, err)
	}
}

func TestPatchBaselineUsesOnlyIntegratedUpstream(t *testing.T) {
	t.Parallel()
	f := newMergedFixture(t)
	w := baselineInspection(t, f.dir)
	want := func(target domain.RepositoryContext, expected string) {
		t.Helper()
		if got := w.patchBaseline(f.recorded, target); got != expected {
			t.Fatalf("upstream %+v: got %s, want %s", target, got, expected)
		}
	}
	target := domain.RepositoryContext{BaseBranch: "main", IntegrateBranch: "integrate", WorkBranch: "work"}
	want(target, f.integrate)
	want(domain.RepositoryContext{DefaultBranch: "integrate"}, f.integrate)
	want(domain.RepositoryContext{BaseBranch: "integrate", WorkBranch: "Integrate"}, f.integrate)
	want(domain.RepositoryContext{BaseBranch: "integrate", IntegrateBranch: "integrate"}, f.integrate)
	want(domain.RepositoryContext{BaseBranch: "main"}, f.recorded)
	want(domain.RepositoryContext{BaseBranch: "missing"}, f.recorded)
	want(domain.RepositoryContext{BaseBranch: "side-01"}, f.recorded)
	want(domain.RepositoryContext{BaseBranch: "old"}, f.recorded)
	want(domain.RepositoryContext{BaseBranch: "work"}, f.recorded)
	if got := w.patchBaseline(f.head, target); got != f.head {
		t.Fatalf("HEAD should keep the checkout baseline: %s", got)
	}
	baselineGit(t, f.dir, "update-ref", "refs/remotes/origin/integrate", f.head)
	want(target, f.recorded)
}

func traceInventoryGit(t *testing.T) func() string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "args")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$@\" >> %q\nexec %q \"$@\"\n", log, real)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string {
		t.Helper()
		args, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return string(args)
	}
}

func TestPatchBaselineDoesNotListRefs(t *testing.T) {
	f := newMergedFixture(t)
	log := traceInventoryGit(t)
	got := baselineInspection(t, f.dir).patchBaseline(f.recorded, domain.RepositoryContext{BaseBranch: "main", IntegrateBranch: "integrate"})
	if got != f.integrate {
		t.Fatalf("wrong baseline %s", got)
	}
	if args := log(); strings.Contains(args, "for-each-ref") || strings.Contains(args, "--remotes") || strings.Count(args, "--hash\n") > 2 {
		t.Fatalf("unbounded ref lookup: %s", args)
	}
}

func TestPatchWorkspaceWaitHonorsCancellationAndReleasesEntry(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockPatchWorkspace(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		release, err := lockPatchWorkspace(ctx, dir)
		if release != nil {
			release()
		}
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("canceled wait=%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("canceled waiter did not exit")
	}
	unlock()
	patchWorkspaceLocks.mu.Lock()
	defer patchWorkspaceLocks.mu.Unlock()
	if _, ok := patchWorkspaceLocks.entries[workspaceLockKey(dir)]; ok {
		t.Error("unused patch lock retained")
	}
}

func TestPatchWorkspaceAliasesDoNotRaceOnIndex(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	alias := filepath.Join(root, "alias")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(work, alias); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockPatchWorkspace(t.Context(), work)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
	defer cancel()
	release, err := lockPatchWorkspace(ctx, alias)
	if release != nil {
		release()
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("duplicate writer acquired the same index through an alias: %v", err)
	}
}
