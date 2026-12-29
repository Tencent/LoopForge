package engine

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/textclip"
)

// A status-only poll need not load any diagnostics. Fetch them once, after
// the parent has exhausted its retries. A missing diagnostic is non-fatal.
func (e *Engine) describeSOPFailure(cause error, child domain.Run, lang locale.Language) error {
	if len(child.Nodes) == 0 {
		current, err := e.repo.RunWithNodes(child.ID)
		if err != nil || current.Status != "failed" {
			return cause
		}
		child = current
	}

	// Report the most recent failed node, with a stable tie-break for a
	// parallel failure or a legacy run without timestamps.
	var id string
	var failed *domain.NodeRun
	for key, step := range child.Nodes {
		if step == nil || (step.Status != "failed" && step.Status != "timed_out") {
			continue
		}
		if failed == nil || step.FinishedAt.After(failed.FinishedAt) || (step.FinishedAt.Equal(failed.FinishedAt) && key < id) {
			id, failed = key, step
		}
	}
	if failed == nil {
		return cause
	}
	label := strings.TrimSpace(nodesByID(child.WorkflowSnapshot)[id].Name)
	if label == "" {
		label = id
	}
	detail := fmt.Sprintf(lang.Text("节点「%s」", "node %q"), textclip.Prefix(sopDiagnosticLine(label), 96))
	if name := sopDiagnosticLine(child.WorkflowSnapshot.Name); name != "" && name != child.WorkflowID {
		detail = textclip.Prefix(name, 80) + " / " + detail
	}
	if failed.Attempt > 0 {
		detail += fmt.Sprintf(lang.Text("（第 %d 次尝试）", " (attempt %d)"), failed.Attempt)
	}
	if reason := sopDiagnosticLine(failed.Error); reason != "" {
		if len(reason) > 480 {
			reason = textclip.Prefix(reason, 260) + " … " + textclip.Suffix(reason, 210)
		}
		detail += ": " + reason
	}
	// A nested LOOP already carries the innermost diagnostic in its error.
	if failed.ChildRunID == "" && failed.Attempt > 0 {
		if line := e.lastSOPStderr(child.ID, id, failed.Attempt); line != "" {
			detail += " · stderr: " + line
		}
	}
	return fmt.Errorf("%w %s", cause, detail)
}

func (e *Engine) lastSOPStderr(runID, nodeID string, attempt int) string {
	page, err := e.repo.QueryRunLogs(runID, nodeID, 0, 0, false, false, 16)
	if err != nil {
		return ""
	}
	for i := len(page.Logs) - 1; i >= 0; i-- {
		rec := page.Logs[i]
		if rec.Stream != "stderr" || rec.Context.NodeID != nodeID || rec.Context.Attempt != attempt {
			continue
		}
		if line := sopDiagnosticLine(rec.Body); line != "" {
			return textclip.Suffix(line, 240)
		}
	}
	return ""
}

// Mask before taking a suffix so a cut cannot separate a value from its key.
func sopDiagnosticLine(raw string) string {
	raw = domain.NotificationText(gitwork.Redact(raw), math.MaxInt)
	return strings.Join(strings.FieldsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}
