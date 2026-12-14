package httpapi

import (
	"context"

	"agentflow/internal/application/squad"
	"agentflow/internal/domain"
)

type teamStore struct{ *deps }

func (h teamStore) Load(ctx context.Context, projectID, issueID string) (*squad.Snapshot, error) {
	state, err := h.repo.IssueSquad(ctx, projectID, issueID)
	if err != nil {
		return nil, err
	}
	return &squad.Snapshot{Squad: &state.Squad, HasMore: state.HasMore, Save: func(ctx context.Context) error { return h.repo.SaveIssueSquad(ctx, state) }}, nil
}
func (h teamStore) SquadRun(ctx context.Context, projectID, attemptID, runID string) (domain.Run, error) {
	return h.repo.SquadRun(ctx, projectID, attemptID, runID)
}
func (h *squadHandlers) teamService() squad.Service {
	return squad.Service{Store: teamStore{h.deps}, Planner: deliveryPlanner(h.deps), Launch: h.launch, Sanitize: h.safeResult}
}
