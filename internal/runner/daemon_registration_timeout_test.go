package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A hung --version probe must never block one-time registration; the daemon
// scans again in the background after a bounded initial inventory.
func TestRegistrationDoesNotWaitForBlockedCLIVersion(t *testing.T) {
	bin := t.TempDir()
	slow := filepath.Join(bin, "slowcli")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\n/bin/sleep 3\necho slowcli-1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Isolate the fixture from installed CLIs and Docker. The provider is
	// found by its absolute path; no real daemon, container or network needed.
	t.Setenv("PATH", bin)
	d, err := New(Config{
		ServerURL:            "http://127.0.0.1:1",
		BootstrapToken:       "new-binding-code",
		StatePath:            filepath.Join(t.TempDir(), "state.json"),
		DefaultWorkspaceRoot: t.TempDir(),
		ExtraBinaries:        map[string]string{"slowcli": slow},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_ = d.registerLocked(context.Background(), "")
	if elapsed := time.Since(start); elapsed > 2500*time.Millisecond {
		t.Fatalf("registration blocked on hung CLI version probe for %v", elapsed)
	}
}
