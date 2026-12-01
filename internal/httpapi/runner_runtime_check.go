package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

const runnerRuntimeTestTimeout = 30 * time.Second

func (h *runnersHandlers) runnerRuntimeTest(c *gin.Context) {
	current, authenticated := h.requestUser(c.Request, true)
	if !authenticated {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后测试执行机器"})
		return
	}
	var input struct {
		RunnerID string `json:"runnerId"`
		Provider string `json:"provider"`
		Action   string `json:"action"`
	}
	if !decode(c, &input) {
		return
	}
	provider := strings.TrimSpace(input.Provider)
	if provider != "grok" && provider != assistantEngineCodeBuddy && !slices.Contains(assistantCLIEngines(), provider) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的 CLI"})
		return
	}
	runner, found := h.repo.Runner(strings.TrimSpace(input.RunnerID))
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "执行机器不存在"})
		return
	}
	if runner.OwnerUserID != current.ID {
		c.JSON(http.StatusForbidden, gin.H{"error": "只能测试自己绑定的执行机器"})
		return
	}
	if runner.Status != domain.RunnerStatusOnline {
		c.JSON(http.StatusConflict, gin.H{"error": "执行机器离线，请启动 Runner 后重试"})
		return
	}
	if !runner.SupportsCLISettings() {
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("执行机器需升级至 %s 才能测试 CLI", domain.RunnerVersionCLISettings)})
		return
	}
	if provider == "grok" {
		h.probeGrokAccount(c, runner, input.Action)
		return
	}
	if !runner.SupportsProvider(provider) {
		c.JSON(http.StatusConflict, gin.H{"error": "该 CLI 未安装或已停用"})
		return
	}
	user, found := h.repo.User(current.ID)
	if !found {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后测试执行机器"})
		return
	}
	runnerLogin := runnerUsesLocalLogin(runner, provider)
	if key, _ := assistantEngineCredential(user, provider); key == "" && !runnerLogin {
		c.JSON(http.StatusBadRequest, gin.H{"error": assistantEngineMissingKey(provider)})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), runnerRuntimeTestTimeout)
	defer cancel()
	if err := h.assistant.testRunnerCLI(ctx, runner.ID, provider, runnerLogin, user); err != nil {
		status, message := assistantGenerationFailure(ctx, err)
		if status == http.StatusGatewayTimeout {
			message = "CLI 测试超时，请检查执行机器和模型服务的连接"
		} else if strings.Contains(err.Error(), "执行机器未安装 CLI") {
			message = "执行机器未安装该 CLI"
		} else if assistantFailureGeneric(classifyAssistantFailure(ctx, err).Code) {
			message = "CLI 测试失败，请检查执行机器上的 CLI、认证和模型服务配置"
		}
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// No credentials or workspace data are sent to the Runner. Only the owner
// can request the fixed, bounded account/model check on their machine.
func (h *runnersHandlers) probeGrokAccount(c *gin.Context, runner domain.Runner, action string) {
	if action != "status" && action != "test" && action != "models" {
		c.JSON(400, gin.H{"error": "Unsupported Grok probe action"})
		return
	}
	supported := false
	for _, rt := range runner.Runtimes {
		if rt.Provider == "grok" && slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokAccountProbe) && (action != "models" || slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokModelCatalog)) {
			supported = true
			break
		}
	}
	if !supported || h.runnerControls == nil {
		c.JSON(409, gin.H{"error": "Update Runner to check Grok account"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), runnerRuntimeTestTimeout)
	defer cancel()
	response, err := h.runnerControls.requestWorkspace(ctx, runner.ID, domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationGrokAccountProbe, Query: action})
	if err != nil || response.Status != 200 {
		c.JSON(502, gin.H{"error": "Grok account/model check failed on the execution machine"})
		return
	}
	var result domain.GrokAccountProbeResult
	if json.Unmarshal(response.Payload, &result) != nil || result.ModelVerified && (!result.Authenticated || action != "test") {
		c.JSON(502, gin.H{"error": "Invalid Grok probe response"})
		return
	}
	hasModels := len(result.Models) > 0 || result.DefaultModel != ""
	expectModels := result.Authenticated && action == "models"
	if hasModels != expectModels || expectModels && (len(result.Models) > 128 || !slices.Contains(result.Models, result.DefaultModel)) {
		c.JSON(502, gin.H{"error": "Invalid Grok probe response"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, result)
}
