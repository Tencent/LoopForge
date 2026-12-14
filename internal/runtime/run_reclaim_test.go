package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestReclaimUsesFrozenDriver(t *testing.T) {
	if !MayHaveRunContainer(nil) {
		t.Fatal("legacy sandbox skipped")
	}
	for _, tc := range []struct {
		driver string
		docker bool
	}{
		{"", true}, {"future", true}, {"docker", true}, {"native", false}, {"local", false}, {"bwrap", false}, {"seatbelt", false},
	} {
		if got := MayHaveRunContainer(&domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: tc.driver}}); got != tc.docker {
			t.Errorf("%q may have container = %v", tc.driver, got)
		}
	}
}

func TestNativeCleanupDoesNotInvokeDocker(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root)
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LF_CLEANUP_MARKER", calls)
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho invoked >> \"$LF_CLEANUP_MARKER\"\nexec sleep 20\n"), 0755); err != nil {
		t.Fatal(err)
	}
	id := "run-native-example"
	dir := m.RunWorkspace(id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := m.ReclaimRunWorkspace(id, &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: domain.SandboxDriverNative}}, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{calls, dir} {
		if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected path %q: %v", name, err)
		}
	}
	// A Docker teardown must still observe a shorter caller deadline.
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := removeDockerContainer(ctx, "fake"); err == nil || ctx.Err() == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("removal exceeded budget or did not report timeout: %v", err)
	}
}
