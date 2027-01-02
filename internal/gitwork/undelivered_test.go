package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func undeliveredFixture(t *testing.T) (remote, work string) {
	t.Helper()
	tmp := t.TempDir()
	remote = filepath.Join(tmp, "remote.git")
	work = filepath.Join(tmp, "work")
	for _, dir := range []string{remote, work} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGitTestCmd(t, remote, "init", "--bare", "-b", "main")
	runGitTestCmd(t, work, "init", "-b", "main")
	runGitTestCmd(t, work, "remote", "add", "origin", remote)
	writeUndeliveredFile(t, work, "src/app.js", "export const a = 1\n")
	runGitTestCmd(t, work, "add", ".")
	runGitTestCmd(t, work, "commit", "-m", "init")
	runGitTestCmd(t, work, "push", "-u", "origin", "main")
	return remote, work
}

func writeUndeliveredFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func undeliveredStatuses(work UndeliveredWork) map[string]string {
	out := map[string]string{}
	for _, f := range work.Files {
		out[f.Path] = f.Status
	}
	return out
}

func TestDetectUndeliveredWorkCleanCheckout(t *testing.T) {
	_, work := undeliveredFixture(t)
	got, err := DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Empty() || len(got.Diff) != 0 {
		t.Fatalf("clean pushed checkout reported %+v", got)
	}
}

func TestDetectUndeliveredWorkUncommittedChangesApplyToFreshClone(t *testing.T) {
	remote, work := undeliveredFixture(t)
	writeUndeliveredFile(t, work, "src/app.js", "export const a = 2\n")
	writeUndeliveredFile(t, work, "src/new.js", "export const b = 1\n")
	writeUndeliveredFile(t, work, ".agentflow/result.md", "LOOP report\n")
	writeUndeliveredFile(t, work, "node_modules/x/index.js", "dep\n")
	writeUndeliveredFile(t, work, ".env", "TOKEN=secret\n")

	got, err := DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	statuses := undeliveredStatuses(got)
	if len(statuses) != 2 || statuses["src/app.js"] != "M" || statuses["src/new.js"] != "A" {
		t.Fatalf("files = %+v, want modified app.js and added new.js only", got.Files)
	}
	if got.UnpushedCommits != 0 {
		t.Fatalf("unpushed = %d, want 0", got.UnpushedCommits)
	}
	if strings.Contains(string(got.Diff), "secret") || strings.Contains(string(got.Diff), "LOOP report") {
		t.Fatalf("diff leaked excluded files:\n%s", got.Diff)
	}

	clone := filepath.Join(t.TempDir(), "clone")
	runGitTestCmd(t, filepath.Dir(clone), "clone", remote, clone)
	patch := filepath.Join(t.TempDir(), "undelivered.patch")
	if err := os.WriteFile(patch, got.Diff, 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, clone, "apply", patch)
	for rel, want := range map[string]string{"src/app.js": "export const a = 2\n", "src/new.js": "export const b = 1\n"} {
		if raw, err := os.ReadFile(filepath.Join(clone, rel)); err != nil || string(raw) != want {
			t.Fatalf("%s after apply = %q, %v; want %q", rel, raw, err, want)
		}
	}
}

func TestDetectUndeliveredWorkUnpushedCommits(t *testing.T) {
	_, work := undeliveredFixture(t)
	runGitTestCmd(t, work, "checkout", "-b", "agentflow/issue-7")
	writeUndeliveredFile(t, work, "src/app.js", "export const a = 3\n")
	runGitTestCmd(t, work, "commit", "-am", "local only")
	writeUndeliveredFile(t, work, "src/later.js", "later\n")

	got, err := DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if got.UnpushedCommits != 1 {
		t.Fatalf("unpushed = %d, want 1", got.UnpushedCommits)
	}
	statuses := undeliveredStatuses(got)
	if statuses["src/app.js"] != "M" || statuses["src/later.js"] != "A" {
		t.Fatalf("files = %+v, want committed and uncommitted work", got.Files)
	}

	runGitTestCmd(t, work, "add", ".")
	runGitTestCmd(t, work, "commit", "-m", "rest")
	runGitTestCmd(t, work, "push", "-u", "origin", "agentflow/issue-7")
	got, err = DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Empty() {
		t.Fatalf("pushed work branch still reported %+v", got)
	}
}

