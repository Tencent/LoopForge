package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"context"
	"errors"
)

type channelReportExecutionKey struct{}

// The notification service supplies this scope from its persisted delivery.
// Calling the older, unscoped helper still requires personal API credentials.
func (h *assistantHandlers) generateChannelSOPReport(ctx context.Context, execution notification.ReportExecution, model, prompt string) (domain.AINotificationContent, error) {
	return h.generateSOPReport(context.WithValue(ctx, channelReportExecutionKey{}, execution), execution.Run, model, prompt)
}

func (h *assistantHandlers) channelReportPlan(execution notification.ReportExecution, model string) (domain.User, botExecutionPlan, error) {
	run := execution.Run
	bot, err := h.repo.NotificationBot(execution.Bot.ID)
	if err != nil || !bot.Enabled || bot.ProjectID != execution.Bot.ProjectID || bot.ProjectID != run.ExecutionContext.ProjectID || bot.ConnectionFingerprint() != execution.Bot.ConnectionFingerprint() || botReportTarget(bot) != botReportTarget(execution.Bot) {
		return domain.User{}, botExecutionPlan{}, notification.ErrReportCredentials
	}
	user, ok := h.repo.User(run.ExecutionContext.ResponsibleUserID)
	project, projectOK := h.repo.Project(bot.ProjectID)
	if !ok || !projectOK || project.ArchivedAt != nil || (!project.HasWritableMember(user.ID) && !h.repo.IsPlatformAdmin(user.LoginName)) {
		return domain.User{}, botExecutionPlan{}, notification.ErrReportCredentials
	}
	plan, err := resolveBotExecutionPlan(h.repo, user, bot.ProjectID, model)
	if errors.Is(err, errFeatureModel) {
		return user, plan, notification.ErrReportModel
	}
	if err != nil {
		return user, plan, notification.ErrReportCredentials
	}
	return user, plan, nil
}

func botReportTarget(bot domain.NotificationBot) string {
	if bot.Target == nil {
		return ""
	}
	return bot.Target.Type + "/" + bot.Target.ID
}
