package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"

	"agentflow/internal/locale"
	"agentflow/internal/runtime"
)

const (
	// Progressive compaction budgets used only after CONTEXT_LIMIT_EXCEEDED.
	assistantHistoryMaxRunes               = 60000
	assistantHistoryMessageMaxRunes        = 8000
	assistantHistoryCompactRunes           = 16000
	assistantHistoryCompactMessageMaxRunes = 3000

	assistantContextCompactStatus = "对话上下文接近上限，已自动压缩早期历史并重建会话继续回答。"
)

type assistantHistoryBudget struct {
	maxRunes        int
	maxMessageRunes int
}

var assistantHistoryCompactTiers = []assistantHistoryBudget{
	{maxRunes: assistantHistoryMaxRunes, maxMessageRunes: assistantHistoryMessageMaxRunes},
	{maxRunes: assistantHistoryCompactRunes, maxMessageRunes: assistantHistoryCompactMessageMaxRunes},
}

// assistantContextCompactedError marks a CONTEXT_LIMIT_EXCEEDED error that
// still failed after at least one automatic history compaction attempt.
type assistantContextCompactedError struct {
	err error
}

func (e assistantContextCompactedError) Error() string { return e.err.Error() }
func (e assistantContextCompactedError) Unwrap() error { return e.err }

func assistantHistoryBudgetForLevel(level int) (int, int) {
	if level <= 0 {
		return 0, 0
	}
	if level > len(assistantHistoryCompactTiers) {
		level = len(assistantHistoryCompactTiers)
	}
	b := assistantHistoryCompactTiers[level-1]
	return b.maxRunes, b.maxMessageRunes
}

// fitAssistantHistoryForPrompt keeps the latest turn intact and packs as many
// recent prior messages as fit within maxRunes, truncating oversized older
// messages only when the total transcript actually exceeds maxRunes.
func fitAssistantHistoryForPrompt(messages []assistantMessage, maxRunes, maxMessageRunes int) ([]assistantMessage, int) {
	cleaned := assistantPromptMessages(messages)
	if len(cleaned) == 0 || maxRunes <= 0 {
		return cleaned, 0
	}
	total := 0
	for _, msg := range cleaned {
		total += utf8.RuneCountInString(msg.Content) + 64
	}
	if total <= maxRunes {
		return cleaned, 0
	}
	last := cleaned[len(cleaned)-1]
	used := utf8.RuneCountInString(last.Content) + 64
	keptRev := make([]assistantMessage, 0, len(cleaned))
	keptRev = append(keptRev, last)
	omitted := 0
	for i := len(cleaned) - 2; i >= 0; i-- {
		msg := cleaned[i]
		if maxMessageRunes > 0 && utf8.RuneCountInString(msg.Content) > maxMessageRunes {
			msg.Content = truncateRunes(msg.Content, maxMessageRunes) + "\n…（历史消息过长，已截断）"
		}
		cost := utf8.RuneCountInString(msg.Content) + 64
		if used+cost > maxRunes {
			omitted = i + 1
			break
		}
		used += cost
		keptRev = append(keptRev, msg)
	}
	for i, j := 0, len(keptRev)-1; i < j; i, j = i+1, j-1 {
		keptRev[i], keptRev[j] = keptRev[j], keptRev[i]
	}
	return keptRev, omitted
}

func formatAssistantHistoryForPrompt(messages []assistantMessage, maxRunes, maxMessageRunes int, lang ...locale.Language) string {
	kept, omitted := fitAssistantHistoryForPrompt(messages, maxRunes, maxMessageRunes)
	history, _ := json.Marshal(kept)
	if omitted > 0 {
		if len(lang) > 0 && lang[0] == locale.English {
			return fmt.Sprintf("Earlier messages omitted to fit context: %d. Continue from the recent messages and current workspace.\n", omitted) + string(history)
		}
		if len(lang) > 0 && lang[0] == locale.Vietnamese {
			return fmt.Sprintf("Đã rút gọn %d tin nhắn cũ để vừa giới hạn ngữ cảnh; hãy tiếp tục dựa trên các tin nhắn gần đây và trạng thái workspace hiện tại.\n", omitted) + string(history)
		}
		return fmt.Sprintf("（为避免超出模型上下文上限，已省略更早的 %d 条历史消息；以下为最近对话，请基于最新内容和工作区实际状态继续。）\n", omitted) + string(history)
	}
	return string(history)
}

