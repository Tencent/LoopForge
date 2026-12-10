package httpapi

import (
	"agentflow/internal/domain"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
)

const assistantActivityByteLimit = 512 << 10

// Coalesce token deltas while retaining the order of thinking, tools and status.
// Bound trace detail independently of the live generation event window.
// Tool lifecycle events are retained even after the detail budget is exhausted.
type assistantActivityLog struct {
	mu           sync.Mutex
	events       []domain.AssistantActivityEvent
	tail         strings.Builder
	leadingSpace string
	bytes        int
	truncated    bool
	complete     bool
	// round and roundText mark where the current CLI run began: events from
	// index round on, plus text appended to a text event that ended at
	// roundText, belong to it. See startRound.
	round     int
	roundText string
}

func (l *assistantActivityLog) add(event assistantStreamEvent) {
	switch event.Kind {
	case "answerReset":
		l.mu.Lock()
		defer l.mu.Unlock()
		l.dropTextLocked()
		return
	case "answer", "text":
		l.mu.Lock()
		defer l.mu.Unlock()
		l.appendTextLocked(event)
		return
	case "thinkingStart", "thinking", "tool", "toolDone", "status", "agentText", "agentModel":
	default:
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.leadingSpace = ""
	starting := event.Kind == "thinkingStart"
	if starting {
		event.Kind = "thinking"
		event.ID = fmt.Sprintf("thinking-%d", len(l.events))
		event.Text = ""
	}
	// Subagents run beside Main Bot, so only thoughts of the same agent join.
	if !starting && event.Kind == "thinking" && len(l.events) > 0 && l.events[len(l.events)-1].Kind == "thinking" && l.events[len(l.events)-1].Parent == event.Parent {
		last := &l.events[len(l.events)-1]
		if event.Full && strings.Contains(last.Text, strings.TrimSpace(event.Text)) {
			return
		}
		if !l.complete && (len(last.Text)+len(event.Text) > 32000 || l.bytes+len(event.Text) > assistantActivityByteLimit) {
			l.truncated = true
			return
		}
		l.appendActivityTextLocked(last, event.Text)
		return
	}
	if event.Kind == "agentText" {
		if len(l.events) > 0 && !event.Full {
			last := &l.events[len(l.events)-1]
			if last.Kind == event.Kind && last.Parent == event.Parent && last.ID == event.ID && !last.Full {
				if !l.complete && (len(last.Text)+len(event.Text) > 32000 || l.bytes+len(event.Text) > assistantActivityByteLimit) {
					l.truncated = true
					return
				}
				l.appendActivityTextLocked(last, event.Text)
				return
			}
		}
		if event.Full {
			for _, existing := range l.events {
				if existing.Kind == "agentText" && existing.Parent == event.Parent && existing.Text == event.Text {
					return
				}
			}
		}
	}
	if !l.complete {
		event.Input = truncateRunes(event.Input, 8000)
		event.Output = truncateRunes(event.Output, 8000)
		event.Text = truncateRunes(event.Text, 32000)
		event.Detail = truncateRunes(event.Detail, 4000)
	}
	if event.Kind == "tool" && event.Tool == assistantDockerBuildTool && event.ID != "" {
		for i := len(l.events) - 1; i >= 0; i-- {
			step := &l.events[i]
			if step.Kind == "tool" && step.Tool == event.Tool && step.ID == event.ID {
				detail := event.Detail
				bytes := l.bytes - len(step.Detail) + len(detail)
				if !l.complete && bytes > assistantActivityByteLimit {
					l.truncated = true
					return
				}
				l.bytes = bytes
				step.Detail = detail
				return
			}
		}
	}
	if event.Kind != "agentText" {
		event.Full = false
	}
	size := assistantActivityDetailBytes(event)
	if !l.complete && l.bytes+size > assistantActivityByteLimit {
		l.truncated = true
		if !assistantActivityKeepsToolState(event.Kind) {
			return
		}
		// Keep the identity, timing and outcome when the optional detail does not fit.
		event.Text, event.Detail, event.Input, event.Output = "", "", "", ""
		size = 0
	}
	l.appendActivityEventLocked(event, size)
}

func (l *assistantActivityLog) appendActivityEventLocked(event assistantStreamEvent, size int) {
	l.tail.Reset()
	l.events = append(l.events, event)
	l.bytes += size
}

func (l *assistantActivityLog) appendActivityTextLocked(last *assistantStreamEvent, text string) {
	if l.tail.Len() == 0 {
		l.tail.WriteString(last.Text)
	}
	l.tail.WriteString(text)
	last.Text = l.tail.String()
	l.bytes += len(text)
}

func assistantActivityKeepsToolState(kind string) bool {
	return kind == "tool" || kind == "toolDone" || kind == "agentModel"
}

func assistantActivityDetailBytes(event domain.AssistantActivityEvent) int {
	size := len(event.Text) + len(event.Detail) + len(event.Input) + len(event.Output)
	if !assistantActivityKeepsToolState(event.Kind) {
		// Count identifiers on detail records, even on an empty thinking start.
		size += len(event.Kind) + len(event.ID) + len(event.Parent)
	}
	return size
}

// Text written between tool calls stays in the transcript, in order. A later
// tool opens the next paragraph instead of appending onto the previous one.
func (l *assistantActivityLog) appendTextLocked(event assistantStreamEvent) {
	text := event.Text
	if text == "" {
		return
	}
	continues := len(l.events) > 0 && l.events[len(l.events)-1].Kind == "text"
	trimmed := strings.TrimSpace(text)
	// The first delta may contain only the indentation of a code block.
	// Keep it until there is text to record. A complete block has its own indentation.
	if !continues && trimmed == "" {
		if !event.Full && (l.complete || len(l.leadingSpace)+len(text) <= 32000) {
			l.leadingSpace += text
		}
		return
	}
	if !event.Full {
		text = l.leadingSpace + text
	}
	l.leadingSpace = ""
	// The CLI sends the finished block again after the tool that followed it.
	// That copy is already on screen; appending it would place the paragraph
	// twice, once on each side of the tool.
	if event.Full && trimmed != "" {
		for _, existing := range l.events {
			if existing.Kind == "text" && strings.Contains(existing.Text, trimmed) {
				return
			}
		}
		if continues {
			last := &l.events[len(l.events)-1]
			previous := strings.TrimSpace(last.Text)
			if previous != "" && (strings.HasPrefix(trimmed, previous) || strings.HasPrefix(replyCompact(trimmed), replyCompact(previous))) {
				if !l.complete && (len(text) > 32000 || l.bytes-len(last.Text)+len(text) > assistantActivityByteLimit) {
					l.truncated = true
					return
				}
				l.bytes += len(text) - len(last.Text)
				l.tail.Reset()
				last.Text = text
				return
			}
		}
	}
	if continues {
		last := &l.events[len(l.events)-1]
		if !l.complete && (len(last.Text)+len(text) > 32000 || l.bytes+len(text) > assistantActivityByteLimit) {
			l.truncated = true
			return
		}
		l.appendActivityTextLocked(last, text)
		return
	}
	event.Kind = "text"
	event.Full = false
	event.Tool = ""
	event.Detail = ""
	event.Text = text
	if !l.complete {
		event.Text = limitRunes(text, 32000)
	}
	if event.ID == "" {
		event.ID = fmt.Sprintf("text-%d", len(l.events))
	}
	size := assistantActivityDetailBytes(event)
	if !l.complete && l.bytes+size > assistantActivityByteLimit {
		l.truncated = true
		return
	}
	l.appendActivityEventLocked(event, size)
}

func (l *assistantActivityLog) dropTextLocked() {
	kept := make([]domain.AssistantActivityEvent, 0, len(l.events))
	used, round := 0, 0
	for i, event := range l.events {
		if event.Kind == "text" {
			continue
		}
		kept = append(kept, event)
		used += assistantActivityDetailBytes(event)
		if i < l.round {
			round++
		}
	}
	l.round, l.roundText = round, ""
	l.events = kept
	l.bytes = used
	l.tail.Reset()
	l.leadingSpace = ""
}

// Remove blank outer lines and trailing space while preserving indentation
// on the first nonblank line, which can start a Markdown code block.
func trimAssistantReplyText(text string) string {
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	for {
		line, rest, ok := strings.Cut(text, "\n")
		if !ok || strings.TrimSpace(line) != "" {
			return text
		}
		text = rest
	}
}

func replyCompact(text string) string {
	return strings.Join(strings.Fields(text), "")
}

// replyRicher keeps the copy that still has its spaces and line breaks when
// two strings are the same once whitespace is ignored.
func replyRicher(primary, alternate string) string {
	if len(alternate) > len(primary) {
		return alternate
	}
	return primary
}

func replyParagraphs(text string) []string {
	var out []string
	for part := range strings.SplitSeq(text, "\n\n") {
		if strings.TrimSpace(part) != "" {
			out = append(out, part)
		}
	}
	return out
}

// dropRepeatedReply keeps distinct paragraphs. A trailing copy of the previous
// paragraph, or a second copy of the whole reply, is removed.
func dropRepeatedReply(text string) string {
	parts := replyParagraphs(text)
	originalCount := len(parts)
	for len(parts) >= 2 && replyCompact(parts[len(parts)-1]) == replyCompact(parts[len(parts)-2]) {
		parts = parts[:len(parts)-1]
	}
	if len(parts) >= 2 && len(parts)%2 == 0 {
		mid := len(parts) / 2
		if replyCompact(strings.Join(parts[:mid], "\n\n")) == replyCompact(strings.Join(parts[mid:], "\n\n")) {
			parts = parts[:mid]
		}
	}
	if len(parts) == originalCount && originalCount > 0 {
		return text
	}
	return strings.Join(parts, "\n\n")
}

// assistantVisibleReply keeps every paragraph the model wrote, including the
// ones that arrived before later tool calls. The CLI result is often only the
// last paragraph, and sometimes repeats that paragraph. A repeated copy is
// stored once.
func assistantVisibleReply(final string, events []domain.AssistantActivityEvent) string {
	final = stripAssistantCLINotices(final)
	parts := make([]string, 0, 4)
	for _, event := range events {
		if event.Kind != "text" {
			continue
		}
		if text := strings.TrimSpace(event.Text); text != "" && !assistantCLINoticeText(text) {
			parts = append(parts, strings.Trim(event.Text, "\r\n"))
		}
	}
	joined := strings.Join(parts, "\n\n")
	final = trimAssistantReplyText(final)
	if joined == "" {
		return dropRepeatedReply(final)
	}
	compactJoined := replyCompact(joined)
	compactFinal := replyCompact(final)
	if final == "" || compactFinal == "" || compactFinal == compactJoined+compactJoined || strings.Contains(joined, final) {
		return joined
	}
	if compactFinal == compactJoined {
		return replyRicher(joined, final)
	}
	if strings.Contains(final, joined) || strings.HasPrefix(compactFinal, compactJoined) {
		repeated := dropRepeatedReply(final)
		if replyCompact(repeated) == compactJoined {
			return replyRicher(joined, repeated)
		}
		return repeated
	}
	// The CLI result is usually only the last paragraph, sometimes with a
	// summary that never streamed as its own segment. Keep every earlier
	// paragraph and append just the new tail.
	last := parts[len(parts)-1]
	if replyCompact(final) == replyCompact(last) {
		if len(final) > len(last) && strings.HasSuffix(joined, last) {
			return strings.TrimSuffix(joined, last) + final
		}
		return joined
	}
	if strings.HasPrefix(final, last) {
		suffix := trimAssistantReplyText(strings.TrimPrefix(final, last))
		if suffix == "" || replyCompact(suffix) == replyCompact(last) {
			return joined
		}
		return dropRepeatedReply(joined + "\n\n" + suffix)
	}
	return dropRepeatedReply(joined + "\n\n" + final)
}

// stripAssistantCLINotices drops the CLI's "Tool ... does not exist" lines
// from a reply. A reply made only of such lines is kept so the turn is not
// stored empty.
func stripAssistantCLINotices(text string) string {
	if !strings.Contains(text, "does not exist in the current tool set") {
		return text
	}
	lines := strings.Split(text, "\n")
	kept := lines[:0:0]
	for _, line := range lines {
		if !assistantCLINoticeText(line) {
			kept = append(kept, line)
		}
	}
	stripped := trimAssistantReplyText(strings.Join(kept, "\n"))
	if stripped == "" {
		return text
	}
	return stripped
}

func transcriptWorthKeeping(text string, events []domain.AssistantActivityEvent) bool {
	if strings.TrimSpace(text) != "" {
		return true
	}
	for _, event := range events {
		switch event.Kind {
		case "text", "thinking":
			if strings.TrimSpace(event.Text) != "" {
				return true
			}
		case "tool", "toolDone":
			return true
		}
	}
	return false
}

// startRound marks the start of another CLI run in the same turn, such as
// the continuation after a progress-only reply. Text the CLI streams next may
// still be appended to the last text event.
func (l *assistantActivityLog) startRound() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.round, l.roundText = len(l.events), ""
	if n := len(l.events); n > 0 && l.events[n-1].Kind == "text" {
		l.roundText = l.events[n-1].Text
	}
}

