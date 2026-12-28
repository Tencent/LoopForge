package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBindCLIInstallsLaunchdServiceOnFreshHome(t *testing.T) {
	home := filepath.Join(t.TempDir(), "runner home")
	fakeBin := filepath.Join(home, "fake-bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"linux-runner": bindFixtureLinuxRunner("arm64", "helper"),
		"uname": `#!/bin/sh
case "$1" in -s) echo Darwin ;; -m) echo arm64 ;; *) exit 1 ;; esac
`,
		"curl": `#!/bin/sh
[ "$1" = -fsSL ] && [ "$3" = -o ] || exit 2
case "$2" in
  'https://isolated.example/runners/agentflow-runner?os=darwin&arch=arm64') printf 'runner' > "$4" ;;
  'https://isolated.example/runners/agentflow-runner?os=linux&arch=arm64') cp "$HOME/fake-bin/linux-runner" "$4" ;;
  'https://isolated.example/runners/agentflow-gate-mcp?'*) printf 'gate' > "$4" ;;
  *) exit 22 ;;
esac
`,
		"launchctl": `#!/bin/sh
[ "$#" -eq 2 ] && [ "$2" = "$HOME/Library/LaunchAgents/com.agentflow.runner.plist" ] || exit 2
[ -s "$2" ] || exit 3
case "$1" in
  unload) exit 0 ;;
  load) printf 'load\n' >> "$HOME/launchctl.log" ;;
  *) exit 4 ;;
esac
`,
	} {
		if err := os.WriteFile(filepath.Join(fakeBin, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	installService := func() {
		t.Helper()
		cmd := exec.Command("/bin/bash", "bind-cli.sh", "--service",
			"--server", "https://isolated.example", "--token", "bind-test", "--name", "fixture-runner")
		cmd.Env = []string{"HOME=" + home, "PATH=" + fakeBin + ":/usr/bin:/bin", "AGENTFLOW_BROWSER=off"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("service install failed: %v\n%s", err, out)
		}
	}
	installService()
	otherAgent := filepath.Join(home, "Library", "LaunchAgents", "com.example.other.plist")
	if err := os.WriteFile(otherAgent, []byte("unrelated agent"), 0o644); err != nil {
		t.Fatal(err)
	}
	installService()

	log, err := os.ReadFile(filepath.Join(home, "launchctl.log"))
	if err != nil || string(log) != "load\nload\n" {
		t.Fatalf("expected launchctl to load the plist after each install: %q, %v", log, err)
	}
	other, err := os.ReadFile(otherAgent)
	if err != nil || string(other) != "unrelated agent" {
		t.Fatalf("repeat install changed an unrelated LaunchAgent: %q, %v", other, err)
	}
}
