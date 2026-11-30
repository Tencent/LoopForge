package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestDetectQoderIsolatesDesktopEnvironment(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("QODER_SDK", "desktop")
	t.Setenv("QODERCN_TOKEN", "legacy")
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
[ "$*" = "--version" ] || exit 1
[ "${QODER_SDK+x}" != x ] || exit 2
[ "${QODERCN_TOKEN+x}" != x ] || exit 3
[ "$QODER_CONFIG_DIR" = "$HOME/.qoder" ] || exit 4
echo 1.1.81
`
	if err := os.WriteFile(filepath.Join(bin, "qoder"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rt := range DetectRuntimes(context.Background(), nil) {
		if rt.Provider == "qoder" {
			if rt.Version != "1.1.81" || rt.Status != domain.RuntimeStatusOnline {
				t.Fatalf("qoder runtime: %+v", rt)
			}
			return
		}
	}
	t.Fatal("Qoder CLI was not detected")
}

func TestDetectQoderChinaWhenInternationalIsMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n[ -d \"$QODERCN_CONFIG_DIR\" ] || exit 1\necho 1.0\n"
	if err := os.WriteFile(filepath.Join(bin, "qodercn"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	for _, rt := range DetectRuntimes(context.Background(), nil) {
		if rt.Provider == "qoder" {
			if filepath.Base(rt.BinaryPath) != "qodercn" || rt.Version != "1.0" {
				t.Fatalf("runtime: %+v", rt)
			}
			return
		}
	}
	t.Fatal("Qoder China CLI was not detected")
}
