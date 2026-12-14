package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestFileStreamProgressKeepsOnlyByteCounts(t *testing.T) {
	var tasks assistantBackgroundTasks
	var filter assistantStreamFilter
	var log assistantActivityLog
	read := func(body string) []assistantStreamEvent {
		var out []assistantStreamEvent
		for _, e := range assistantStreamEventsWithTasks(`{"type":"stream_event","event":`+body+`}`, &tasks) {
			if filter.accept(e) {
				out = append(out, e)
				log.add(e)
			}
		}
		return out
	}
	start := read(`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","name":"Write","id":"w","input":{}}}`)
	if len(start) != 1 || start[0].Tool != "Write" {
		t.Fatal(start)
	}
	delta := func(index int) []assistantStreamEvent {
		return read(fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":%q}}`, index, strings.Repeat("never-broadcast", 60)))
	}
	if len(delta(3)) != 0 {
		t.Fatal("mixed argument streams")
	}
	p := delta(2)
	if len(p) != 1 || p[0].ArgumentBytes != 900 || p[0].ID != "w" {
		t.Fatal(p)
	}
	if len(delta(2)) != 0 {
		t.Fatal("not throttled")
	}
	tasks.fileInput.last = tasks.fileInput.last.Add(-3 * time.Second)
	if q := delta(2); len(q) != 1 || q[0].ArgumentBytes != 2700 {
		t.Fatal(q)
	}
	rows := log.snapshot()
	data, _ := json.Marshal(rows)
	if len(rows) != 1 || rows[0].ArgumentBytes != 2700 || strings.Contains(string(data), "never-broadcast") {
		t.Fatal("snapshot must hold only one row without file body")
	}
	read(`{"type":"content_block_stop","index":2}`)
	if len(delta(2)) != 0 {
		t.Fatal("late data resurrected progress")
	}
	read(`{"type":"content_block_start","index":3,"content_block":{"type":"tool_use","name":"submit_assistant_reply","id":"r","input":{}}}`)
	if q := delta(3); len(q) != 1 || q[0].Kind != "draftDelta" {
		t.Fatal("legitimate reply draft was suppressed")
	}
}

func TestConversationBuildProgressAndCancellation(t *testing.T) {
	var rows assistantActivityLog
	session := &AgentToolSession{Notify: func(kind string, e any) { rows.add(e.(assistantStreamEvent)) }}
	ctx, cancel := context.WithCancel(t.Context())
	observe := runtime.DockerBuildProgressObserver(withAssistantDockerBuildProgress(ctx, session))
	for _, step := range []string{"启动构建", "读取基础镜像信息", "导出镜像"} {
		observe(domain.WorkspaceImageBuildProgress{ID: "test", Step: step})
	}
	observe(domain.WorkspaceImageBuildProgress{ID: "test", Done: true})
	cancel()
	observe(domain.WorkspaceImageBuildProgress{ID: "late", Step: "after cancellation"})
	history := rows.snapshot()
	if len(history) != 3 || history[0].Detail != "导出镜像" || history[1].Kind != "toolDone" || history[2].Kind != "status" {
		t.Fatal(history)
	}
}
func TestVisibleReplyJoinsTrailingPunctuationAcrossTools(t *testing.T) {
	events := []assistantStreamEvent{{Kind: "text", Text: "正在生成页面"}, {Kind: "tool", Tool: "Write"}, {Kind: "text", Text: "。"}, {Kind: "text", Text: "已交付。"}}
	if got := assistantVisibleReply("已交付。", events); got != "正在生成页面。\n\n已交付。" {
		t.Fatal(got)
	}
}

func TestAssistantStreamCLIInitIsNotAModelResponse(t *testing.T) {
	events := assistantStreamEventsWithTasks(`{"type":"system","subtype":"init"}`, &assistantBackgroundTasks{})
	if len(events) != 1 || events[0].Kind != "status" || events[0].Text != "执行器已就绪，正在等待模型响应…" {
		t.Fatalf("unexpected startup status: %+v", events)
	}
}
