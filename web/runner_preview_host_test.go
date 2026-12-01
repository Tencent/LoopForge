package web

import (
	"os/exec"
	"testing"
)

func TestRunnerPreviewHostControls(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "runner_preview_host_test.js").CombinedOutput(); err != nil {
		t.Fatalf("runner preview host: %v\n%s", err, out)
	}
}
