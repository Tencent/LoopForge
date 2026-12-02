package httpapi

import (
	"os"
	"testing"

	"agentflow/internal/repo"
)

// Tests isolate assistant state by pointing AGENTFLOW_ASSISTANT_SESSION_DIR at
// a temporary directory. Conversation roots follow it only while
// AGENTFLOW_CONVERSATION_DIR is unset, so a value from the shell would send
// them to a real directory shared by every test.
func TestMain(m *testing.M) {
	os.Unsetenv("AGENTFLOW_CONVERSATION_DIR")
	kiroCLIInstalled = func() bool { return false }
	cleanup := repo.UseSandboxVisibleTempDir()
	code := m.Run()
	cleanup()
	repo.DropTestSchemas()
	os.Exit(code)
}
