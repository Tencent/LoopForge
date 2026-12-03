package httpapi

import (
	"net/http"

	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func (h *assistantHandlers) sessionRunCompletions(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	session, ok := h.repo.AssistantSessionMetadata(c.Param("id"))
	allowed := session.UserID == user.ID || repo.ProjectSharedAssistantSession(session)
	if allowed && session.ProjectID != "" {
		allowed = h.workbenchProjectAllowed(c, session.ProjectID, user.ID)
	}
	if !ok || session.RunID != "" || session.Shared || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "对话不存在"})
		return
	}
	reports, err := h.repo.AssistantRunCompletions(c.Request.Context(), session)
	if err != nil {
		respond(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, reports)
}
