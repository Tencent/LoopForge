package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func decodeAgentContentChanges(raw json.RawMessage) (domain.AgentContentChanges, error) {
	var changes domain.AgentContentChanges
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&changes); err != nil {
		return changes, fmt.Errorf("role changes accept name, description, prompt, rules, skills and mcpServers: %w", err)
	}
	return changes, changes.Validate()
}

func (h *catalogHandlers) editAgentContent(c *gin.Context, id, projectID string, updatedAt *time.Time, raw json.RawMessage) {
	lang := locale.Request(c.Request)
	current, ok := h.repo.Agent(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": lang.Text("角色不存在", "Role not found")})
		return
	}
	if projectID == "" || current.ProjectID != projectID {
		c.JSON(http.StatusConflict, gin.H{"error": lang.Text("请在角色所属项目修改", "Edit this role in its owning project.")})
		return
	}
	if !h.requireAgentWriter(c, current) {
		return
	}
	if updatedAt == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": lang.Text("缺少审阅时的角色版本", "The reviewed role version is required.")})
		return
	}
	if !current.UpdatedAt.Equal(*updatedAt) {
		c.JSON(http.StatusConflict, gin.H{"error": lang.Text("角色已更新，请让助手重新生成修改草稿", "The role has changed. Ask the assistant to draft the edit again.")})
		return
	}
	changes, err := decodeAgentContentChanges(raw)
	if err != nil {
		respond(c, err)
		return
	}
	// The catalog PUT runs without a signed-in user when auth is not
	// required, so a missing editor is recorded as the zero user, as for
	// rule content edits.
	var editorID int64
	if user, ok := h.requestUser(c.Request, true); ok {
		editorID = user.ID
	}
	saved, err := h.repo.EditAgentContent(current, changes, editorID)
	if err != nil {
		respond(c, err)
		return
	}
	h.recordAgentPromptEdit(c, current, saved)
	c.JSON(http.StatusOK, saved)
}

func (h *catalogHandlers) recordAgentPromptEdit(c *gin.Context, previous, updated domain.AgentDefinition) {
	if previous.Prompt == updated.Prompt {
		return
	}
	source, note := catalogEditSource(c.Request.Context())
	var uid int64
	if user, ok := h.requestUser(c.Request, true); ok {
		uid = user.ID
	}
	_, _, _ = h.repo.RecordAssetEdit(domain.EvoAssetAgent, updated.ID, previous.Prompt, updated.Prompt, source, note, uid)
}
