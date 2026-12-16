package httpapi

import (
	"strings"
	"testing"

	"agentflow/internal/locale"
)

// A failed checkpoint is a platform fault. It must reach the user as a
// recoverable failure, never as their own cancellation, and the raw database
// error must stay in the diagnostic report.
func TestAssistantCheckpointFailureIsRecoverableAndKeepsTheCauseOut(t *testing.T) {
	zh := assistantCheckpointFailure(locale.Chinese)
	if zh.Code != "CHECKPOINT_FAILED" || zh.Phase != "server" {
		t.Fatalf("failure = %+v", zh)
	}
	if zh.Message == "" || zh.Suggestion == "" {
		t.Fatalf("checkpoint failure has no message or recovery hint: %+v", zh)
	}
	if strings.Contains(zh.Message, "dial tcp") || strings.Contains(zh.Message, "127.0.0.11") {
		t.Fatalf("user-facing message leaked the database error: %q", zh.Message)
	}

	en := assistantCheckpointFailure(locale.English)
	if en.Code != zh.Code || en.Message == zh.Message || en.Suggestion == zh.Suggestion {
		t.Fatalf("English checkpoint failure = %+v", en)
	}
}
