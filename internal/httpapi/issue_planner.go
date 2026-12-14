package httpapi

import (
	"context"
	"net/http"

	"agentflow/internal/application/delivery"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/locale"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type issueLoopRequest = delivery.Request
type issueLoopPreview = delivery.Preview

// Keep the same repository and dispatch resolvers for preview and launch.
type planningCatalog struct{ *repo.Store }
type planningResolution struct{ *deps }

func deliveryPlanner(d *deps) delivery.Planner {
	return delivery.Planner{Catalog: planningCatalog{d.repo}, Resolution: planningResolution{d}, Preflight: d.engine}
}

func (s planningCatalog) Outcomes(ctx context.Context, projectID string) ([]delivery.Outcome, error) {
	rows, err := s.RecentIssueWorkflowOutcomes(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]delivery.Outcome, len(rows))
	for i, row := range rows {
		out[i] = delivery.Outcome(row)
	}
	return out, nil
}

func (s planningCatalog) ValidateRouting(flow domain.WorkflowDefinition) error {
	return engine.ValidateWorkflowRoutingWithStore(s.Store, flow)
}

func (s planningCatalog) Squad(ctx context.Context, projectID, issueID string) (domain.Squad, error) {
	snapshot, err := s.IssueSquad(ctx, projectID, issueID)
	if err != nil {
		return domain.Squad{}, err
	}
	return snapshot.Squad, nil
}

func (r planningResolution) LoadForDispatch(id string, lang locale.Language) (domain.Issue, int64, error) {
	return loadIssueForDispatch(r.deps, id, false, lang)
}

func (r planningResolution) Resolve(req delivery.Dispatch, issue domain.Issue, uid int64) ([]domain.RepositoryContext, domain.TelemetryContext, error) {
	plan, err := planIssueDispatch(r.deps, dispatchRequest{
		IssueID: issue.ID, WorkflowID: req.WorkflowID, TriggerUserID: req.TriggerUserID, previewDraft: req.PreviewDraft,
		Language: req.Language, WorkspaceRunID: req.WorkspaceRunID,
	}, issue, uid)
	return plan.repositories, plan.execution, err
}

func (r planningResolution) SquadRepositories(issue domain.Issue) ([]domain.RepositoryContext, error) {
	return issueRunRepositories(r.deps, issue, false)
}

func (h issuesHandlers) previewIssueLoop(c *gin.Context, issue domain.Issue) {
	var in issueLoopRequest
	if !decode(c, &in) {
		return
	}
	req := delivery.Dispatch{Language: string(locale.Request(c.Request))}
	if user, ok := h.requestUser(c.Request, true); ok && user != nil {
		req.TriggerUserID = user.ID
	}
	req.WorkspaceRunID = dispatchConversationWorkspace(h.deps, c.Request, req.TriggerUserID, issue.ProjectID)
	planner := deliveryPlanner(h.deps)
	planner.Advise = h.suggestIssuePlan
	out, err := planner.Plan(c.Request.Context(), issue, in, req)
	if err != nil {
		respond(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, out)
}

func (h issuesHandlers) confirmIssueLoop(c *gin.Context, issue domain.Issue, in issueLoopRequest, req *dispatchRequest) error {
	if c.FullPath() != "/api/issues/:id/dispatch" {
		return HTTPError{400, "请先预览并确认本次执行范围"}
	}
	approval, err := deliveryPlanner(h.deps).Confirm(c.Request.Context(), issue, in, delivery.Dispatch{
		Language: req.Language, TriggerUserID: req.TriggerUserID, WorkspaceRunID: req.WorkspaceRunID,
		WorkflowID: req.WorkflowID, Rerun: req.Rerun, Clarification: req.Clarification,
	})
	if err != nil {
		return err
	}
	req.approval = approval
	req.plannedRepositories = &approval.RepositoryIDs
	req.Clarification = approval.Clarification
	return nil
}
