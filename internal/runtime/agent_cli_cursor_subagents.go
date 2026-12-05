package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Cursor's print stream reports Task calls on the main session. Children write
// their steps to per-child transcripts; the terminal Task result names the
// actual child session ID, which can differ from the requested agentId.
type cursorSubagentObserver struct {
	mu      sync.Mutex
	home    string
	publish func(string)
	tasks   map[string]*cursorObservedTask
}

type cursorObservedTask struct {
	parent   string
	prompt   string
	started  time.Time
	child    string
	file     string
	offset   int64
	stream   ClaudeStream
	open     []string
	finished bool
}

const cursorSubagentFramePrefix = `{"loopforge_cursor_subagent":`

// CursorSubagentFrame unwraps an event emitted by the conversation process on
// the same pipe as Cursor's native output. It has no main-session ID.
func CursorSubagentFrame(line string) string {
	if body, found := strings.CutPrefix(line, cursorSubagentFramePrefix); found {
		return strings.TrimSuffix(body, "}")
	}
	return ""
}

func (o *cursorSubagentObserver) watch(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				o.mu.Lock()
				o.collect()
				o.mu.Unlock()
			}
		}
	}()
	return func() {
		cancel()
		<-done
		o.mu.Lock()
		defer o.mu.Unlock()
		o.collect()
	}
}

func (o *cursorSubagentObserver) forward(line string, native func()) {
	if !strings.Contains(line, `"taskToolCall"`) {
		native()
		return
	}
	var frame struct {
		Type      string `json:"type"`
		Phase     string `json:"subtype"`
		Call      string `json:"call_id"`
		Session   string `json:"session_id"`
		Timestamp int64  `json:"timestamp_ms"`
		Tool      struct {
			StartedAt string `json:"startedAtMs"`
			Task      *struct {
				Args   struct{ Prompt string }
				Result struct {
					Success struct {
						AgentID      string `json:"agentId"`
						IsBackground bool   `json:"isBackground"`
					}
				}
			} `json:"taskToolCall"`
		} `json:"tool_call"`
	}
	if json.Unmarshal([]byte(line), &frame) != nil || frame.Type != "tool_call" || frame.Tool.Task == nil || frame.Call == "" || !nativeConversationUUID.MatchString(frame.Session) {
		native()
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if frame.Phase == "started" {
		native()
		if o.tasks == nil {
			o.tasks = make(map[string]*cursorObservedTask)
		}
		started, _ := strconv.ParseInt(frame.Tool.StartedAt, 10, 64)
		if started == 0 {
			started = frame.Timestamp
		}
		startTime := time.Now()
		if started > 0 {
			startTime = time.UnixMilli(started)
		}
		o.tasks[frame.Call] = &cursorObservedTask{
			parent: frame.Session, prompt: strings.TrimSpace(frame.Tool.Task.Args.Prompt),
			started: startTime, stream: ClaudeStream{parent: frame.Call},
		}
		return
	}
	if task := o.tasks[frame.Call]; task != nil && frame.Phase == "completed" {
		result := frame.Tool.Task.Result.Success
		if nativeConversationUUID.MatchString(result.AgentID) {
			task.child = result.AgentID
		}
		o.collect()
		if !result.IsBackground {
			delete(o.tasks, frame.Call)
		}
	}
	native()
}

func (o *cursorSubagentObserver) collect() {
	if len(o.tasks) == 0 {
		return
	}
	home, err := os.OpenRoot(o.home)
	if err != nil {
		return
	}
	defer home.Close()
	for id, task := range o.tasks {
		if task.finished {
			delete(o.tasks, id)
			continue
		}
		if task.file == "" {
			o.bind(home, task)
		}
		if task.file != "" {
			o.emit(task.read(home))
		}
	}
}

func (o *cursorSubagentObserver) bind(home *os.Root, task *cursorObservedTask) {
	// Before Task completion, match only an unambiguous native child under
	// this session whose first prompt is exactly the dispatched prompt.
	if task.prompt == "" {
		return
	}
	if task.child == "" {
		for _, other := range o.tasks {
			if other != task && other.parent == task.parent && other.prompt == task.prompt && other.file == "" {
				return
			}
		}
	}
	name := task.child
	if name == "" {
		name = "*"
	}
	files, _ := fs.Glob(home.FS(), ".cursor/projects/*/agent-transcripts/"+task.parent+"/subagents/"+name+".jsonl")
	var match string
	var offset int64
	for _, path := range files {
		info, err := home.Lstat(path)
		child := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(task.started) || !nativeConversationUUID.MatchString(child) {
			continue
		}
		if start, ok := cursorChildTurn(home, path, task.prompt); ok {
			if match != "" {
				return
			}
			match, offset = path, start
		}
	}
	if match != "" {
		task.file, task.offset = match, offset
		task.child = strings.TrimSuffix(filepath.Base(match), ".jsonl")
	}
}

type cursorTranscriptRow struct {
	Role    string `json:"role"`
	Type    string `json:"type"`
	Status  string `json:"status"`
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func cursorChildTurn(home *os.Root, path, prompt string) (int64, bool) {
	var start int64
	var match bool
	readCursorTranscript(home, path, 0, func(row cursorTranscriptRow, next int64) {
		if row.Role == "user" {
			start, match = next, false
			for _, item := range row.Message.Content {
				_, query, found := strings.Cut(item.Text, "<user_query>")
				query, _, ended := strings.Cut(query, "</user_query>")
				if found && ended && strings.TrimSpace(query) == prompt {
					match = true
				}
			}
		}
	})
	return start, match
}

func readCursorTranscript(home *os.Root, path string, offset int64, read func(cursorTranscriptRow, int64)) int64 {
	file, err := home.Open(path)
	if err != nil {
		return offset
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() <= offset {
		return offset
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return offset
	}
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			// Cursor may still be writing the last line. Read it next time.
			return offset
		}
		offset += int64(len(line))
		var row cursorTranscriptRow
		if json.Unmarshal(line, &row) == nil {
			read(row, offset)
		}
	}
}

func (t *cursorObservedTask) read(home *os.Root) (out []string) {
	t.offset = readCursorTranscript(home, t.file, t.offset, func(row cursorTranscriptRow, next int64) {
		if row.Role == "assistant" || row.Type == "turn_ended" && row.Status == "success" {
			for _, id := range t.open {
				out = append(out, t.stream.ToolResult(id, false, "")...)
			}
			t.open = nil
		}
		if row.Role == "assistant" {
			for i, item := range row.Message.Content {
				switch item.Type {
				case "text":
					out = append(out, t.stream.Text(item.Text)...)
				case "tool_use":
					id := t.stream.parent + "/" + strconv.FormatInt(next, 10) + "/" + strconv.Itoa(i)
					t.open = append(t.open, id)
					out = append(out, t.stream.ToolUse(id, item.Name, item.Input)...)
				}
			}
		}
		if row.Type == "turn_ended" {
			status := row.Status
			switch status {
			case "success":
				status = "completed"
			case "error":
				status = "failed"
			case "aborted":
				status = "cancelled"
			}
			if terminal := (&ClaudeStream{}).SubagentUpdate(t.stream.parent, t.child, status, t.stream.LastText); len(terminal) != 0 {
				t.finished = true
				out = append(out, terminal...)
			}
		}
	})
	return out
}

func (o *cursorSubagentObserver) emit(frames []string) {
	for _, frame := range frames {
		o.publish(cursorSubagentFramePrefix + frame + "}")
	}
}
