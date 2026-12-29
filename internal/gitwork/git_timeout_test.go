package gitwork

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGitNetworkErrorClassification(t *testing.T) {
	for _, err := range []error{
		context.DeadlineExceeded,
		errors.New("fatal: unable to access: Failed to connect to git.example.org port 443: Connection timed out"),
		errors.New("ssh_exchange_identification: read: Connection reset by peer"),
	} {
		if !isGitNetworkError(err) {
			t.Errorf("%q was not classified as network error", err)
		}
	}
	for _, err := range []error{errors.New("Authentication failed"), errors.New("non-fast-forward")} {
		if isGitNetworkError(err) {
			t.Errorf("%q was incorrectly classified as network error", err)
		}
	}
}

func TestWithGitNetworkTimeoutPreservesShorterDeadline(t *testing.T) {
	short, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	got, stop := withGitNetworkTimeout(short, []string{"push", "origin"})
	defer stop()
	deadline, ok := got.Deadline()
	if !ok || time.Until(deadline) > 100*time.Millisecond {
		t.Fatal("short caller deadline was not preserved")
	}
}

func TestGitDiagnosticIsBoundedAndRedacted(t *testing.T) {
	dir := t.TempDir()
	os.Setenv(GitNetworkTimeoutEnv, "1s")
	defer os.Unsetenv(GitNetworkTimeoutEnv)
	recordGitDiagnostic(dir, []string{"push", "https://user:secret@git.example.org/team/repo"}, context.Background(), time.Now().Add(-time.Second), "Authorization: Bearer secret\n"+strings.Repeat("x", 9000), errors.New("exit status 7"))
	b, err := os.ReadFile(filepath.Join(dir, gitDiagnosticFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > gitDiagnosticMax || !strings.Contains(string(b), "[truncated]") || strings.Contains(string(b), "secret") {
		t.Fatalf("unsafe diagnostic: %q", b)
	}
	if !strings.Contains(string(b), "git.example.org") {
		t.Fatalf("missing host: %s", b)
	}
}

func TestCanceledIsNotRetryable(t *testing.T) {
	if isGitNetworkError(context.Canceled) {
		t.Fatal("user cancellation must not be retried")
	}
}

func TestRunPushFakeGitTimesOut(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "git")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'connecting' >&2\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)
	os.Setenv(GitNetworkTimeoutEnv, "100ms")
	defer os.Unsetenv(GitNetworkTimeoutEnv)
	start := time.Now()
	out, err := Run(context.Background(), dir, "push", "origin", "HEAD:refs/heads/test")
	if !errors.Is(err, context.DeadlineExceeded) || !isGitNetworkError(err) || time.Since(start) > 2*time.Second || !strings.Contains(out, "connecting") {
		t.Fatalf("push timeout output=%q err=%v", out, err)
	}
}

func TestWorkspaceExecutorAndCRecordPushDiagnostics(t *testing.T) {
	dir := t.TempDir()
	ctx := WithWorkspaceExecutor(context.Background(), func(_ context.Context, _ string, spec WorkspaceCommand) (string, error) {
		return "token=hidden\nconnection reset", errors.New("connection reset")
	})
	if _, err := Run(ctx, dir, "push", "origin"); err == nil {
		t.Fatal("expected executor error")
	}
	if _, err := C(ctx, dir, "push", "origin"); err == nil {
		t.Fatal("expected C error")
	}
	b, err := os.ReadFile(filepath.Join(dir, gitDiagnosticFile))
	if err != nil || strings.Count(string(b), `"command":"push"`) != 2 {
		t.Fatalf("executor diagnostics missing: %s (%v)", b, err)
	}
	if strings.Contains(string(b), "hidden") {
		t.Fatal("executor diagnostic leaked token")
	}
}

func TestDiagnosticTailRedactsCredentialForms(t *testing.T) {
	got, _ := diagnosticTail("password=one\ntoken=two\nsecret: three\nAuthorization Bearer four\nCookie: session=five")
	for _, leaked := range []string{"one", "two", "three", "four", "five"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("credential leaked in %q", got)
		}
	}
}

func TestDiagnosticRejectsSymlinkAndPreservesHardlink(t *testing.T) {
	for _, target := range []string{"directory", "file", "hardlink"} {
		t.Run(target, func(t *testing.T) {
			workspace, outside := t.TempDir(), t.TempDir()
			sentinel := filepath.Join(outside, "sentinel")
			if err := os.WriteFile(sentinel, []byte("private"), 0o600); err != nil {
				t.Fatal(err)
			}
			var err error
			if target == "directory" {
				err = os.Symlink(outside, filepath.Join(workspace, ".agentflow"))
			} else {
				if err := os.Mkdir(filepath.Join(workspace, ".agentflow"), 0o700); err != nil {
					t.Fatal(err)
				}
				if target == "file" {
					err = os.Symlink(sentinel, filepath.Join(workspace, gitDiagnosticFile))
				} else {
					err = os.Link(sentinel, filepath.Join(workspace, gitDiagnosticFile))
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			recordGitDiagnostic(workspace, []string{"push", "origin"}, context.Background(), time.Now(), "public", nil)
			got, err := os.ReadFile(sentinel)
			if err != nil || string(got) != "private" {
				t.Fatalf("outside file changed: %q, %v", got, err)
			}
			if target == "directory" {
				if _, err := os.Stat(filepath.Join(outside, "git-network-diagnostics.jsonl")); !os.IsNotExist(err) {
					t.Fatalf("outside write: %v", err)
				}
			}
		})
	}
}

func TestPushTimeoutConfigurationAndArguments(t *testing.T) {
	for _, value := range []string{"0", "-1s", "invalid"} {
		t.Setenv(GitNetworkTimeoutEnv, value)
		if gitNetworkTimeout() != defaultGitNetworkTimeout {
			t.Fatalf("unsafe timeout for %q", value)
		}
	}
	t.Setenv(GitLowSpeedLimitEnv, "0")
	t.Setenv(GitLowSpeedTimeEnv, "-1")
	args := PushNetworkArgs([]string{"push", "origin"})
	if !strings.Contains(strings.Join(args, " "), "http.lowSpeedLimit=1024") {
		t.Fatal(args)
	}
	for _, msg := range []string{"TLS certificate verification failed", "Authentication failed: timeout", "Permission denied (TLS)", "remote rejected: timeout"} {
		if isGitNetworkError(errors.New(msg)) {
			t.Fatalf("must not retry %q", msg)
		}
	}
}
