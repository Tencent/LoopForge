package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

func antigravitySubagents(s *ClaudeStream, step map[string]any, index int64) []string {
	info, _ := step["subagent_info"].(map[string]any)
	parent := stringValue(step["conversation_id"])
	var out []string
	for ordinal, item := range sliceValue(info["subagents"]) {
		agent, _ := item.(map[string]any)
		id := fmt.Sprintf("%s#%d/subagent/%d", parent, index, ordinal)
		out = append(out, s.ToolUse(id, "Agent", map[string]any{
			"subagent_type": agent["type_name"],
			"description":   agent["role"],
			"prompt":        agent["initial_prompt"],
		})...)
		if child := stringValue(agent["conversation_id"]); child != "" {
			// The DONE launch step supplies the child ID while its work is
			// still running. Its own transcript supplies the terminal status.
			out = append(out, s.SubagentUpdate(id, child, "running", "")...)
		} else if stringValue(step["state"]) == "ERROR" || stringValue(step["state"]) == "FAILED" {
			out = append(out, s.ToolResult(id, true, errorText(step["error"]))...)
		}
	}
	return out
}

var antigravityConversationID = regexp.MustCompile(`^[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

const antigravitySubagentTranscriptTail = 256 << 10

// Antigravity's headless stream announces each child and writes the child's
// turn to its private profile. Read only the children announced by this CLI
// invocation, when a native system message indicates a report or at exit.
type antigravitySubagentObserver struct {
	home     string
	children map[string]string // child conversation ID -> parent conversation ID
}

func (o *antigravitySubagentObserver) observe(line string) []string {
	var frame struct {
		Event string `json:"event"`
		Step  struct {
			Kind           string `json:"step_type"`
			ConversationID string `json:"conversation_id"`
			Info           struct {
				Subagents []struct {
					ConversationID string `json:"conversation_id"`
				} `json:"subagents"`
			} `json:"subagent_info"`
		} `json:"step_update"`
	}
	if json.Unmarshal([]byte(line), &frame) != nil {
		return nil
	}
	switch frame.Event {
	case "step_update":
		switch frame.Step.Kind {
		case "subagent":
			parent := frame.Step.ConversationID
			if !antigravityConversationID.MatchString(parent) {
				return nil
			}
			for _, child := range frame.Step.Info.Subagents {
				id := child.ConversationID
				if id != parent && antigravityConversationID.MatchString(id) {
					if o.children == nil {
						o.children = make(map[string]string)
					}
					o.children[id] = parent
				}
			}
		case "system_message":
			return o.outcomes()
		}
	case "result":
		return o.outcomes()
	}
	return nil
}

func (o *antigravitySubagentObserver) outcomes() []string {
	if len(o.children) == 0 {
		return nil
	}
	home, err := os.OpenRoot(o.home)
	if err != nil {
		return nil
	}
	defer home.Close()
	brain := filepath.Join(".gemini", "antigravity-cli", "brain")
	var out []string
	for id, parent := range o.children {
		status, summary := antigravitySubagentOutcome(home, brain, parent, id)
		if status == "" {
			continue
		}
		delete(o.children, id)
		frame, _ := json.Marshal(map[string]string{
			"event": "loopforge_subagent_outcome", "task_id": id, "status": status, "summary": summary,
		})
		out = append(out, string(frame))
	}
	return out
}

func antigravitySubagentOutcome(home *os.Root, brain, parent, id string) (string, string) {
	descriptor := filepath.Join(brain, parent, ".system_generated", "subagents", id+".json")
	var child struct {
		State          string `json:"state"`
		ConversationID string `json:"conversationId"`
	}
	if raw := readAntigravityTranscriptTail(home, descriptor); json.Unmarshal(raw, &child) == nil && child.ConversationID == id {
		switch child.State {
		case "SUBAGENT_STATE_KILLED", "SUBAGENT_STATE_STOPPED":
			return "stopped", ""
		case "SUBAGENT_STATE_FAILED":
			return "failed", ""
		}
	}
	transcript := filepath.Join(brain, id, ".system_generated", "logs", "transcript.jsonl")
	raw := readAntigravityTranscriptTail(home, transcript)
	raw = bytes.TrimSpace(raw)
	last := raw[bytes.LastIndexByte(raw, '\n')+1:]
	var step struct {
		Type      string            `json:"type"`
		Status    string            `json:"status"`
		Content   string            `json:"content"`
		ToolCalls []json.RawMessage `json:"tool_calls"`
	}
	if json.Unmarshal(last, &step) != nil || step.Type != "PLANNER_RESPONSE" {
		return "", ""
	}
	switch step.Status {
	case "ERROR", "FAILED":
		return "failed", step.Content
	case "CANCELLED":
		return "cancelled", step.Content
	case "DONE":
		// A response that requested tools is an intermediate child step.
		if len(step.ToolCalls) == 0 {
			return "completed", step.Content
		}
	}
	return "", ""
}

func readAntigravityTranscriptTail(home *os.Root, name string) []byte {
	info, err := home.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	file, err := home.Open(name)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	offset := max(0, info.Size()-antigravitySubagentTranscriptTail)
	data, err := io.ReadAll(io.NewSectionReader(file, offset, info.Size()-offset))
	if err != nil {
		return nil
	}
	return data
}
