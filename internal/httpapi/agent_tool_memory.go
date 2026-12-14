package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
)

const assistantMemoryTool = "workbench_memory_save"

// memoryToolOffered reports whether Main Bot may suggest a private
// memory this turn: only after the user turned memory on. Read-only IM Bots
// share the Main Bot session type but write nothing, so they never get it.
func (h *agentToolGateway) memoryToolOffered(session *AgentToolSession) bool {
	if session == nil || session.Mode != AgentToolAssistant || session.ProjectID != "" || session.RunID != "" || session.SpaceID != "" || (session.ChatOwnerID > 0 && session.ChatOwnerID != session.UserID) || session.ExecMode.ReadOnly || session.sopDesigner() || session.UserID <= 0 || h.deps == nil || h.repo == nil {
		return false
	}
	if assistantSessionOriginFrom(session.ctx).Source == domain.AssistantSourceScheduled || !h.repo.AssistantPreferences(session.UserID).MemoryEnabled {
		return false
	}
	if session.ChatSessionID != "" {
		saved, ok := h.repo.AssistantSessionMetadata(session.ChatSessionID)
		return ok && privateMemoryTurn(session.UserID, saved)
	}
	return true
}

func memoryToolDescriptor() agentToolDescriptor {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"memory": map[string]any{"type": "string", "maxLength": domain.MemoryTextMax},
		},
		"required":             []string{"memory"},
		"additionalProperties": false,
	})
	return agentToolDescriptor{
		Name:        assistantMemoryTool,
		Description: fmt.Sprintf("向当前个人会话的用户建议记住一项长期偏好（最多 %d 字）。用户需在 AI 助手设置确认后才生效。不能覆盖已有内容或保存密码、密钥和令牌。", domain.MemoryTextMax),
		InputSchema: schema,
		Kind:        "workbench",
	}
}

func (h *agentToolGateway) saveMemory(session *AgentToolSession, raw json.RawMessage) (map[string]any, error) {
	lang := sessionLanguage(session)
	if !h.memoryToolOffered(session) {
		return mcpToolTextResult(lang.Text("用户没有打开记忆，不能保存。", "The user has not turned on memory."), true), nil
	}
	var input map[string]json.RawMessage
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && string(trimmed) != "null" {
		if err := json.Unmarshal(trimmed, &input); err != nil {
			return mcpToolTextResult(lang.Text(`参数需要是 JSON 对象，例如 {"memory":"一项偏好"}。`, `Arguments must be a JSON object, for example {"memory":"one preference"}.`), true), nil
		}
	}
	value, ok := input["memory"]
	if !ok || string(bytes.TrimSpace(value)) == "null" {
		return mcpToolTextResult(lang.Text("缺少 memory 字段：请传入一项偏好。", "memory is missing. Pass one preference."), true), nil
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return mcpToolTextResult(lang.Text("memory 必须是字符串。", "memory must be a string."), true), nil
	}
	memory := strings.TrimSpace(text)
	if utf8.RuneCountInString(memory) > domain.MemoryTextMax {
		return mcpToolTextResult(fmt.Sprintf(lang.Text("记忆最多 %d 字，请精简后重新保存。", "Memory cannot exceed %d characters. Shorten it and save again."), domain.MemoryTextMax), true), nil
	}
	if memory == "" {
		return mcpToolTextResult(lang.Text("记忆建议不能为空。", "Suggestions cannot be empty."), true), nil
	}
	ctx := session.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := h.repo.SuggestMemory(ctx, session.UserID, session.ChatSessionID, memory); err != nil {
		return mcpToolTextResult(lang.Text("未能保存建议，请检查个人记忆设置和可用条数。", "Cannot save this suggestion. Check personal memory settings and available space."), true), nil
	}
	logAgentToolEvent("call", "mode="+string(session.Mode), "tool="+assistantMemoryTool, "ok=1")
	return mcpToolTextResult(lang.Text("建议已保存。请在设置的 AI 助手页面确认后启用。", "Suggestion saved. Confirm it in AI assistant settings before use."), false), nil
}
