package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func TestAssistantVisibleReplyKeepsParagraphsBetweenTools(t *testing.T) {
	var log assistantActivityLog
	log.add(assistantStreamEvent{Kind: "answer", Text: "第一"})
	log.add(assistantStreamEvent{Kind: "answer", Text: "段。"})
	log.add(assistantStreamEvent{Kind: "answer", Text: "第一段。", Full: true})
	log.add(assistantStreamEvent{Kind: "tool", ID: "a", Tool: "issues_list"})
	log.add(assistantStreamEvent{Kind: "toolDone", ID: "a"})
	// The finished block is streamed again after the tool. It stays where it was.
	log.add(assistantStreamEvent{Kind: "answer", Text: "第一段。", Full: true})
	log.add(assistantStreamEvent{Kind: "answer", Text: "第二段。"})
	events := log.snapshot()
	var kinds []string
	for _, event := range events {
		kinds = append(kinds, event.Kind)
	}
	if strings.Join(kinds, ",") != "text,tool,toolDone,text" {
		t.Fatalf("order: %s", strings.Join(kinds, ","))
	}
	if got := assistantVisibleReply("第二段。", events); got != "第一段。\n\n第二段。" {
		t.Fatalf("joined reply: %q", got)
	}
	if got := assistantVisibleReply("第二段。\n\n汇总", events); got != "第一段。\n\n第二段。\n\n汇总" {
		t.Fatalf("tail reply: %q", got)
	}
	log.add(assistantStreamEvent{Kind: "answerReset"})
	left := log.snapshot()
	if len(left) != 2 || left[0].Kind != "tool" || strings.Contains(assistantVisibleReply("", left), "第一段") {
		t.Fatalf("reset kept paragraphs: %+v", left)
	}
	h := &assistantHandlers{}
	prompt := h.turnPrompt(assistantRequest{Messages: []assistantMessage{
		{Role: "user", Content: "先查项目"},
		{Role: "assistant", Content: `{"message":"第一段。","drafts":[]}`},
		{Role: "user", Content: "改查仓库", Trigger: "steer"},
	}}, "", true)
	if !strings.Contains(prompt, "第一段。") || !strings.Contains(prompt, "改查仓库") || !strings.Contains(prompt, "新的要求") {
		t.Fatalf("steer prompt: %s", prompt)
	}
}

