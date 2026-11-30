package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestHandoffPromptsAskForAShortAckInsteadOfSilence(t *testing.T) {
	for name, prompt := range map[string]string{
		"workspace system": assistantWorkspaceSystemPrompt,
		"platform":         assistantPlatformExecutionReminder,
		"tool result":      assistantHandoffNotice,
	} {
		// A phase with reasoning only (no text, no tool call) is replayed on
		// resume and rejected by providers, so no prompt may ask for silence.
		if strings.Contains(prompt, "静默") || strings.Contains(prompt, "不再输出说明") || !strings.Contains(prompt, "「"+assistantHandoffAck+"」") {
			t.Fatalf("%s prompt does not ask for the handoff ack: %s", name, prompt)
		}
	}
}

// A fallback after a handoff runs in the new mode's tool set, so the replayed
// context must describe that mode, not the one the turn started in.
func TestFreshPhasePromptFollowsCurrentMode(t *testing.T) {
	h := &assistantHandlers{}
	req := assistantRequest{Messages: []assistantMessage{{Role: "user", Content: "改一下文案"}}}
	platform := h.freshPhasePrompt(req, t.TempDir(), 0)
	req.workspaceMode = true
	workspace := h.freshPhasePrompt(req, t.TempDir(), 1)
	if !strings.Contains(platform, assistantPlatformExecutionReminder) || strings.Contains(platform, "工作区原生文件、补丁和命令直接执行") {
		t.Fatal("platform phase prompt does not describe platform mode")
	}
	if strings.Contains(workspace, assistantPlatformExecutionReminder) || !strings.Contains(workspace, "工作区原生文件、补丁和命令直接执行") {
		t.Fatal("workspace phase prompt still describes platform mode")
	}
	for _, prompt := range []string{platform, workspace} {
		if !strings.Contains(prompt, "改一下文案") {
			t.Fatal("fresh phase prompt lost the transcript")
		}
	}
	if strings.Contains(platform, "本轮之前的阶段已执行过操作") || !strings.Contains(workspace, "本轮之前的阶段已执行过操作") {
		t.Fatal("prior-phase note does not follow the handoff count")
	}
	// A fresh session after a switch must not switch again to redo it.
	if !strings.Contains(workspace, "你现在就在工作区里") || strings.Contains(platform, "你现在就在工作区里") {
		t.Fatal("fresh workspace phase does not say it already entered the workspace")
	}
	req.workspaceMode = false
	if back := h.freshPhasePrompt(req, t.TempDir(), 2); !strings.Contains(back, "本轮已经切回平台模式") {
		t.Fatal("fresh platform phase after a switch does not say it is back in platform mode")
	}
}

