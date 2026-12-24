package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursorSubagentUsesNativeTranscriptDuringDispatch(t *testing.T) {
	home := t.TempDir()
	const parent = "10000000-0000-4000-8000-000000000001"
	const child = "10000000-0000-4000-8000-000000000002"
	dir := filepath.Join(home, ".cursor", "projects", "workspace", "agent-transcripts", parent, "subagents")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var frames []string
	observer := cursorSubagentObserver{home: home, publish: func(line string) {
		frames = append(frames, CursorSubagentFrame(line))
	}}
	var forwarded int
	observer.forward(`{"type":"tool_call","subtype":"started","call_id":"task-1","session_id":"`+parent+`","tool_call":{"startedAtMs":"1","taskToolCall":{"args":{"prompt":"Inspect sample.txt","agentId":"requested-id"}}}}`, func() { forwarded++ })
	appendRows := func(id, rows string) {
		t.Helper()
		file, err := os.OpenFile(filepath.Join(dir, id+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if _, err := file.WriteString(rows); err != nil {
			t.Fatal(err)
		}
	}
	appendRows("10000000-0000-4000-8000-000000000003", `{"role":"user","message":{"content":[{"type":"text","text":"<user_query>Another dispatch</user_query>"}]}}`+"\n")
	appendRows(child, `{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>today</timestamp>\n<user_query>\nInspect sample.txt\n</user_query>"}]}}`+"\n"+`{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"path":"sample.txt"}}]}}`+"\n")
	observer.collect()
	if forwarded != 1 || len(frames) != 1 || !strings.Contains(frames[0], `"parent_tool_use_id":"task-1"`) || !strings.Contains(frames[0], `"name":"Read"`) {
		t.Fatalf("live records = %v, forwarded %d", frames, forwarded)
	}
	observer.collect()
	if len(frames) != 1 {
		t.Fatalf("reread the previous page of the transcript: %v", frames)
	}
	appendRows(child, `{"role":"assistant","message":{"content":[{"type":"text","text":"Verified report"}]}}`+"\n"+`{"type":"turn_ended","status":"success"}`+"\n")
	observer.collect()
	if len(frames) != 4 || !strings.Contains(frames[2], `"text":"Verified report"`) || !strings.Contains(frames[3], `"task_id":"`+child+`"`) || strings.Contains(frames[3], "parent_tool_use_id") {
		t.Fatalf("child report or completion was missing: %v", frames)
	}
}
