package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// A resumed ACP session is an authorization boundary: do not send a prompt
// to a different native session, even if the agent returns a valid ID.
func TestAssistantACPRejectsDifferentResumeSession(t *testing.T) {
	acp, err := newAssistantACP(t.TempDir(), "private prompt", "stored-session")
	if err != nil {
		t.Fatal(err)
	}
	defer acp.close()
	wire := json.NewDecoder(acp.input)
	var req json.RawMessage
	if err := wire.Decode(&req); err != nil {
		t.Fatal(err)
	}
	acp.translate(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true}}}`)
	if err := wire.Decode(&req); err != nil {
		t.Fatal(err)
	}
	lines := acp.translate(`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"foreign-session","models":{"currentModelId":"grok-4.7"}}}`)
	if !strings.Contains(strings.Join(lines, "\n"), `"is_error":true`) {
		t.Fatalf("foreign native session did not produce a terminal error: %v", lines)
	}
	if acp.session != "" {
		t.Fatalf("foreign session was accepted: %q", acp.session)
	}
	select {
	case <-acp.finished:
	default:
		t.Fatal("foreign session did not terminate the turn")
	}
}

// An unsolicited or out-of-order result must never mark an ACP turn
// successful before the negotiated session receives its prompt.
func TestAssistantACPRejectsPrematureSuccess(t *testing.T) {
	acp, err := newAssistantACP(t.TempDir(), "prompt", "")
	if err != nil {
		t.Fatal(err)
	}
	defer acp.close()
	lines := acp.translate(`{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`)
	if !strings.Contains(strings.Join(lines, "\n"), `"is_error":true`) {
		t.Fatalf("premature success was accepted: %v", lines)
	}
}