func TestCLIParagraphsSurviveTheFinalResult(t *testing.T) {
	lines := []string{
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"第 1 段。"}}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"第 1 段。"}]}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"第 1 段。"},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"第 2 段。"}}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"第 2 段。"}]}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"pwd"}}}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"ok"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"第 10 段。\n\n| 项 | 结果 |\n| 轮次 | 10 |"}]}}`,
	}
	var filter assistantStreamFilter
	var log assistantActivityLog
	for _, line := range lines {
		for _, ev := range assistantStreamEvents(line) {
			if filter.accept(ev) {
				log.add(ev)
			}
		}
	}
	events := log.snapshot()
	var texts []string
	for _, event := range events {
		if event.Kind == "text" {
			texts = append(texts, strings.TrimSpace(event.Text))
		}
	}
	if strings.Join(texts, "|") != "第 1 段。|第 2 段。|第 10 段。\n\n| 项 | 结果 |\n| 轮次 | 10 |" {
		t.Fatalf("paragraphs: %#v\nevents: %+v", texts, events)
	}
	final := "第 10 段。\n\n| 项 | 结果 |\n| 轮次 | 10 |"
	got := assistantVisibleReply(final, events)
	for _, part := range []string{"第 1 段。", "第 2 段。", "第 10 段。", "轮次"} {
		if !strings.Contains(got, part) {
			t.Fatalf("visible reply lost %q: %s", part, got)
		}
	}
	if strings.Count(got, "第 1 段。") != 1 || strings.Count(got, "第 10 段。") != 1 {
		t.Fatalf("paragraph repeated or dropped: %s", got)
	}
}

func TestAssistantVisibleReplyDropsARepeatedParagraph(t *testing.T) {
	events := []domain.AssistantActivityEvent{{Kind: "text", Text: "收到，这是一个新测试对话。"}}
	once := "收到，这是一个新测试对话。"
	for _, final := range []string{once, once + "\n\n" + once, "收到，这是一个新测试对话。 "} {
		if got := assistantVisibleReply(final, events); got != once {
			t.Fatalf("final %q stored %q", final, got)
		}
	}
	parts := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "第一段。"},
		{Kind: "tool", ID: "a"},
		{Kind: "text", Text: "第二段。"},
	}
	if got := assistantVisibleReply("第一段。\n\n第二段。\n\n第一段。\n\n第二段。", parts); got != "第一段。\n\n第二段。" {
		t.Fatalf("whole reply repeated: %q", got)
	}
	if got := assistantVisibleReply("第二段。\n\n汇总", parts); got != "第一段。\n\n第二段。\n\n汇总" {
		t.Fatalf("new tail dropped: %q", got)
	}
}

func TestAssistantReplyKeepsMarkdownSpacing(t *testing.T) {
	var log assistantActivityLog
	for _, piece := range []string{"##", " ", "合入结果", "\n", "| 项 | 值 |", "\n", "|---|---|"} {
		log.add(assistantStreamEvent{Kind: "answer", Text: piece})
	}
	events := log.snapshot()
	const want = "## 合入结果\n| 项 | 值 |\n|---|---|"
	if len(events) != 1 || events[0].Kind != "text" || events[0].Text != want {
		t.Fatalf("stream dropped markdown space: %#v", events)
	}
	broken := []domain.AssistantActivityEvent{{Kind: "text", Text: "##合入结果|项 |值 |\n|---|---|"}}
	if got := assistantVisibleReply(want, broken); got != want {
		t.Fatalf("stored the copy without spaces: %q", got)
	}
	spacedLast := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "第一段。"},
		{Kind: "tool", ID: "a"},
		{Kind: "text", Text: "##合入结果|项 |"},
	}
	if got := assistantVisibleReply("## 合入结果\n| 项 |", spacedLast); got != "第一段。\n\n## 合入结果\n| 项 |" {
		t.Fatalf("earlier paragraph lost while restoring the heading: %q", got)
	}
}

func TestAssistantVisibleReplyPreservesIndentedCode(t *testing.T) {
	const intro = "Minimal example:"
	const code = "    first()\n    second()"
	const final = intro + "\n\n" + code
	reply, ok := recoverNativeAssistantReply(final, "")
	if !ok {
		t.Fatal("native reply was rejected")
	}
	if got := assistantVisibleReply(reply.Message, nil); got != final {
		t.Fatalf("saved reply lost indentation: %q", got)
	}
	var activity assistantActivityLog
	activity.add(assistantStreamEvent{Kind: "answer", Text: "Earlier progress."})
	activity.add(assistantStreamEvent{Kind: "tool", ID: "t1"})
	activity.add(assistantStreamEvent{Kind: "answer", Text: intro})
	if got := assistantVisibleReply(reply.Message, activity.snapshot()); got != "Earlier progress.\n\n"+final {
		t.Fatalf("appending the unstreamed code altered the reply: %q", got)
	}
	activity.add(assistantStreamEvent{Kind: "tool", ID: "t2"})
	line := `{"type":"assistant","message":{"content":[{"type":"text","text":"    first()\n    second()"}]}}`
	for _, event := range assistantStreamEvents(line) {
		activity.add(event)
	}
	if got := assistantVisibleReply(reply.Message, activity.snapshot()); got != "Earlier progress.\n\n"+final {
		t.Fatalf("merging streamed text altered the reply: %q", got)
	}
}

func TestStoppedGenerationKeepsPartialTranscript(t *testing.T) {
	h, user := workbenchFixture(t)
	started := make(chan struct{})
	h.generate = func(ctx context.Context, _ string, _ domain.User) (string, error) {
		sink := ctx.Value(assistantGenerationSinkKey{}).(func(string, any))
		sink("thought", assistantStreamEvent{Kind: "answer", Text: "已经写到这里"})
		sink("thought", assistantStreamEvent{Kind: "tool", ID: "t1", Tool: "issues_list", Text: "正在查看需求"})
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBufferString(`{"projectId":"workbench","sessionId":"partial-chat","messages":[{"role":"user","content":"查一下项目"}]}`))
	h.startGeneration(c)
	if rec.Code != 202 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("generation never wrote")
	}
	g, _ := h.repo.AssistantGeneration(user.ID, "partial-chat")
	if err := h.repo.CancelAssistantGeneration(user.ID, "partial-chat", g.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		saved, _ := h.repo.AssistantSession(user.ID, "partial-chat")
		current, _ := h.repo.AssistantGeneration(user.ID, "partial-chat")
		if current.Status == "cancelled" && len(saved.Messages) == 2 {
			body := saved.Messages[1].Content
			if !strings.Contains(body, "已经写到这里") || !strings.Contains(body, `"stopped":true`) {
				t.Fatalf("partial reply: %s", body)
			}
			var sawTool bool
			for _, event := range saved.Messages[1].Activity {
				if event.Kind == "tool" && event.Tool == "issues_list" {
					sawTool = true
				}
			}
			if !sawTool {
				t.Fatalf("tool row missing: %+v", saved.Messages[1].Activity)
			}
			return
		}
		if current.Status != "running" && current.Status != "cancelled" && current.Status != "" {
			t.Fatalf("generation: %+v", current)
		}
		if time.Now().After(deadline) {
			t.Fatalf("partial transcript was not kept: status=%s messages=%d", current.Status, len(saved.Messages))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSteerContinuesFromPartialTranscript(t *testing.T) {
	for _, tc := range []struct {
		name, cli               string
		runner, login, prefixed bool
	}{
		{"codebuddy cloud", "codebuddy", false, false, false},
		{"codebuddy runner", "codebuddy", true, false, false},
		{"codex login bare model", "codex", true, true, false},
		{"codex login prefixed model", "codex", true, true, true},
		{"codex cloud key", "codex", false, false, true},
		{"cursor cloud bare model", "cursor", false, false, false},
		{"cursor runner prefixed model", "cursor", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, user := workbenchFixture(t)
			stubCLIModelDiscovery(t)
			discoverCLIModels = func(context.Context, string, string) []string { return []string{"claude-opus-5.5", "gpt-6-sol"} }
			credentials := repo.UserCredentialUpdate{CodeBuddyAPIKeyClear: tc.cli != "codebuddy"}
			if !tc.login {
				credentials.CodexAPIKey = "test-codex"
				credentials.AgentCLICredentials = map[string]repo.AgentCLICredentialUpdate{"cursor": {APIKey: "test-cursor"}}
			}
			var err error
			user, err = h.repo.UpdateUserCredentials(user.ID, credentials)
			if err != nil {
				t.Fatal(err)
			}
			target := domain.AssistantExecutionTarget{Pool: domain.ExecutionModeCloud}
			if tc.runner {
				runner := domain.Runner{ID: "steer-runner", OwnerUserID: user.ID, Runtimes: []domain.RunnerRuntime{{Provider: "codex", AuthMode: domain.RuntimeAuthLocal}}}
				if err := h.repo.PutRunner(runner); err != nil {
					t.Fatal(err)
				}
				if err := h.repo.SetRunnerSharedProjects(runner.ID, user.ID, []string{"workbench"}); err != nil {
					t.Fatal(err)
				}
				target = domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: runner.ID}
			}
			// Switch between CodeBuddy models and reset an effort the new one does not support.
			initialModel, selectedModel, initialEffort := "claude-opus-5.5", "gpt-6-sol", "max"
			if tc.cli != "codebuddy" {
				initialModel, selectedModel, initialEffort = tc.cli+":initial", tc.cli+":selected", ""
			}
			messages := []assistantMessage{{Role: "user", Content: "上一轮"}, {Role: "assistant", Content: "上一轮已完成", Model: initialModel}}
			if err := h.repo.PutAssistantSession(user.ID, domain.AssistantSession{ID: "steer-chat", ProjectID: "workbench", Executor: tc.cli, Model: initialModel, ExecutionTarget: &target, Messages: messages}); err != nil {
				t.Fatal(err)
			}
			started := make(chan struct{})
			var mu sync.Mutex
			var prompts []string
			h.generate = func(ctx context.Context, prompt string, _ domain.User) (string, error) {
				mu.Lock()
				prompts = append(prompts, prompt)
				n := len(prompts)
				mu.Unlock()
				if n == 1 {
					sink := ctx.Value(assistantGenerationSinkKey{}).(func(string, any))
					sink("thought", assistantStreamEvent{Kind: "answer", Text: "第一段说明"})
					close(started)
					<-ctx.Done()
					return "", ctx.Err()
				}
				return "已改为查看仓库", nil
			}
			messages = append(messages, assistantMessage{Role: "user", Content: "先查项目"})
			request, _ := json.Marshal(assistantRequest{ProjectID: "workbench", SessionID: "steer-chat", Model: initialModel, Effort: initialEffort, Messages: messages})
			c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(request))
			h.startGeneration(c)
			if rec.Code != 202 {
				t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
			}
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("generation never wrote")
			}
			g, _ := h.repo.AssistantGeneration(user.ID, "steer-chat")
			requestedModel := selectedModel
			if tc.cli != "codebuddy" && !tc.prefixed {
				requestedModel = "selected"
			}
			body, _ := json.Marshal(gin.H{"content": "改查仓库", "model": requestedModel, "effort": "", "approvalMode": "confirm"})
			c, rec = workbenchContext(user, "POST", "/api/assistant/sessions/steer-chat/generation/steer?generationId="+g.ID, bytes.NewBuffer(body))
			c.Params = gin.Params{{Key: "id", Value: "steer-chat"}}
			h.steerGeneration(c)
			if rec.Code != 200 {
				t.Fatalf("steer: %d %s", rec.Code, rec.Body.String())
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				saved, _ := h.repo.AssistantSession(user.ID, "steer-chat")
				current, _ := h.repo.AssistantGeneration(user.ID, "steer-chat")
				if current.Status == "completed" && len(saved.Messages) == 6 {
					if saved.Effort != "" {
						t.Fatalf("follow-up kept the old effort %q", saved.Effort)
					}
					if saved.Executor != tc.cli || saved.Model != selectedModel || saved.Execution() != target || saved.Messages[5].Model != selectedModel {
						t.Fatalf("follow-up changed CLI, model or execution target: %+v", saved)
					}
					if saved.Messages[3].Model != initialModel || !strings.Contains(saved.Messages[3].Content, "第一段说明") {
						t.Fatalf("partial missing: %+v", saved.Messages[3])
					}
					if saved.Messages[4].Content != "改查仓库" || saved.Messages[4].Trigger != "steer" {
						t.Fatalf("steer message: %+v", saved.Messages[4])
					}
					if !strings.Contains(saved.Messages[5].Content, "已改为查看仓库") {
						t.Fatalf("follow-up: %s", saved.Messages[5].Content)
					}
					mu.Lock()
					got := append([]string(nil), prompts...)
					mu.Unlock()
					if len(got) < 2 || !strings.Contains(got[1], "第一段说明") || !strings.Contains(got[1], "改查仓库") {
						t.Fatalf("follow-up prompt: %v", got)
					}
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("steer did not continue: status=%s messages=%d error=%s", current.Status, len(saved.Messages), current.Error)
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}

// A steer on a remembered CodeBuddy model this instance has not listed yet
// (another instance served the picker) refreshes the list instead of
// switching the rest of the turn to the default model.
func TestSteerRefreshesTheModelListBeforeFallingBack(t *testing.T) {
	h, user := workbenchFixture(t)
	stubCLIModelDiscovery(t)
	discoverCLIModels = func(context.Context, string, string) []string { return []string{"claude-opus-5.5"} }
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	started := make(chan struct{})
	h.generate = func(ctx context.Context, _ string, _ domain.User) (string, error) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		return "", ctx.Err()
	}
	c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBufferString(`{"projectId":"workbench","sessionId":"steer-model","messages":[{"role":"user","content":"先查项目"}]}`))
	h.startGeneration(c)
	if rec.Code != 202 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("generation never started")
	}
	// This instance has not seen the model list yet.
	cliModelMu.Lock()
	cliModelCache = map[string]cliModelEntry{}
	cliModelMu.Unlock()
	g, _ := h.repo.AssistantGeneration(user.ID, "steer-model")
	c, rec = workbenchContext(user, "POST", "/api/assistant/sessions/steer-model/generation/steer?generationId="+g.ID, bytes.NewBufferString(`{"content":"改查仓库","model":"claude-opus-5.5","approvalMode":"confirm"}`))
	c.Params = gin.Params{{Key: "id", Value: "steer-model"}}
	h.steerGeneration(c)
	if rec.Code != 200 {
		t.Fatalf("steer: %d %s", rec.Code, rec.Body.String())
	}
	current, _ := h.repo.AssistantGeneration(user.ID, "steer-model")
	if current.Steer == nil || current.Steer.Model != "claude-opus-5.5" {
		t.Fatalf("steer model = %+v, want claude-opus-5.5", current.Steer)
	}
}

// A turn that switches phases (opening a workspace, falling back to the
// platform, a handoff) streams the paragraphs of every phase, while the CLI
// result of the last phase repeats all of that phase's paragraphs. Cursor glues
// them together without the blank line, so neither the whole-reply nor the
// last-paragraph comparison matched and the phase was stored twice.
func TestAssistantVisibleReplyDropsTheLastPhaseResult(t *testing.T) {
	events := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "先查看仓库和运行环境。"},
		{Kind: "tool", ID: "open"},
		{Kind: "status", Text: assistantWorkspaceFallbackStatus},
		{Kind: "text", Text: "工作区这次没有打开。我先核对需求。"},
		{Kind: "tool", ID: "issue"},
		{Kind: "text", Text: "代码还没改。\n\n- 验收：每位会员最多借 3 本。"},
	}
	want := "先查看仓库和运行环境。\n\n工作区这次没有打开。我先核对需求。\n\n代码还没改。\n\n- 验收：每位会员最多借 3 本。"
	for name, final := range map[string]string{
		"glued":     "工作区这次没有打开。我先核对需求。代码还没改。\n\n- 验收：每位会员最多借 3 本。",
		"separated": "工作区这次没有打开。我先核对需求。\n\n代码还没改。\n\n- 验收：每位会员最多借 3 本。",
	} {
		if got := assistantVisibleReply(final, events); got != want {
			t.Fatalf("%s: last phase stored twice:\n%s", name, got)
		}
	}
	// A summary that never streamed is still appended once.
	final := "工作区这次没有打开。我先核对需求。代码还没改。\n\n- 验收：每位会员最多借 3 本。\n\n下一轮继续实现。"
	if got := assistantVisibleReply(final, events); got != want+"\n\n下一轮继续实现。" {
		t.Fatalf("new tail: %q", got)
	}
	// The last segment alone can hold several paragraphs; a result that glues
	// them and adds a summary keeps them once and appends only the summary.
	single := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "先看代码。"},
		{Kind: "tool", ID: "read"},
		{Kind: "text", Text: "改好了。\n\n测试通过。"},
	}
	if got := assistantVisibleReply("改好了。测试通过。\n\n下一步合入。", single); got != "先看代码。\n\n改好了。\n\n测试通过。\n\n下一步合入。" {
		t.Fatalf("last segment glued: %q", got)
	}
	if got := assistantVisibleReply("改好了。测试通过。", single); got != "先看代码。\n\n改好了。\n\n测试通过。" {
		t.Fatalf("last segment glued, no tail: %q", got)
	}
	// Text that merely starts like the last phase is not mistaken for it.
	final = "工作区这次没有打开。我先核对需求。另一个结论。"
	if got := assistantVisibleReply(final, events); !strings.HasSuffix(got, "\n\n"+final) {
		t.Fatalf("different result dropped: %q", got)
	}
}

func TestAssistantVisibleReplyPreservesUnstreamedContinuation(t *testing.T) {
	for _, tc := range []struct{ streamed, final string }{
		{"成功导入 12", "成功导入 128 条需求。"},
		{"The result is pro", "The result is progress."},
		{"Cost: 1", "Cost: 1.25"},
		{"Everything", "Everything is ready."},
		{"Step one.", "Step one.\n\nNext step."},
	} {
		events := []domain.AssistantActivityEvent{
			{Kind: "text", Text: "Opened."},
			{Kind: "tool", ID: "open"},
			{Kind: "text", Text: "Validated."},
			{Kind: "tool", ID: "validate"},
			{Kind: "text", Text: tc.streamed},
		}
		for _, final := range []string{tc.final, "Validated.\n\n" + tc.final} {
			want := "Opened.\n\nValidated.\n\n" + tc.final
			if got := assistantVisibleReply(final, events); got != want {
				t.Errorf("final %q: got %q, want %q", final, got, want)
			}
		}
	}
}

func TestAssistantVisibleReplyKeepsWhitespaceCorrections(t *testing.T) {
	const earlier = "I checked both setting names."
	const streamed = "The configured value is \"read only\"."
	const corrected = "The configured value is \"readonly\"."
	events := []domain.AssistantActivityEvent{
		{Kind: "text", Text: earlier},
		{Kind: "tool", ID: "lookup"},
		{Kind: "text", Text: streamed},
	}
	for _, final := range []string{corrected, corrected + " Keep the default."} {
		got := assistantVisibleReply(final, events)
		if !strings.HasPrefix(got, earlier) || !strings.HasSuffix(got, final) {
			t.Fatalf("stored %q, want the earlier phase and final %q", got, final)
		}
	}
}

func TestAssistantVisibleReplyPreservesRicherMarkdownAndFinalLiterals(t *testing.T) {
	for _, tc := range []struct{ streamed, final, want string }{
		{"## Heading\n| key | value |", "##Heading|key|value|", "## Heading\n| key | value |"},
		{"The literal is \"a + b\".", "The literal is \"a+b\".", "The literal is \"a+b\"."},
		{"Set read only.", "Set readonly.", "Set readonly."},
	} {
		for _, prefix := range []string{"", "Earlier work."} {
			events := []domain.AssistantActivityEvent{}
			want := tc.want
			if prefix != "" {
				events = append(events, domain.AssistantActivityEvent{Kind: "text", Text: prefix}, domain.AssistantActivityEvent{Kind: "tool", ID: "read"})
				want = prefix + "\n\n" + want
			}
			events = append(events, domain.AssistantActivityEvent{Kind: "text", Text: tc.streamed})
			if got := assistantVisibleReply(tc.final, events); got != want {
				t.Errorf("stream=%q final=%q: got %q, want %q", tc.streamed, tc.final, got, want)
			}
		}
	}
}

// The CLI result of a multi-phase turn may differ from the streamed paragraphs
// in layout whitespace only. That is the same paragraph and is stored once;
// a changed literal is still a correction.
func TestAssistantVisibleReplyMatchesPhasesDespiteLayoutWhitespace(t *testing.T) {
	two := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "先看代码。"},
		{Kind: "tool", ID: "read"},
		{Kind: "text", Text: "已修复。 "},
	}
	if got := assistantVisibleReply("已修复。\n\n总结：改了 1 个文件。", two); got != "先看代码。\n\n已修复。 \n\n总结：改了 1 个文件。" {
		t.Fatalf("trailing space: %q", got)
	}
	for name, second := range map[string]string{"trailing space": "第二阶段完成。 ", "double space": "第二阶段  完成。", "tab": "第二阶段\t完成。"} {
		three := []domain.AssistantActivityEvent{
			{Kind: "text", Text: "第一阶段。"},
			{Kind: "tool", ID: "a"},
			{Kind: "text", Text: second},
			{Kind: "tool", ID: "b"},
			{Kind: "text", Text: "第三阶段。"},
		}
		final := strings.ReplaceAll(strings.TrimSpace(second), "  ", " ")
		final = strings.ReplaceAll(final, "\t", " ") + "\n\n第三阶段。\n\n总结。"
		want := "第一阶段。\n\n" + strings.Trim(second, "\r\n") + "\n\n第三阶段。\n\n总结。"
		if got := assistantVisibleReply(final, three); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	// A literal that changed in the result is not the streamed paragraph.
	literal := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "先看配置。"},
		{Kind: "tool", ID: "read"},
		{Kind: "text", Text: "值是 \"read only\"。"},
		{Kind: "tool", ID: "check"},
		{Kind: "text", Text: "完成。"},
	}
	final := "值是 \"readonly\"。\n\n完成。"
	if got := assistantVisibleReply(final, literal); !strings.HasSuffix(got, "\n\n"+final) {
		t.Fatalf("literal correction lost: %q", got)
	}
	// A repeated final copy that differs only in layout is dropped once.
	if got := dropRepeatedReply("完成 了。\n\n完成  了。"); got != "完成 了。" {
		t.Fatalf("layout-only repeat kept: %q", got)
	}
}

func TestAssistantVisibleReplyKeepsIndentationInsideFences(t *testing.T) {
	const block = "```go\nfunc main() {\n\n\tfmt.Println(\"a b\")\n}\n```"
	for _, tc := range []struct{ name, streamed, final, want string }{
		{"removed indentation", block, strings.Replace(block, "\tfmt", "fmt", 1), block},
		{"corrected literal", block, strings.Replace(block, "a b", "ab", 1), strings.Replace(block, "a b", "ab", 1)},
		{"corrected inline code", "Use `read only`.", "Use `readonly`.", "Use `readonly`."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := []domain.AssistantActivityEvent{{Kind: "text", Text: "Earlier."}, {Kind: "tool", ID: "read"}, {Kind: "text", Text: tc.streamed}}
			if got := assistantVisibleReply(tc.final, events); got != "Earlier.\n\n"+tc.want {
				t.Fatalf("got %q, want final phase %q", got, tc.want)
			}
		})
	}
}

