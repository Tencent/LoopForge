package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"agentflow/internal/apperr"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h issuesHandlers) createStarterRoles(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		respond(c, HTTPError{401, "请先登录后创建角色"})
		return
	}
	issue, ok := h.repo.Issue(c.Param("id"))
	if !ok || issue.ProjectID == "" {
		respond(c, HTTPError{404, "需求不存在"})
		return
	}
	if !h.requireProjectWriter(c, issue.ProjectID) {
		return
	}
	// No caller-supplied project ID, model, privileges or prompts.
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
	var body map[string]any
	if decoder.Decode(&body) != nil || body == nil || len(body) > 0 || decoder.Decode(new(any)) != io.EOF {
		respond(c, HTTPError{400, "请提交空的 JSON 对象"})
		return
	}
	err := h.repo.CreateIssueStarterRoles(c.Request.Context(), issue.ID, issue.ProjectID, user.ID, h.isPlatformAdmin(c.Request))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		respond(c, HTTPError{409, "项目或需求已变更，请刷新后重试"})
		return
	}
	if err != nil {
		if _, known := apperr.As(err); !known {
			respond(c, HTTPError{500, "创建入门角色失败，请稍后重试"})
			return
		}
		respond(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"created": 2})
}
