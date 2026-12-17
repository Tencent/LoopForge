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

var claudeCodeChildID = regexp.MustCompile(`^a[0-9a-fA-F]+$`)

// Claude Code's print output forwards a background child's tools, but omits
// its prose and reasoning blocks. The task events identify its sidechain.
type claudeCodeSubagentObserver struct {
	mu      sync.Mutex
	home    string
	publish func(string)
	active  map[string]*claudeCodeSidechain
}

type claudeCodeSidechain struct {
	session, file string
	offset        int64
	stream        ClaudeStream
}

func (o *claudeCodeSubagentObserver) forward(line string, native func()) {
	if !strings.Contains(line, `"task_`) {
		native()
		return
	}
	var event struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
		Task    string `json:"task_id"`
		Call    string `json:"tool_use_id"`
		Session string `json:"session_id"`
	}
	if json.Unmarshal([]byte(line), &event) != nil || event.Type != "system" || !claudeCodeChildID.MatchString(event.Task) {
		native()
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	switch event.Subtype {
	case "task_started", "task_progress":
		native()
		if event.Call != "" && nativeConversationUUID.MatchString(event.Session) && o.active[event.Task] == nil {
			if o.active == nil {
				o.active = make(map[string]*claudeCodeSidechain)
			}
			o.active[event.Task] = &claudeCodeSidechain{session: event.Session, stream: ClaudeStream{parent: event.Call}}
		}
		return
	case "task_notification":
		o.collectLocked()
		delete(o.active, event.Task)
	}
	native()
}

func (o *claudeCodeSubagentObserver) collect() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.collectLocked()
}

func (o *claudeCodeSubagentObserver) collectLocked() {
	if len(o.active) == 0 {
		return
	}
	home, err := os.OpenRoot(o.home)
	if err != nil {
		return
	}
	defer home.Close()
	for id, child := range o.active {
		if child.file == "" {
			pattern := filepath.Join(".claude", "projects", "*", child.session, "subagents", "agent-"+id+".jsonl")
			if paths, _ := fs.Glob(home.FS(), pattern); len(paths) == 1 {
				child.file = paths[0]
			}
		}
		if child.file != "" {
			child.offset = readConversationJournal(home, child.file, child.offset, func(line []byte) {
				o.readBlock(child, id, line)
			})
		}
	}
}

func (o *claudeCodeSubagentObserver) readBlock(child *claudeCodeSidechain, id string, line []byte) {
	var row struct {
		Type      string `json:"type"`
		Agent     string `json:"agentId"`
		Session   string `json:"sessionId"`
		Sidechain bool   `json:"isSidechain"`
		Message   struct {
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &row) != nil || row.Type != "assistant" || !row.Sidechain || row.Agent != id || row.Session != child.session {
		return
	}
	for _, block := range row.Message.Content {
		var frames []string
		switch block.Type {
		case "text":
			frames = child.stream.Text(block.Text)
		case "thinking":
			frames = child.stream.Thinking(block.Thinking)
		}
		for _, frame := range frames {
			o.publish(frame)
		}
	}
}