func TestAssistantVisibleReplyAcceptsSpaceBetweenPhaseParagraphs(t *testing.T) {
	const expected = "先看代码。\n\n改好了。\n\n测试通过。\n\n下一步合入。"
	events := []domain.AssistantActivityEvent{{Kind: "text", Text: "先看代码。"}, {Kind: "tool", ID: "read"}, {Kind: "text", Text: "改好了。\n\n测试通过。"}}
	for _, sep := range []string{" ", "\u3000"} {
		if got := assistantVisibleReply("改好了。"+sep+"测试通过。\n\n下一步合入。", events); got != expected {
			t.Errorf("separator %q: got %q", sep, got)
		}
	}
}

func TestAssistantVisibleReplyPreservesIndentationWhenQuoteSpansLines(t *testing.T) {
	// A lone apostrophe in a comment (# don't …) or a contraction inside a
	// fenced block must not cause replyContentTokens to treat everything up to
	// the next single-quote on a later line as one token, which would make the
	// two sides look equal even when the CLI has flattened the indentation.
	const block = "```python\n# don't flatten this\ndef f():\n    return 'x'\n```"
	const want = "Earlier.\n\n" + block
	events := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "Earlier."},
		{Kind: "tool", ID: "write"},
		{Kind: "text", Text: block},
	}
	// The CLI strips leading spaces from each line, repeating either the
	// whole reply or only the last phase.
	for _, final := range []string{
		"Earlier.\n\n```python\n# don't flatten this\ndef f():\nreturn 'x'\n```",
		"```python\n# don't flatten this\ndef f():\nreturn 'x'\n```",
	} {
		if got := assistantVisibleReply(final, events); got != want {
			t.Errorf("indentation inside fenced block was lost:\ngot  %q\nwant %q", got, want)
		}
	}
}

