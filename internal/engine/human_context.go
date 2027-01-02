package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/textclip"
	"os"
	"path/filepath"
	"strings"
)

const maxHumanContextBytes = 8000
const maxHumanHistoryBytes = 65535 // runs.human_context is a MySQL TEXT column.
const humanContextSeparator = "\n\n---\n"

// An explicit pending route is a decision to approve, not a request to
// re-execute the agent. Manual gates, recovery and pauses stay independent.
func needsNodeAnswer(r domain.Run, nodeID string) bool {
	n := r.Nodes[nodeID]
	if !r.AcceptsApproval() || n.Question() == "" || len(n.GateResult.Route) != 0 || n.RouteDecision != nil || n.EffectiveRecoveryState() != domain.RunRecoveryNone {
		return false
	}
	for _, def := range r.WorkflowSnapshot.Nodes {
		if def.ID == nodeID {
			return def.Type == "agent"
		}
	}
	return false
}

func composeHumanFeedback(reason, context string) string {
	reason = strings.TrimSpace(reason)
	context = strings.TrimSpace(context)
	// The web folds the context into the reason as well as sending it on its
	// own (withHumanContext), so the block is already there; appending it
	// again would hand the agent and the timeline the same context twice.
	if context != "" && strings.HasSuffix(reason, "\n\n人工补充上下文：\n"+context) {
		return reason
	}
	context = textclip.Prefix(context, maxHumanContextBytes)
	switch {
	case context == "":
		return reason
	case reason == "":
		return "人工补充上下文：\n" + context
	default:
		return reason + "\n\n人工补充上下文：\n" + context
	}
}

func recordHumanContext(r *domain.Run, nodeID, reason, context string) string {
	note := composeHumanFeedback(reason, context)
	ctx := textclip.Prefix(strings.TrimSpace(context), maxHumanContextBytes)
	if ctx == "" {
		return note
	}
	if prev := strings.TrimSpace(r.HumanContext); prev != "" && prev != ctx {
		r.HumanContext = prev + humanContextSeparator + ctx
		// Keep recent notes together for the next agent. All individual
		// submissions remain available as human-context artifacts.
		if len(r.HumanContext) > maxHumanHistoryBytes {
			const marker = "…"
			recent := textclip.Suffix(r.HumanContext, maxHumanHistoryBytes-len(marker))
			if cut := strings.Index(recent, humanContextSeparator); cut >= 0 {
				recent = recent[cut:]
			}
			r.HumanContext = marker + recent
		}
	} else {
		r.HumanContext = ctx
	}
	attempt := 0
	if nr := r.Nodes[nodeID]; nr != nil {
		attempt = nr.Attempt
	}
	appendArtifact(r, nodeID, attempt, "human-context", "human-context.md", "text/markdown", []byte("# 人工补充上下文\n\n"+ctx+"\n"))
	return note
}

func writeHumanContextFile(workspace, note string) error {
	note = strings.TrimSpace(note)
	if note == "" || strings.TrimSpace(workspace) == "" {
		return nil
	}
	// Replace through a rename: a parallel branch's CLI may be reading the
	// file and must never see it truncated.
	target := filepath.Join(workspace, "human-context.md")
	content := []byte("# 人工补充上下文\n\n" + note + "\n")
	if existing, err := os.ReadFile(target); err == nil && string(existing) == string(content) {
		return nil
	}
	temp, err := os.CreateTemp(workspace, ".human-context-*.md")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(content); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), target)
}

func safePathSegment(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "artifact"
	}
	return b.String()
}

func extensionFor(mediaType string) string {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	switch base {
	case "", "text/markdown":
		return ".md"
	case "application/json":
		return ".json"
	case "text/html":
		return ".html"
	case "image/svg+xml":
		return ".svg"
	default:
		return ".txt"
	}
}
