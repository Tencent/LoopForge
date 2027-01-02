package runtime

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strconv"
	"testing"

	"agentflow/internal/domain"
)

func TestDSHLiveReasoningFrames(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to load the headless plugin")
	}
	// Exercise the exact module URL the launcher receives. Leave the final
	// message pending while checking the first delta and the coalesced tail.
	script := `
		import assert from 'node:assert/strict';
		const { apply } = await import(process.argv[1]);
		let receive, now = 1000;
		const events = [];
		Date.now = () => now;
		process.stdout.write = line => events.push(JSON.parse(line));
		apply({ on(name, fn) { assert.equal(name, 'agent/assistant-stream'); receive = fn; } });
		function chunk(text, origin) {
			receive({ agent: { id: 'root', session: { header: { origin } } }, frame: {
				type: 'chunk', attemptId: 'attempt-1', chunk: { type: 'reasoning-delta', index: 0, text }
			} });
		}
		chunk('child', 'subagent');
		chunk('first');
		assert.deepEqual(events.map(e => e.text), ['first']);
		chunk(' + ');
		now += 100;
		chunk('next');
		assert.deepEqual(events.map(e => e.text), ['first', ' + next']);
		chunk(' tail');
  await new Promise(r => setTimeout(r, 150));
  assert.deepEqual(events.map(e => e.text), ['first', ' + next', ' tail']);
		receive({agent: { id: 'root', session: { header: {} } }, frame: {
			type: 'chunk', chunk: { type: 'block-end' }
		}});
		assert.deepEqual(events.map(e => e.text), ['first', ' + next', ' tail']);
		assert.ok(events.every(e => e.type === 'thinking_delta' && e.sessionId === 'root' && e.block === 'attempt-1/0'));
	`
	if output, err := exec.Command(node, "--input-type=module", "-e", script, dshReasoningModuleURL).CombinedOutput(); err != nil {
		t.Fatalf("reasoning plugin: %s (%v)", output, err)
	}
}

// An incomplete request can stream reasoning before dsh automatically retries.
func TestDSHReasoningMarksOnlyUncommittedAttempts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to load the headless plugin")
	}
	script := `
  import assert from 'node:assert/strict';
  const { apply } = await import(process.argv[1]);
  const root = { id: 'root', session: { header: {} } };
  const child = { id: 'child', session: { header: { origin: 'subagent' } } };
  const events = [];
  let receive;
  process.stdout.write = line => events.push(JSON.parse(line));
  apply({ on(_name, fn) { receive = fn; } });
  const chunk = (attemptId, text) => receive({ agent: root, frame: {type: 'chunk', attemptId, chunk: {type: 'reasoning-delta', index: 0, text}} });
  const end = (agent, attemptId, outcome) => receive({ agent, frame: {type: 'end', attemptId, outcome} });
  const incomplete = {kind: 'committed', eventType: 'assistant/attempt'};
  const complete = {kind: 'committed', eventType: 'assistant/message'};
  end(root, 'empty', incomplete);
  chunk('first', 'first part');
  chunk('first', ' pending');
  end(child, 'first', incomplete);
  end(root, 'first', incomplete);
  end(root, 'first', incomplete);
  chunk('second', 'successful');
  end(root, 'second', complete);
  chunk('third', 'abandoned');
  end(root, 'third', {kind: 'abandoned'});
  const text = key => events.filter(e => e.block === key + '/0').map(e => e.text).join('');
  assert.match(text('first'), /^first part pending[\s\S]*此尝试未完成/);
  assert.equal(text('second'), 'successful');
  assert.match(text('third'), /^abandoned[\s\S]*此尝试未完成/);
  assert.equal(events.filter(e => e.text.includes('此尝试未完成')).length, 2);
  assert.ok(events.every(e => e.type === 'thinking_delta' && e.sessionId === 'root'));
 `
	if output, err := exec.Command(node, "--input-type=module", "-e", script, dshReasoningModuleURL).CombinedOutput(); err != nil {
		t.Fatalf("reasoning after an interrupted request: %s (%v)", output, err)
	}
}

