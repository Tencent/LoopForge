package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
)

const assistantMemoryTool = "workbench_memory_save"

// memoryToolOffered reports whether Main Bot may rewrite the speaker's
// memory this turn: only after the user turned memory on. Read-only IM Bots
// share the Main Bot session type but write nothing, so they never get it.
func (h *agentToolGateway) memoryToolOffered(session *AgentToolSession) bool {
	if session == nil || session.Mode != AgentToolAssistant || session.ExecMode.ReadOnly || session.sopDesigner() || session.UserID <= 0 || h.deps == nil || h.repo == nil {
		return false
	}
	return h.repo.AssistantPreferences(session.UserID).MemoryEnabled
}

func memoryToolDescriptor() agentToolDescriptor {
	schema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"memory": map[string]any{"type": "string", "maxLength": domain.AssistantPreferencesMemoryMax},
		},
		"required":             []string{"memory"},
		"additionalProperties": false,
	})
	return agentToolDescriptor{
		Name:        assistantMemoryTool,
		Description: fmt.Sprintf("保存你跨会话记住的关于用户的内容。memory 传整理后的完整记忆（最多 %d 字），整体替换原记忆，传空字符串清空。直接保存到用户的 AI 助手设置，不需要草稿或确认；不要写入密钥、令牌、密码。", domain.AssistantPreferencesMemoryMax),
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
			return mcpToolTextResult(lang.Text(`参数需要是 JSON 对象，例如 {"memory":"整理后的完整记忆"}。`, `Arguments must be a JSON object, for example {"memory":"the complete memory"}.`), true), nil
		}
	}
	value, ok := input["memory"]
	if !ok || string(bytes.TrimSpace(value)) == "null" {
		return mcpToolTextResult(lang.Text("缺少 memory 字段：传入整理后的完整记忆，传空字符串清空。", "memory is missing. Pass the complete memory, or an empty string to clear it."), true), nil
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return mcpToolTextResult(lang.Text("memory 必须是字符串。", "memory must be a string."), true), nil
	}
	memory := strings.TrimSpace(text)
	if utf8.RuneCountInString(memory) > domain.AssistantPreferencesMemoryMax {
		return mcpToolTextResult(fmt.Sprintf(lang.Text("记忆最多 %d 字，请精简后重新保存。", "Memory cannot exceed %d characters. Shorten it and save again."), domain.AssistantPreferencesMemoryMax), true), nil
	}
	if err := h.repo.PutAssistantMemory(session.UserID, memory); err != nil {
		return mcpToolTextResult(lang.Text("保存记忆失败：", "Could not save memory: ")+err.Error(), true), nil
	}
	logAgentToolEvent("call", "mode="+string(session.Mode), "tool="+assistantMemoryTool, "ok=1")
	if memory == "" {
		return mcpToolTextResult(lang.Text("记忆已清空。", "Memory cleared."), false), nil
	}
	return mcpToolTextResult(lang.Text("记忆已保存。", "Memory saved."), false), nil
}
