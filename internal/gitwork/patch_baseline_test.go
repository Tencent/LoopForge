package gitwork

// Regression cases adapted from #1920 to use the isolated checkout reader.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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
	sides                               []string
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
		f.sides = append(f.sides, side)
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

func (f mergedFixture) checkCandidates(t *testing.T, got []string) {
	t.Helper()
	found := false
	for _, sha := range got {
		for _, side := range f.sides {
			if sha == side {
				t.Fatalf("candidates %v include unmerged side tip %s", got, side)
			}
		}
		if sha == f.head {
			t.Fatalf("candidates %v include HEAD", got)
		}
		found = found || sha == f.integrate
	}
	if !found {
		t.Fatalf("candidates %v miss the merged integrate tip %s", got, f.integrate)
	}
}

// Only the tips HEAD gained since the recorded checkout are offered, and the
// nearest of them still wins after a merge.
func TestPatchBaselineCandidatesSkipUnrelatedAndOlderRefs(t *testing.T) {
	t.Parallel()
	f := newMergedFixture(t)

	got := baselineInspection(t, f.dir).patchBaselineCandidates(f.head, f.recorded, true)
	f.checkCandidates(t, got)
	if exec.Command("git", "-C", f.dir, "for-each-ref", "--merged=HEAD", "--no-merged=HEAD").Run() == nil &&
		!reflect.DeepEqual(got, []string{f.integrate}) {
		t.Fatalf("candidates = %v, want only the merged integrate tip %s", got, f.integrate)
	}
	if nearest := baselineInspection(t, f.dir).nearestPatchBaseline(f.recorded); nearest != f.integrate {
		t.Fatalf("nearest baseline = %s, want integrate tip %s", nearest, f.integrate)
	}

	unresolved := strings.Repeat("0", 40)
	got = baselineInspection(t, f.dir).patchBaselineCandidates(f.head, unresolved, false)
	f.checkCandidates(t, got)
	if want := []string{f.integrate, f.recorded, f.old}; !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates without a recorded baseline = %v, want %v", got, want)
	}
	if nearest := baselineInspection(t, f.dir).nearestPatchBaseline(unresolved); nearest != f.integrate {
		t.Fatalf("nearest baseline without a recorded baseline = %s, want %s", nearest, f.integrate)
	}
}

// Git releases that reject the combined filters, or --merged altogether, get
// the same baseline through the fallback queries.
func TestNearestPatchBaselineFallsBackForOlderGit(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	f := newMergedFixture(t)
	for _, mode := range []string{"combined", "merged"} {
		t.Run(mode, func(t *testing.T) {
			bin := t.TempDir()
			script := fmt.Sprintf(`#!/bin/sh
merged=0
nomerged=0
for arg in "$@"; do
	case "$arg" in
	--merged=*) merged=1 ;;
	--no-merged=*) nomerged=1 ;;
	esac
done
if [ %q = combined ] && [ $merged = 1 ] && [ $nomerged = 1 ]; then echo "unsupported" >&2; exit 129; fi
if [ %q = merged ] && [ $merged = 1 ]; then echo "unsupported" >&2; exit 129; fi
exec %q "$@"
`, mode, mode, realGit)
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			f.checkCandidates(t, baselineInspection(t, f.dir).patchBaselineCandidates(f.head, f.recorded, true))
			if nearest := baselineInspection(t, f.dir).nearestPatchBaseline(f.recorded); nearest != f.integrate {
				t.Fatalf("nearest baseline = %s, want integrate tip %s", nearest, f.integrate)
			}
		})
	}
}

// The remote default branch pointer is not a candidate of its own, so a tie
// is broken by branch name as for any other ref.
func TestPatchBaselineCandidatesSkipSymbolicOriginHead(t *testing.T) {
	t.Parallel()
	dir, commit := baselineRepo(t)
	recorded := commit("checkout")
	baselineGit(t, dir, "checkout", "-q", "-b", "a")
	a := commit("a")
	baselineGit(t, dir, "checkout", "-q", "-b", "b", recorded)
	b := commit("b")
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/a", a)
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/b", b)
	baselineGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/b")
	baselineGit(t, dir, "checkout", "-q", "-b", "work", a)
	baselineGit(t, dir, "merge", "-q", "--no-edit", "b")
	head := baselineGit(t, dir, "rev-parse", "HEAD")

	if got := baselineInspection(t, dir).patchBaselineCandidates(head, recorded, true); !reflect.DeepEqual(got, []string{a, b}) {
		t.Fatalf("candidates = %v, want origin/a then origin/b", got)
	}
	if got := baselineInspection(t, dir).nearestPatchBaseline(recorded); got != a {
		t.Fatalf("nearest baseline = %s, want origin/a %s on a tie", got, a)
	}
}

// A branch tip the work has not merged never becomes the baseline, and with
// no nearer upstream the recorded checkout is kept.
func TestNearestPatchBaselineKeepsRecordedWithoutNearerUpstream(t *testing.T) {
	t.Parallel()
	dir, commit := baselineRepo(t)
	recorded := commit("checkout")
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/main", recorded)
	baselineGit(t, dir, "checkout", "-q", "-b", "ahead")
	baselineGit(t, dir, "update-ref", "refs/remotes/origin/ahead", commit("unmerged upstream"))
	baselineGit(t, dir, "checkout", "-q", "-b", "work", recorded)
	head := commit("issue fix")

	for _, sha := range baselineInspection(t, dir).patchBaselineCandidates(head, recorded, true) {
		if sha != recorded {
			t.Fatalf("unexpected candidate %s", sha)
		}
	}
	if got := baselineInspection(t, dir).nearestPatchBaseline(recorded); got != recorded {
		t.Fatalf("nearest baseline = %s, want recorded %s", got, recorded)
	}
	if got := baselineInspection(t, dir).nearestPatchBaseline(head); got != head {
		t.Fatalf("nearest baseline at HEAD = %s, want HEAD %s", got, head)
	}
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

func TestPatchBaselineDropsDominatedTipsAndKeepsLocalChanges(t *testing.T) {
	dir := t.TempDir()
	cacheTestGit(t, dir, "init", "-q", "-b", "work")
	base := cacheTestCommit(t, dir, "base")
	if err := os.WriteFile(BaselinePath(dir), []byte(base), 0600); err != nil {
		t.Fatal(err)
	}
	var earlier []string
	for i := 0; i < 4; i++ {
		sha := cacheTestCommit(t, dir, fmt.Sprintf("merged-%d", i))
		cacheTestGit(t, dir, "update-ref", fmt.Sprintf("refs/remotes/origin/tip-%d", i), sha)
		earlier = append(earlier, sha)
	}
	last := earlier[len(earlier)-1]
	cacheTestGit(t, dir, "update-ref", "refs/remotes/origin/also-merged", last)
	head := cacheTestCommit(t, dir, "local")
	cacheTestGit(t, dir, "update-ref", "refs/remotes/origin/pushed-work", head)
	w := baselineInspection(t, dir)
	if got := w.independentPatchTips(earlier); !reflect.DeepEqual(got, []string{last}) {
		t.Fatalf("undominated tips = %v", got)
	}
	if got := w.nearestPatchBaseline(base); got != last {
		t.Fatalf("nearest %s want %s", got, last)
	}
	inv, err := PatchInventory(dir)
	if err != nil || !strings.Contains(string(inv), "local") || strings.Contains(string(inv), "merged-") {
		t.Fatalf("inventory %s %v", inv, err)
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
