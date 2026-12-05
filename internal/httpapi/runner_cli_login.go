package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

func (h *runnersHandlers) runnerCLILogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user, authenticated := h.requestUser(c.Request, true)
	if !authenticated {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后管理执行机器"})
		return
	}
	runner, found := h.repo.Runner(strings.TrimSpace(c.Param("id")))
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "执行机器不存在"})
		return
	}
	if runner.OwnerUserID == 0 || runner.OwnerUserID != user.ID {
		c.JSON(http.StatusForbidden, gin.H{"error": "只能登录自己绑定的执行机器上的 CLI"})
		return
	}
	if runner.Status != domain.RunnerStatusOnline || h.runnerControls == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "执行机器暂未连接，请稍后重试"})
		return
	}
	var req domain.RunnerCLILoginRequest
	if !decode(c, &req) {
		return
	}
	req.Provider = strings.TrimSpace(req.Provider)
	req.Operation = strings.TrimSpace(req.Operation)
	req.ID = strings.TrimSpace(req.ID)
	if !domain.SupportsRunnerWebCLILogin(req.Provider) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持通过网页登录该 CLI"})
		return
	}
	switch req.Operation {
	case "open", "read", "input", "resize", "close":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "未知终端操作"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	response, err := h.runnerControls.requestWorkspace(ctx, runner.ID, domain.RunnerWorkspaceRequest{
		Operation:       domain.RunnerWorkspaceOperationCLILogin,
		CLILogin:        &req,
		CLILoginOwnerID: user.ID,
	})
	if errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, errRunnerWorkspaceUnavailable) {
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "执行机器处理 CLI 登录超时"})
		return
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "暂时无法连接执行机器，请稍后重试"})
		return
	}
	if response.Error != "" {
		if response.Code == domain.WorkspaceErrorMissing || strings.Contains(response.Error, "run id") {
			c.JSON(http.StatusConflict, gin.H{"error": "该执行机器版本较旧，请先升级 agentflow-runner 后再使用网页 CLI 登录"})
			return
		}
		c.JSON(runnerWorkspaceErrorStatus(response.Status), gin.H{"error": response.Error})
		return
	}
	if len(response.Payload) == 0 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "执行机器返回了无效的登录响应"})
		return
	}
	c.Data(http.StatusOK, "application/json", response.Payload)
}
