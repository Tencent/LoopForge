package httpapi

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A packaged deployment ships the helper next to the server executable. The
// download endpoints must serve that copy instead of reporting "not
// configured" or trying to build from source.
func TestSidecarBinaryFindsPlatformSpecificCopy(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "agentflow-gate-mcp-windows-amd64")
	if err := os.WriteFile(other, []byte("windows helper"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "agentflow-gate-mcp-linux-amd64")
	if err := os.WriteFile(target, []byte("linux helper"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := sidecarBinaryIn(dir, "linux", "amd64", "agentflow-gate-mcp"); got != target {
		t.Fatalf("sidecarBinaryIn() = %q, want %q", got, target)
	}
	if got := sidecarBinaryIn(dir, "windows", "amd64", "agentflow-gate-mcp"); got != other {
		t.Fatalf("sidecarBinaryIn(windows) = %q, want %q", got, other)
	}
}

func TestSidecarBinaryUsesPlainNameOnlyForHostPlatform(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "agentflow-runner")
	if err := os.WriteFile(plain, []byte("host runner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := sidecarBinaryIn(dir, runtime.GOOS, runtime.GOARCH, "agentflow-runner"); got != plain {
		t.Fatalf("host platform should use the plain sidecar, got %q", got)
	}
	otherOS := "linux"
	if runtime.GOOS == "linux" {
		otherOS = "darwin"
	}
	if got := sidecarBinaryIn(dir, otherOS, runtime.GOARCH, "agentflow-runner"); got != "" {
		t.Fatalf("a plain sidecar must not serve another platform, got %q", got)
	}
}

func TestSidecarBinaryIgnoresMissingAndNonExecutableFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "agentflow-gate-mcp-linux-amd64")
	if err := os.WriteFile(file, []byte("helper"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := sidecarBinaryIn(dir, "linux", "amd64", "agentflow-gate-mcp"); got != "" {
		t.Fatalf("non-executable sidecar must be ignored, got %q", got)
	}
	if got := sidecarBinaryIn(dir, "linux", "arm64", "agentflow-gate-mcp"); got != "" {
		t.Fatalf("missing sidecar must be ignored, got %q", got)
	}
}
