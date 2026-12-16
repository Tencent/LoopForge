package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// CheckDispatchRunner resolves machine permissions before an issue is reserved.
// Start resolves them again because grants and bindings can change concurrently.
func (e *Engine) CheckDispatchRunner(workflowID string, repositories []domain.RepositoryContext, ec domain.TelemetryContext) error {
	wf, ok := e.repo.Workflow(workflowID)
	if !ok {
		return nil // normal start reports a missing workflow
	}
	if ec.WorkspaceRunID != "" {
		if _, err := e.bindSOPConversationWorkspace(locale.Language(ec.Language), &ec, repositories); err != nil {
			return err
		}
	}
	if err := e.applyWorkflowRunnerBinding(wf, &ec); err != nil {
		return err
	}
	e.selectSOPExecutionTarget(&ec, true)
	if ec.ExecutionRunnerID != "" {
		if err := e.checkRunnerShare(ec); err != nil {
			return err
		}
	}
	return e.checkRunnerApprovers(wf, ec, nil)
}
