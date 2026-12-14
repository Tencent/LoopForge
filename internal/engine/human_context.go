package engine

import (
	"agentflow/internal/domain"
	"os"
	"path/filepath"
	"strings"
)

const maxHumanContextBytes = 8000

// maxRunHumanContextBytes bounds the context a run accumulates over repeated
// approvals, rejections and retries. runs.human_context is a MySQL TEXT
// column (65,535 bytes): a longer value fails the whole write, so the oldest
// notes are dropped first and the latest ones stay whole.
const maxRunHumanContextBytes = 48000

const (
	// humanContextLabel prefixes the operator note composeHumanFeedback folds
	// into a node's feedback.
	humanContextLabel = "人工补充上下文：\n"
	// humanContextSeparator joins successive notes in Run.HumanContext.
	humanContextSeparator = "\n\n---\n"
)

func composeHumanFeedback(reason, context string) string {
	reason = strings.TrimSpace(reason)
	context = strings.TrimSpace(context)
	// The web sends context both separately and folded into the reason. Strip
	// that copy before applying the byte limit and composing the note once.
	if context != "" {
		if reason == context {
			reason = ""
		} else {
			reason = strings.TrimSuffix(reason, "\n\n人工补充上下文：\n"+context)
		}
	}
	context = domain.ClipUTF8(context, maxHumanContextBytes)
	switch {
	case context == "":
		return reason
	case reason == "":
		return humanContextLabel + context
	default:
		return reason + "\n\n" + humanContextLabel + context
	}
}

// feedbackWithoutHumanContext drops the operator notes recordHumanContext
// folded into a node's feedback when the prompt renders Run.HumanContext as its
// own section, so the agent reads each note once. Text the notes do not cover,
// such as the retry reason, stays.
func feedbackWithoutHumanContext(feedback, humanContext string) string {
	humanContext = strings.TrimSpace(humanContext)
	if feedback == "" || humanContext == "" {
		return feedback
	}
	notes := append([]string{humanContext}, strings.Split(humanContext, humanContextSeparator)...)
	for {
		previous := feedback
		for _, note := range notes {
			if note = strings.TrimSpace(note); note == "" {
				continue
			}
			block := humanContextLabel + note
			if feedback == block {
				return ""
			}
			if prefix, ok := strings.CutSuffix(feedback, "\n"+block); ok {
				// composeHumanFeedback uses a blank line after the reason.
				// Resume appends another note with a single newline.
				if reason, composed := strings.CutSuffix(prefix, "\n"); composed {
					return reason
				}
				feedback = prefix
				break
			}
		}
		if feedback == previous {
			return feedback
		}
	}
}

func recordHumanContext(r *domain.Run, nodeID, reason, context string) string {
	note := composeHumanFeedback(reason, context)
	ctx := strings.TrimSpace(context)
	if ctx == "" {
		return note
	}
	ctx = domain.ClipUTF8(ctx, maxHumanContextBytes)
	if prev := strings.TrimSpace(r.HumanContext); prev != "" && prev != ctx {
		r.HumanContext = keepLatestHumanContext(prev + humanContextSeparator + ctx)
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

func keepLatestHumanContext(all string) string {
	for len(all) > maxRunHumanContextBytes {
		i := strings.Index(all, humanContextSeparator)
		if i < 0 {
			return domain.TailUTF8(all, maxRunHumanContextBytes)
		}
		all = all[i+len(humanContextSeparator):]
	}
	return all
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
