package gitwork

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureNewOrEstablishedWorkBranch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	source, remote := filepath.Join(root, "source"), filepath.Join(root, "remote.git")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, err := C(ctx, dir, args...)
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
		return out
	}
	runGit(source, "init", "-q", "-b", "master")
	runGit(source, "config", "user.name", "Test")
	runGit(source, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(source, "add", ".")
	runGit(source, "commit", "-qm", "base")
	runGit("", "clone", "--bare", source, remote)

	// Remote branch absent: caller may create a new branch regardless of established flag.
	absentWS := filepath.Join(root, "absent")
	runGit("", "clone", "-q", "--single-branch", "--depth=1", "-b", "master", remote, absentWS)
	for _, established := range []bool{false, true} {
		resumed, err := EnsureNewOrEstablishedWorkBranch(ctx, absentWS, "feature/missing", established, "")
		if err != nil || resumed {
			t.Fatalf("established=%t: got (%t, %v), want (false, nil)", established, resumed, err)
		}
	}

	// Publish a commit on feature/run-branch and advance master so the branch tip differs from base.
	publisher := filepath.Join(root, "publisher")
	runGit("", "clone", "-q", remote, publisher)
	runGit(publisher, "config", "user.name", "Test")
	runGit(publisher, "config", "user.email", "test@example.com")
	runGit(publisher, "checkout", "-q", "-b", "feature/run-branch")
	if err := os.WriteFile(filepath.Join(publisher, "work.txt"), []byte("step1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(publisher, "add", "work.txt")
	runGit(publisher, "commit", "-qm", "step1")
	pushedSHA := strings.TrimSpace(runGit(publisher, "rev-parse", "HEAD"))
	runGit(publisher, "push", "-q", "origin", "feature/run-branch")

	// Unestablished checkout must still refuse the remote branch.
	unestablishedWS := filepath.Join(root, "unestablished")
	runGit("", "clone", "-q", "--single-branch", "-b", "master", remote, unestablishedWS)
	if _, err := EnsureNewOrEstablishedWorkBranch(ctx, unestablishedWS, "feature/run-branch", false, pushedSHA); !errors.Is(err, ErrWorkBranchExists) {
		t.Fatalf("unestablished checkout error = %v, want ErrWorkBranchExists", err)
	}

	// Established checkout without recorded SHA (legacy runner) must fail closed.
	missingSHAWS := filepath.Join(root, "missing-sha")
	runGit("", "clone", "-q", "--single-branch", "-b", "master", remote, missingSHAWS)
	if _, err := EnsureNewOrEstablishedWorkBranch(ctx, missingSHAWS, "feature/run-branch", true, ""); !errors.Is(err, ErrWorkBranchExists) {
		t.Fatalf("empty expected SHA error = %v, want ErrWorkBranchExists", err)
	}

	// Diverged remote branch must fail closed without creating local ref or tracking ref.
	divergedWS := filepath.Join(root, "diverged")
	runGit("", "clone", "-q", "--single-branch", "-b", "master", remote, divergedWS)
	wrongSHA := strings.Repeat("a", 40)
	if _, err := EnsureNewOrEstablishedWorkBranch(ctx, divergedWS, "feature/run-branch", true, wrongSHA); !errors.Is(err, ErrWorkBranchDiverged) {
		t.Fatalf("diverged checkout error = %v, want ErrWorkBranchDiverged", err)
	}
	if _, ok := RevParse(ctx, divergedWS, "refs/heads/feature/run-branch"); ok {
		t.Fatal("diverged checkout created local branch")
	}
	if _, ok := RevParse(ctx, divergedWS, "refs/remotes/origin/feature/run-branch"); ok {
		t.Fatal("diverged checkout created remote-tracking ref")
	}

	// Matching established provenance on a shallow single-branch clone resumes cleanly with history and tracking.
	resumeWS := filepath.Join(root, "resume")
	runGit("", "clone", "-q", "--single-branch", "--depth=1", "-b", "master", remote, resumeWS)
	resumed, err := EnsureNewOrEstablishedWorkBranch(ctx, resumeWS, "feature/run-branch", true, pushedSHA)
	if err != nil || !resumed {
		t.Fatalf("matching checkout got (%t, %v), want (true, nil)", resumed, err)
	}
	if got := strings.TrimSpace(runGit(resumeWS, "branch", "--show-current")); got != "feature/run-branch" {
		t.Fatalf("branch = %q, want feature/run-branch", got)
	}
	if got, ok := RevParse(ctx, resumeWS, "HEAD"); !ok || got != pushedSHA {
		t.Fatalf("HEAD = %q (ok=%t), want %q", got, ok, pushedSHA)
	}
	if got, ok := RevParse(ctx, resumeWS, "refs/remotes/origin/feature/run-branch"); !ok || got != pushedSHA {
		t.Fatalf("tracking ref = %q (ok=%t), want %q", got, ok, pushedSHA)
	}
	if shallow, err := IsShallowRepository(ctx, resumeWS); err != nil || shallow {
		t.Fatalf("resumed branch should have full history: shallow=%t err=%v", shallow, err)
	}
	if spec := strings.TrimSpace(runGit(resumeWS, "config", "--get", "remote.origin.fetch")); spec != "+refs/heads/*:refs/remotes/origin/*" {
		t.Fatalf("fetch refspec = %q", spec)
	}
}
