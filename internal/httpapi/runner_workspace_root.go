package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func (h *runnersHandlers) runnerWorkspaceRoot(c *gin.Context) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": "只能管理自己绑定的执行机器的工作区根目录"})
		return
	}
	if !runner.SupportsWorkspaceRootSettings() {
		lang := locale.Request(c.Request)
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf(lang.Text("在线设置工作区根目录需要 Runner %s 或更新版本", "Changing the workspace root remotely requires Runner %s or newer.", "Thay đổi thư mục gốc workspace từ xa cần Runner %s hoặc mới hơn."), domain.RunnerVersionWorkspaceRootSettings), "code": "runner_workspace_root_upgrade_required"})
		return
	}
	if runner.Status != domain.RunnerStatusOnline || h.runnerControls == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "执行机器暂未连接，请稍后重试"})
		return
	}

	request := domain.RunnerWorkspaceRequest{
		Operation:            domain.RunnerWorkspaceOperationRootSettings,
		WorkspaceRootOwnerID: user.ID,
	}
	if c.Request.Method == http.MethodPut {
		settings := new(domain.RunnerWorkspaceRootSettings)
		if !decode(c, settings) {
			return
		}
		request.WorkspaceRootSettings = settings
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	response, err := h.runnerControls.requestWorkspace(ctx, runner.ID, request)
	if errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, errRunnerWorkspaceUnavailable) {
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "执行机器处理工作区根目录设置超时"})
		return
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "暂时无法连接执行机器，请稍后重试"})
		return
	}
	if response.Error != "" {
		c.JSON(runnerWorkspaceErrorStatus(response.Status), gin.H{"error": response.Error})
		return
	}
	var settings domain.RunnerWorkspaceRootSettings
	if response.Status != http.StatusOK || json.Unmarshal(response.Payload, &settings) != nil || !filepath.IsAbs(settings.Path) {
		c.JSON(http.StatusBadGateway, gin.H{"error": "执行机器返回了无效的工作区根目录"})
		return
	}
	c.JSON(http.StatusOK, settings)
}
