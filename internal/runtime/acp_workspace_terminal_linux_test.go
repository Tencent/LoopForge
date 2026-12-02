//go:build linux

package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestACPWorkspaceCgroupEmpty(t *testing.T) {
	dir := t.TempDir()
	scope := filepath.Join(dir, "test.scope")
	if err := os.Mkdir(scope, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(scope, "cgroup.events")
	for _, tc := range []struct {
		content string
		want    bool
	}{
		{"populated 1\nfrozen 0\n", false},
		{"populated 0\nfrozen 0\n", true},
		{"frozen 0\n", false},
		{"populated 0\npopulated 1\n", false},
	} {
		if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
			t.Fatal(err)
		}
		if got := acpTerminalScopeEmpty(scope); got != tc.want {
			t.Fatalf("events %q: got %v", tc.content, got)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if acpTerminalScopeEmpty(scope) {
		t.Fatal("existing cgroup without events was treated as empty")
	}
	if err := os.Remove(scope); err != nil {
		t.Fatal(err)
	}
	if !acpTerminalScopeEmpty(scope) {
		t.Fatal("removed cgroup was not treated as empty")
	}
}

type acpTerminalTestSignal struct {
	once  sync.Once
	ready chan struct{}
}

func (s *acpTerminalTestSignal) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "sandbox-started") {
		s.once.Do(func() { close(s.ready) })
	}
	return len(p), nil
}

func TestACPWorkspaceCgroupCancellationLive(t *testing.T) {
	if os.Getenv("LOOPFORGE_ACP_TERMINAL_LIVE_TEST") != "1" {
		t.Skip("requires explicit sandbox live-test opt-in")
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	signal := &acpTerminalTestSignal{ready: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, err := RunACPWorkspaceTerminal(ctx, root, ".", "printf sandbox-started; sleep 60", signal)
		done <- err
	}()
	select {
	case <-signal.ready:
	case err := <-done:
		t.Fatalf("terminal exited before cancellation test: %v", err)
	case <-ctx.Done():
		t.Fatal("sandbox did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected verified cancellation, got %v", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("terminal teardown did not finish")
	}
}
