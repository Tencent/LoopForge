package httpapi

import (
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// Each update replaces the previous text of the same block. A subscriber can
// therefore miss an intermediate update or reattach mid-block and still read it.
type clarifyThinkingBlock struct {
	Kind    string `json:"kind"`
	BlockID int    `json:"blockId"`
	Text    string `json:"text"`
}

// clarifyThoughtInterval throttles snapshots of a growing block.
const clarifyThoughtInterval = 200 * time.Millisecond

type clarifyThoughtStream struct {
	user domain.User
	emit func(string, any)
	lang locale.Language

	// mu guards the fields below: the trailing flush runs on a timer.
	mu        sync.Mutex
	blockID   int
	parent    string
	text      strings.Builder
	sentBytes int
	lastSent  time.Time
	flush     *time.Timer
}

func (s *clarifyThoughtStream) handle(event assistantStreamEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch event.Kind {
	case "thinkingStart", "answer":
		s.finishBlock()
	case "tool":
		s.finishBlock()
		if event.Tool != "" {
			s.emit("thought", map[string]string{"kind": "tool", "tool": event.Tool, "text": s.lang.Text("正在调用 ", "Calling ") + event.Tool})
		}
	case "thinking":
		if event.Text == "" {
			return
		}
		// English mode drops Han-carrying thinking fragments exactly like
		// the unbuffered stream's emitModelThought, so the Han-free text
		// before and after a Chinese quote keeps streaming instead of the
		// block freezing at its last Han-free snapshot.
		if s.lang == locale.English && locale.ContainsHan(event.Text) {
			return
		}
		// Some CLIs send the complete block after a prefix has streamed;
		// others send independent complete blocks without a start marker.
		if event.Parent != s.parent || (event.Full && !strings.HasPrefix(strings.TrimSpace(event.Text), strings.TrimSpace(s.text.String()))) {
			s.finishBlock()
		}
		if s.text.Len() == 0 {
			s.blockID++
			s.parent = event.Parent
		}
		if event.Full {
			s.text.Reset()
			s.sentBytes = 0
		}
		s.text.WriteString(event.Text)
		if event.Full {
			s.finishBlock()
		} else if wait := clarifyThoughtInterval - time.Since(s.lastSent); s.sentBytes == 0 || wait <= 0 {
			s.publish()
		} else if s.flush == nil {
			// The block may go quiet while the model writes a hidden protocol
			// call; send the held tail then instead of when the turn ends.
			s.flush = time.AfterFunc(wait, s.flushPending)
		}
	}
}

func (s *clarifyThoughtStream) flushPending() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush = nil
	s.publish()
}

// Finish publishes the current block's unsent text and closes the block.
func (s *clarifyThoughtStream) Finish() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finishBlock()
}

func (s *clarifyThoughtStream) publish() {
	if s.text.Len() == s.sentBytes {
		return
	}
	text := redactAssistantSecrets(s.text.String(), s.user)
	s.sentBytes = s.text.Len()
	s.lastSent = time.Now()
	s.emit("thought", clarifyThinkingBlock{Kind: "thinking", BlockID: s.blockID, Text: text})
}

func (s *clarifyThoughtStream) finishBlock() {
	if s.flush != nil {
		s.flush.Stop()
		s.flush = nil
	}
	s.publish()
	s.text.Reset()
	s.sentBytes = 0
}
