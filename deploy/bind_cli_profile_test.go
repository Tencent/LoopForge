package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindCLIScriptSyntaxAndProfileIsolation(t *testing.T) {
	syntax := exec.Command("/bin/bash", "-n", "bind-cli.sh")
	if out, err := syntax.CombinedOutput(); err != nil {
		t.Fatalf("bash -n bind-cli.sh failed: %v\n%s", err, out)
	}

	home := t.TempDir()
	profileHome := filepath.Join(home, "profiles", "acc-2")
	workspace := filepath.Join(home, "workspaces", "acc-2")
	binDir := filepath.Join(home, "bin")
	runner := filepath.Join(home, "runner-source")
	if err := os.WriteFile(runner, []byte("runner"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Pre-create a default state.json to verify --uninstall --profile acc-2 leaves it untouched.
	defaultHome := filepath.Join(home, ".agentflow-runner")
	if err := os.MkdirAll(defaultHome, 0o700); err != nil {
		t.Fatal(err)
	}
	defaultState := filepath.Join(defaultHome, "state.json")
	if err := os.WriteFile(defaultState, []byte(`{"serverUrl":"https://isolated.example"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	fakeBin := filepath.Join(home, "fake-bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	serviceLog := filepath.Join(home, "service.log")
	busReady := filepath.Join(home, "bus-ready")
	if err := os.WriteFile(busReady, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"uname": "#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; -m) echo x86_64 ;; *) echo Linux ;; esac\n",
		"curl": `#!/bin/sh
case "$*" in
  *https://isolated.example/runners/agentflow-gate-mcp*)
    previous=""
    for argument in "$@"; do
      if [ "$previous" = -o ]; then printf gate-helper > "$argument"; exit 0; fi
      previous="$argument"
    done
    exit 2
    ;;
esac
exit 22
`,
		"systemctl": `#!/bin/sh
printf '%s\n' "$*" >> "$TEST_SERVICE_LOG"
exit 0
`,
		"pkill": "#!/bin/sh\nexit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(fakeBin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	env := []string{
		"HOME=" + home,
		"PATH=" + fakeBin + ":/usr/bin:/bin",
		"XDG_RUNTIME_DIR=" + filepath.Join(home, "run"),
		"AGENTFLOW_BROWSER=off",
		"TEST_SERVICE_LOG=" + serviceLog,
		"TEST_BUS_READY=" + busReady,
	}

	installCmd := exec.Command("/bin/bash", "bind-cli.sh",
		"--server", "https://isolated.example",
		"--token", "bind-profile-test",
		"--name", "agy-acc-2",
		"--concurrency", "4",
		"--profile", "acc-2",
		"--home", profileHome,
		"--labels", "gpu,acc2",
		"--no-reuse-sandbox",
		"--no-auto-update",
		"--workspace", workspace,
		"--from", runner,
		"--bin-dir", binDir,
		"--service",
	)
	installCmd.Env = env
	if out, err := installCmd.CombinedOutput(); err != nil {
		t.Fatalf("profiled service install failed: %v\n%s", err, out)
	}

	profileRunnerHome := filepath.Join(home, ".agentflow-runner-acc-2")
	envBytes, err := os.ReadFile(filepath.Join(profileRunnerHome, "env"))
	if err != nil {
		t.Fatalf("isolated env file missing: %v", err)
	}
	envText := string(envBytes)
	for _, want := range []string{
		"AGENTFLOW_RUNNER_NAME=agy-acc-2",
		"AGENTFLOW_RUNNER_CONCURRENCY=4",
		"AGENTFLOW_RUNNER_PROFILE=acc-2",
		"AGENTFLOW_RUNNER_LABELS=gpu,acc2",
		"AGENTFLOW_RUNNER_WORKSPACE=" + workspace,
	} {
		if !strings.Contains(envText, want) {
			t.Fatalf("env missing %q:\n%s", want, envText)
		}
	}

	unitPath := filepath.Join(home, ".config", "systemd", "user", "agentflow-runner-acc-2.service")
	unitBytes, err := os.ReadFile(unitPath)
	if err != nil {
		t.Fatalf("profiled systemd unit missing: %v", err)
	}
	unitText := string(unitBytes)
	for _, want := range []string{
		"Description=AgentFlow CLI Runner (acc-2)",
		"Environment=HOME=" + profileHome,
		`"-labels" "gpu,acc2"`,
		`"-reuse-run-sandbox=false"`,
		`"-auto-update=false"`,
		`"-state" "` + filepath.Join(profileRunnerHome, "state.json") + `"`,
	} {
		if !strings.Contains(unitText, want) {
			t.Fatalf("systemd unit missing %q:\n%s", want, unitText)
		}
	}

	uninstallCmd := exec.Command("/bin/bash", "bind-cli.sh", "--uninstall", "--profile", "acc-2", "--bin-dir", binDir)
	uninstallCmd.Env = env
	if out, err := uninstallCmd.CombinedOutput(); err != nil {
		t.Fatalf("profiled uninstall failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(unitPath); !os.IsNotExist(err) {
		t.Fatalf("profiled unit should have been removed: %v", err)
	}
	if _, err := os.Stat(profileRunnerHome); !os.IsNotExist(err) {
		t.Fatalf("profiled runner dir should have been removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(binDir, "agentflow-runner")); err != nil {
		t.Fatalf("profiled uninstall should keep shared binary: %v", err)
	}
	if _, err := os.Stat(defaultState); err != nil {
		t.Fatalf("profiled uninstall should keep default profile state untouched: %v", err)
	}
}
