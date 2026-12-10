package httpapi

import (
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/locale"
)

func TestClarifyThoughtStreamKeepsBlockBoundaries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var emitted []any
		stream := clarifyThoughtStream{emit: func(event string, payload any) {
			if event != "thought" {
				t.Fatalf("unexpected event %q", event)
			}
			emitted = append(emitted, payload)
		}}
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Look"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: " at\n"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "需求"})
		stream.handle(assistantStreamEvent{Kind: "tool", Tool: "read"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Next"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Next step.", Full: true})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Separate block.", Full: true})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Parent"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Child", Parent: "agent-1"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: " reasoning", Parent: "agent-1"})
		stream.Finish()

		want := []any{
			clarifyThinkingBlock{"thinking", 1, "Look"},
			clarifyThinkingBlock{"thinking", 1, "Look at\n需求"},
			map[string]string{"kind": "tool", "tool": "read", "text": "正在调用 read"},
			clarifyThinkingBlock{"thinking", 2, "Next"},
			clarifyThinkingBlock{"thinking", 2, "Next step."},
			clarifyThinkingBlock{"thinking", 3, "Separate block."},
			clarifyThinkingBlock{"thinking", 4, "Parent"},
			clarifyThinkingBlock{"thinking", 5, "Child"},
			clarifyThinkingBlock{"thinking", 5, "Child reasoning"},
		}
		if !reflect.DeepEqual(emitted, want) {
			t.Fatalf("thought stream = %#v, want %#v", emitted, want)
		}
	})
}

func TestClarifyThoughtStreamFlushesHeldTailWhenBlockGoesQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var emitted []any
		stream := clarifyThoughtStream{emit: func(_ string, payload any) {
			mu.Lock()
			emitted = append(emitted, payload)
			mu.Unlock()
		}}
		snapshot := func() []any {
			mu.Lock()
			defer mu.Unlock()
			return append([]any(nil), emitted...)
		}
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Draft"})
		time.Sleep(50 * time.Millisecond)
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: " the reply."})
		if got := snapshot(); len(got) != 1 {
			t.Fatalf("tail sent before the interval: %#v", got)
		}
		// The model now writes a hidden submit call: no more stream events.
		time.Sleep(clarifyThoughtInterval)
		synctest.Wait()
		want := []any{
			clarifyThinkingBlock{"thinking", 1, "Draft"},
			clarifyThinkingBlock{"thinking", 1, "Draft the reply."},
		}
		if got := snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("quiet block = %#v, want %#v", got, want)
		}
		stream.Finish()
		if got := snapshot(); len(got) != 2 {
			t.Fatalf("finish repeated a sent block: %#v", got)
		}

		// A block that closes before the timer fires is sent once.
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Next"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: " step"})
		stream.handle(assistantStreamEvent{Kind: "tool", Tool: "read"})
		time.Sleep(2 * clarifyThoughtInterval)
		synctest.Wait()
		if got := snapshot(); len(got) != 5 || !reflect.DeepEqual(got[3], clarifyThinkingBlock{"thinking", 2, "Next step"}) {
			t.Fatalf("closed block = %#v", got)
		}
	})
}

func TestClarifyThoughtReplayRetainsLatestSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		job := &clarifyJob{subs: make(map[chan clarifyJobEvent]struct{}), done: make(chan struct{})}
		job.publish("open", "session")
		stream := clarifyThoughtStream{emit: job.publish}
		const updates = clarifyThoughtCap + 10
		for i := 0; i < updates; i++ {
			time.Sleep(time.Second)
			stream.handle(assistantStreamEvent{Kind: "thinking", Text: "x"})
		}
		ch, replay, _, _, _ := job.subscribe()
		defer job.unsubscribe(ch)
		want := clarifyThinkingBlock{"thinking", 1, strings.Repeat("x", updates)}
		if len(replay) != 2 || replay[0].Type != "open" || replay[1].Seq != updates+1 || replay[1].Payload != want {
			t.Fatalf("reconnect after %d updates: %#v", updates, replay)
		}
		stream.handle(assistantStreamEvent{Kind: "thinkingStart"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "fresh"})
		if got := <-ch; got.Seq != updates+2 || got.Payload != (clarifyThinkingBlock{"thinking", 2, "fresh"}) {
			t.Fatalf("live event after replay = %#v", got)
		}
	})
}

// English mode drops Han-carrying thinking fragments per event, the same way
// the unbuffered stream drops them: the Han-free text around a mid-block
// Chinese quote keeps streaming instead of the block freezing at its last
// Han-free snapshot, and a Han-only block never opens a row.
func TestClarifyThoughtStreamEnglishModeKeepsStreamingAroundHanFragments(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var emitted []any
		stream := clarifyThoughtStream{lang: locale.English, emit: func(event string, payload any) {
			if event != "thought" {
				t.Fatalf("unexpected event %q", event)
			}
			emitted = append(emitted, payload)
		}}
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Reading the work item "})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "titled 登录页 "})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "and then I will check the API handler and decide on 3 questions."})
		stream.Finish()
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "需求分析开始"})
		stream.handle(assistantStreamEvent{Kind: "thinking", Text: "Next English block."})
		stream.Finish()

		want := []any{
			clarifyThinkingBlock{"thinking", 1, "Reading the work item "},
			clarifyThinkingBlock{"thinking", 1, "Reading the work item and then I will check the API handler and decide on 3 questions."},
			clarifyThinkingBlock{"thinking", 2, "Next English block."},
		}
		if !reflect.DeepEqual(emitted, want) {
			t.Fatalf("thought stream = %#v, want %#v", emitted, want)
		}
	})
}