// nextAssistantCompactLevel picks the next compaction tier (1=60k, 2=16k)
// after CONTEXT_LIMIT_EXCEEDED. When recovering from a resumed native journal,
// rebuilding on tier 1 already drops bulky tool traces even if the text
// transcript itself fits under 60k. On a fresh session, skip tiers that would
// not shrink the replayed history.
func nextAssistantCompactLevel(messages []assistantMessage, currentLevel int, fromResume bool) (int, bool) {
	if fromResume {
		if currentLevel < 1 {
			return 1, true
		}
		return currentLevel, false
	}
	if len(messages) <= 1 {
		return currentLevel, false
	}
	prevMax, prevMsgMax := assistantHistoryBudgetForLevel(currentLevel)
	prevLen := len(formatAssistantHistoryForPrompt(messages, prevMax, prevMsgMax))
	for level := currentLevel + 1; level <= len(assistantHistoryCompactTiers); level++ {
		nextMax, nextMsgMax := assistantHistoryBudgetForLevel(level)
		if len(formatAssistantHistoryForPrompt(messages, nextMax, nextMsgMax)) < prevLen {
			return level, true
		}
	}
	return currentLevel, false
}

// freshPhasePrompt rebuilds the full transcript for a fresh native session.
// req.workspaceMode follows the current phase, so a fallback after a handoff
// describes the new mode rather than the one the turn started in.
func (h *assistantHandlers) freshPhasePrompt(req assistantRequest, sourceRoot string, switches int) string {
	return h.freshPhasePromptWithCompactLevel(req, sourceRoot, switches, 0)
}

func (h *assistantHandlers) freshPhasePromptWithCompactLevel(req assistantRequest, sourceRoot string, switches int, compactLevel int) string {
	maxRunes, maxMsgRunes := assistantHistoryBudgetForLevel(compactLevel)
	prompt := h.turnPromptWithBudget(req, sourceRoot, false, maxRunes, maxMsgRunes)
	if compactLevel > 0 {
		prompt += req.language.Text("\n（原原生会话因上下文过长已自动压缩并重建，请基于保留的近期对话与当前状态继续完成用户请求。）", "\nThe original session exceeded its context window and was condensed. Continue from the retained history and current state.", "\n(Phiên gốc vượt giới hạn ngữ cảnh nên đã được nén và tạo lại tự động; hãy tiếp tục xử lý yêu cầu dựa trên lịch sử gần đây và trạng thái hiện tại.)")
	}
	if switches > 0 {
		// The fresh session has no record of the switch it continues from.
		prompt += req.language.Text("\n本轮之前的阶段已执行过操作。先核对工作区实际文件与状态，避免重复执行。", "\nEarlier phases may have taken actions. Check the current workspace and state before repeating them. ", "\nCác pha trước trong lượt này có thể đã thực thi thao tác. Hãy kiểm tra tệp và trạng thái thực tế trong workspace trước để tránh chạy lại.")
		if req.workspaceMode {
			prompt += req.language.Text("本轮已经进入工作区模式，你现在就在工作区里：直接用原生文件与命令工具继续，不要再调用 workbench_workspace_open 或 workbench_platform_mode，除非任务确实需要换运行环境或回到平台管理。", "You are now in the workspace. Continue using native file and command tools. Use workbench_platform_mode only when you need to change the environment or manage the platform.", "Lượt này đã ở chế độ workspace: hãy dùng trực tiếp công cụ tệp và lệnh gốc để tiếp tục, không gọi lại workbench_workspace_open hoặc workbench_platform_mode trừ khi cần đổi môi trường hoặc quay lại quản lý nền tảng.")
		} else {
			prompt += req.language.Text("本轮已经切回平台模式：直接用平台工具继续，不要为重做上一阶段的操作再切换模式。", "The turn has returned to platform mode. Continue with platform tools without repeating actions from previous phases.", "Lượt này đã quay lại chế độ nền tảng: dùng trực tiếp công cụ nền tảng để tiếp tục, không chuyển chế độ lại để làm lại pha trước.")
		}
	}
	return prompt
}

