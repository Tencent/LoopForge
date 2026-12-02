package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func acpTermCall(t *testing.T, b *ACPTerminalBroker, method string, params map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	result, err := b.Handle(context.Background(), method, raw)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return result
}

func TestACPTerminalBrokerLifecycle(t *testing.T) {
	agent, workspace := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	b, err := NewACPTerminalBroker(workspace, agent, "session", func(ctx context.Context, root *os.Root, cwd, command string, w io.Writer) (int, error) {
		if filepath.Clean(root.Name()) != filepath.Clean(workspace) || cwd != "src" || command != "printf hello" {
			return -1, fmt.Errorf("unexpected typed command")
		}
		_, err := io.WriteString(w, "0123456789")
		return 7, err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	start := acpTermCall(t, b, "terminal/create", map[string]any{"sessionId": "session", "command": "printf hello", "cwd": filepath.Join(agent, "src"), "args": []string{}, "env": []map[string]string{{"name": "SECRET", "value": "not forwarded"}}, "outputByteLimit": 5})
	id, ok := start["terminalId"].(string)
	if !ok || id == "" {
		t.Fatal("missing terminal ID")
	}
	ref := map[string]any{"sessionId": "session", "terminalId": id}
	exit := acpTermCall(t, b, "terminal/wait_for_exit", ref)
	if exit["exitCode"] != 7 {
		t.Fatalf("exit = %#v", exit)
	}
	out := acpTermCall(t, b, "terminal/output", ref)
	if out["output"] != "56789" || out["truncated"] != true {
		t.Fatalf("output = %#v", out)
	}
	acpTermCall(t, b, "terminal/release", ref)
	raw, _ := json.Marshal(ref)
	if _, err := b.Handle(context.Background(), "terminal/output", raw); err == nil {
		t.Fatal("released terminal accessible")
	}
}

func TestACPTerminalBrokerRejectsInvalidAndCancels(t *testing.T) {
	agent, workspace := t.TempDir(), t.TempDir()
	started, finished := make(chan struct{}), make(chan struct{})
	b, err := NewACPTerminalBroker(workspace, agent, "session", func(ctx context.Context, _ *os.Root, _, _ string, _ io.Writer) (int, error) {
		close(started)
		<-ctx.Done()
		close(finished)
		return -1, ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, p := range []map[string]any{
		{"sessionId": "foreign", "command": "echo hi"},
		{"sessionId": "session", "command": "echo hi", "cwd": "/etc"},
		{"sessionId": "session", "command": "echo hi", "cwd": "../outside"},
		{"sessionId": "session", "command": "echo hi", "cwd": ".agentflow"},
		{"sessionId": "session", "command": "echo hi", "args": []string{"unsafe"}},
		{"sessionId": "session", "command": "echo hi", "unknown": true},
	} {
		raw, _ := json.Marshal(p)
		if _, err := b.Handle(context.Background(), "terminal/create", raw); err == nil {
			t.Fatalf("accepted invalid parameters %#v", p)
		}
	}
	id := acpTermCall(t, b, "terminal/create", map[string]any{"sessionId": "session", "command": "sleep 100"})["terminalId"].(string)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("terminal not started")
	}
	raw, _ := json.Marshal(map[string]any{"sessionId": "session", "command": "echo second"})
	if _, err := b.Handle(context.Background(), "terminal/create", raw); err == nil {
		t.Fatal("second concurrent terminal accepted")
	}
	acpTermCall(t, b, "terminal/kill", map[string]any{"sessionId": "session", "terminalId": id})
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("terminal not cancelled")
	}
}

func TestACPWorkspaceTerminalSandboxLive(t *testing.T) {
	if os.Getenv("LOOPFORGE_ACP_TERMINAL_LIVE_TEST") != "1" {
		t.Skip("requires explicit bwrap live-test opt-in")
	}
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "visible.txt"), []byte("synthetic-safe"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".env"), []byte("secret-sentinel"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(workspace, ".agentflow"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".agentflow", "token"), []byte("secret-sentinel"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret-sentinel"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "symlink.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, filepath.Join(workspace, "hardlink.txt")); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	cmd := "set -e; cat visible.txt; test ! -e .env; test ! -e .agentflow; test ! -e symlink.txt; test ! -e hardlink.txt; test ! -e /home; test ! -e /run/user; test ! -e /var/run/docker.sock; test -z \"$XAI_API_KEY\"; test \"$(wc -l < /proc/net/route)\" = 1; echo changed > visible.txt; printf sandbox-pass"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	t.Setenv("XAI_API_KEY", "sentinel-env")
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	code, err := RunACPWorkspaceTerminal(ctx, root, ".", cmd, &output)
	if err != nil || code != 0 || output.String() != "synthetic-safesandbox-pass" {
		t.Fatalf("terminal code=%d: %v; output=%s", code, err, output.String())
	}
	data, err := os.ReadFile(filepath.Join(workspace, "visible.txt"))
	if err != nil || string(data) != "synthetic-safe" {
		t.Fatalf("terminal mutated original workspace")
	}
}

func TestACPTerminalBrokerPinsRoot(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := NewACPTerminalBroker(workspace, t.TempDir(), "session", func(ctx context.Context, root *os.Root, _, _ string, w io.Writer) (int, error) {
		data, err := root.ReadFile("input.txt")
		if err != nil {
			return -1, err
		}
		_, err = w.Write(data)
		return 0, err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = os.Rename(workspace, filepath.Join(parent, "old")); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(workspace, "input.txt"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	id := acpTermCall(t, b, "terminal/create", map[string]any{"sessionId": "session", "command": "read"})["terminalId"]
	ref := map[string]any{"sessionId": "session", "terminalId": id}
	acpTermCall(t, b, "terminal/wait_for_exit", ref)
	if got := acpTermCall(t, b, "terminal/output", ref)["output"]; got != "original" {
		t.Fatalf("root swapped: %v", got)
	}
}

func TestACPTerminalCleanupFailurePoisonsBroker(t *testing.T) {
	b, err := NewACPTerminalBroker(t.TempDir(), t.TempDir(), "session", func(context.Context, *os.Root, string, string, io.Writer) (int, error) {
		return -1, ErrACPTerminalCleanup
	})
	if err != nil {
		t.Fatal(err)
	}
	id := acpTermCall(t, b, "terminal/create", map[string]any{"sessionId": "session", "command": "test"})["terminalId"]
	ref, _ := json.Marshal(map[string]any{"sessionId": "session", "terminalId": id})
	if _, err := b.Handle(context.Background(), "terminal/wait_for_exit", ref); err != ErrACPTerminalCleanup {
		t.Fatalf("cleanup failure was not propagated: %v", err)
	}
	if _, err := b.Handle(context.Background(), "terminal/release", ref); err != ErrACPTerminalCleanup {
		t.Fatalf("unsafe release: %v", err)
	}
	if !b.Active() {
		t.Fatal("filesystem operations unblocked after unresolved teardown")
	}
	newReq, _ := json.Marshal(map[string]any{"sessionId": "session", "command": "test"})
	if _, err := b.Handle(context.Background(), "terminal/create", newReq); err == nil {
		t.Fatal("accepted new terminal after unresolved teardown")
	}
	if err := b.Close(); err != ErrACPTerminalCleanup {
		t.Fatalf("cleanup failure did not reach caller: %v", err)
	}
}

func TestACPTerminalConcurrentCloseWaitsForTeardown(t *testing.T) {
	started, stopping, finish := make(chan struct{}), make(chan struct{}), make(chan struct{})
	b, err := NewACPTerminalBroker(t.TempDir(), t.TempDir(), "session", func(ctx context.Context, _ *os.Root, _, _ string, _ io.Writer) (int, error) {
		close(started)
		<-ctx.Done()
		close(stopping)
		<-finish
		return -1, ErrACPTerminalCleanup
	})
	if err != nil {
		t.Fatal(err)
	}
	acpTermCall(t, b, "terminal/create", map[string]any{"sessionId": "session", "command": "test"})
	<-started
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- b.Close() }()
	<-stopping
	go func() { second <- b.Close() }()
	select {
	case err := <-second:
		close(finish)
		<-first
		t.Fatalf("second close returned before teardown: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if !b.Active() {
		close(finish)
		<-first
		t.Fatal("filesystem unblocked while closing")
	}
	close(finish)
	if err := <-first; err != ErrACPTerminalCleanup {
		t.Fatal(err)
	}
	if err := <-second; err != ErrACPTerminalCleanup {
		t.Fatal(err)
	}
}
