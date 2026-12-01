package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"errors"
	"fmt"
	"strings"
)

// botExecutionPlan is scoped to the actor, never the channel editor.
// A runner target is fixed for one native invocation and its terminal retries.
type botExecutionPlan struct {
	Model, RunnerID string
	RunnerLogin     bool
	UserID          int64
	ProjectID       string
}

func botLoginRunner(r *repo.Store, userID int64, projectID string) (domain.Runner, error) {
	if r == nil || userID <= 0 {
		return domain.Runner{}, fmt.Errorf("请先绑定可用的平台账号")
	}
	id := r.DefaultRunner(userID)
	machine, ok := r.Runner(id)
	if id == "" || !ok || machine.OwnerUserID != userID {
		return domain.Runner{}, fmt.Errorf("你的平台账号尚未配置可用的模型凭据。请配置本人默认执行机器并登录 Codex，或在个人配置填写 Codex API Key")
	}
	if !r.CanUseConversationRunner(machine, projectID, userID) {
		return domain.Runner{}, fmt.Errorf("你没有该项目的执行权限，无法使用默认执行机器")
	}
	if !machine.SupportsCLISettings() {
		return domain.Runner{}, fmt.Errorf("默认执行机器需升级至 %s 才能使用 Codex 账号登录", domain.RunnerVersionCLISettings)
	}
	if !machine.SupportsProvider(assistantEngineCodex) {
		return domain.Runner{}, fmt.Errorf("默认执行机器未安装或未启用 Codex CLI")
	}
	if !runnerUsesLocalLogin(machine, assistantEngineCodex) {
		return domain.Runner{}, fmt.Errorf("请在默认执行机器上启用 Codex 账号登录")
	}
	if machine.Status != domain.RunnerStatusOnline {
		return domain.Runner{}, fmt.Errorf("默认执行机器 %s 已离线，请启动 Runner 后重试", firstNonEmpty(machine.Name, machine.ID))
	}
	return machine, nil
}

func resolveBotExecutionPlan(r *repo.Store, user domain.User, projectID, requested string) (botExecutionPlan, error) {
	plan := botExecutionPlan{UserID: user.ID, ProjectID: projectID}
	model, err := normalizeFeatureModel(requested)
	if err != nil {
		return plan, err
	}
	if resolved, keyErr := resolveFeatureModel(user, model); keyErr == nil {
		plan.Model = resolved
		return plan, nil
	}
	engine, _ := assistantModelEngine(model)
	if !assistantModelUnspecified(model) && engine != assistantEngineCodex {
		_, err = resolveFeatureModel(user, model)
		return plan, err
	}
	machine, err := botLoginRunner(r, user.ID, projectID)
	if err != nil {
		return plan, err
	}
	if assistantModelUnspecified(model) || model == "codex:default" {
		model = "codex:default"
		if defaults := user.AssistantDefaults; defaults.Executor == assistantEngineCodex && assistantValidEngineModel(defaults.Model) {
			model = "codex:" + defaults.Model
		} else if models := machine.LoginModels[assistantEngineCodex]; len(models) > 0 && assistantValidEngineModel(models[0].ID) {
			model = "codex:" + models[0].ID
		} else {
			model = featureDefaultModel(domain.User{}, assistantEngineCodex)
		}
	}
	plan.Model, plan.RunnerID, plan.RunnerLogin = model, machine.ID, true
	return plan, nil
}

// Only known operational failures become channel replies. Provider diagnostics
// remain private, and uncertain remote starts are never automatically replayed.
func botRunnerFailureReply(err error) (string, bool) {
	if errors.Is(err, errAssistantRunnerAccessRevoked) {
		return "执行机器或项目授权已失效，请在平台检查后重新发送请求。", true
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "本机登录态") || assistantAuthFailureText(text) {
		return assistantRunnerLoginError(assistantEngineCodex).Error(), true
	}
	if errors.Is(err, runtime.ErrConversationNotStarted) {
		return "Codex 本轮未启动，请检查执行机器的连接、版本和 CLI 状态。", true
	}
	if errors.Is(err, errAssistantExecutionUnavailable) {
		return "Codex 执行机器暂不可用，本次处理状态需要先在平台核实。", true
	}
	if (strings.Contains(text, "model") || strings.Contains(text, "模型")) && (strings.Contains(text, "not available") || strings.Contains(text, "not found") || strings.Contains(text, "model_not_found") || strings.Contains(text, "does not exist") || strings.Contains(text, "not supported") || strings.Contains(text, "unsupported") || strings.Contains(text, "do not have access") || strings.Contains(text, "不可用") || strings.Contains(text, "不存在")) {
		return "通道所选的 Codex 模型当前不可用，请在通道管理中选择当前执行账号可用的模型。", true
	}
	return "", false
}

func (h *assistantHandlers) authorizeBotActor(origin botCLIOrigin, sender string, expectedUserID int64) (domain.User, error) {
	bot, err := h.repo.NotificationBot(origin.ConfigID)
	if err != nil || bot.ProjectID != origin.ProjectID {
		return domain.User{}, fmt.Errorf("通道不存在或项目已变化")
	}
	user, err := h.botExecutionUser(bot, sender)
	if err != nil {
		return user, err
	}
	if expectedUserID <= 0 || user.ID != expectedUserID {
		return domain.User{}, fmt.Errorf("发起人的平台账号绑定已变化")
	}
	return user, nil
}

func (h *assistantHandlers) authorizeBotTurn(bot domain.NotificationBot, sender string, userID int64, plan botExecutionPlan) error {
	user, err := h.botExecutionUser(bot, sender)
	current, configErr := h.repo.NotificationBot(bot.ID)
	if err != nil || user.ID != userID || configErr != nil || botWritePolicyRestricted(current, bot) {
		return fmt.Errorf("账号绑定、通道配置或项目权限已变化，本轮后续处理已停止；请在平台核实执行结果。")
	}
	return authorizeBotRunner(h.repo, plan)
}
func authorizeBotRunner(r *repo.Store, plan botExecutionPlan) error {
	if !plan.RunnerLogin {
		return nil
	}
	machine, ok := r.Runner(plan.RunnerID)
	if !ok || machine.OwnerUserID != plan.UserID || machine.Status != domain.RunnerStatusOnline || !machine.SupportsCLISettings() || !machine.SupportsProvider(assistantEngineCodex) || !runnerUsesLocalLogin(machine, assistantEngineCodex) || !r.CanUseConversationRunner(machine, plan.ProjectID, plan.UserID) {
		return fmt.Errorf("Codex 执行机器登录或项目授权已失效，本轮未启动")
	}
	return nil
}

type botTurnAuthorizerKey struct{}

func withBotTurnAuthorizer(ctx context.Context, authorize func(context.Context) error) context.Context {
	return context.WithValue(ctx, botTurnAuthorizerKey{}, authorize)
}
func authorizeBotTurnAction(ctx context.Context) error {
	if authorize, ok := ctx.Value(botTurnAuthorizerKey{}).(func(context.Context) error); ok {
		return authorize(ctx)
	}
	return nil
}
