package engine

import (
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/runtime"
)

// Kiro on the platform's own kiro-cli login reports the "platform_login"
// credential source (the LOOP start dialog shows 平台 Kiro 登录); without a
// login it has none.
func TestKiroPlatformLoginCredentialSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENTFLOW_KIRO_DATA_DIR", dir)
	access := sopExecutorAccess{}
	if got := access.credentialSource(runtime.AgentCLIKiro); got != "" {
		t.Fatalf("no login: source = %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "data.sqlite3"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := access.credentialSource(runtime.AgentCLIKiro); got != "platform_login" {
		t.Fatalf("platform login: source = %q", got)
	}
	if !access.hasCredential(runtime.AgentCLIKiro) {
		t.Fatal("platform login must count as a credential")
	}
}
