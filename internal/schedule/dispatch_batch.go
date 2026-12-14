package schedule

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/locale"
)

type batchFailure struct {
	text   string
	causes []error
}

func (e *batchFailure) Error() string   { return e.text }
func (e *batchFailure) Unwrap() []error { return e.causes }

// dispatchBatch runs under dispatchMu after the job-wide admission checks.
// Issue failures are independent. Do not retry any issue within a batch,
// including those whose outcome is uncertain after a timeout.
func (s *Service) dispatchBatch(job *domain.ScheduleJob, issues []domain.Issue, blocked map[string]domain.ScheduleJobBlocker, exec *domain.ScheduleJobExecution, origin string) error {
	job.LastDispatched = 0
	lang := locale.Language(job.Language)
	var failures batchFailure
	var labels, stale []string
	var single string
	record := func(issue domain.Issue, status, code, reason string) {
		if exec == nil {
			return
		}
		if status != "failed" {
			exec.Skipped++
		}
		exec.DispatchProblems = append(exec.DispatchProblems, domain.ScheduleDispatchProblem{
			IssueID: issue.ID, IssueTitle: domain.NotificationText(issue.Title, 256), Status: status, Code: code, Reason: reason,
		})
	}
	deferRemaining := func(count int) {
		if exec != nil {
			exec.Deferred = count
		}
	}
	for i, issue := range issues {
		if job.LastDispatched >= job.DispatchLimit() {
			deferRemaining(len(issues) - i)
			break
		}
		if len(blocked) > 0 && issueBlocked(s.repo, issue, blocked) {
			record(issue, "blocked", "baseline", lang.Text("仓库基线未就绪", "Repository baseline is not ready"))
			continue
		}
		if s.runDispatch == nil && s.dispatch == nil {
			deferRemaining(len(issues) - i)
			return errors.New("schedule dispatcher is not configured")
		}
		runID, err := s.dispatchIssue(*job, issue, origin)
		// A nonempty run ID is evidence a run started even when follow-up
		// work failed. Count it against the limit and retain its link.
		if err == nil || runID != "" {
			job.LastDispatched++
			if exec != nil {
				exec.Runs = append(exec.Runs, domain.ScheduleJobExecutionRun{IssueID: issue.ID, IssueTitle: issue.Title, RunID: runID})
			}
		}
		if err == nil {
			continue
		}
		reason := domain.NotificationText(strings.Join(strings.Fields(err.Error()), " "), 512)
		code := "dispatch_error"
		switch {
		case errors.Is(err, engine.ErrExecutionDisabled):
			code = "disabled"
		case runID == "" && (strings.Contains(reason, "workflow not found") || strings.Contains(reason, "LOOP 不存在或已删除") || (strings.HasPrefix(reason, "LOOP ") && strings.Contains(reason, "不存在或已被删除"))):
			if job.UseIssueWorkflow && strings.TrimSpace(issue.WorkflowID) != "" && issue.WorkflowID != job.WorkflowID {
				record(issue, "skipped", "missing_workflow", reason)
				if len(stale) < 5 {
					stale = append(stale, domain.NotificationText(issue.Title+" ("+issue.ID+")", 256))
				}
				continue
			}
			record(issue, "failed", "missing_default_workflow", reason)
			deferRemaining(len(issues) - i - 1)
			return fmt.Errorf("%s %q: %w", lang.Text("定时任务的默认 LOOP 已删除，请重新选择", "The scheduled default LOOP is missing. Select another workflow."), job.WorkflowID, err)
		case errors.Is(err, context.Canceled):
			code = "canceled"
		case errors.Is(err, context.DeadlineExceeded):
			code = "timeout"
		case runID == "" && strings.Contains(reason, "已经跑过"):
			record(issue, "skipped", "duplicate", reason)
			continue
		case runID == "" && strings.Contains(reason, "澄清未达标"):
			record(issue, "skipped", "clarification", reason)
			continue
		}
		if reason == "" {
			reason = lang.Text("派发失败", "Dispatch failed")
		}
		record(issue, "failed", code, reason)
		failures.causes = append(failures.causes, err)
		single = reason
		if len(labels) < 5 {
			labels = append(labels, issue.ID+" · "+reason)
		}
		if code == "canceled" || code == "disabled" {
			deferRemaining(len(issues) - i - 1)
			break
		}
	}
	if len(failures.causes) == 0 && job.LastDispatched == 0 && len(stale) > 0 {
		return errors.New(lang.Text("以下需求绑定的 LOOP 已删除，请重新选择后重试。", "Select a new LOOP for these requirements. ") + strings.Join(stale, ", "))
	}
	if len(failures.causes) == 0 {
		return nil
	}
	// Keep the original single-issue error contract and the existing failed
	// status so dashboard filters, failure notifications and stats still work.
	failures.text = single
	if len(issues) > 1 {
		format := lang.Text("派发失败 %d 条，已启动 %d 条。%s", "%d dispatch errors, %d started. %s")
		failures.text = domain.NotificationText(fmt.Sprintf(format, len(failures.causes), job.LastDispatched, strings.Join(labels, " · ")), 1800)
	}
	return &failures
}
