package workspacessh

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDesktopWorkspace(t *testing.T) {
	workspace, err := parseDesktopWorkspace("loopforge://workspace?server=https%3A%2F%2Floopforge.example&run=run-1")
	if err != nil || workspace.server != "https://loopforge.example" || workspace.runID != "run-1" {
		t.Fatalf("desktop link: %v, %+v", err, workspace)
	}
	for _, invalid := range []string{
		"loopforge://other?server=https%3A%2F%2Floopforge.example&run=run-1",
		"loopforge://workspace?server=http%3A%2F%2Floopforge.example&run=run-1",
		"loopforge://workspace?server=https%3A%2F%2Floopforge.example%2Fapi&run=run-1",
		"loopforge://workspace?server=https%3A%2F%2Floopforge.example&run=..",
		"loopforge://workspace?server=https%3A%2F%2Floopforge.example&run=run-1&run=run-2",
	} {
		if _, err := parseDesktopWorkspace(invalid); err == nil {
			t.Fatalf("accepted invalid desktop link %q", invalid)
		}
	}
}

func TestManagedSSHConfigUsesPrivateFilesAndPreservesOtherHosts(t *testing.T) {
	dir := t.TempDir()
	actual := filepath.Join(dir, "user-config")
	config := filepath.Join(dir, "active-config")
	original := "Host other\n    HostName other.example\nHost *\n    ServerAliveInterval 29\n"
	if err := os.WriteFile(actual, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(actual, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(actual, config); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "LoopForge's config")
	connector := desktopConnector{root: root, sshConfig: config, executable: filepath.Join(dir, "LoopForge's runner")}
	hostKey, err := HostPublicKey(HostSeed("test-only", "run-1"))
	if err != nil {
		t.Fatal(err)
	}
	const alias = "loopforge-0123456789abcdefabcd"
	for range 2 {
		if err := connector.configureSSH(t.Context(), desktopWorkspace{server: "https://loopforge.example", runID: "run-1"},
			desktopDevice{Identity: filepath.Join(dir, "trial-key")}, desktopGrant{HostKey: hostKey, Grant: "test-grant"}, alias); err != nil {
			t.Fatal(err)
		}
	}
	if linked, err := os.Readlink(config); err != nil || linked != actual {
		t.Fatal("the SSH config symlink was replaced")
	}
	got, err := os.ReadFile(actual)
	if err != nil || strings.Count(string(got), "Include ") != 1 || !strings.HasSuffix(string(got), original) {
		t.Fatal("the connector did not preserve the user SSH configuration")
	}
	for file, mode := range map[string]os.FileMode{
		actual: 0o640, filepath.Join(root, "connections", alias, "connection.json"): 0o600,
	} {
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != mode {
			t.Fatalf("unexpected file mode for %s", filepath.Base(file))
		}
	}
	if ssh, err := exec.LookPath("ssh"); err == nil {
		output, err := exec.Command(ssh, "-G", "-F", config, alias).CombinedOutput()
		if err != nil || !strings.Contains(string(output), "desktop-ssh connect") || !strings.Contains(string(output), "serveraliveinterval 29") {
			t.Fatalf("SSH alias did not load the connector: %v: %s", err, output)
		}
		output, err = exec.Command(ssh, "-G", "-F", config, "other").CombinedOutput()
		if err != nil || !strings.Contains(string(output), "hostname other.example") || strings.Contains(string(output), "desktop-ssh connect") {
			t.Fatalf("unrelated SSH host was changed: %v: %s", err, output)
		}
	}
}
