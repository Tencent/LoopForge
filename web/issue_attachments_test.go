package web

import (
	"os/exec"
	"testing"
)

func TestIssueAttachmentsUI(t *testing.T) {
	out, err := exec.Command("node", "issue_attachments_test.js").CombinedOutput()
	if err != nil {
		t.Fatalf("issue_attachments_test.js failed: %v\n%s", err, out)
	}
}
