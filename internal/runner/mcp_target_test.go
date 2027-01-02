package runner

import "testing"

func TestDaemonMCPTargetPlatformMCPURLOverride(t *testing.T) {
	d := &Daemon{cfg: Config{ServerURL: "http://127.0.0.1:8090"}}

	t.Setenv("AGENTFLOW_PLATFORM_MCP_URL", "")
	if got := d.mcpTarget(false).ServerURL; got != "http://127.0.0.1:8090" {
		t.Fatalf("unset override = %q, want %q", got, "http://127.0.0.1:8090")
	}

	t.Setenv("AGENTFLOW_PLATFORM_MCP_URL", " http://platform:8080 ")
	if got := d.mcpTarget(false).ServerURL; got != "http://platform:8080" {
		t.Fatalf("with override = %q, want %q", got, "http://platform:8080")
	}
}
