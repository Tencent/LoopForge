package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/notification"
	"context"
	"errors"
	"path/filepath"
)

func (h *assistantHandlers) generateSOPReport(ctx context.Context, run domain.Run, model, prompt string) (domain.AINotificationContent, error) {
	lang := locale.Language(run.ExecutionContext.Language)
	return h.generateReport(locale.WithContext(ctx, lang), run, model, prompt, lang.Text("你是整体交付报告编写者。只能根据提供的资料总结结果。仅允许调用 submit_notification_report，必须通过该工具提交报告，不能用普通文本代替。", "You write the overall delivery report in English from the supplied facts. Submit it with submit_notification_report. Ordinary text does not count as submission.", "Bạn là người viết báo cáo bàn giao tổng thể bằng tiếng Việt từ dữ liệu được cung cấp. Bắt buộc nộp báo cáo qua công cụ submit_notification_report; văn bản thường không được tính là đã nộp."))
}
func (h *assistantHandlers) generateReport(ctx context.Context, run domain.Run, model, prompt, system string) (domain.AINotificationContent, error) {
	user, ok := h.repo.User(run.ExecutionContext.ResponsibleUserID)
	if !ok {
		return domain.AINotificationContent{}, notification.ErrReportCredentials
	}
	model, err := resolveFeatureModel(user, model)
	if errors.Is(err, errFeatureModel) {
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
	generate := h.generate
	if generate == nil {
		generate = func(callCtx context.Context, input string, u domain.User) (string, error) {
			raw, _, err := runAssistantCLI(callCtx, assistantCLIRequest{Prompt: input, Model: model, UserID: u.ID, ReportOnly: true, Native: true, MCPConfig: files.MCPConfig, Settings: files.Settings, SystemPrompt: system}, u, nil)
			return raw, err
		}
	}
	for attempt := 0; attempt <= nativeTerminalMaxRetries; attempt++ {
		input := prompt
		if attempt > 0 {
			input = locale.FromContext(ctx).Text("上一轮没有有效提交报告。请修正参数并调用 submit_notification_report；普通文本不会被接收。\n", "The previous report was not accepted. Correct the parameters and call submit_notification_report.\n", "Báo cáo lượt trước chưa được chấp nhận. Hãy sửa tham số và gọi submit_notification_report; văn bản thường sẽ không được tiếp nhận.\n") + prompt
		}
		_, cliErr := generate(modelCtx, input, user)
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
		if cliErr != nil && !nativeShouldRetryTerminal(ctx, cliErr) {
			return domain.AINotificationContent{}, notification.ErrReportCLI
		}
	}
	return domain.AINotificationContent{}, notification.ErrReportFormat
}
