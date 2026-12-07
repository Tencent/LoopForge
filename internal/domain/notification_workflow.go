package domain

import (
	"agentflow/internal/locale"
	"encoding/json"
	"strings"
)

// WorkflowNotifications selects one LOOP Bot, with compatibility for legacy node bindings.
// Explicit LOOP configuration takes precedence over all node configuration.
func WorkflowNotifications(w WorkflowDefinition) []NotificationBinding {
	var selected *NotificationBinding
	if len(w.Notifications) > 0 {
		b := w.Notifications[0]
		selected = &b
	}
	// Prefer legacy LOOP configuration to individual node settings.
	if selected == nil {
		for _, node := range w.Nodes {
			for _, b := range node.Notifications {
				if b.Scope == "run" {
					copy := b
					selected = &copy
					break
				}
			}
			if selected != nil {
				break
			}
		}
	}
	if selected == nil {
		for _, node := range w.Nodes {
			if len(node.Notifications) > 0 {
				b := node.Notifications[0]
				b.ContentMode = "ai"
				b.Template = ""
				b.AIInstruction = ""
				selected = &b
				break
			}
		}
	}
	if selected == nil || selected.BotID == "" {
		return nil
	}
	selected.Scope = "run"
	selected.Events = []string{"succeeded"}
	selected.ContentMode = "ai"
	return []NotificationBinding{*selected}
}

// Node reminders always use platform status and never reuse an AI completion report.
func NodeReminderBindings(bindings []NotificationBinding, languages ...locale.Language) []NotificationBinding {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	out := []NotificationBinding{}
	for _, b := range bindings {
		events := []string{"waiting", "failed"}
		out = append(out, NotificationBinding{BotID: b.BotID, Events: events, Scope: "node", WaitingPolicy: "actionable", Template: lang.Text("### {{status}}\n需求：{{issue.title}}\nLOOP：{{workflow}}\n节点：{{node}}\n{{error}}\n查看详情：{{url}}", "### {{status}}\nRequirement: {{issue.title}}\nLOOP: {{workflow}}\nNode: {{node}}\n{{error}}\nView details: {{url}}", "### {{status}}\nYêu cầu: {{issue.title}}\nLOOP: {{workflow}}\nBước: {{node}}\n{{error}}\nXem chi tiết: {{url}}")})
	}
	return out
}

// BuildWorkflowNotificationResult combines contributions from every node in graph order.
// No model call occurs inside a database transaction or during notification retries.
func BuildWorkflowNotificationResult(run Run) string {
	lang := locale.Language(run.ExecutionContext.Language)
	run.WorkflowSnapshot = run.WorkflowSnapshot.LocalizedTemplate(lang)
	sections := []string{}
	generatedAny, simulated := false, false
	budget := 1200
	if count := len(run.WorkflowSnapshot.Nodes); count > 0 {
		budget = 6000 / count
		if budget > 1800 {
			budget = 1800
		}
	}
	for _, node := range run.WorkflowSnapshot.Nodes {
		status, result, errorText := lang.Text("未执行", "Not started", "Chưa thực thi"), "", ""
		if nr := run.Nodes[node.ID]; nr != nil {
			status = nr.Status
			if label, ok := map[string]string{
				"succeeded":        lang.Text("已完成", "Completed", "Hoàn tất"),
				"failed":           lang.Text("失败", "Failed", "Thất bại"),
				"skipped":          lang.Text("已跳过", "Skipped", "Đã bỏ qua"),
				"pending":          lang.Text("未执行", "Not started", "Chưa thực thi"),
				"running":          lang.Text("执行中", "Running", "Đang chạy"),
				"waiting_approval": lang.Text("待人工处理", "Waiting for approval", "Chờ phê duyệt thủ công"),
			}[status]; ok {
				status = label
			}
			result = nr.Output
			errorText = nr.Error
		}
		ai, plain, generated := ParseNotificationResult(result)
		if generated {
			generatedAny = true
			simulated = simulated || ai.Simulated
			plain = ai.Body
			if plain == "" {
				plain = ai.Summary
			}
		}
		section := "### " + NotificationText(node.Name, 160) + lang.Text("（", " (", " (") + status + lang.Text("）", ")", ")")
		if text := NotificationText(plain, budget); text != "" {
			section += "\n" + text
		}
		if errorText != "" {
			section += lang.Text("\n失败原因：", "\nFailure: ", "\nNguyên nhân lỗi: ") + NotificationText(errorText, 600)
		}
		sections = append(sections, section)
	}
	body := strings.Join(sections, "\n\n")
	if !generatedAny {
		return body
	}
	content := AINotificationContent{Title: run.WorkflowSnapshot.Name + lang.Text(" · LOOP 已完成", " · LOOP completed", " · LOOP hoàn tất"), Summary: body, Body: body, Simulated: simulated}
	raw, _ := json.Marshal(content)
	return body + "\n\n```notification\n" + string(raw) + "\n```"
}
