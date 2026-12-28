package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindCLIUninstallProtectsRunnerCheckpoints(t *testing.T) {
	for _, workspace := range []string{"workspace", "custom path/work"} {
		t.Run(workspace, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, ".agentflow-runner", workspace, ".loopforge-checkpoints")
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