// A real Cursor turn: the CLI result glued the phases together, so the fence
// that opened the code block ended up mid-sentence. The streamed layout,
// with the fence on its own line, is the copy to keep.
func TestAssistantVisibleReplyKeepsFenceWhenCLIGluesPhases(t *testing.T) {
	const code = "```python\ndef keep_value(value):\n    return value\n```"
	events := []domain.AssistantActivityEvent{
		{Kind: "text", Text: "先看看目录。"},
		{Kind: "tool", ID: "ls"},
		{Kind: "text", Text: "接着读代码。"},
		{Kind: "tool", ID: "read"},
		{Kind: "text", Text: code},
	}
	const want = "先看看目录。\n\n接着读代码。\n\n" + code
	for name, final := range map[string]string{
		"glued":           "先看看目录。接着读代码。" + code,
		"glued flattened": "先看看目录。接着读代码。```python\ndef keep_value(value):\nreturn value\n```",
	} {
		if got := assistantVisibleReply(final, events); got != want {
			t.Errorf("%s: stored %q\nwant %q", name, got, want)
		}
	}
}

// A lone backtick inside a code block must not swallow the lines up to the
// next backtick, or flattened indentation reads as the same content.
func TestAssistantVisibleReplyPreservesIndentationAfterLoneBacktick(t *testing.T) {
	const block = "Done.\n\n```go\n// split on the ` rune\nfunc f() {\n\treturn\n}\n```"
	final := "Done.\n\n```go\n// split on the ` rune\nfunc f() {\nreturn\n}\n```"
	got := assistantVisibleReply(final, []domain.AssistantActivityEvent{
		{Kind: "text", Text: "Done."},
		{Kind: "tool", ID: "write"},
		{Kind: "text", Text: "```go\n// split on the ` rune\nfunc f() {\n\treturn\n}\n```"},
	})
	if got != block {
		t.Fatalf("indentation after a lone backtick was lost:\ngot  %q\nwant %q", got, block)
	}
}

