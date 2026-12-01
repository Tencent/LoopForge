package httpapi

import (
	"agentflow/internal/domain"
	"context"
	"fmt"
)

// Only internal job options create this context; HTTP model/actor fields do
// not grant permission to use a Runner subscription.
type botClarifyExecution struct {
	Origin   botCLIOrigin
	SenderID string
	UserID   int64
}
type botClarifyExecutionKey struct{}
type botActorAuthorizer func(botCLIOrigin, string, int64) (domain.User, error)

func withBotClarifyExecution(ctx context.Context, source *botClarifyExecution) context.Context {
	if source == nil {
		return ctx
	}
	snapshot := *source
	return context.WithValue(ctx, botClarifyExecutionKey{}, &snapshot)
}
func sameBotClarifyExecution(a, b *botClarifyExecution) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (h *streamHandlers) clarificationExecution(ctx context.Context, issue domain.Issue, request chatClarifyRequest) (domain.User, botExecutionPlan, *botClarifyExecution, error) {
	source, _ := ctx.Value(botClarifyExecutionKey{}).(*botClarifyExecution)
	if source == nil {
		user, err := h.clarifyUser(issue, request)
		if err != nil {
			return user, botExecutionPlan{}, nil, err
		}
		model, err := resolveFeatureModel(user, request.Model)
		return user, botExecutionPlan{Model: model, UserID: user.ID, ProjectID: issue.ProjectID}, nil, err
	}
	if h.botActor == nil || source.Origin.ProjectID != issue.ProjectID || request.ProjectID != issue.ProjectID || request.ActorUserID != source.UserID {
		return domain.User{}, botExecutionPlan{}, source, fmt.Errorf("通道澄清身份或项目不匹配")
	}
	user, err := h.botActor(source.Origin, source.SenderID, source.UserID)
	if err != nil {
		return user, botExecutionPlan{}, source, err
	}
	plan, err := resolveBotExecutionPlan(h.repo, user, issue.ProjectID, request.Model)
	return user, plan, source, err
}