// roundEvents returns what the current CLI run recorded. A continuation is
// judged by its own text and tools: joined with the plan the previous run
// ended with, its answer would read as more of that plan.
func (l *assistantActivityLog) roundEvents() []domain.AssistantActivityEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	start := min(l.round, len(l.events))
	var out []domain.AssistantActivityEvent
	if start > 0 && l.roundText != "" {
		if last := l.events[start-1]; last.Kind == "text" {
			if rest, ok := strings.CutPrefix(last.Text, l.roundText); ok && strings.TrimSpace(rest) != "" {
				last.Text = rest
				out = append(out, last)
			}
		}
	}
	return append(out, l.events[start:]...)
}

func (l *assistantActivityLog) snapshot() []domain.AssistantActivityEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := append([]domain.AssistantActivityEvent(nil), l.events...)
	if l.truncated {
		out = append(out, domain.AssistantActivityEvent{Kind: "status", Text: "部分执行记录超过保存上限，已省略。"})
	}
	return out
}
func publicAssistantEvent(event assistantStreamEvent, user domain.User) assistantStreamEvent {
	if event.At == nil {
		now := time.Now().UTC()
		event.At = &now
	}
	event.Text = redactAssistantSecrets(event.Text, user)
	event.Detail = redactAssistantSecrets(event.Detail, user)
	event.Input = redactAssistantSecrets(event.Input, user)
	event.Output = redactAssistantSecrets(event.Output, user)
	return event
}

// Execution metadata belongs to the UI, never the model's conversation prompt.
func assistantPromptMessages(messages []assistantMessage) []assistantMessage {
	out := append([]assistantMessage(nil), messages...)
	for i := range out {
		out[i].Activity = nil
		out[i].ActivityRef = ""
		out[i].RunIDs = nil
		out[i].Assets = nil
		out[i].KnowledgeReads = nil
		out[i].Model = ""
		out[i].Usage = nil
		if out[i].Unfinished != "" {
			out[i].Content = assistantUnfinishedPromptContent(messages[i])
			out[i].Unfinished = ""
		}
	}
	return out
}

func (l *assistantActivityLog) forUser(user domain.User) []domain.AssistantActivityEvent {
	out := l.snapshot()
	for i := range out {
		out[i] = publicAssistantEvent(out[i], user)
	}
	return out
}