func TestDetectUndeliveredWorkAfterMergingNewerRemoteAppliesToFreshClone(t *testing.T) {
	remote, work := undeliveredFixture(t)
	runGitTestCmd(t, work, "checkout", "-b", "agentflow/issue-8")
	writeUndeliveredFile(t, work, "src/app.js", "export const a = 4\n")
	runGitTestCmd(t, work, "commit", "-am", "local only")

	upstream := filepath.Join(t.TempDir(), "upstream")
	runGitTestCmd(t, filepath.Dir(upstream), "clone", remote, upstream)
	writeUndeliveredFile(t, upstream, "src/pushed.js", "export const p = 1\n")
	runGitTestCmd(t, upstream, "add", ".")
	runGitTestCmd(t, upstream, "commit", "-m", "remote moved on")
	runGitTestCmd(t, upstream, "push", "origin", "main")
	runGitTestCmd(t, work, "fetch", "origin")
	runGitTestCmd(t, work, "merge", "--no-edit", "origin/main")

	got, err := DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if statuses := undeliveredStatuses(got); len(statuses) != 1 || statuses["src/app.js"] != "M" {
		t.Fatalf("files = %+v, want only the local app.js change", got.Files)
	}

	clone := filepath.Join(t.TempDir(), "clone")
	runGitTestCmd(t, filepath.Dir(clone), "clone", remote, clone)
	patch := filepath.Join(t.TempDir(), "undelivered.patch")
	if err := os.WriteFile(patch, got.Diff, 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, clone, "apply", "--check", patch)
}

// The work branch was pushed, then both it and main moved on remotely. A
// local commit merged with the newer main leaves two boundaries that share
// only the old fork point; the patch is cut against one of them instead, and
// names it so a checkout of that commit takes the patch.
func TestDetectUndeliveredWorkAfterBothRemoteBranchesMovedNamesItsBase(t *testing.T) {
	remote, work := undeliveredFixture(t)
	runGitTestCmd(t, work, "checkout", "-b", "agentflow/issue-9")
	writeUndeliveredFile(t, work, "src/branch.js", "export const w = 1\n")
	runGitTestCmd(t, work, "add", ".")
	runGitTestCmd(t, work, "commit", "-m", "pushed work")
	runGitTestCmd(t, work, "push", "-u", "origin", "agentflow/issue-9")

	upstream := filepath.Join(t.TempDir(), "upstream")
	runGitTestCmd(t, filepath.Dir(upstream), "clone", remote, upstream)
	writeUndeliveredFile(t, upstream, "src/main-new.js", "export const m = 1\n")
	runGitTestCmd(t, upstream, "add", ".")
	runGitTestCmd(t, upstream, "commit", "-m", "main moved on")
	runGitTestCmd(t, upstream, "push", "origin", "main")
	runGitTestCmd(t, upstream, "checkout", "-b", "agentflow/issue-9", "origin/agentflow/issue-9")
	writeUndeliveredFile(t, upstream, "src/branch-new.js", "export const w2 = 1\n")
	runGitTestCmd(t, upstream, "add", ".")
	runGitTestCmd(t, upstream, "commit", "-m", "work branch moved on")
	runGitTestCmd(t, upstream, "push", "origin", "agentflow/issue-9")

	pushedWork := strings.TrimSpace(runGitTestCmd(t, work, "rev-parse", "HEAD"))
	writeUndeliveredFile(t, work, "src/app.js", "export const a = 9\n")
	runGitTestCmd(t, work, "commit", "-am", "local only")
	runGitTestCmd(t, work, "fetch", "origin")
	runGitTestCmd(t, work, "merge", "--no-edit", "origin/main")

	got, err := DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if got.BaseCommit != pushedWork || got.Base != pushedWork || got.BaseRef != "origin/agentflow/issue-9" {
		t.Fatalf("base = %q / %q on %q, want the pushed work commit %s on its upstream", got.Base, got.BaseCommit, got.BaseRef, pushedWork)
	}
	if statuses := undeliveredStatuses(got); statuses["src/branch.js"] != "" || statuses["src/app.js"] != "M" {
		t.Fatalf("files = %+v, the pushed work branch file must not be in the patch", got.Files)
	}

	clone := filepath.Join(t.TempDir(), "clone")
	runGitTestCmd(t, filepath.Dir(clone), "clone", remote, clone)
	runGitTestCmd(t, clone, "checkout", "--detach", got.BaseCommit)
	patch := filepath.Join(t.TempDir(), "undelivered.patch")
	if err := os.WriteFile(patch, got.Diff, 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, clone, "apply", "--check", patch)
}

