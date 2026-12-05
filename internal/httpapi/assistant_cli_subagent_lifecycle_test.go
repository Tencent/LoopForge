package httpapi

import (
	"encoding/json"
	"testing"

	"agentflow/internal/runtime"
)

func TestAssistantCLIReportsNativeSubagentOutcomes(t *testing.T) {
	cases := []struct {
		provider string
		start    string
		receipt  string
		outcome  string
		want     string
		failed   bool
	}{
		{
			provider: runtime.AgentCLIZCode,
			start:    `{"type":"model.streaming","payload":{"kind":"tool_call","toolName":"Agent","toolCallId":"call","input":{"subagent_type":"role-review"}}}`,
			receipt:  `{"type":"tool.updated","payload":{"kind":"result","toolCallId":"call","result":{"success":true,"content":[{"type":"text","text":"Async agent launched successfully.\ntask_id: agent_child"}]}}}`,
			outcome:  `{"type":"session.updated","payload":{"taskKind":"subagent","toolCallId":"call","taskId":"agent_child","status":"completed"}}`,
			want:     "completed",
		},
		{
			provider: runtime.AgentCLIDeepSeek,
			start:    `{"type":"tool_call","callId":"call","tool":"subagent","input":{"agentPreset":"role-review","description":"Review"}}`,
			receipt:  `{"type":"tool_result","callId":"call","status":"completed","result":"started subagent child"}`,
			outcome:  `{"type":"loopforge_subagent_end","taskId":"child","reason":"aborted","summary":"Interrupted"}`,
			want:     "cancelled",
			failed:   true,
		},
		{
			provider: runtime.AgentCLIKimi,
			start:    `{"role":"assistant","tool_calls":[{"id":"call","function":{"name":"Agent","arguments":"{}"}}]}`,
			outcome:  `{"role":"tool","tool_call_id":"call","content":"agent_id: agent-1\nactual_subagent_type: explore\nstatus: failed\nstop_reason: error\n\nsubagent error: test failure"}`,
			want:     "failed",
			failed:   true,
		},
		{
			provider: runtime.AgentCLIKimi,
			start:    `{"role":"assistant","tool_calls":[{"id":"call","function":{"name":"Agent","arguments":"{}"}}]}`,
			outcome:  `{"role":"tool","tool_call_id":"call","content":"subagent error: Subagent type \"missing\" is not allowed for this agent."}`,
			failed:   true,
		},
		{
			provider: runtime.AgentCLIOpenCode,
			start:    `{"type":"tool_use","sessionID":"main","part":{"callID":"call","tool":"task","state":{"status":"running","input":{"subagent_type":"role-review"}}}}`,
			outcome:  `{"type":"tool_use","sessionID":"main","part":{"callID":"call","tool":"task","state":{"status":"completed","input":{"subagent_type":"role-review"},"output":"Done."}}}`,
		},
		{
			provider: runtime.AgentCLICursor,
			start:    `{"type":"tool_call","subtype":"started","call_id":"call","tool_call":{"taskToolCall":{"args":{"description":"Review"}}}}`,
			outcome:  `{"type":"tool_call","subtype":"completed","call_id":"call","tool_call":{"taskToolCall":{"result":{"error":{"message":"Could not run named role"}}}}}`,
			failed:   true,
		},
		{
			provider: runtime.AgentCLIAntigravity,
			start:    `{"event":"step_update","step_update":{"step_type":"subagent","conversation_id":"main","step_index":2,"state":"ACTIVE","subagent_info":{"subagents":[{"type_name":"role-review","role":"Reviewer","initial_prompt":"Review changes"}]}}}`,
			receipt:  `{"event":"step_update","step_update":{"step_type":"subagent","conversation_id":"main","step_index":2,"state":"DONE","subagent_info":{"subagents":[{"type_name":"role-review","conversation_id":"child"}]}}}`,
			outcome:  `{"event":"loopforge_subagent_outcome","task_id":"child","status":"completed","summary":"Reviewed"}`,
			want:     "completed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			translate := runtime.NewAgentCLITranslator(tc.provider)
			var tasks assistantBackgroundTasks
			var session AgentToolSession
			consume := func(line string, kind string) []assistantStreamEvent {
				var out []assistantStreamEvent
				for _, normalized := range translate(line) {
					for _, event := range assistantStreamEventsWithTasks(normalized, &tasks) {
						session.trackDispatch(event)
						if event.Kind == kind {
							out = append(out, event)
						}
					}
				}
				return out
			}
			start := consume(tc.start, "tool")
			if len(start) != 1 || !assistantDispatchTool(start[0].Tool) || !session.dispatchRunning() {
				t.Fatalf("start = %+v, running = %v", start, session.dispatchRunning())
			}
			if tc.receipt != "" {
				if receipt := consume(tc.receipt, "toolDone"); len(receipt) != 0 || !session.dispatchRunning() {
					t.Fatalf("dispatch was settled by its receipt: %+v", receipt)
				}
			}
			done := consume(tc.outcome, "toolDone")
			if len(done) != 1 || done[0].ID != start[0].ID || done[0].Failed != tc.failed ||
				done[0].Outcome != tc.want || session.dispatchRunning() {
				t.Fatalf("outcome = %+v, running = %v", done, session.dispatchRunning())
			}
		})
	}
}

