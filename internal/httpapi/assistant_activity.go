package httpapi

import (
	"agentflow/internal/domain"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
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
	if event.Kind == "tool" && event.ArgumentBytes > 0 {
		// Checkpoints only need the latest count. Never append one history
		// record per progress pulse or replace a verified tool detail.
		for i := len(l.events) - 1; i >= 0; i-- {
			step := &l.events[i]
			if step.ID != event.ID || step.Parent != event.Parent {
				continue
			}
			if step.Kind == "toolDone" {
				return
			}
			if step.Kind == "tool" && step.Tool == event.Tool {
				step.ArgumentBytes = max(step.ArgumentBytes, event.ArgumentBytes)
				return
			}
		}
		return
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

// When only whitespace differs, keep richer Markdown layout. A change to a
// word boundary or a quoted value is an actual correction from the final reply.
// A fence marker delimits a block. Compare the words and literals inside it individually.
// Quoted literals are single-line: a lone apostrophe in a comment (# don't …) or
// contraction inside a code block must not absorb the rest of the block up to the
// next matching quote on a later line. The same holds for a lone backtick
// (// split on the ` rune) inside a code block.
var replyContentTokens = regexp.MustCompile("`{3,}" + `|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|` + "`[^`\n]*`" + `|[\pL\pN_]+`)

// Some CLIs fold a newline and its indentation to a space in the final
// rendering of a code literal. Preserve every other character, including
// multiple spaces on the same line, when deciding whether it was reflowed.
var replyLineBreak = regexp.MustCompile("[ \\t]*(?:\\r?\\n[ \\t]*)+")

func replyCodeLinesFolded(streamed, final string) bool {
	return strings.Contains(streamed, "`") && strings.Count(streamed, "\n") > strings.Count(final, "\n") &&
		replyLineBreak.ReplaceAllString(streamed, " ") == replyLineBreak.ReplaceAllString(final, " ")
}

func replyRicher(streamed, final string) string {
	if replyCodeLinesFolded(streamed, final) {
		return streamed
	}
	if len(final) >= len(streamed) || !replySameContent(streamed, final) {
		return final
	}
	return streamed
}

// replySameContent reports whether two texts differ only in layout
// whitespace: the same words in the same order, and identical quoted or
// code literals.
func replySameContent(a, b string) bool {
	return a == b || (replyCompact(a) == replyCompact(b) &&
		slices.Equal(replyContentTokens.FindAllString(a, -1), replyContentTokens.FindAllString(b, -1)))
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
	for len(parts) >= 2 && replySameContent(parts[len(parts)-1], parts[len(parts)-2]) {
		parts = parts[:len(parts)-1]
	}
	if len(parts) >= 2 && len(parts)%2 == 0 {
		mid := len(parts) / 2
		if replySameContent(strings.Join(parts[:mid], "\n\n"), strings.Join(parts[mid:], "\n\n")) {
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
			// Some CLIs announce the next tool just before the last punctuation delta.
			if len(parts) > 0 && strings.Trim(text, "。！？；，、：") == "" {
				parts[len(parts)-1] += text
				continue
			}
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
		if rest, ok := cutReplyParagraph(repeated, joined); ok && rest != "" && replyCodeLinesFolded(joined, repeated[:len(repeated)-len(rest)]) {
			return joined + rest
		}
		return repeated
	}
	// The CLI result is usually only the last paragraph, sometimes with a
	// summary that never streamed as its own segment. Keep every earlier
	// paragraph and append just the new tail.
	last := parts[len(parts)-1]
	if replyCompact(final) == replyCompact(last) {
		return strings.TrimSuffix(joined, last) + replyRicher(last, final)
	}
	if suffix, ok := strings.CutPrefix(final, last); ok {
		if replyCompact(suffix) == replyCompact(last) {
			return joined
		}
		// The stream may stop inside a number or word. The final reply
		// already supplies the exact boundary before its remaining text.
		return dropRepeatedReply(joined + suffix)
	}
	// A turn that switches phases (opening a workspace, falling back to the
	// platform, a handoff) streams every phase, while the result of the last
	// phase repeats all of that phase's paragraphs, sometimes glued together
	// without the blank line. Match it against the trailing paragraphs,
	// down to the last segment alone: one segment can hold several
	// paragraphs that the result glues together.
	for i := 1; i < len(parts); i++ {
		rest, ok := cutReplyPhase(final, parts[i:])
		if !ok {
			continue
		}
		if rest == "" {
			return joined
		}
		return dropRepeatedReply(joined + rest)
	}
	return dropRepeatedReply(joined + "\n\n" + final)
}

// A CLI may glue paragraphs together at a phase boundary, and its result can
// differ from the streamed text in layout whitespace (a trailing space, a
// doubled space between words). Such a paragraph is the same paragraph; a
// changed word boundary or literal is not (see replySameContent).
func cutReplyPhase(text string, parts []string) (string, bool) {
	matched := false
	for _, part := range parts {
		for _, paragraph := range replyParagraphs(part) {
			var ok bool
			if text, ok = cutReplyParagraph(text, paragraph); !ok {
				return "", false
			}
			matched = true
		}
	}
	return text, matched
}

// cutReplyParagraph removes paragraph from the start of text, skipping
// whitespace in text, and returns what follows when the consumed prefix has
// the same content as paragraph.
func cutReplyParagraph(text, paragraph string) (string, bool) {
	want := replyCompact(paragraph)
	if want == "" {
		return "", false
	}
	end := len(text)
	for i, r := range text {
		if want == "" {
			end = i
			break
		}
		if unicode.IsSpace(r) {
			continue
		}
		head, size := utf8.DecodeRuneInString(want)
		if head != r {
			return "", false
		}
		want = want[size:]
	}
	if want != "" || (!replySameContent(text[:end], paragraph) && !replyCodeLinesFolded(paragraph, text[:end])) {
		return "", false
	}
	return text[end:], true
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

// assistantProgressText is the part of a reply that tells whether the turn
// stopped at a progress note. Most CLIs report only the text written after
// their last tool call as the result, but Cursor joins every paragraph of the
// turn, so a reply that opened with "我先…" before calling tools still starts
// with that plan after the answer followed. Judge Main Bot's text after its
// last tool call, as the other CLIs report it; without a tool call, the text
// Main Bot wrote in events is judged, and without any such text the whole
// reply is. events are those of the current CLI run: a continuation that
// answers without tools must not be read together with the plan the previous
// run ended with, which a streamed reply still carries.
func assistantProgressText(message string, events []domain.AssistantActivityEvent) string {
	last := -1
	for i, event := range events {
		if event.Kind == "tool" && event.Parent == "" {
			last = i
		}
	}
	var parts []string
	for _, event := range events[last+1:] {
		if event.Kind != "text" || event.Parent != "" {
			continue
		}
		if text := strings.TrimSpace(event.Text); text != "" && !assistantCLINoticeText(text) {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return message
	}
	return strings.Join(parts, "\n\n")
}
