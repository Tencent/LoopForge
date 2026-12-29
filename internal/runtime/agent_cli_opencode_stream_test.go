package runtime

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replayOpenCode feeds one recorded `opencode run --format json` stream back
// through the translator, so the fixtures stay the only record of the shapes
// the CLI prints.
func replayOpenCode(t *testing.T, name string) []map[string]any {
	t.Helper()
	file, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	translate := NewAgentCLITranslator(AgentCLIOpenCode)
	var out []map[string]any
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		for _, line := range translate(scanner.Text()) {
			var event map[string]any
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatal(err)
			}
			out = append(out, event)
		}
	}
	return out
}

func openCodeEventText(t *testing.T, events []map[string]any) string {
	t.Helper()
	var joined strings.Builder
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		joined.Write(data)
		joined.WriteByte('\n')
	}
	return joined.String()
}

// 2.4.3 prints the tool call id as part.id and keeps the part's own id in
// part.partID. Reading callID alone dropped every tool call on 2.x, so the
// sample has to produce a tool_use block carrying the call id.
func TestOpenCodeTranslatorV2ToolSample(t *testing.T) {
	text := openCodeEventText(t, replayOpenCode(t, "opencode-2.4.3-tool-sample.ndjson"))
	if !strings.Contains(text, `"tool_use"`) || !strings.Contains(text, "call_fixture_1") {
		t.Fatalf("tool call dropped: %s", text)
	}
	if !strings.Contains(text, "a.txt") {
		t.Fatalf("tool output missing: %s", text)
	}
	if !strings.Contains(text, "共 3 个文件") {
		t.Fatalf("assistant text missing: %s", text)
	}
}

func TestOpenCodeTranslatorV2TextSample(t *testing.T) {
	text := openCodeEventText(t, replayOpenCode(t, "opencode-2.4.3-text-sample.ndjson"))
	if !strings.Contains(text, "你好") {
		t.Fatalf("assistant text missing: %s", text)
	}
	if strings.Contains(text, `"tool_use"`) {
		t.Fatalf("unexpected tool call: %s", text)
	}
}

// 2.4.4 prints the same id layout as 2.4.3. The sample is a real capture, so
// the translated stream has to keep the call id and the tool output.
func TestOpenCodeTranslatorV244ToolSample(t *testing.T) {
	text := openCodeEventText(t, replayOpenCode(t, "opencode-2.4.4-tool-sample.ndjson"))
	for _, want := range []string{`"tool_use"`, "call_stub_1", "hello from container", "你好"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in translated stream: %s", want, text)
		}
	}
}

// 1.x keeps the call id in callID; the fallback must not break it.
func TestOpenCodeTranslatorKeepsV1CallID(t *testing.T) {
	stream := &ClaudeStream{}
	translate := &openCodeStream{}
	translate.translate(stream, map[string]any{"type": "text", "sessionID": "ses_v1", "part": map[string]any{"text": "hi"}})
	for _, line := range translate.translate(stream, map[string]any{
		"type": "tool_use",
		"part": map[string]any{"callID": "call_v1", "tool": "read", "state": map[string]any{"status": "running"}},
	}) {
		if !strings.Contains(line, "call_v1") {
			t.Fatalf("v1 call id lost: %s", line)
		}
	}
}

// The 2.x-only progress events must be consumed without producing transcript
// content, and without ending the turn.
func TestOpenCodeTranslatorIgnoresV2ProgressEvents(t *testing.T) {
	stream := &ClaudeStream{}
	translate := &openCodeStream{}
	if out := translate.translate(stream, map[string]any{"type": "step_start", "sessionID": "ses_v2", "part": map[string]any{"type": "step-start"}}); len(out) != 1 {
		t.Fatalf("init only, got %v", out)
	}
	if out := translate.translate(stream, map[string]any{"type": "background_wait", "jobs": []any{map[string]any{"id": "job_1"}}}); len(out) != 0 {
		t.Fatalf("progress leaked into transcript: %v", out)
	}
	if out := translate.translate(stream, map[string]any{"type": "retry", "messageID": "msg_1", "attempt": 2}); len(out) != 0 {
		t.Fatalf("retry leaked into transcript: %v", out)
	}
}
