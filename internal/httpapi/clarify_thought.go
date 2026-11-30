package httpapi

import (
	"strings"
	"time"

	"agentflow/internal/domain"
)

// Each update replaces the previous text of the same block. A subscriber can
// therefore miss an intermediate update or reattach mid-block and still read it.
type clarifyThinkingBlock struct {
	Kind    string `json:"kind"`
	BlockID int    `json:"blockId"`
	Text    string `json:"text"`
}

type clarifyThoughtStream struct {
	user domain.User
	emit func(string, any)

	blockID   int
	parent    string
	text      strings.Builder
	sentBytes int
	lastSent  time.Time
}

func (s *clarifyThoughtStream) handle(event assistantStreamEvent) {
	switch event.Kind {
	case "thinkingStart", "answer":
		s.finishBlock()
	case "tool":
		s.finishBlock()
		if event.Tool != "" {
			s.emit("thought", map[string]string{"kind": "tool", "tool": event.Tool, "text": "正在调用 " + event.Tool})
		}
	case "thinking":
		if event.Text == "" {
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
		} else if s.sentBytes == 0 || time.Since(s.lastSent) >= 200*time.Millisecond {
			s.publish()
		}
	}
}

func (s *clarifyThoughtStream) publish() {
	if s.text.Len() == s.sentBytes {
		return
	}
	s.emit("thought", clarifyThinkingBlock{Kind: "thinking", BlockID: s.blockID, Text: redactAssistantSecrets(s.text.String(), s.user)})
	s.sentBytes = s.text.Len()
	s.lastSent = time.Now()
}

func (s *clarifyThoughtStream) finishBlock() {
	s.publish()
	s.text.Reset()
	s.sentBytes = 0
}