// assistantResumeRejectedRe matches providers refusing a replayed native
// journal: a 400/422, or the wording CodeBuddy, Claude and OpenAI-compatible
// gateways use for a transcript whose structure they reject.
var assistantResumeRejectedRe = regexp.MustCompile(`(?i)(must end with a user message|request parameters were rejected|invalid_request_error|invalid request|tool_use[^\n]*without[^\n]*tool_result|unexpected[^\n]*tool_use_id|missing[^\n]*tool_result|each tool_use[^\n]*must have[^\n]*tool_result|(?:status|status code|http)[ =:]*(?:400|422)\b|\b(?:400|422) bad request)`)

// assistantContextLimitExceeded reports whether err failed because the
// conversation exceeded the model's context window.
func assistantContextLimitExceeded(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && classifyAssistantFailure(ctx, err).Code == "CONTEXT_LIMIT_EXCEEDED"
}

// assistantPhaseProgress reports whether an event shows the CLI got past
// replaying its journal: model output or a tool call. A phase that failed
// with none of these executed nothing and can safely start over.
func assistantPhaseProgress(ev assistantStreamEvent) bool {
	switch ev.Kind {
	case "tool", "toolDone", "toolEnd", "text", "answer", "agentText", "agentModel", "draftStart", "draftDelta", "thinking", "thinkingStart":
		return true
	}
	return false
}

// assistantResumeRecoverable reports whether resuming a native session failed
// because the journal itself is unusable (missing, overflowed its context
// window, or rejected by the provider) rather than for a reason a fresh
// session would hit again or that the user must fix: cancellation,
// credentials, an unavailable execution machine, a missing CLI, rate limits,
// quota or network failures.
func assistantResumeRecoverable(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	if errors.Is(err, errAssistantSessionMissing) {
		return true
	}
	var credential assistantCredentialError
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, runtime.ErrConversationNotStarted) || errors.Is(err, errAssistantExecutionUnavailable) ||
		errors.Is(err, errAssistantCredentialRejected) || errors.Is(err, errAssistantCLIMissing) ||
		errors.Is(err, runtime.ErrMaxTurns) || errors.As(err, &credential) {
		return false
	}
	failure := classifyAssistantFailure(ctx, err)
	if failure.Code == "CONTEXT_LIMIT_EXCEEDED" {
		return true
	}
	if assistantResumeRejectedRe.MatchString(err.Error()) {
		// A rejection wording outranks generic exit codes, but never an
		// explicit provider cause such as authentication or rate limiting.
		return assistantFailureGeneric(failure.Code)
	}
	return failure.Code == "MISSING_RESULT" || failure.Code == "CLI_EXIT_NONZERO"
}

const assistantWorkspaceFallbackStatus = "工作区启动失败，已回到平台模式，继续本轮对话。"

const assistantWorkspaceFallbackPrompt = "工作区启动失败。本轮请用平台工具继续处理用户请求，如实说明仍需工作区的步骤。后续轮次有需要时可重新打开工作区。"

// Recovery requires a workspace-specific failure and confirmation that the
// CLI did not run. A lost runner response cannot provide that confirmation.
func assistantWorkspaceStartupFailed(ctx context.Context, err error) bool {
	var workspaceErr *runtime.ConversationWorkspaceSetupError
	var stateErr *runtime.ConversationStateError
	return ctx.Err() == nil && errors.Is(err, runtime.ErrConversationNotStarted) &&
		errors.As(err, &workspaceErr) && !errors.As(err, &stateErr) &&
		!errors.Is(err, errAssistantExecutionUnavailable) && !errors.Is(err, errAssistantRunnerAccessRevoked) &&
		!errors.Is(err, errRunnerWorkspaceUnavailable)
}

// assistantHandoffOutlivesPhaseError reports whether a phase error should be
// ignored because a mode handoff already succeeded in that phase. The old CLI
// may end without type=result once it has nothing left to do; failing the
// turn there would leave the session in the old mode.
func assistantHandoffOutlivesPhaseError(ctx context.Context, s *AgentToolSession, err error) bool {
	return err != nil && s != nil && s.requestedMode() != "" && ctx.Err() == nil && !errors.Is(err, runtime.ErrConversationNotStarted)
}
