package httpapi

import (
	"net/http"
	"strings"

	"agentflow/internal/integrations"
	"github.com/gin-gonic/gin"
)

type integrationHandlers struct{ deps }

func (h *integrationHandlers) catalog(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	id := strings.TrimSpace(c.Query("projectId"))
	if id == "" {
		c.JSON(400, gin.H{"error": "请先选择项目"})
		return
	}
	project, ok := h.repo.Project(id)
	admin := h.isPlatformAdmin(c.Request)
	if !ok || project.ID != id || project.ArchivedAt != nil || (!admin && !project.HasMember(user.ID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "项目不存在或没有访问权限"})
		return
	}
	catalog, err := integrations.ProjectCatalog(c.Request.Context(), h.repo, project, user.ID, admin)
	if err != nil {
		c.JSON(500, gin.H{"error": "无法读取项目连接，请稍后重试"})
		return
	}
	c.JSON(200, catalog)
}
