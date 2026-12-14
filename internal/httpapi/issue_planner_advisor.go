package httpapi

import (
	"context"
	"time"

	"agentflow/internal/application/delivery"
	"agentflow/internal/domain"
)

func (h issuesHandlers) suggestIssuePlan(ctx context.Context, req delivery.AdviceRequest) map[string]any {
	if h.assistant == nil || h.engine == nil {
		return nil
	}
	ec := domain.TelemetryContext{
		ProjectID: req.ProjectID, ResponsibleUserID: req.ActorID,
		ExecutionRunnerID: h.repo.ResolveConversationRunnerDefaults(req.ActorID, req.ProjectID).Runner.ID,
	}
	defaults := h.engine.SquadQuestionDefaults(ec, domain.AgentDefinition{})
	if defaults.Executor == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	memory, _ := h.repo.ProjectMemoryContext(ctx, req.ProjectID, req.ActorID)
	raw, err := h.assistant.runSOPHelper(ctx, ec, defaults, req.Policy, func(user domain.User) string {
		return redactSOPHelperText(req.Content(memory), user)
	})
	if err != nil || ctx.Err() != nil || len(raw) > 8192 {
		return nil
	}
	v, _ := extractJSONObject(raw)
	reply, _ := v.(map[string]any)
	return reply
}
