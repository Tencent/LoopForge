package httpapi

import (
	"errors"
	"net/http"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func (h *projectCredentialsHandlers) gitHTTP(c *gin.Context) {
	projectID, canManage, ok := h.authorize(c, c.Request.Method != http.MethodGet)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	switch c.Request.Method {
	case http.MethodGet:
		items, err := h.repo.ProjectGitCredentials(ctx, projectID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取共享 Git 凭据失败"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"credentials": items, "canManage": canManage, "hosts": h.repo.ProjectGitCredentialHosts(ctx, projectID)})
	case http.MethodPut:
		var input domain.ProjectGitCredentialInput
		if !decodeLimit(c, &input, 32<<10) {
			return
		}
		item, err := h.repo.SaveProjectGitCredential(ctx, projectID, input)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, repo.ErrProjectCredentialKey) {
				status = http.StatusServiceUnavailable
			}
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, item)
	case http.MethodDelete:
		if err := h.repo.DeleteProjectGitCredential(ctx, projectID, c.Param("credentialId")); err != nil {
			if errors.Is(err, repo.ErrProjectCredentialUnavailable) {
				c.JSON(http.StatusNotFound, gin.H{"error": "共享 Git 凭据不存在"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "删除共享 Git 凭据失败"})
			return
		}
		c.Status(http.StatusNoContent)
	}
}
