package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// A workflow shell script is promised "Shell (bash/sh)", but the launcher is
// "sh -lc". Images whose /bin/sh is dash reject "set -o pipefail" and exit
// before the body runs. Force that layout on the test host by putting a dash
// stub ahead of the real /bin/sh on PATH, then require a bash-only script to
// succeed and to observe a real bash interpreter.
func TestShellScriptNodePrefersBashOverDashSh(t *testing.T) {
	if _, err := os.Stat("/bin/dash"); err != nil {
		t.Skip("/bin/dash is unavailable")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is unavailable")
	}
	stubDir := t.TempDir()
	stub := filepath.Join(stubDir, "sh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexec /bin/dash \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	script := "set -o pipefail\n" +
		"printf 'bash=%s\\n' \"${BASH_VERSION:-unset}\" > bash-version.txt\n" +
		"printf ok"
	wf := domain.WorkflowDefinition{
		ID: "script-bash-preference", Name: "Script bash preference", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{
			ID: "pipefail", Name: "Pipefail", Type: "script", ScriptLanguage: "shell", MaxAttempts: 1,
			Script: script,
			ArtifactOutputs: []domain.ArtifactContract{{
				Name: "bash-version", Path: "bash-version.txt", Required: true,
			}},
		}},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 1))
	run, err := e.Start(wf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, run.ID, "succeeded")

	finished, _ := s.Run(run.ID)
	node := finished.Nodes["pipefail"]
	if node.Status != "succeeded" {
		t.Fatalf("script node status = %s, error = %q", node.Status, node.Error)
	}
	if !strings.Contains(node.Output, "ok") {
		t.Fatalf("script output = %q", node.Output)
	}
	var version string
	for _, artifact := range finished.Artifacts {
		if artifact.Name == "bash-version" {
			version = artifact.Content
		}
	}
	if strings.Contains(version, "unset") || !strings.HasPrefix(version, "bash=") {
		t.Fatalf("script did not run under bash, artifact = %q", version)
	}
}