func TestCursorACPTaskReportsErrorOnCompletedToolCall(t *testing.T) {
	acp := &assistantACP{session: "session"}
	var tasks assistantBackgroundTasks
	start := acp.update(json.RawMessage(`{"sessionId":"session","update":{"sessionUpdate":"tool_call","toolCallId":"call","title":"Task: Subagent task","status":"pending","kind":"other","rawInput":{"_toolName":"task"}}}`))
	if len(start) != 1 {
		t.Fatalf("start = %v", start)
	}
	initial := assistantStreamEventsWithTasks(start[0], &tasks)
	if len(initial) != 1 || initial[0].Tool != "Task" {
		t.Fatalf("start = %+v", initial)
	}
	result := acp.update(json.RawMessage(`{"sessionId":"session","update":{"sessionUpdate":"tool_call_update","toolCallId":"call","status":"completed","rawOutput":{"error":{"message":"Unknown role"}}}}`))
	if len(result) != 1 {
		t.Fatalf("result = %v", result)
	}
	events := assistantStreamEventsWithTasks(result[0], &tasks)
	if len(events) != 1 || events[0].ID != "call" || events[0].Kind != "toolDone" || !events[0].Failed {
		t.Fatalf("terminal = %+v", events)
	}
}

func TestOpenCodeWorkspaceNativeEventsSettleTaskBeforeTurnEnds(t *testing.T) {
	translate := runtime.NewAgentCLITranslator(runtime.AgentCLIOpenCode)
	var tasks assistantBackgroundTasks
	consume := func(line string) (events []assistantStreamEvent) {
		for _, normalized := range translate(line) {
			events = append(events, assistantStreamEventsWithTasks(normalized, &tasks)...)
		}
		return
	}
	consume(`{"type":"loopforge_opencode_observer","sessionID":"parent","loopforge_native":true}`)
	start := consume(`{"type":"tool_use","sessionID":"parent","loopforge_native":true,"part":{"callID":"task-1","tool":"task","state":{"status":"running"}}}`)
	if len(start) != 1 || start[0].Kind != "tool" || start[0].ID != "task-1" {
		t.Fatalf("start = %+v", start)
	}
	if duplicate := consume(`{"type":"tool_use","sessionID":"parent","part":{"callID":"task-1","tool":"task","state":{"status":"completed"}}}`); len(duplicate) != 0 {
		t.Fatalf("stock stdout duplicated the observer stream: %+v", duplicate)
	}
	if child := consume(`{"type":"tool_use","sessionID":"child","loopforge_native":true,"part":{"callID":"read-1","tool":"read","state":{"status":"running"}}}`); len(child) != 0 {
		t.Fatalf("child emitted before its dispatch was identified: %+v", child)
	}
	bound := consume(`{"type":"tool_use","sessionID":"parent","loopforge_native":true,"part":{"callID":"task-1","tool":"task","state":{"status":"running","metadata":{"sessionId":"child"}}}}`)
	if len(bound) != 1 || bound[0].ID != "read-1" || bound[0].Parent != "task-1" {
		t.Fatalf("child steps were not replayed under their dispatch: %+v", bound)
	}
	childReply := consume(`{"type":"text_delta","sessionID":"child","loopforge_native":true,"part":{"id":"text-1","text":"Veri"}}`)
	if len(childReply) != 1 || childReply[0].Kind != "agentText" || childReply[0].Parent != "task-1" || childReply[0].Text != "Veri" {
		t.Fatalf("child reply did not stream under its dispatch: %+v", childReply)
	}
	consume(`{"type":"text","sessionID":"child","loopforge_native":true,"part":{"id":"text-1","text":"Verified."}}`)
	end := consume(`{"type":"tool_use","sessionID":"parent","loopforge_native":true,"part":{"callID":"task-1","tool":"task","state":{"status":"completed","metadata":{"sessionId":"child"},"output":"Wrapper with a report"}}}`)
	if len(end) != 1 || end[0].Kind != "toolDone" || end[0].ID != start[0].ID || end[0].Failed || end[0].Output != "Verified." {
		t.Fatalf("end = %+v", end)
	}
	if delta := consume(`{"type":"text_delta","sessionID":"parent","loopforge_native":true,"part":{"id":"text-1","text":"Verified."}}`); len(delta) == 0 {
		t.Fatal("native live answer was dropped")
	}
	if frames := translate(`{"type":"result","sessionID":"parent","loopforge_native":true}`); len(frames) == 0 {
		t.Fatal("native idle event did not close the turn")
	}
}

