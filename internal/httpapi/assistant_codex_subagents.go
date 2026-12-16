package httpapi

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
)

type codexAgentState struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type codexSubagent struct {
	callID      string
	threadID    string
	role        string
	description string
	prompt      string
	model       string
	report      string
	lookup      string
	status      string
	emitted     bool
}

// Codex reports the spawn operation and the child turn independently.
// Completion of the spawn item only tells us which thread to follow.
func (s *codexAppServer) collaborationItem(item codexAppItem, completed bool) []string {
	switch item.Type {
	case "subAgentActivity":
		switch item.Kind {
		case "started", "interacted":
			return s.startSubagent(item.AgentThreadID, item)
		case "completed", "interrupted":
			if completed {
				return s.finishSubagent(item.AgentThreadID, item.Kind, "")
			}
		}
	case "collabAgentToolCall":
		// Older app servers report spawn and wait using this item shape.
		if !completed {
			if item.Tool == "spawnAgent" && item.ID != "" {
				return []string{codexSubagentStart(&codexSubagent{callID: item.ID, role: item.AgentType, prompt: item.Prompt, model: item.Model})}
			}
			return nil
		}
		var out []string
		if item.Tool == "spawnAgent" || item.Tool == "sendInput" || item.Tool == "followupTask" {
			for _, threadID := range item.ReceiverThreadIDs {
				out = append(out, s.startSubagent(threadID, item)...)
			}
			if item.Tool == "spawnAgent" && len(item.ReceiverThreadIDs) == 0 && item.Status != "completed" && item.ID != "" {
				out = append(out, codexMessageBlock("user", "", map[string]any{
					"type": "tool_result", "tool_use_id": item.ID, "is_error": true,
				}))
			}
		}
		for _, threadID := range slices.Sorted(maps.Keys(item.AgentsStates)) {
			state := item.AgentsStates[threadID]
			switch state.Status {
			case "completed", "errored", "interrupted", "shutdown", "notFound":
				out = append(out, s.finishSubagent(threadID, state.Status, state.Message)...)
			}
		}
		return out
	}
	return nil
}

func (s *codexAppServer) startSubagent(threadID string, item codexAppItem) []string {
	if threadID == "" || threadID == s.threadID || item.ID == "" {
		return nil
	}
	if prior := s.subagents[threadID]; prior != nil && (prior.callID == item.ID || !prior.emitted) {
		return nil
	}
	if s.subagents == nil {
		s.subagents = make(map[string]*codexSubagent)
		s.roleLookups = make(map[string]string)
	}
	agent := &codexSubagent{
		callID: item.ID, threadID: threadID, role: item.AgentType, prompt: item.Prompt, model: item.Model,
	}
	if item.AgentPath != "" {
		agent.description = path.Base(item.AgentPath)
	}
	s.subagents[threadID] = agent
	out := append(s.closeBlock(), codexSubagentStart(agent))
	if agent.role == "" {
		// Current start items carry the agent path, which is its task name.
		// The thread metadata identifies the selected platform role.
		agent.lookup = s.request("thread/read", map[string]any{"threadId": threadID, "includeTurns": false})
		s.roleLookups[agent.lookup] = threadID
	}
	return out
}

func (s *codexAppServer) subagentRole(requestID string, raw json.RawMessage) []string {
	threadID := s.roleLookups[requestID]
	delete(s.roleLookups, requestID)
	agent := s.subagents[threadID]
	if agent == nil || agent.lookup != requestID {
		return nil
	}
	agent.lookup = ""
	var result struct {
		Thread struct {
			ID        string `json:"id"`
			AgentRole string `json:"agentRole"`
		} `json:"thread"`
	}
	var out []string
	if json.Unmarshal(raw, &result) == nil && result.Thread.ID == threadID && result.Thread.AgentRole != "" {
		agent.role = result.Thread.AgentRole
		out = append(out, codexSubagentStart(agent))
	}
	return append(out, s.emitSubagentResult(agent)...)
}

func (s *codexAppServer) subagentNotification(threadID, method, itemID, delta string, item codexAppItem, status string) []string {
	agent := s.subagents[threadID]
	if agent == nil || agent.emitted {
		return nil
	}
	switch method {
	case "item/agentMessage/delta":
		if itemID != "" && delta != "" {
			return []string{codexLine(map[string]any{
				"type": "stream_event", "parent_tool_use_id": agent.callID,
				"event": map[string]any{
					"type": "content_block_delta", "block_id": itemID,
					"delta": map[string]string{"type": "text_delta", "text": delta},
				},
			})}
		}
	case "item/started", "item/completed":
		return s.item(item, method == "item/completed", agent)
	case "turn/completed":
		return s.finishSubagent(threadID, status, "")
	}
	return nil
}

func (s *codexAppServer) finishSubagent(threadID, status, report string) []string {
	agent := s.subagents[threadID]
	if agent == nil || agent.status != "" || status == "" {
		return nil
	}
	agent.status = status
	agent.report = firstNonEmpty(report, agent.report)
	if agent.lookup != "" {
		return nil
	}
	return s.emitSubagentResult(agent)
}

func (s *codexAppServer) emitSubagentResult(agent *codexSubagent) []string {
	if agent.status == "" || agent.emitted {
		return nil
	}
	agent.emitted = true
	return []string{codexSubagentDone(agent)}
}

func (s *codexAppServer) flushSubagentResults() []string {
	var out []string
	for _, threadID := range slices.Sorted(maps.Keys(s.subagents)) {
		out = append(out, s.emitSubagentResult(s.subagents[threadID])...)
	}
	return out
}

func codexSubagentStart(agent *codexSubagent) string {
	return codexMessageBlock("assistant", "", map[string]any{
		"type": "tool_use", "id": agent.callID, "name": "Agent",
		"input": map[string]string{
			"subagent_type": firstNonEmpty(agent.role, "default"),
			"description":   agent.description, "prompt": agent.prompt, "model": agent.model,
		},
	})
}

func codexSubagentDone(agent *codexSubagent) string {
	status := "failed"
	switch agent.status {
	case "completed", "interrupted":
		status = agent.status
	case "shutdown":
		status = "stopped"
	}
	return codexLine(map[string]any{
		"type": "system", "subtype": "task_notification", "tool_use_id": agent.callID,
		"task_id": agent.threadID, "status": status, "summary": agent.report,
	})
}
