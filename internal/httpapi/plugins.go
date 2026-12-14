package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type pluginHandlers struct{ *deps }

// Reject unknown permissions, action fields and executable configuration.
// An unsupported manifest must not be interpreted as a successful install.
func readPluginBody(c *gin.Context, dest any) bool {
	reader := http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil || decoder.Decode(new(any)) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提交一份有效的插件 JSON，仅支持页面入口、已有 MCP 和项目授权"})
		return false
	}
	return true
}

func pluginError(c *gin.Context, err error) {
	code := http.StatusBadRequest
	switch {
	case errors.Is(err, repo.ErrPluginAccess):
		code = http.StatusForbidden
	case errors.Is(err, repo.ErrPluginMissing):
		code = http.StatusNotFound
	case errors.Is(err, repo.ErrPluginExists):
		code = http.StatusConflict
	case errors.Is(err, repo.ErrPluginInvalid), errors.Is(err, repo.ErrPluginProject), errors.Is(err, repo.ErrPluginMCP):
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "暂时无法读取或保存插件，请稍后重试"})
		return
	}
	c.JSON(code, gin.H{"error": err.Error()})
}

func (h *pluginHandlers) adminRead(c *gin.Context) bool {
	c.Header("Cache-Control", "private, no-store")
	if !h.isPlatformAdmin(c.Request) {
		c.JSON(http.StatusForbidden, gin.H{"error": "仅平台管理员可以查看插件配置"})
		return false
	}
	return true
}

func (h *pluginHandlers) versions(c *gin.Context) {
	if !h.adminRead(c) {
		return
	}
	items, err := h.repo.PluginVersions(c.Request.Context())
	if err != nil {
		pluginError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *pluginHandlers) history(c *gin.Context) {
	if !h.adminRead(c) {
		return
	}
	items, err := h.repo.PluginHistory(c.Request.Context(), c.Param("pluginId"))
	if err != nil {
		pluginError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *pluginHandlers) install(c *gin.Context) {
	if !h.platformAdminWrite(c) {
		return
	}
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		pluginError(c, repo.ErrPluginAccess)
		return
	}
	var req struct {
		domain.PluginManifest
		Enabled    *bool    `json:"enabled"`
		ProjectIDs []string `json:"projectIds"`
	}
	if !readPluginBody(c, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if err := req.PluginManifest.Validate(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	version, err := h.repo.InstallPlugin(c.Request.Context(), user.ID, req.PluginManifest, req.Enabled == nil || *req.Enabled, req.ProjectIDs)
	if err != nil {
		pluginError(c, err)
		return
	}
	c.JSON(http.StatusCreated, version)
}

func (h *pluginHandlers) grants(c *gin.Context) {
	if !h.platformAdminWrite(c) {
		return
	}
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		pluginError(c, repo.ErrPluginAccess)
		return
	}
	var req struct {
		Enabled    *bool    `json:"enabled"`
		ProjectIDs []string `json:"projectIds"`
	}
	if !readPluginBody(c, &req) {
		return
	}
	if req.Enabled == nil || (*req.Enabled && req.ProjectIDs == nil) || (!*req.Enabled && len(req.ProjectIDs) > 0) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请明确启用状态及授权项目列表，停用时请清空授权项目"})
		return
	}
	version, err := h.repo.SetPluginGrants(c.Request.Context(), user.ID, c.Param("pluginId"), c.Param("version"), *req.Enabled, req.ProjectIDs)
	if err != nil {
		pluginError(c, err)
		return
	}
	c.JSON(http.StatusOK, version)
}

func (h *pluginHandlers) project(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		pluginError(c, repo.ErrPluginAccess)
		return
	}
	items, err := h.repo.ProjectPlugins(c.Request.Context(), c.Param("id"), user.ID, h.isPlatformAdmin(c.Request))
	if err != nil {
		pluginError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
