package httpapi

import (
	"context"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// The designer uses the same private, per-turn execution target as ordinary
// chat. An account login belongs only to the machine owner, even on a shared
// project machine. A CLI that only supports personal API keys stays unavailable
// until the user configures that credential and a model.
func (h *assistantHandlers) addSOPDesignerRunnerModels(ctx context.Context, user domain.User, projectID string, catalog *assistantModelCatalog) {
	preferred := h.repo.ResolveConversationRunnerDefaults(user.ID, projectID).Runner.ID
	runners := slices.DeleteFunc(h.repo.Runners(), func(runner domain.Runner) bool {
		return runner.OwnerUserID != user.ID || !h.repo.CanUseConversationRunner(runner, projectID, user.ID)
	})
	if index := slices.IndexFunc(runners, func(runner domain.Runner) bool { return runner.ID == preferred }); index > 0 {
		runners[0], runners[index] = runners[index], runners[0]
	}
	for i := range catalog.Engines {
		option := &catalog.Engines[i]
		hasModels := slices.ContainsFunc(catalog.Models, func(model assistantModel) bool {
			engine, _ := assistantModelEngine(model.ID)
			return engine == option.ID
		})
		if option.Configured && hasModels && !option.ServerMissing {
			continue
		}
		option.UnavailableReason = designerModelUnavailable(*option, hasModels)
		if assistantSupportsRunnerLogin(option.ID) && h.runnerControls != nil {
			h.addSOPDesignerRunnerOption(ctx, user, option, runners, catalog)
		}
		option.Configured = option.UnavailableReason == ""
	}
}

func designerModelUnavailable(option assistantEngineOption, hasModels bool) string {
	switch {
	case option.ServerMissing && option.ServerInstallable && option.Configured:
		return "平台执行环境尚未安装该 CLI，可在 AI 工作台安装，或连接支持账号登录的执行机器。"
	case option.ServerMissing && !option.ServerInstallable && option.Configured:
		return "平台执行环境未安装该 CLI，请联系管理员或连接支持账号登录的执行机器。"
	case option.Configured && !hasModels:
		return "当前凭据未返回具体模型，请测试连接或添加模型。"
	case assistantSupportsRunnerLogin(option.ID):
		return "当前没有已配置个人模型或可用于此项目的本机账号登录。"
	default:
		return "该 CLI 在编排助手中需要个人 API Key 和模型目录。安装 CLI 后仍需配置凭据。"
	}
}

func (h *assistantHandlers) addSOPDesignerRunnerOption(ctx context.Context, user domain.User, option *assistantEngineOption, runners []domain.Runner, catalog *assistantModelCatalog) {
	for _, runner := range runners {
		if !runnerUsesLocalLogin(runner, option.ID) || !runner.SupportsProvider(option.ID) {
			continue
		}
		if runner.Status != domain.RunnerStatusOnline {
			option.UnavailableReason = "本机执行机器离线，请启动 Runner 后刷新模型。"
			continue
		}
		if !runner.SupportsCLISettings() || !runner.SupportsConversationCLI() {
			option.UnavailableReason = "本机执行机器版本过旧，请升级 Runner 后刷新模型。"
			continue
		}
		if !slices.ContainsFunc(runner.Runtimes, func(item domain.RunnerRuntime) bool {
			return item.Provider == option.ID && item.Status == domain.RuntimeStatusOnline
		}) {
			option.UnavailableReason = "执行机器上的所选 CLI 当前不可用，请检查安装与登录。"
			continue
		}
		saved := runner.LoginModels[option.ID]
		if option.ID == runtime.AgentCLIAntigravity {
			saved = assistantEngineCustomModels(user, option.ID)
		}
		_, models := runnerLoginModelCatalog(ctx, h.runnerControls, runner, option.ID, saved)
		if len(models.Models) == 0 {
			option.UnavailableReason = "本机账号模型不可用。" + models.Error
			continue
		}
		catalog.Models = slices.DeleteFunc(catalog.Models, func(model assistantModel) bool {
			engine, _ := assistantModelEngine(model.ID)
			return engine == option.ID
		})
		for _, item := range models.Models {
			id := strings.TrimPrefix(item.ID, option.ID+":")
			model := option.ID + ":" + id
			catalog.Models = append(catalog.Models, assistantModel{
				ID: model, Name: firstNonEmpty(item.Name, id), Family: assistantModelFamily(id, option.ID), Engine: option.ID,
				Efforts: assistantModelEffortsInCatalog(model, models.Models, true),
			})
		}
		option.ExecutionTarget = &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: runner.ID}
		option.ExecutionMachine = firstNonEmpty(runner.Name, runner.ID)
		option.UnavailableReason = ""
		return
	}
}
