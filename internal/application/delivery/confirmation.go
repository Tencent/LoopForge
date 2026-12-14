package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

// Digest binds a review to the same ordered JSON values on confirmation.
func Digest(parts ...any) string {
	raw, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// Confirmation is always re-planned from current server data. No workflow,
// script, approval list, role body or credential is accepted from the browser.
func (p Planner) Confirm(ctx context.Context, issue domain.Issue, in Request, req Dispatch) (*Approval, error) {
	if in.AI || in.Squad || !in.Confirmed || in.Digest == "" || req.Rerun || req.Clarification != "" {
		return nil, apperr.New(apperr.Invalid, "请先预览并确认本次执行范围")
	}
	result, err := p.Plan(ctx, issue, in, req)
	if err != nil {
		return nil, err
	}
	if result.Check.Blocker != "" {
		return nil, apperr.New(apperr.Conflict, result.Check.Blocker)
	}
	if result.Request.Digest != in.Digest || result.WorkflowID != req.WorkflowID {
		return nil, apperr.New(apperr.Conflict, "规划、执行范围或项目配置已变化，请重新预览并确认")
	}
	if result.Draft != nil {
		if err := p.Catalog.PutWorkflow(*result.Draft); err != nil {
			return nil, err
		}
		created, ok := p.Catalog.Workflow(result.WorkflowID)
		if !ok || created.ID != result.WorkflowID || created.ProjectID != issue.ProjectID || created.Shared || created.Status != "draft" || created.Revision != 1 {
			return nil, apperr.New(apperr.Conflict, "创建的 LOOP 已变化，请重新规划")
		}
		result.flow = created
	}
	return &Approval{
		RepositoryIDs: slices.Clone(*result.Request.RepositoryIDs),
		scope:         result.scope,
		workflow:      Digest(result.flow),
		issue:         Digest(issue.ID, issue.UpdatedAt),
		Clarification: fmt.Sprintf("交付目标\n%s\n\n验收标准\n%s", result.Request.Goal, result.Request.Acceptance),
	}, nil
}

// Approval is created only by confirming a fresh server-side plan. The final
// dispatch checks these fingerprints again after resolving the actual run.
type Approval struct {
	RepositoryIDs          []string
	Clarification          string
	scope, workflow, issue string
}

func (a Approval) MatchesIssue(issue domain.Issue) bool {
	return a.issue == Digest(issue.ID, issue.UpdatedAt)
}

func (a Approval) MatchesExecution(flow domain.WorkflowDefinition, repositories []domain.RepositoryContext, execution domain.TelemetryContext) bool {
	return a.workflow == Digest(flow) && a.scope == Digest(repositories, execution)
}
