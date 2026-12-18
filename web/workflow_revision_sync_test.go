package web

import (
	"os/exec"
	"testing"
)

func TestWorkflowRevisionSync(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "workflow_revision_sync_test.js", "orchestrate.js", "app/flows.js", "app/sops.js").CombinedOutput(); err != nil {
		t.Fatalf("workflow revision sync: %v\n%s", err, out)
	}
}