func TestAssistantVisibleReplyKeepsFlattenedRawString(t *testing.T) {
	for _, lang := range []string{"go", "js"} {
		for _, indent := range []string{"", "    "} {
			block := "```" + lang + "\nconst msg = `line one\n" + indent + "line two`\n```"
			flat := strings.Replace(block, "\n"+indent+"line two", " line two", 1)
			for _, pre := range []string{"", "Earlier.\n\n"} {
				events := []domain.AssistantActivityEvent{}
				if pre != "" {
					events = append(events, domain.AssistantActivityEvent{Kind: "text", Text: "Earlier."}, domain.AssistantActivityEvent{Kind: "tool", ID: "read"})
				}
				events = append(events, domain.AssistantActivityEvent{Kind: "text", Text: block})
				for _, summary := range []string{"", "\n\nTests pass."} {
					for _, final := range []string{flat + summary, pre + flat + summary} {
						if got, want := assistantVisibleReply(final, events), pre+block+summary; got != want {
							t.Errorf("%s: got %q, want %q", lang, got, want)
						}
					}
				}
			}
		}
	}
	// A same-line change to the string's contents is still an explicit final correction.
	original := "```js\nconst msg = `line  one\nline two`\n```"
	final := "```js\nconst msg = `line one line two`\n```"
	if got := assistantVisibleReply(final, []domain.AssistantActivityEvent{{Kind: "text", Text: original}}); got != final {
		t.Fatalf("lost final correction inside the literal: %q", got)
	}
}
