package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravitySubagentObserverReadsEachChildOutcome(t *testing.T) {
	home := t.TempDir()
	parent := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	alpha := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	bravo := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	write := func(path, contents string) {
		t.Helper()
		path = filepath.Join(home, ".gemini", "antigravity-cli", "brain", path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	trace := func(child string) string {
		return filepath.Join(child, ".system_generated", "logs", "transcript.jsonl")
	}
	write(trace(alpha), `{"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"read_file","args":{"path":"sample.txt"}}]}`)
	write(trace(bravo), `{"type":"PLANNER_RESPONSE","status":"ACTIVE","content":"Working"}`)
	observer := antigravitySubagentObserver{home: home}
	observer.observe(`{"event":"step_update","step_update":{"step_type":"subagent","conversation_id":"` + parent + `","subagent_info":{"subagents":[{"conversation_id":"` + alpha + `"},{"conversation_id":"` + bravo + `"},{"conversation_id":"../../other"}]}}}`)
	const report = `{"event":"step_update","step_update":{"step_type":"system_message"}}`
	intermediate := strings.Join(observer.observe(report), "\n")
	if !strings.Contains(intermediate, `"name":"read_file"`) || !strings.Contains(intermediate, `"text":"Working"`) ||
		strings.Contains(intermediate, "loopforge_subagent_outcome") || len(observer.children) != 2 {
		t.Fatalf("intermediate frames = %s, children = %v", intermediate, observer.children)
	}
	check := func(frames []string, id, status, summary string) {
		t.Helper()
		for _, line := range frames {
			var frame map[string]json.RawMessage
			if json.Unmarshal([]byte(line), &frame) == nil && string(frame["event"]) == `"loopforge_subagent_outcome"` {
				var report map[string]string
				if json.Unmarshal([]byte(line), &report) != nil || report["task_id"] != id || report["status"] != status || report["summary"] != summary {
					t.Fatalf("incorrect outcome for %s, got status %q and summary length %d", id, report["status"], len(report["summary"]))
				}
				return
			}
		}
		t.Fatalf("no terminal outcome among %d frames", len(frames))
	}
	summary := "Working " + strings.Repeat("result ", 55000)
	row, _ := json.Marshal(map[string]string{"type": "PLANNER_RESPONSE", "status": "DONE", "content": summary})
	write(trace(bravo), string(row))
	check(observer.observe(report), bravo, "completed", summary)
	write(filepath.Join(parent, ".system_generated", "subagents", alpha+".json"), `{"conversationId":"`+alpha+`","state":"SUBAGENT_STATE_KILLED"}`)
	check(observer.observe(`{"event":"result"}`), alpha, "stopped", "")
	if frames := observer.collect(); len(frames) != 0 {
		t.Fatalf("duplicate outcomes = %v", frames)
	}
}