func TestDetectUndeliveredWorkWithoutRemoteHistory(t *testing.T) {
	work := t.TempDir()
	runGitTestCmd(t, work, "init", "-b", "main")
	writeUndeliveredFile(t, work, "main.go", "package main\n")
	got, err := DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if statuses := undeliveredStatuses(got); statuses["main.go"] != "A" {
		t.Fatalf("unborn checkout files = %+v", got.Files)
	}

	runGitTestCmd(t, work, "add", ".")
	runGitTestCmd(t, work, "commit", "-m", "local root")
	got, err = DetectUndeliveredWork(work)
	if err != nil {
		t.Fatal(err)
	}
	if got.UnpushedCommits != 1 || undeliveredStatuses(got)["main.go"] != "A" {
		t.Fatalf("local-only history = %+v", got)
	}
}

func TestDetectUndeliveredWorkSkipsNonCheckout(t *testing.T) {
	dir := t.TempDir()
	writeUndeliveredFile(t, dir, "notes.txt", "x\n")
	got, err := DetectUndeliveredWork(dir)
	if err != nil || !got.Empty() {
		t.Fatalf("non-checkout = %+v, %v", got, err)
	}
}

func TestDetectUndeliveredWorkBoundedWhenPublished(t *testing.T) {
	_, work := undeliveredFixture(t)
	log := traceInventoryGit(t)
	for _, tracking := range []bool{true, false} {
		if !tracking {
			runGitTestCmd(t, work, "branch", "--unset-upstream")
		}
		writeUndeliveredFile(t, work, "src/dirty.go", "pending\n")
		got, err := DetectUndeliveredWork(work)
		if err != nil || got.UnpushedCommits != 0 || got.BaseRef != "origin/main" || !strings.Contains(string(got.Diff), "src/dirty.go") {
			t.Fatalf("tracking %v: lost pending edits: %+v %v", tracking, got, err)
		}
	}
	if args := log(); strings.Contains(args, "for-each-ref") || strings.Contains(args, "--remotes") {
		t.Fatalf("unnecessary ref listing after push: %s", args)
	}
}

func TestDetectUndeliveredWorkLocalUpstreamAndAlternateRemote(t *testing.T) {
	_, work := undeliveredFixture(t)
	runGitTestCmd(t, work, "checkout", "-b", "work")
	cacheTestCommit(t, work, "one.go")
	cacheTestCommit(t, work, "two.go")
	runGitTestCmd(t, work, "branch", "local-copy")
	runGitTestCmd(t, work, "branch", "--set-upstream-to=local-copy")
	log := traceInventoryGit(t)
	got, err := DetectUndeliveredWork(work)
	if err != nil || got.UnpushedCommits != 2 || got.BaseRef != "origin/main" ||
		!strings.Contains(string(got.Diff), "one.go") || !strings.Contains(string(got.Diff), "two.go") {
		t.Fatalf("a local upstream hid the unpublished commits: %+v %v", got, err)
	}
	if args := log(); strings.Count(args, "--remotes\n") != 1 {
		t.Fatalf("expected one walk for unpublished work: %s", args)
	}
	// Even without a matching upstream the same commits may be published
	// under a different name. Use the full lookup for that case.
	runGitTestCmd(t, work, "push", "origin", "HEAD:refs/heads/other")
	got, err = DetectUndeliveredWork(work)
	if err != nil || !got.Empty() {
		t.Fatalf("already published work reported as missing: %+v %v", got, err)
	}
	writeUndeliveredFile(t, work, "src/last.go", "unsaved\n")
	got, err = DetectUndeliveredWork(work)
	if err != nil || got.UnpushedCommits != 0 || got.BaseRef != "origin/other" || !strings.Contains(string(got.Diff), "last.go") {
		t.Fatalf("alternate delivery branch not found: %+v %v", got, err)
	}
}
