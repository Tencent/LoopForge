package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type zzDockerSandbox struct{ Sandbox }

func (zzDockerSandbox) Driver() string { return "docker" }

// The image can run as a different UID from the platform, so a scratch path
// created on the host under .agentflow (0700) is not writable inside the
// container. Docker invocations must create LOOPFORGE_NODE_TMPDIR in the
// container itself, refuse to inherit a host path, clean it up and keep the
// command's exit status.
func TestScriptTemporaryDirectoryDockerScratch(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	cmd, cleanup := WithScriptTemporaryDirectory(t.TempDir(), zzDockerSandbox{}, CommandSpec{Argv: []string{
		"sh", "-lc", `printf 'tmp=%s\n' "$LOOPFORGE_NODE_TMPDIR"; test -w "$LOOPFORGE_NODE_TMPDIR" && echo writable; echo x > "$LOOPFORGE_NODE_TMPDIR/x"; exit 3`,
	}})
	defer cleanup()
	argv := append([]string{"/bin/sh"}, cmd.Argv[1:]...)
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = append(os.Environ(), "LOOPFORGE_NODE_TMPDIR=/host/leaked")
	out, err := c.CombinedOutput()
	if code, ok := err.(*exec.ExitError); !ok || code.ExitCode() != 3 {
		t.Fatalf("exit status not forwarded: %v (%s)", err, out)
	}
	if !strings.Contains(string(out), "writable") || !strings.Contains(string(out), "tmp=/tmp/") {
		t.Fatalf("scratch not created inside the container: %s", out)
	}
	if left, _ := filepath.Glob(os.TempDir() + "/loopforge-script.*"); len(left) != 0 {
		t.Fatalf("scratch left behind after exit: %v", left)
	}
}
