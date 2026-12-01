package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"agentflow/internal/repo"
	"context"
	"errors"
	"path/filepath"
)

func (h *assistantHandlers) generateSOPReport(ctx context.Context, run domain.Run, model, prompt string) (domain.AINotificationContent, error) {
	return h.generateReport(ctx, run, model, prompt, "你是整体交付报告编写者。只能根据提供的资料总结结果。仅允许调用 submit_notification_report，必须通过该工具提交报告，不能用普通文本代替。")
}
func (h *assistantHandlers) generateReport(ctx context.Context, run domain.Run, model, prompt, system string) (domain.AINotificationContent, error) {
	user, ok := h.repo.User(run.ExecutionContext.ResponsibleUserID)
	if !ok {
		return domain.AINotificationContent{}, notification.ErrReportCredentials
	}
	reportScope, isChannelReport := ctx.Value(channelReportExecutionKey{}).(notification.ReportExecution)
	var plan botExecutionPlan
	var err error
	if isChannelReport {
		user, plan, err = h.channelReportPlan(reportScope, model)
		model = plan.Model
	} else {
		model, err = resolveFeatureModel(user, model)
	}
	if errors.Is(err, errFeatureModel) || errors.Is(err, notification.ErrReportModel) {
		return domain.AINotificationContent{}, notification.ErrReportModel
	}
	if err != nil {
		return domain.AINotificationContent{}, notification.ErrReportCredentials
	}

	modelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := ensureAssistantSessionDirs(user.ID); err != nil {
		return domain.AINotificationContent{}, notification.ErrReportCLI
	}
	session, files, err := startAgentToolSession(ctx, user, run.ExecutionContext.ProjectID, AgentToolReport, assistantExecMode{}, "", nil, cancel, filepath.Join(assistantSessionRoot(user.ID), "mcp-reports"))
	if err != nil {
		return domain.AINotificationContent{}, notification.ErrReportCLI
	}
	defer session.Close()
	defer files.Cleanup()
	session.RunID = run.ID
	session.SetTerminalOnly()
	if isChannelReport {
		session.authorizeOperation = func(context.Context) error {
			current, next, authErr := h.channelReportPlan(reportScope, model)
			if authErr != nil || current.ID != user.ID || next.RunnerID != plan.RunnerID || next.RunnerLogin != plan.RunnerLogin {
				return notification.ErrReportCredentials
			}
			return authorizeBotRunner(h.repo, plan)
		}
	}
	var execution *botCLIExecution
	if isChannelReport && plan.RunnerLogin && h.generate == nil {
		execution, err = h.newBotCLIExecution(modelCtx, plan, botCLIOrigin{ConfigID: reportScope.Bot.ID, ProjectID: run.ExecutionContext.ProjectID, BotSessionID: run.ID, InteractionID: repo.BotMessageID(reportScope.Bot.ID, "report/"+run.ID+"/"+newAssistantSessionID())}, session, "")
		if err != nil {
			return domain.AINotificationContent{}, notification.ErrReportCLI
		}
		defer execution.Close()
	}
	generate := h.generate
	if generate == nil {
		resume := false
		generate = func(callCtx context.Context, input string, u domain.User) (string, error) {
			request := assistantCLIRequest{Prompt: input, Model: model, UserID: u.ID, ReportOnly: true, Native: true, MCPConfig: files.MCPConfig, Settings: files.Settings, SystemPrompt: system}
			var raw string
			var err error
			if execution != nil {
				request.Resume = resume
				raw, _, err = execution.Run(callCtx, request, u, nil)
				resume = true
			} else {
				raw, _, err = runAssistantCLI(callCtx, request, u, nil)
			}
			return raw, err
		}
	}
	for attempt := 0; attempt <= nativeTerminalMaxRetries; attempt++ {
		if isChannelReport {
			current, next, authErr := h.channelReportPlan(reportScope, model)
			if authErr != nil || current.ID != user.ID || next.RunnerID != plan.RunnerID || next.RunnerLogin != plan.RunnerLogin {
				return domain.AINotificationContent{}, notification.ErrReportCredentials
			}
		}
		input := prompt
		if attempt > 0 {
			input = "上一轮没有有效提交报告。请修正参数并调用 submit_notification_report；普通文本不会被接收。\n" + prompt
		}
		_, cliErr := generate(modelCtx, input, user)
		if ctx.Err() != nil {
			return domain.AINotificationContent{}, ctx.Err()
		}
		if err := session.authorizeCurrentOperation(ctx); err != nil {
			return domain.AINotificationContent{}, notification.ErrReportCredentials
		}
		if result, ok := session.takeFinal(); ok && result.Report != nil {
			report := *result.Report
			report.Title = redactAssistantSecrets(report.Title, user)
			report.Summary = redactAssistantSecrets(report.Summary, user)
			report.Body = redactAssistantSecrets(report.Body, user)
			return report, nil
		}
		if ctx.Err() != nil {
			return domain.AINotificationContent{}, ctx.Err()
		}
		if plan.RunnerLogin && cliErr != nil {
			if _, known := botRunnerFailureReply(cliErr); known {
				return domain.AINotificationContent{}, notification.ErrReportCLI
			}
		}
		if cliErr != nil && !nativeShouldRetryTerminal(ctx, cliErr) {
			return domain.AINotificationContent{}, notification.ErrReportCLI
		}
	}
	return domain.AINotificationContent{}, notification.ErrReportFormat
}
