package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindCLIUninstallProtectsRunnerCheckpoints(t *testing.T) {
	for _, workspace := range []string{"workspace", "custom path/work", "external"} {
		t.Run(workspace, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, ".agentflow-runner", workspace, ".loopforge-checkpoints")
			if workspace == "external" {
				root := filepath.Join(home, ".agentflow-runner")
				if err := os.MkdirAll(root, 0700); err != nil {
					t.Fatal(err)
				}
				custom := filepath.Join(t.TempDir(), "custom path")
				dir = filepath.Join(custom, ".loopforge-checkpoints")
				if err := os.WriteFile(filepath.Join(root, "env"), []byte("AGENTFLOW_RUNNER_WORKSPACE="+custom+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "only-copy.tgz")
			if err := os.WriteFile(file, []byte("backup"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"pkill", "launchctl", "systemctl", "docker", "crontab", "curl"} {
				if err := os.WriteFile(filepath.Join(home, name), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/bash", "bind-cli.sh", "--uninstall")
			cmd.Env = []string{"HOME=" + home, "PATH=" + home + ":/usr/bin:/bin"}
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "本地快照") {
				t.Fatalf("uninstall: %s, %v", output, err)
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != "backup" {
				t.Fatalf("archive missing: %v", err)
			}
		})
	}
}

func TestBindCLIUninstallRequiresConfirmedDeregistration(t *testing.T) {
	for _, status := range []string{"000", "302", "409", "500", "204"} {
		t.Run(status, func(t *testing.T) {
			home := t.TempDir()
			root := filepath.Join(home, ".agentflow-runner")
			if err := os.MkdirAll(root, 0700); err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(root, "state.json")
			const fixture = `{"runnerId": "test", "serverUrl": "https://example.invalid", "sessionToken": "fixture"}`
			if err := os.WriteFile(state, []byte(fixture), 0600); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"pkill", "launchctl", "systemctl", "docker", "crontab", "curl"} {
				script := "#!/bin/sh\nexit 1\n"
				if name == "curl" {
					script = "#!/bin/sh\necho " + status + "\n"
				}
				if err := os.WriteFile(filepath.Join(home, name), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/bash", "bind-cli.sh", "--uninstall")
			cmd.Env = []string{"HOME=" + home, "PATH=" + home + ":/usr/bin:/bin"}
			out, err := cmd.CombinedOutput()
			data, readErr := os.ReadFile(state)
			if status == "204" {
				if err != nil || !os.IsNotExist(readErr) {
					t.Fatalf("confirmed uninstall: %s %v", out, err)
				}
			} else if err == nil || readErr != nil || string(data) != fixture {
				t.Fatalf("unconfirmed uninstall lost identity: %s %v", out, err)
			}
		})
	}
}
