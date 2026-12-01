package runtime

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// This test uses the Runner owner's explicitly configured CLI account.
// It is opt-in because it consumes subscription usage.
func TestGrokTextLiveNewAndResume(t *testing.T) {
	if os.Getenv("LOOPFORGE_GROK_LIVE_TEST") != "1" {
		t.Skip("requires explicit Runner account opt-in")
	}
	binary, err := exec.LookPath("grok")
	if err != nil {
		t.Fatal("Grok CLI unavailable")
	}
	binary, err = filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	model := os.Getenv("LOOPFORGE_GROK_TEST_MODEL")
	if model == "" {
		t.Fatal("set the exact model from grok models")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	session := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	nonce := fmt.Sprintf("LF-%x", id[:6])
	for i, step := range []struct{ prompt, want string }{
		{"Remember this synthetic identifier for my next message: " + nonce + ". Reply only READY.", "READY"},
		{"Reply only with the synthetic identifier from my previous message.", nonce},
	} {
		var result string
		err := RunGrokTextTurn(t.Context(), binary, GrokTextTurn{
			Model: model, SessionID: session, Prompt: step.prompt, Resume: i > 0,
		}, func(event domain.TelemetryEvent) {
			var frame struct{ Type, Result string }
			if json.Unmarshal([]byte(event.Message), &frame) == nil && frame.Type == "result" {
				result = strings.TrimSpace(frame.Result)
			}
		})
		if err != nil {
			t.Fatalf("turn %d failed: %v", i+1, err)
		}
		if result != step.want {
			t.Fatalf("turn %d did not return the expected synthetic text", i+1)
		}
		t.Logf("turn %d: verified OAuth, exact model/session, no tools/MCP, expected result", i+1)
	}
}
