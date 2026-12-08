package httpapi

import (
	"encoding/json"
	"strings"

	"agentflow/internal/locale"
)

var englishSessionToolDescriptions = map[string]string{
	"workbench_tool_schema":        "Read a platform tool's exact parameter schema before submitting a draft. Use the declared fields and body, path, or query containers.",
	"workbench_platform_mode":      "Return to platform mode on the same execution machine, keeping workspace files and conversation history.",
	"workbench_workspace_open":     "Open the workspace for files, shell commands, builds, or repository operations. Pass sandboxProfileId to select a runtime environment or workspaceRunId to reuse a run on the same machine. The platform provides per-host Git credentials; never reveal them. With handoff=true, reply only “Okay.” and stop this phase so the session can resume in the workspace. Subagents cannot call this tool.",
	"workbench_preview_service":    "Start, inspect, or stop a preview service in the current workspace. Use a foreground command, provide its port, and verify the result before sharing its URL.",
	"workbench_publish_artifact":   "Publish a file from the current workspace as a downloadable conversation artifact. Use the returned link in the reply.",
	assistantMemoryTool:            "Save what you remember about the user across conversations. Pass the complete, tidied memory; it replaces the old memory, and an empty string clears it. It saves directly to the user's AI assistant settings without a draft or confirmation. Never store keys, tokens, or passwords.",
	"workbench_browser_navigate":   "Open a URL or search in the shared Agent browser. Use action to go back, forward, or reload. The browser opens on the same execution machine.",
	"workbench_browser_snapshot":   "Get the active page URL, title, tabs, visible text, and element references. Take a snapshot before clicking or typing.",
	"workbench_browser_click":      "Click an element by its current snapshot reference. Returns a fresh snapshot.",
	"workbench_browser_type":       "Enter text in an element from the snapshot. Set submit=true to press Enter afterward.",
	"workbench_browser_press":      "Press a key in the focused element and get a fresh snapshot.",
	"workbench_browser_screenshot": "Capture the active page to check visual details. The screenshot is attached to the reply and the user can view the same browser.",
	"workbench_browser_tabs":       "List tabs, switch by tabId, open a tab, or close the specified or active tab.",
	submitClarificationTool:        "Submit findings and specific clarification questions. If ready=true, provide a summary. For choice questions provide at least two distinct options. For free-text questions set freeText=true and options=[].",
	submitNotificationReportTool:   "Submit the overall LOOP report based on the supplied material. body is required and supports Markdown. Correct validation errors and resubmit.",
}

func localizeSessionTool(s *AgentToolSession, tool agentToolDescriptor) agentToolDescriptor {
	lang := sessionLanguage(s)
	if (lang != locale.English && lang != locale.Vietnamese) || tool.ServerID != "" {
		return tool
	}
	if desc := englishSessionToolDescriptions[tool.Name]; desc != "" {
		tool.Description = desc
	} else if tool.Name == submitAssistantReplyTool {
		switch {
		case s.ExecMode.ReviewWrites:
			tool.Description = "Call platform write tools directly for AI approval. Report the actual decision in text. This terminal tool is reserved for drafts requiring user confirmation."
		case s.ExecMode.AutoWrite && !s.ExecMode.ConfirmDangerous:
			tool.Description = "Call authorized writes directly in full access mode and report the results in text. Do not submit a draft."
		default:
			tool.Description = "Submit one pending write draft with complete parameters. Check dependencies before deletion and explain what the draft will do. It executes only after confirmation."
		}
	}
	if strings.HasPrefix(tool.Description, "平台写入工具") {
		_, desc, ok := strings.Cut(tool.Description, "：")
		if ok {
			policy := "Authorized platform write. "
			if s.ExecMode.ReviewWrites {
				policy = "Platform write subject to independent AI approval. "
			}
			tool.Description = policy + desc
		}
	}
	if locale.ContainsHan(string(tool.InputSchema)) {
		var schema any
		if json.Unmarshal(tool.InputSchema, &schema) == nil {
			localizeToolSchemaCopy(schema, lang)
			tool.InputSchema, _ = json.Marshal(schema)
		}
	}
	return tool
}

// Only descriptive schema fields are localized. Property names, types and enum
// values are part of the tool's contract and must stay identical.
func localizeToolSchemaCopy(schema any, lang locale.Language) {
	switch schema := schema.(type) {
	case map[string]any:
		for key, value := range schema {
			if description, ok := value.(string); ok && key == "description" {
				schema[key] = lang.Message(description)
				continue
			}
			localizeToolSchemaCopy(value, lang)
		}
	case []any:
		for _, item := range schema {
			localizeToolSchemaCopy(item, lang)
		}
	}
}
