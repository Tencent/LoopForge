package httpapi

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// requireNativeSandbox skips a test whose workflow nodes run in the shared
// test-native sandbox (repo.TestNativeSandboxID): bubblewrap on Linux,
// sandbox-exec on macOS. CI installs bubblewrap for exactly this reason
// (.github/workflows/platform.yml), so an image without it reports the shared
// sandbox as unavailable; skipping then matches how the rest of the repository
// treats Docker, MySQL and Chromium dependent tests instead of reporting the
// environment gap as a product failure.
func requireNativeSandbox(t *testing.T) {
	t.Helper()
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
}
