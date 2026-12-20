package domain

import "strings"

const AssistantUnfinishedToolLimit = 20

type AssistantActivityPage struct {
	Events []AssistantActivityEvent `json:"events"`
	Next   *int                     `json:"next,omitempty"`
}

func (event AssistantActivityEvent) IsDispatch() bool {
	return event.Kind == "tool" && (strings.EqualFold(event.Tool, "Agent") || strings.EqualFold(event.Tool, "Task"))
}

func (event AssistantActivityEvent) BelongsToDispatch(id string) bool {
	return id == "" || event.Parent == id || (event.ID == id && (event.Kind == "tool" || event.Kind == "toolDone"))
}

// CompactAssistantActivity keeps reply boundaries and the state used by the
// subagent list. The detailed process and reports can be loaded separately.
func CompactAssistantActivity(events []AssistantActivityEvent, recentToolCount int) []AssistantActivityEvent {
	recentTools := len(events)
	for i := len(events) - 1; i >= 0 && recentToolCount > 0; i-- {
		if events[i].Kind == "tool" && (events[i].Tool != "" || strings.TrimSpace(events[i].Text) != "") {
			recentTools = i
			recentToolCount--
		}
	}
	var preview []AssistantActivityEvent
	toolIsDispatch := make(map[string]bool)
	deliveryTools := make(map[string]bool)
	textOpen := false
	for i, event := range events {
		recentTool := i >= recentTools && event.Kind == "tool"
		if recentTool && !event.IsDispatch() && event.Tool != "交付物" && event.Tool != "发布产物" {
			event.Input, event.Output, event.Detail = "", "", ""
			if text := []rune(event.Text); len(text) > 120 {
				event.Text = string(text[:120])
			}
		}
		if event.Parent != "" {
			// Older traces can start at a child event without a dispatch row.
			if _, seen := toolIsDispatch[event.Parent]; !seen {
				toolIsDispatch[event.Parent] = true
				if event.Kind != "agentModel" {
					preview = append(preview, AssistantActivityEvent{Kind: "agentModel", Parent: event.Parent})
				}
				textOpen = false
			}
			switch {
			case event.Kind == "agentModel":
				preview = append(preview, event)
			case event.Kind == "tool" && (event.Tool == "交付物" || event.Tool == "发布产物"):
				deliveryTools[event.ID] = true
				event.Input, event.Output, event.Text = "", "", ""
				preview = append(preview, event)
			case event.Kind == "toolDone" && deliveryTools[event.ID]:
				event.Input, event.Output, event.Detail, event.Text = "", "", "", ""
				preview = append(preview, event)
			case recentTool:
				preview = append(preview, event)
			}
			continue
		}
		switch event.Kind {
		case "text", "answer", "answerReset":
			if event.Kind != "answerReset" && event.Text == "" {
				continue
			}
			preview = append(preview, event)
			textOpen = event.Kind != "answerReset"
		case "thinkingStart", "thinking", "tool", "status":
			if event.Kind == "status" && event.Text == "" {
				continue
			}
			if event.Kind == "tool" {
				dispatch := event.IsDispatch() || (event.Tool == "" && toolIsDispatch[event.ID])
				toolIsDispatch[event.ID] = dispatch
				if dispatch {
					event.Input, event.Output, event.Text = "", "", ""
					preview = append(preview, event)
					textOpen = false
					continue
				}
				if recentTool {
					preview = append(preview, event)
					textOpen = false
					continue
				}
			}
			if textOpen {
				preview = append(preview, AssistantActivityEvent{Kind: "thinkingStart"})
			}
			textOpen = false
		case "toolDone":
			dispatch, seen := toolIsDispatch[event.ID]
			if dispatch {
				event.Input, event.Output, event.Detail, event.Text = "", "", "", ""
				preview = append(preview, event)
			} else if !seen && event.Failed {
				// An unmatched failure opens its own row in the client.
				toolIsDispatch[event.ID] = false
				if textOpen {
					preview = append(preview, AssistantActivityEvent{Kind: "thinkingStart"})
				}
				textOpen = false
			}
		}
	}
	return preview
}
