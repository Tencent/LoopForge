package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type memoryHandlers struct{ *deps }

func (h *memoryHandlers) library(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	ctx := c.Request.Context()
	if c.Request.Method != http.MethodGet && !requireWriteOrigin(c) {
		return
	}
	var result any
	var err error
	switch c.Request.Method {
	case http.MethodGet:
		result, err = h.repo.MemoryLibrary(ctx, user.ID, c.Query("projectId"))
	case http.MethodDelete:
		revision, _ := strconv.ParseInt(c.Query("revision"), 10, 64)
		err = h.repo.DeleteMemory(ctx, user.ID, c.Query("projectId"), c.Param("memoryId"), revision)
		result = gin.H{"ok": true}
	case http.MethodPost, http.MethodPut:
		reader := http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		d := json.NewDecoder(reader)
		d.DisallowUnknownFields()
		var input domain.MemoryInput
		if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF {
			c.JSON(http.StatusBadRequest, gin.H{"error": "记忆格式不正确，请检查内容和可见范围"})
			return
		}
		result, err = h.repo.SaveMemory(ctx, user.ID, c.Param("memoryId"), input)
	}
	switch {
	case err == nil:
		c.JSON(http.StatusOK, result)
	case errors.Is(err, repo.ErrMemoryAccess):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, repo.ErrMemoryChanged):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, repo.ErrMemoryInvalid), errors.Is(err, repo.ErrMemoryLimit):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "暂时无法读取或保存记忆，请稍后重试"})
	}
}
