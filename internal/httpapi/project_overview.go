package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *projectsHandlers) overview(c *gin.Context) {
	p, ok := h.repo.Project(c.Param("id"))
	if !ok || p.ArchivedAt != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "项目不存在或已归档"})
		return
	}
	if !h.projectReadAllowed(c.Request, p) {
		c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的访问权限"})
		return
	}
	user, identified := h.requestUser(c.Request, true)
	writable := !authRequired() || !identified || h.isPlatformAdmin(c.Request) || (p.OwnerID == 0 && len(p.Members) == 0) || p.HasWritableMember(user.ID)
	if c.Query("view") == "issues" {
		offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
		search := strings.TrimSpace(c.Query("q"))
		if err != nil || offset < 0 || offset > 1000000 || len(search) > 512 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的分页或搜索条件"})
			return
		}
		items, err := h.repo.ProjectIssueOptions(c.Request.Context(), p.ID, c.Query("id"), search, offset)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "暂时无法读取需求"})
			return
		}
		more := len(items) > 20
		if more {
			items = items[:20]
		}
		c.Header("Cache-Control", "private, no-store")
		c.JSON(http.StatusOK, gin.H{"items": items, "more": more, "canWrite": writable})
		return
	}
	activity, err := h.repo.ProjectActivity(c.Request.Context(), p.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "暂时无法获取项目进度"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, gin.H{"projectId": p.ID, "canWrite": writable, "counts": activity.Counts, "recent": activity.Recent})
}