func TestDSHLoopEmitsLiveReasoning(t *testing.T) {
	var reasoning []string
	observer := NewProtocolObserver(domain.ExecutorDefinition{Kind: AgentCLIDeepSeek, Protocol: "stream-json"}, func(event domain.TelemetryEvent) {
		if event.Name == "agent.reasoning" {
			reasoning = append(reasoning, event.Message)
		}
	})
	send := func(raw string) { observer.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: raw}) }
	send(`{"type":"session","sessionId":"root"}`)
	send(`{"type":"thinking_delta","sessionId":"child","block":"c/0","text":"unrelated"}`)
	send(`{"type":"thinking_delta","sessionId":"root","block":"a/0","text":"first"}`)
	if !slices.Equal(reasoning, []string{"first"}) {
		t.Fatalf("reasoning before the step completed: %q", reasoning)
	}
	send(`{"type":"thinking_delta","sessionId":"root","block":"a/0","text":" tail"}`)
	send(`{"type":"thinking","text":"first tail"}`)
	send(`{"type":"final","text":"done","reason":{"kind":"completed"}}`)
	if !slices.Equal(reasoning, []string{"first", " tail"}) || observer.VisibleOutput() != "done" {
		t.Fatalf("reasoning %q, output %q", reasoning, observer.VisibleOutput())
	}
}