func TestHandoffOutlivesOldPhaseError(t *testing.T) {
	s := &AgentToolSession{}
	ctx := context.Background()
	if assistantHandoffOutlivesPhaseError(ctx, s, errAssistantMissingResult) {
		t.Fatal("error without a handoff was ignored")
	}
	s.requestMode(domain.AssistantModeWorkspace)
	if !assistantHandoffOutlivesPhaseError(ctx, s, errAssistantMissingResult) {
		t.Fatal("missing result after a successful handoff failed the turn")
	}
	if !assistantHandoffOutlivesPhaseError(ctx, s, fmt.Errorf("exit status 1; stderr=boom")) {
		t.Fatal("non-zero exit after a successful handoff failed the turn")
	}
	if assistantHandoffOutlivesPhaseError(ctx, s, fmt.Errorf("%w: x", runtime.ErrConversationNotStarted)) {
		t.Fatal("a process that never started cannot have handed off")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if assistantHandoffOutlivesPhaseError(cancelled, s, context.Canceled) {
		t.Fatal("cancellation must still stop the turn")
	}
}

func TestResumeRecoverableOnlyForUnusableJournals(t *testing.T) {
	ctx := context.Background()
	for _, err := range []error{
		errAssistantSessionMissing,
		errors.New("exit status 1; stderr=API Error: 400 the request parameters were rejected by the model provider"),
		errors.New("API Error: 400 {\"error\":\"the conversation must end with a user message\"}"),
		errors.New("API Error: 400 tool_use ids were found without tool_result blocks immediately after"),
		errors.New("API Error: 400 prompt is too long: 210000 tokens > 200000 maximum"),
		errors.New("exit status 1; stderr=maximum context length exceeded"),
		errAssistantMissingResult,
		errors.New("exit status 1"),
	} {
		if !assistantResumeRecoverable(ctx, err) {
			t.Fatalf("unusable journal not recovered: %v", err)
		}
	}
	for _, err := range []error{
		nil,
		errors.New("exit status 1; stderr=network interrupted"),
		errors.New("status code 429: rate limit exceeded"),
		errors.New("status 401 unauthorized"),
		errors.New("insufficient_quota"),
		errAssistantCredentialRejected,
		errAssistantCLIMissing,
		assistantCredentialError{engine: "codex"},
		fmt.Errorf("%w: offline", errAssistantExecutionUnavailable),
		fmt.Errorf("%w: sandbox", runtime.ErrConversationNotStarted),
		runtime.ErrMaxTurns,
		context.Canceled,
	} {
		if assistantResumeRecoverable(ctx, err) {
			t.Fatalf("restarted the native session for %v", err)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if assistantResumeRecoverable(cancelled, errAssistantSessionMissing) {
		t.Fatal("restarted after cancellation")
	}
}

func TestFitAssistantHistoryForPromptBoundsLongConversations(t *testing.T) {
	short := []assistantMessage{
		{Role: "user", Content: "你好"},
		{Role: "assistant", Content: "你好，有什么可以帮你？"},
		{Role: "user", Content: "帮我看看日志"},
	}
	kept, omitted := fitAssistantHistoryForPrompt(short, assistantHistoryMaxRunes, assistantHistoryMessageMaxRunes)
	if omitted != 0 || len(kept) != len(short) {
		t.Fatalf("short history altered: omitted=%d len=%d", omitted, len(kept))
	}
	if formatted := formatAssistantHistoryForPrompt(short, assistantHistoryMaxRunes, assistantHistoryMessageMaxRunes); strings.Contains(formatted, "已省略更早的") {
		t.Fatalf("short history unexpectedly added omission notice: %s", formatted)
	}

	var long []assistantMessage
	for i := 0; i < 40; i++ {
		long = append(long,
			assistantMessage{Role: "user", Content: fmt.Sprintf("第%d轮提问：%s", i, strings.Repeat("问", 2000))},
			assistantMessage{Role: "assistant", Content: fmt.Sprintf("第%d轮回答：%s", i, strings.Repeat("答", 4000))},
		)
	}
	long = append(long, assistantMessage{Role: "user", Content: "LATEST-QUESTION-MUST-SURVIVE"})

	kept, omitted = fitAssistantHistoryForPrompt(long, assistantHistoryCompactRunes, assistantHistoryCompactMessageMaxRunes)
	if omitted == 0 {
		t.Fatal("long history was not compacted")
	}
	if kept[len(kept)-1].Content != "LATEST-QUESTION-MUST-SURVIVE" {
		t.Fatalf("latest user message lost: %q", kept[len(kept)-1].Content)
	}
	if len(kept) < 2 {
		t.Fatalf("expected recent context alongside latest message, got %d", len(kept))
	}
	for _, msg := range kept[:len(kept)-1] {
		if !strings.Contains(msg.Content, "历史消息过长，已截断") && len([]rune(msg.Content)) > assistantHistoryCompactMessageMaxRunes+64 {
			t.Fatalf("oversized older message was not truncated: len=%d", len([]rune(msg.Content)))
		}
	}

	h := &assistantHandlers{}
	req := assistantRequest{Messages: long}
	normal := h.freshPhasePromptWithBudget(req, t.TempDir(), 0, false)
	compact := h.freshPhasePromptWithBudget(req, t.TempDir(), 0, true)
	if !strings.Contains(normal, "LATEST-QUESTION-MUST-SURVIVE") || !strings.Contains(compact, "LATEST-QUESTION-MUST-SURVIVE") {
		t.Fatal("fresh phase prompt dropped the latest user message")
	}
	if !strings.Contains(compact, "已省略更早的") || !strings.Contains(compact, "原原生会话因上下文过长已自动压缩并重建") {
		t.Fatalf("compact prompt missing compaction notices: %.300s", compact)
	}
	if len(compact) >= len(normal) {
		t.Fatalf("compact prompt (%d) should be smaller than normal prompt (%d)", len(compact), len(normal))
	}
}

func TestPhaseProgressIgnoresStatusOnly(t *testing.T) {
	if assistantPhaseProgress(assistantStreamEvent{Kind: "status"}) {
		t.Fatal("status counted as progress")
	}
	for _, kind := range []string{"tool", "text", "answer", "thinking"} {
		if !assistantPhaseProgress(assistantStreamEvent{Kind: kind}) {
			t.Fatalf("%s not counted as progress", kind)
		}
	}
}

func TestWorkspaceFallbackRequiresConfirmedStartFailure(t *testing.T) {
	ctx := context.Background()
	timeout := conversationNotStarted(context.DeadlineExceeded, true)
	if !assistantWorkspaceStartupFailed(ctx, timeout) {
		t.Fatal("a CLI setup deadline must allow recovery while the turn is live")
	}
	for _, err := range []error{
		context.DeadlineExceeded,
		&runtime.ConversationWorkspaceSetupError{Cause: context.DeadlineExceeded},
		conversationNotStarted(context.DeadlineExceeded, false),
		conversationNotStarted(&runtime.ConversationStateError{Message: "shared conversation state"}, true),
		conversationNotStarted(errAssistantExecutionUnavailable, true),
		conversationNotStarted(errAssistantRunnerAccessRevoked, true),
		conversationNotStarted(errRunnerWorkspaceUnavailable, true),
	} {
		if assistantWorkspaceStartupFailed(ctx, err) {
			t.Fatalf("attempted fallback for %v", err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if assistantWorkspaceStartupFailed(canceled, timeout) {
		t.Fatal("a stopped turn must not launch a platform CLI")
	}
}
