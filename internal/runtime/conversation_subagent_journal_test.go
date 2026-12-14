package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func appendTestJournal(t *testing.T, home, file string, records ...string) {
	t.Helper()
	path := filepath.Join(home, file)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Join(records, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

func TestKimiSubagentJournalStreamsOwnedChild(t *testing.T) {
	home := t.TempDir()
	agents := ".kimi-code/sessions/wd_workspace/session_fixture/agents"
	main := agents + "/main/wire.jsonl"
	appendTestJournal(t, home, main, `{"type":"subagent.spawned","callerAgentId":"main","parentAgentId":"main","parentToolCallId":"old","subagentId":"agent-0","taskId":"old-task"}`)
	var frames []string
	translate := NewAgentCLITranslator(AgentCLIKimi)
	observer := newKimiSubagentObserver(home, func(line string) { frames = append(frames, translate(line)...) })
	appendTestJournal(t, home, main,
		`{"type":"context.append_loop_event","agentId":"main","event":{"type":"tool.call","toolCallId":"dispatch","name":"Agent","args":{"prompt":"check a marker"}}}`,
		`{"type":"subagent.spawned","callerAgentId":"main","parentAgentId":"main","parentToolCallId":"dispatch","subagentId":"agent-1","taskId":"new-task"}`)
	appendTestJournal(t, home, agents+"/agent-1/wire.jsonl",
		`{"type":"context.append_loop_event","event":{"type":"content.part","part":{"type":"text","text":"Checking marker"}}}`,
		`{"type":"context.append_loop_event","event":{"type":"tool.call","toolCallId":"child-shell","name":"Shell","args":{"command":"pwd"}}}`)
	observer.collect()
	live := strings.Join(frames, "\n")
	if !strings.Contains(live, `"task_id":"new-task"`) || !strings.Contains(live, `"parent_tool_use_id":"dispatch"`) ||
		!strings.Contains(live, "Checking marker") || !strings.Contains(live, "child-shell") || strings.Contains(live, "old-task") || strings.Contains(live, "task_notification") {
		t.Fatalf("unexpected live frames: %s", live)
	}
	frames = nil
	appendTestJournal(t, home, agents+"/agent-1/wire.jsonl", `{"type":"context.append_loop_event","event":{"type":"content.part","part":{"type":"text","text":"Report complete"}}}`)
	appendTestJournal(t, home, main, `{"type":"subagent.completed","subagentId":"agent-1","resultSummary":"short summary"}`)
	observer.collect()
	observer.collect()
	if len(frames) != 2 || !strings.Contains(frames[0], "Report complete") ||
		!strings.Contains(frames[1], `"summary":"Report complete"`) || !strings.Contains(frames[1], `"status":"completed"`) {
		t.Fatalf("missing or repeated child result: %v", frames)
	}
}

func TestClaudeCodeSubagentJournalStreamsSidechainText(t *testing.T) {
	const session = "4e4b0b6b-ace5-480f-b3ff-a9d849902eaa"
	home := t.TempDir()
	var frames []string
	observer := &claudeCodeSubagentObserver{home: home, publish: func(line string) { frames = append(frames, line) }}
	observer.forward(`{"type":"system","subtype":"task_started","session_id":"`+session+`","task_id":"a123","tool_use_id":"dispatch"}`, func() {
		frames = append(frames, "started")
	})
	file := ".claude/projects/workspace/" + session + "/subagents/agent-a123.jsonl"
	appendTestJournal(t, home, file,
		`{"type":"assistant","sessionId":"`+session+`","agentId":"a123","isSidechain":true,"message":{"content":[{"type":"text","text":"Checking marker"},{"type":"tool_use","id":"native-tool"}]}}`,
		`{"type":"assistant","sessionId":"`+session+`","agentId":"a456","isSidechain":true,"message":{"content":[{"type":"text","text":"Unrelated"}]}}`)
	observer.collect()
	observer.forward(`{"type":"system","subtype":"task_notification","session_id":"`+session+`","task_id":"a123"}`, func() {
		frames = append(frames, "completed")
	})
	if len(frames) != 3 || !strings.Contains(frames[1], "Checking marker") || !strings.Contains(frames[1], `"parent_tool_use_id":"dispatch"`) || frames[2] != "completed" {
		t.Fatalf("unexpected sidechain frames: %v", frames)
	}
}
