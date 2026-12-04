package web

import (
	"os/exec"
	"testing"
)

func TestAgentRoleOwnerMenuXSSAndLocale(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	cmd := exec.Command(node, "agent_owner_xss_test.js", "app/agents.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("role ownership menu XSS/locale: %v\n%s", err, out)
	}
}
