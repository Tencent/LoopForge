package engine

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/textclip"
)

// The failed child may itself be a parent. Check its persisted failure before
// deciding whether a fresh attempt can safely replace the whole subtree.
func (e *Engine) sopFailure(ctx context.Context, cause error, id string, node domain.WorkflowNode, attempt int, lang locale.Language) error {
	child, ok := readSOPState(ctx, id, func(id string) (domain.Run, bool) {
		run, err := e.repo.RunWithNodes(id)
		return run, err == nil && run.ID != ""
	})
	if !ok || child.Status != "failed" {
		return sopBindingError{cause}
	}
	for _, step := range child.Nodes {
		if step == nil || step.Status != "failed" || step.ChildRunID == "" {
			continue
		}
		if step.SOPBindingFailed || legacyHandoffFailure(step) {
			return sopBindingError{e.describeSOPFailure(cause, child, lang)}
		}
	}
	// Child diagnostics can contain phrases used by the retry classifier.
	// Preserve the parent's original retry decision and feedback.
	if shouldRetryFailedAttempt(node, attempt, cause) {
		return cause
	}
	return e.describeSOPFailure(cause, child, lang)
}

// Legacy reads named the bound child. Writes used a fixed message. Both
// could append the storage error after the original ": " separator.
func legacyHandoffFailure(step *domain.NodeRun) bool {
	for _, msg := range []string{
		fmt.Sprintf("读取子 LOOP %s 的产物失败", step.ChildRunID),
		fmt.Sprintf("Could not read artifacts from child LOOP %s.", step.ChildRunID),
		"保存子 LOOP 产物失败",
		"Could not save child LOOP artifacts",
	} {
		if step.Error == msg || strings.HasPrefix(step.Error, msg+": ") {
			return true
		}
	}
	return false
}

func (e *Engine) describeSOPFailure(cause error, child domain.Run, lang locale.Language) error {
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
