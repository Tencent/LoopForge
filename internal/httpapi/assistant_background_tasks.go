package httpapi

import (
	"encoding/json"
	"regexp"
	"strings"
)

// A launch receipt acknowledges the tool call. A task outcome settles the
// dispatch, including when the CLI sends it before the call-to-task mapping.
type assistantBackgroundTasks struct {
	fileInput  assistantFileInput
	dispatches map[string]*assistantBackgroundTask
	taskCalls  map[string]string
	unbound    map[string]assistantTaskEvent
}

type assistantBackgroundTask struct {
	parent     string
	background bool
	terminal   assistantStreamEvent
}

// Some CLIs send the terminal status before the report. Preserve the first
// outcome and allow a later frame for the same task to supply the report.
func (t *assistantBackgroundTask) finish(event assistantStreamEvent) (assistantStreamEvent, bool) {
	if previous := t.terminal; previous.Kind != "" {
		if previous.Failed != event.Failed || previous.Output != "" || event.Output == "" {
			return assistantStreamEvent{}, false
		}
		previous.Output = event.Output
		if previous.AgentID == "" {
			previous.AgentID = event.AgentID
		}
		event = previous
	}
	t.terminal = event
	return event, true
}

type assistantTaskEvent struct {
	Subtype        string `json:"subtype"`
	TaskID         string `json:"task_id"`
	ToolUseID      string `json:"tool_use_id"`
	Status         string `json:"status"`
	Summary        string `json:"summary"`
	IsBackgrounded *bool  `json:"is_backgrounded"`
	Patch          struct {
		Status    string `json:"status"`
		ToolUseID string `json:"tool_use_id"`
	} `json:"patch"`
}

type assistantDispatchResult struct {
	IsAsync bool   `json:"isAsync"`
	Status  string `json:"status"`
	TaskID  string `json:"task_id"`
	AgentID string `json:"agentId"`
}

func (s *assistantBackgroundTasks) start(event assistantStreamEvent, parent string) {
	if s == nil || event.ID == "" || !assistantDispatchTool(event.Tool) {
		return
	}
	if s.dispatches == nil {
		s.dispatches = make(map[string]*assistantBackgroundTask)
		s.taskCalls = make(map[string]string)
		s.unbound = make(map[string]assistantTaskEvent)
	}
	if s.dispatches[event.ID] == nil {
		s.dispatches[event.ID] = &assistantBackgroundTask{parent: parent}
	}
}

var assistantBackgroundTaskID = regexp.MustCompile(`(?i)\btask[ _]?id:[ \t]*([a-z0-9][a-z0-9_-]*)\b`)
var assistantBackgroundAgentID = regexp.MustCompile(`(?im)^agent[ _]?id:[ \t]*([a-z0-9][a-z0-9_-]*)\b`)

func (s *assistantBackgroundTasks) result(event assistantStreamEvent, text string, metadata json.RawMessage) (assistantStreamEvent, bool) {
	if s == nil || s.dispatches[event.ID] == nil {
		return event, true
	}
	task := s.dispatches[event.ID]
	var native assistantDispatchResult
	_ = json.Unmarshal(metadata, &native)
	if !event.Failed {
		if native.IsAsync || native.Status == "async_launched" {
			task.background = true
			taskID := firstNonEmpty(native.TaskID, native.AgentID)
			if taskID == "" {
				taskID = backgroundReceiptTaskID(text)
			}
			if taskID != "" {
				return s.bind(event.ID, taskID)
			}
			return event, false
		}
		if taskID := backgroundReceiptTaskID(text); taskID != "" {
			task.background = true
			return s.bind(event.ID, taskID)
		}
		if task.background && native.Status != "completed" {
			return event, false
		}
		if native.AgentID != "" {
			event.AgentID = native.AgentID
		}
	}
	if event.Output == "" {
		event.Output = assistantAgentReport(text)
	}
	return task.finish(event)
}

func backgroundReceiptTaskID(text string) string {
	switch {
	case strings.HasPrefix(text, "Async agent launched successfully."),
		strings.HasPrefix(text, "Task started in background"),
		strings.HasPrefix(text, "Spawned successfully."):
		if match := assistantBackgroundTaskID.FindStringSubmatch(text); match != nil {
			return match[1]
		}
		if match := assistantBackgroundAgentID.FindStringSubmatch(text); match != nil {
			return match[1]
		}
	}
	return ""
}

func (s *assistantBackgroundTasks) bind(callID string, taskID string) (assistantStreamEvent, bool) {
	s.taskCalls[taskID] = callID
	if outcome, ok := s.unbound[taskID]; ok {
		delete(s.unbound, taskID)
		return s.notification(outcome)
	}
	return assistantStreamEvent{}, false
}

func (s *assistantBackgroundTasks) notification(event assistantTaskEvent) (assistantStreamEvent, bool) {
	taskID := strings.TrimSpace(event.TaskID)
	if s == nil || len(s.dispatches) == 0 || taskID == "" {
		return assistantStreamEvent{}, false
	}
	callID := firstNonEmpty(strings.TrimSpace(event.ToolUseID), strings.TrimSpace(event.Patch.ToolUseID))
	if s.dispatches[callID] == nil {
		callID = s.taskCalls[taskID]
	}
	task := s.dispatches[callID]
	switch event.Subtype {
	case "task_started":
		if task != nil && task.terminal.Kind == "" {
			if event.IsBackgrounded != nil && *event.IsBackgrounded {
				task.background = true
			}
			return s.bind(callID, taskID)
		}
	case "task_updated", "task_notification":
		status := firstNonEmpty(event.Status, event.Patch.Status)
		switch status {
		case "completed", "failed", "stopped", "killed", "cancelled", "canceled", "interrupted":
			if task == nil {
				// CodeBuddy may finish a fast worker before returning its
				// launch receipt, the first frame that relates task and call IDs.
				if prior, ok := s.unbound[taskID]; !ok {
					s.unbound[taskID] = event
				} else if prior.Summary == "" && firstNonEmpty(prior.Status, prior.Patch.Status) == status {
					prior.Summary = event.Summary
					s.unbound[taskID] = prior
				}
				break
			}
			switch status {
			case "killed":
				status = "stopped"
			case "canceled":
				status = "cancelled"
			}
			return task.finish(assistantStreamEvent{
				Kind: "toolDone", ID: callID, Parent: task.parent, AgentID: taskID,
				Failed: status != "completed", Outcome: status, Output: event.Summary,
			})
		}
	}
	return assistantStreamEvent{}, false
}