func TestAgentCLITranslatorDeepSeekFlushesHeldTruncatedText(t *testing.T) {
	// kinds 把翻译出的事件压成 "块类型:文本" 序列，便于断言顺序。
	kinds := func(lines []string) []string {
		var out []string
		for _, line := range lines {
			var event struct {
				Type    string
				IsError bool `json:"is_error"`
				Result  string
				Message struct {
					Content []struct{ Type, Text, Thinking string }
				}
			}
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatalf("invalid event %q: %v", line, err)
			}
			switch event.Type {
			case "assistant", "user":
				for _, block := range event.Message.Content {
					out = append(out, block.Type+":"+block.Text+block.Thinking)
				}
			case "result":
				out = append(out, "result:"+strconv.FormatBool(event.IsError)+":"+event.Result)
			}
		}
		return out
	}
	run := func(raws ...string) []string {
		translate := NewAgentCLITranslator(AgentCLIDeepSeek)
		var lines []string
		for _, raw := range raws {
			lines = append(lines, translate(raw)...)
		}
		return kinds(lines)
	}

	for _, tc := range []struct {
		name string
		raws []string
		want []string
	}{
		{
			name: "thinking flushes the held text first",
			raws: []string{
				`{"type":"text","truncated":true,"text":"截断A"}`,
				`{"type":"thinking","text":"想一想"}`,
			},
			want: []string{"text:截断A", "thinking:想一想"},
		},
		{
			name: "tool result flushes the held text first",
			raws: []string{
				`{"type":"text","truncated":true,"text":"截断A"}`,
				`{"type":"tool_result","callId":"c1","status":"completed","result":"ok"}`,
			},
			want: []string{"text:截断A", "tool_result:"},
		},
		{
			name: "a second truncated text flushes the first and is held itself",
			raws: []string{
				`{"type":"text","truncated":true,"text":"截断A"}`,
				`{"type":"text","truncated":true,"text":"截断B"}`,
			},
			want: []string{"text:截断A"},
		},
		{
			name: "final that does not extend the held text keeps the held text",
			raws: []string{
				`{"type":"text","truncated":true,"text":"截断A"}`,
				`{"type":"final","reason":{"kind":"completed"},"text":"另一段总结"}`,
			},
			want: []string{"text:截断A", "result:false:另一段总结"},
		},
		{
			name: "status and session events do not flush the held text",
			raws: []string{
				`{"type":"text","truncated":true,"text":"截断A"}`,
				`{"type":"status","phase":"step_end","usage":{"inputTokens":1}}`,
				`{"type":"session","sessionId":"s-2"}`,
			},
			want: nil,
		},
		{
			name: "failed final without text reports the held text and the error",
			raws: []string{
				`{"type":"text","truncated":true,"text":"截断A"}`,
				`{"type":"error","message":"quota exceeded"}`,
				`{"type":"final","reason":{"kind":"error"}}`,
			},
			want: []string{"text:截断A", "result:true:quota exceeded"},
		},
		{
			name: "failed final repeats progress but reports the CLI error",
			raws: []string{
				`{"type":"text","text":"saved a draft"}`,
				`{"type":"error","message":"upstream failure"}`,
				`{"type":"final","reason":{"kind":"error"},"text":"saved a draft"}`,
			},
			want: []string{"text:saved a draft", "result:true:upstream failure"},
		},
		{
			name: "failed final extends a held text block",
			raws: []string{
				`{"type":"text","truncated":true,"text":"saved"}`,
				`{"type":"final","reason":{"kind":"error"},"text":"saved a draft"}`,
			},
			want: []string{"text:saved a draft", "result:true:DeepSeek Harness 运行结束：error"},
		},
		{
			name: "an error repeated in final is not assistant progress",
			raws: []string{
				`{"type":"error","message":"upstream failure"}`,
				`{"type":"final","reason":{"kind":"error"},"text":"upstream failure"}`,
				`{"type":"final","reason":{"kind":"error"},"text":"late text"}`,
			},
			want: []string{"result:true:upstream failure"},
		},
		{
			name: "failed final without text or error names the reason",
			raws: []string{
				`{"type":"final","reason":{"kind":"aborted"}}`,
			},
			want: []string{"result:true:DeepSeek Harness 运行结束：aborted"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := run(tc.raws...); !slices.Equal(got, tc.want) {
				t.Fatalf("events = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDSHStepUsageSnapshotAndAliases(t *testing.T) {
	translate := NewAgentCLITranslator(AgentCLIDeepSeek)
	translate(`{"type":"session","sessionId":"dsh-sess-1"}`)

	parseDelta := func(lines []string) map[string]int64 {
		t.Helper()
		if len(lines) != 1 {
			t.Fatalf("expected 1 stream_event line, got %d: %q", len(lines), lines)
		}
		var ev struct {
			Type  string `json:"type"`
			Event struct {
				Type  string           `json:"type"`
				Usage map[string]int64 `json:"usage"`
			} `json:"event"`
		}
		if err := json.Unmarshal([]byte(lines[0]), &ev); err != nil {
			t.Fatalf("unmarshal %q: %v", lines[0], err)
		}
		if ev.Type != "stream_event" || ev.Event.Type != "message_delta" {
			t.Fatalf("unexpected event: %+v", ev)
		}
		return ev.Event.Usage
	}

	u1 := parseDelta(translate(`{"type":"status","phase":"step_end","usage":{"inputTokens":100,"outputTokens":20,"cachedInputTokens":500,"cacheCreationTokens":40,"reasoningTokens":10}}`))
	if u1["input_tokens"] != 100 || u1["output_tokens"] != 20 || u1["cache_read_input_tokens"] != 500 || u1["cache_creation_input_tokens"] != 40 || u1["reasoning_tokens"] != 10 {
		t.Fatalf("step 1 usage = %+v", u1)
	}

	u2 := parseDelta(translate(`{"type":"status","phase":"step_end","usage":{"prompt_tokens":150,"completion_tokens":30,"prompt_tokens_details":{"cached_tokens":700},"completion_tokens_details":{"reasoning_tokens":15}}}`))
	if u2["input_tokens"] != 250 || u2["output_tokens"] != 50 || u2["cache_read_input_tokens"] != 1200 || u2["cache_creation_input_tokens"] != 40 || u2["reasoning_tokens"] != 25 {
		t.Fatalf("step 2 cumulative usage = %+v", u2)
	}

	u3 := parseDelta(translate(`{"type":"status","phase":"step_end","usage":{"input_tokens":50,"output_tokens":5,"cachedTokens":300}}`))
	if u3["input_tokens"] != 300 || u3["output_tokens"] != 55 || u3["cache_read_input_tokens"] != 1500 {
		t.Fatalf("step 3 cumulative usage = %+v", u3)
	}
}