func TestDeepSeekHarnessStreamsChildFramesUnderTheirDispatch(t *testing.T) {
	translate := runtime.NewAgentCLITranslator(runtime.AgentCLIDeepSeek)
	var tasks assistantBackgroundTasks
	consume := func(line string) (events []assistantStreamEvent) {
		for _, normalized := range translate(line) {
			events = append(events, assistantStreamEventsWithTasks(normalized, &tasks)...)
		}
		return
	}
	consume(`{"type":"tool_call","callId":"dispatch","tool":"subagent","input":{"description":"Inspect a sample"}}`)
	if got := consume(`{"type":"loopforge_subagent_activity","taskId":"child","event":{"type":"text_delta","block":"block","text":"Reading "}}`); len(got) != 0 {
		t.Fatalf("child event emitted before the launch was correlated: %+v", got)
	}
	got := consume(`{"type":"tool_result","callId":"dispatch","status":"completed","result":"started subagent child"}`)
	if len(got) != 1 || got[0].Parent != "dispatch" || got[0].Kind != "agentText" || got[0].Text != "Reading " {
		t.Fatalf("buffered delta = %+v", got)
	}
	got = consume(`{"type":"loopforge_subagent_activity","taskId":"child","event":{"type":"tool_call","callId":"read","tool":"read","input":{"path":"sample"}}}`)
	if len(got) != 1 || got[0].Parent != "dispatch" || got[0].Kind != "tool" || got[0].ID != "read" {
		t.Fatalf("child tool = %+v", got)
	}
	got = consume(`{"type":"loopforge_subagent_end","taskId":"child","reason":"completed","summary":"Finished reading"}`)
	if len(got) != 1 || got[0].Parent != "" || got[0].Kind != "toolDone" || got[0].ID != "dispatch" || got[0].Output != "Finished reading" {
		t.Fatalf("child completion = %+v", got)
	}
}
