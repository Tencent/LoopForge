package runtime

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func antigravitySubagents(s *ClaudeStream, step map[string]any, index int64) []string {
	info, _ := step["subagent_info"].(map[string]any)
	parent := stringValue(step["conversation_id"])
	var out []string
	for ordinal, item := range sliceValue(info["subagents"]) {
		agent, _ := item.(map[string]any)
		id := antigravityDispatchID(parent, index, ordinal)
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

func antigravityDispatchID(parent string, index int64, ordinal int) string {
	return fmt.Sprintf("%s#%d/subagent/%d", parent, index, ordinal)
}

// Antigravity's headless stream announces each child. The child writes its
// steps to its own native transcript while the parent process is running.
type antigravitySubagentObserver struct {
	mu       sync.Mutex
	home     string
	children map[string]*antigravityChild
}

type antigravityChild struct {
	parent   string
	stream   ClaudeStream
	steps    map[int64]antigravityChildStep
	open     []string
	size     int64
	modified time.Time
	finished bool
}

type antigravityChildStep struct {
	Index     int64  `json:"step_index"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Content   string `json:"content"`
	Thinking  string `json:"thinking"`
	ToolCalls []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"tool_calls"`
}

func (o *antigravitySubagentObserver) observe(line string) []string {
	var frame struct {
		Event string `json:"event"`
		Step  struct {
			Kind           string `json:"step_type"`
			ConversationID string `json:"conversation_id"`
			Index          int64  `json:"step_index"`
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
	if frame.Event == "result" || frame.Event == "system_message" || frame.Step.Kind == "system_message" {
		return o.collect()
	}
	parent := frame.Step.ConversationID
	if frame.Event != "step_update" || frame.Step.Kind != "subagent" || !nativeConversationUUID.MatchString(parent) {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.children == nil {
		o.children = make(map[string]*antigravityChild)
	}
	for ordinal, child := range frame.Step.Info.Subagents {
		id := child.ConversationID
		if id == parent || !nativeConversationUUID.MatchString(id) {
			continue
		}
		call := antigravityDispatchID(parent, frame.Step.Index, ordinal)
		previous := o.children[id]
		if previous == nil || previous.stream.parent != call {
			next := &antigravityChild{
				parent: parent, stream: ClaudeStream{parent: call},
				steps: make(map[int64]antigravityChildStep),
			}
			if previous != nil {
				next.steps = previous.steps
			}
			o.children[id] = next
		}
	}
	return nil
}

func (o *antigravitySubagentObserver) collect() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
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
	for id, child := range o.children {
		if child.finished {
			continue
		}
		progress, status, summary := child.read(home, brain, id)
		for _, line := range progress {
			frame, _ := json.Marshal(struct {
				Event string          `json:"event"`
				Frame json.RawMessage `json:"frame"`
			}{"loopforge_subagent_activity", json.RawMessage(line)})
			out = append(out, string(frame))
		}
		if status == "" {
			continue
		}
		child.finished = true
		frame, _ := json.Marshal(map[string]string{
			"event": "loopforge_subagent_outcome", "task_id": id, "call_id": child.stream.parent, "status": status, "summary": summary,
		})
		out = append(out, string(frame))
	}
	return out
}

// Antigravity can rewrite a step as its content grows. Reconcile each native
// step only when the transcript changes instead of replaying the entire file.
func (c *antigravityChild) read(home *os.Root, brain, id string) ([]string, string, string) {
	transcript := filepath.Join(brain, id, ".system_generated", "logs", "transcript.jsonl")
	var out []string
	var last antigravityChildStep
	if info, err := home.Lstat(transcript); err == nil && info.Mode().IsRegular() &&
		(info.Size() != c.size || !info.ModTime().Equal(c.modified)) {
		if file, err := home.Open(transcript); err == nil {
			reader := bufio.NewReader(file)
			for {
				line, err := reader.ReadBytes('\n')
				var step antigravityChildStep
				if len(line) > 0 && json.Unmarshal(line, &step) == nil {
					out = append(out, c.record(step)...)
					last = step
				}
				if err != nil {
					break
				}
			}
			file.Close()
			c.size, c.modified = info.Size(), info.ModTime()
		}
	}
	descriptor := filepath.Join(brain, c.parent, ".system_generated", "subagents", id+".json")
	var state struct {
		Status string `json:"state"`
		ID     string `json:"conversationId"`
	}
	if raw, err := home.ReadFile(descriptor); err == nil && json.Unmarshal(raw, &state) == nil && state.ID == id {
		switch state.Status {
		case "SUBAGENT_STATE_KILLED", "SUBAGENT_STATE_STOPPED":
			return out, "stopped", ""
		case "SUBAGENT_STATE_FAILED":
			return out, "failed", ""
		}
	}
	if last.Type == "PLANNER_RESPONSE" {
		switch last.Status {
		case "ERROR", "FAILED":
			return out, "failed", last.Content
		case "CANCELLED":
			return out, "cancelled", last.Content
		case "DONE":
			if len(last.ToolCalls) == 0 {
				return out, "completed", last.Content
			}
		}
	}
	return out, "", ""
}

func (c *antigravityChild) record(step antigravityChildStep) (out []string) {
	previous, seen := c.steps[step.Index]
	switch step.Type {
	case "PLANNER_RESPONSE":
		key := fmt.Sprintf("planner-%d", step.Index)
		for _, block := range []struct{ kind, old, text string }{
			{"thinking", previous.Thinking, step.Thinking},
			{"text", previous.Content, step.Content},
		} {
			if delta, ok := strings.CutPrefix(block.text, block.old); ok && delta != "" {
				out = append(out, c.stream.Delta(key+"-"+block.kind, block.kind, delta)...)
			}
		}
		for i := len(previous.ToolCalls); i < len(step.ToolCalls); i++ {
			tool := step.ToolCalls[i]
			id := fmt.Sprintf("%s/%d/%d", c.stream.parent, step.Index, i)
			c.open = append(c.open, id)
			out = append(out, c.stream.ToolUse(id, tool.Name, tool.Args)...)
		}
	case "GENERIC":
		if !seen && len(c.open) > 0 && step.Status == "DONE" {
			failed := strings.Contains(step.Content, "\nCommand failed to run:")
			out = append(out, c.stream.ToolResult(c.open[0], failed, step.Content)...)
			c.open = c.open[1:]
		}
	}
	c.steps[step.Index] = step
	return out
}
