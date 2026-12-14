package httpapi

import (
	"strings"
	"time"
)

// Only count payload bytes of the current native editor call. Discard the
// arguments immediately. Tool contents and paths are not progress messages.
type assistantFileInput struct {
	id, tool        string
	index, received int
	last            time.Time
}

func (p *assistantFileInput) start(ev assistantStreamEvent, index int) {
	*p = assistantFileInput{}
	switch strings.ToLower(ev.Tool) {
	case "write", "edit", "multiedit", "write_file", "apply_patch":
		*p = assistantFileInput{id: ev.ID, tool: ev.Tool, index: index}
	}
}

func (p *assistantFileInput) receive(index, size int, now time.Time) []assistantStreamEvent {
	if p.id == "" || index != p.index || size <= 0 {
		return nil
	}
	p.received += size
	if p.received < 512 || now.Sub(p.last) < 2*time.Second {
		return nil
	}
	p.last = now
	return []assistantStreamEvent{{Kind: "tool", ID: p.id, Tool: p.tool, ArgumentBytes: p.received}}
}
