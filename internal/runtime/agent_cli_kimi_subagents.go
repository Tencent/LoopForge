package runtime

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Kimi's print transport can buffer the assistant tool call until the child
// finishes. The approval request carries the same native call ID at launch.
func kimiApprovedSubagent(request, response json.RawMessage) string {
	var call struct {
		Method string `json:"method"`
		Params struct {
			Name string          `json:"name"`
			ID   string          `json:"toolCallId"`
			Args json.RawMessage `json:"input"`
		} `json:"params"`
	}
	if json.Unmarshal(request, &call) != nil || call.Method != "agentflow/nativeApproval" ||
		call.Params.Name != "Agent" || call.Params.ID == "" {
		return ""
	}
	var approval struct {
		Result struct {
			Allow   bool `json:"allow"`
			Pending bool `json:"pending"`
		} `json:"result"`
	}
	if json.Unmarshal(response, &approval) != nil || !approval.Result.Allow || approval.Result.Pending {
		return ""
	}
	line, _ := json.Marshal(map[string]any{
		"role": "assistant",
		"tool_calls": []map[string]any{{
			"id":       call.Params.ID,
			"function": map[string]string{"name": "Agent", "arguments": string(call.Params.Args)},
		}},
	})
	return string(line)
}

const kimiMainJournalPattern = ".kimi-code/sessions/wd_*/session_*/agents/main/wire.jsonl"

var kimiChildAgentID = regexp.MustCompile(`^agent-[a-zA-Z0-9_-]+$`)

// Kimi's print stream omits the native child events. Its main wire journal
// binds the dispatch to a child journal in the same session.
type kimiSubagentObserver struct {
	mu      sync.Mutex
	home    string
	publish func(string)
	main    map[string]int64
	active  map[string]*kimiChildJournal
	stream  ClaudeStream
}

type kimiChildJournal struct {
	path, taskID string
	offset       int64
	stream       ClaudeStream
}

type kimiWireEntry struct {
	Type       string `json:"type"`
	AgentID    string `json:"agentId"`
	Caller     string `json:"callerAgentId"`
	Parent     string `json:"parentAgentId"`
	DispatchID string `json:"parentToolCallId"`
	ChildID    string `json:"subagentId"`
	TaskID     string `json:"taskId"`
	Summary    string `json:"resultSummary"`
	Event      struct {
		Type string          `json:"type"`
		ID   string          `json:"toolCallId"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
		Part struct {
			Type  string `json:"type"`
			Text  string `json:"text"`
			Think string `json:"think"`
		} `json:"part"`
		Result struct {
			Output any  `json:"output"`
			Error  any  `json:"error"`
			Failed bool `json:"isError"`
		} `json:"result"`
	} `json:"event"`
}

func newKimiSubagentObserver(home string, publish func(string)) *kimiSubagentObserver {
	o := &kimiSubagentObserver{home: home, publish: publish, main: map[string]int64{}, active: map[string]*kimiChildJournal{}}
	root, err := os.OpenRoot(home)
	if err != nil {
		return o
	}
	defer root.Close()
	paths, _ := fs.Glob(root.FS(), kimiMainJournalPattern)
	for _, path := range paths {
		if info, err := root.Lstat(path); err == nil && info.Mode().IsRegular() {
			o.main[path] = info.Size()
		}
	}
	return o
}

func (o *kimiSubagentObserver) collect() {
	o.mu.Lock()
	defer o.mu.Unlock()
	home, err := os.OpenRoot(o.home)
	if err != nil {
		return
	}
	defer home.Close()
	paths, _ := fs.Glob(home.FS(), kimiMainJournalPattern)
	for _, path := range paths {
		o.main[path] = readConversationJournal(home, path, o.main[path], func(line []byte) {
			var row kimiWireEntry
			if json.Unmarshal(line, &row) == nil {
				o.mainEvent(home, filepath.Dir(filepath.Dir(path)), row)
			}
		})
	}
	for _, child := range o.active {
		o.childEvents(home, child)
	}
}

func (o *kimiSubagentObserver) mainEvent(home *os.Root, agents string, row kimiWireEntry) {
	key := filepath.Join(agents, row.ChildID)
	switch row.Type {
	case "context.append_loop_event":
		if row.AgentID == "main" && row.Event.Type == "tool.call" && row.Event.Name == "Agent" {
			o.emit(o.stream.ToolUse(row.Event.ID, row.Event.Name, row.Event.Args))
		}
	case "subagent.spawned":
		if row.Caller != "main" || row.Parent != "main" || row.DispatchID == "" ||
			row.TaskID == "" || !kimiChildAgentID.MatchString(row.ChildID) || o.active[key] != nil {
			return
		}
		o.active[key] = &kimiChildJournal{path: filepath.Join(key, "wire.jsonl"), taskID: row.TaskID, stream: ClaudeStream{parent: row.DispatchID}}
		o.emit(o.stream.SubagentUpdate(row.DispatchID, row.TaskID, "running", ""))
	case "subagent.completed", "subagent.failed", "subagent.cancelled", "subagent.stopped":
		if child := o.active[key]; child != nil {
			o.childEvents(home, child)
			status := strings.TrimPrefix(row.Type, "subagent.")
			o.emit(o.stream.SubagentUpdate(child.stream.parent, child.taskID, status, firstNonEmpty(child.stream.LastText, row.Summary)))
			delete(o.active, key)
		}
	}
}

func (o *kimiSubagentObserver) childEvents(home *os.Root, child *kimiChildJournal) {
	child.offset = readConversationJournal(home, child.path, child.offset, func(line []byte) {
		var row kimiWireEntry
		if json.Unmarshal(line, &row) != nil || row.Type != "context.append_loop_event" {
			return
		}
		event := row.Event
		switch event.Type {
		case "content.part":
			if event.Part.Type == "text" {
				o.emit(child.stream.Text(event.Part.Text))
			} else if event.Part.Type == "think" {
				o.emit(child.stream.Thinking(event.Part.Think))
			}
		case "tool.call":
			o.emit(child.stream.ToolUse(event.ID, event.Name, event.Args))
		case "tool.result":
			failure := errorText(event.Result.Error)
			o.emit(child.stream.ToolResult(event.ID, event.Result.Failed || failure != "", firstNonEmpty(failure, contentText(event.Result.Output))))
		}
	})
}

func (o *kimiSubagentObserver) emit(lines []string) {
	for _, line := range lines {
		o.publish(conversationChildActivity(line))
	}
}
