package gitwork

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/procwatch"
)

func readPushReport(t *testing.T, dir string) []pushAttempt {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".git", "agentflow-push.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report []pushAttempt
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestControlledPushStopsTransferHelpers(t *testing.T) {
	dir, bin := t.TempDir(), t.TempDir()
	cacheTestGit(t, dir, "init", "-q", "-b", "main")
	marker := filepath.Join(bin, "continued")
	t.Setenv("LF_TEST_MARKER", marker)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
(sleep 2 && echo continued > "$LF_TEST_MARKER") &
wait
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(networkTimeoutEnv, "1s")
	_, err := C(t.Context(), dir, "push", "origin", "HEAD")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected push deadline, got %v", err)
	}
	report := readPushReport(t, dir)
	if len(report) != 1 || report[0].Classification != "timeout" || report[0].TimeoutMS > 1000 || report[0].Signal == "" {
		t.Fatalf("timeout diagnostic: %+v", report)
	}
	time.Sleep(2200 * time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("helper outlived cancellation: %v", err)
	}
}

func TestPushReportRetainsOnlyRedactedAttempts(t *testing.T) {
	dir := t.TempDir()
	cacheTestGit(t, dir, "init", "-q", "-b", "main")
	count := 0
	ctx := WithWorkspaceExecutor(WithToken(t.Context(), "marker-one"), func(ctx context.Context, dir string, cmd WorkspaceCommand) (string, error) {
		count++
		if count == 1 {
			return strings.Repeat("文", 2000) + "\nmarker-one\nAuthorization: marker-two\nCould not resolve host: git.example.invalid", errors.New("exit status 128")
		}
		return "", nil
	})
	if err := pushBranch(ctx, dir, dir, []string{"push", "origin", "HEAD"}); err != nil {
		t.Fatal(err)
	}
	report := readPushReport(t, dir)
	if len(report) != 2 || report[0].Classification != "network" || report[1].Classification != "success" || report[1].Attempt != 2 {
		t.Fatalf("attempts: %+v", report)
	}
	if tail := report[0].OutputTail; len(tail) > 2048 || strings.Contains(tail, "marker-") || !utf8.ValidString(tail) || !strings.Contains(tail, "Could not resolve host") {
		t.Fatalf("unexpected tail %q", tail)
	}
	if status := cacheTestGit(t, dir, "status", "--porcelain"); status != "" {
		t.Fatalf("report dirtied checkout: %q", status)
	}
}

const sshDisconnect = "client_loop: send disconnect: Broken pipe\nfatal: the remote end hung up unexpectedly"

func TestPushRetriesSSHDisconnect(t *testing.T) {
	for _, message := range []string{sshDisconnect, "Connection closed by remote host\nfatal: Could not read from remote repository."} {
		t.Run(strings.SplitN(message, "\n", 2)[0], func(t *testing.T) {
			t.Parallel()
			testPushRetriesDisconnect(t, message)
		})
	}
}

func testPushRetriesDisconnect(t *testing.T, message string) {
	dir := t.TempDir()
	cacheTestGit(t, dir, "init", "-q", "-b", "main")
	calls := 0
	ctx := WithWorkspaceExecutor(t.Context(), func(context.Context, string, WorkspaceCommand) (string, error) {
		calls++
		if calls == 1 {
			return message, errors.New("exit status 128")
		}
		return "", nil
	})
	err := pushBranch(ctx, dir, dir, []string{"push", "origin", "HEAD"})
	report := readPushReport(t, dir)
	if err != nil || calls != 2 || len(report) != 2 || report[0].Classification != "network" || report[1].Classification != "success" {
		t.Fatalf("calls=%d report=%+v err=%v", calls, report, err)
	}
}

func TestPushHonorsCallerAndStopsOnRejection(t *testing.T) {
	for _, value := range []string{"0", "-1s", "oops"} {
		t.Setenv(networkTimeoutEnv, value)
		if pushTimeout() != 2*time.Minute {
			t.Fatalf("invalid timeout %q", value)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	want, _ := ctx.Deadline()
	dir := t.TempDir()
	for _, message := range []string{
		"Authentication failed: connection reset", "remote rejected: connection reset", "non-fast-forward", "unknown failure",
		"Permission denied (publickey).\n" + sshDisconnect, "[remote rejected] (pre-receive hook declined)\n" + sshDisconnect,
		"non-fast-forward\n" + sshDisconnect, "write |1: broken pipe",
		"Permission denied (keyboard-interactive).\nConnection closed by remote host",
		"Host key verification failed.\nConnection closed by 192.0.2.1 port 22",
		"fatal: Could not read from remote repository.",
	} {
		calls := 0
		execCtx := WithWorkspaceExecutor(ctx, func(call context.Context, _ string, _ WorkspaceCommand) (string, error) {
			calls++
			if deadline, ok := call.Deadline(); !ok || !deadline.Equal(want) {
				t.Error("lost caller deadline")
			}
			return "", errors.New(message)
		})
		if err := pushBranch(execCtx, dir, dir, []string{"push", "origin", "HEAD"}); err == nil || calls != 1 {
			t.Errorf("%q: calls=%d err=%v", message, calls, err)
		}
	}
	t.Setenv(networkTimeoutEnv, "15ms")
	execCtx := WithWorkspaceExecutor(ctx, func(call context.Context, _ string, _ WorkspaceCommand) (string, error) {
		<-call.Done()
		return "", call.Err()
	})
	if _, err := Watch(execCtx, dir, procwatch.Options{}, "push", "origin"); !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("watched push exceeded its budget: %v", err)
	}
}

func TestPushTimeoutSeconds(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		" 90 ": 90 * time.Second, "45s": 45 * time.Second, "250ms": 250 * time.Millisecond,
		"9223372037": 2 * time.Minute, "1.5": 2 * time.Minute,
	} {
		t.Setenv(networkTimeoutEnv, raw)
		if got := pushTimeout(); got != want {
			t.Errorf("pushTimeout(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestPushFailureLabel(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errors.New("TLS handshake timeout"), "timeout"},
		{errors.New("Operation too slow. Less than 1 bytes/sec"), "timeout"},
		{errors.New("context deadline exceeded"), "timeout"},
		{errors.New("remote rejected: connection timed out"), "rejected"},
		{errors.New("Authentication failed: TLS handshake timeout"), "auth"},
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "timeout"},
		{errors.New("Authentication failed: connection reset"), "auth"},
		{errors.New("remote rejected: connection reset"), "rejected"},
		{errors.New("non-fast-forward"), "rejected"},
		{errors.New("Could not resolve host"), "network"},
		{errors.New("unknown failure"), "other"},
	} {
		if got := pushFailureLabel(tc.err); got != tc.want {
			t.Errorf("pushFailureLabel(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestPushTimeoutLabelKeepsTransientRetry(t *testing.T) {
	err := errors.New("TLS handshake timeout")
	if pushClassification(err) != "network" || pushFailureLabel(err) != "timeout" {
		t.Fatal("a transient timeout must retain network retry eligibility and a timeout label")
	}
}
