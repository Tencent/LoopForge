package web

import (
	"os/exec"
	"testing"
)

func TestApprovalNodeApprovers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "approval_approvers_test.js", appBundlePath(t)).CombinedOutput(); err != nil {
		t.Fatalf("approval node approvers: %v\n%s", err, out)
	}
}
