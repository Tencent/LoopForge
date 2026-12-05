package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	write(trace(alpha), `{"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"read_file"}]}`)
	write(trace(bravo), `{"type":"PLANNER_RESPONSE","status":"ACTIVE","content":"Working"}`)
	observer := antigravitySubagentObserver{home: home}
	observer.observe(`{"event":"step_update","step_update":{"step_type":"subagent","conversation_id":"` + parent + `","subagent_info":{"subagents":[{"conversation_id":"` + alpha + `"},{"conversation_id":"` + bravo + `"},{"conversation_id":"../../other"}]}}}`)
	const report = `{"event":"step_update","step_update":{"step_type":"system_message"}}`
	if frames := observer.observe(report); len(frames) != 0 || len(observer.children) != 2 {
		t.Fatalf("intermediate frames = %v, children = %v", frames, observer.children)
	}
	check := func(frames []string, id, status string) {
		t.Helper()
		var frame map[string]string
		if len(frames) != 1 || json.Unmarshal([]byte(frames[0]), &frame) != nil ||
			frame["task_id"] != id || frame["status"] != status {
			t.Fatalf("frames = %v", frames)
		}
	}
	write(trace(bravo), `{"type":"PLANNER_RESPONSE","status":"DONE","content":"Finished Bravo"}`)
	check(observer.observe(report), bravo, "completed")
	write(filepath.Join(parent, ".system_generated", "subagents", alpha+".json"), `{"conversationId":"`+alpha+`","state":"SUBAGENT_STATE_KILLED"}`)
	check(observer.observe(`{"event":"result"}`), alpha, "stopped")
	if frames := observer.outcomes(); len(frames) != 0 {
		t.Fatalf("duplicate outcomes = %v", frames)
	}
}
