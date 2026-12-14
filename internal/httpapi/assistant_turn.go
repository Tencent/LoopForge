package httpapi

import (
	"time"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

type assistantTurnMode uint8

const (
	directTurn assistantTurnMode = iota
	backgroundTurn
)

// Both transports must authorize against the same saved transcript and resolve
// the same execution target. Each retains ownership of its lock and persistence.
type assistantTurn struct {
	session          domain.AssistantSession
	exists           bool
	user             domain.User
	runner           domain.Runner
	model            string
	previousExecutor string
}

func (h *assistantHandlers) prepareAssistantTurn(c *gin.Context, req *assistantRequest, ownerID int64, stored domain.User, shared bool, mode assistantTurnMode) *assistantTurn {
	if err := h.bindSOPDesignerTranscript(ownerID, req); err != nil {
		c.JSON(409, gin.H{"error": err.Error()})
		return nil
	}
	old, exists := h.repo.AssistantSession(ownerID, req.SessionID)
	if !restoreAssistantActivities(req.Messages, old.Messages) {
		c.JSON(409, gin.H{"error": "会话执行记录已更新，请重新打开后发送"})
		return nil
	}
	if !h.bindTurnExecutionTarget(c, req, stored.ID, old) {
		return nil
	}
	req.Model = h.assistantChatRequestModel(*req, old, stored)
	cliEngine, _ := assistantModelEngine(req.Model)
	loginRunner := h.assistantLoginRunner(stored.ID, req.ExecutionTarget, cliEngine)
	runnerLogin := loginRunner.ID != ""
	user, model, refusal := h.assistantTurnUser(stored, req.Model, runnerLogin)
	if refusal != "" {
		c.JSON(400, gin.H{"error": refusal})
		return nil
	}
	req.Model = model
	if err := h.validateAssistantTriggerHistory(ownerID, *req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return nil
	}
	if !bindAssistantAuthors(c, req, old, user, shared, mode) {
		return nil
	}
	if err := h.authorizeWorkbenchTurn(c, req, user.ID); err != nil {
		code := 400
		if mode == backgroundTurn {
			code = 403
		}
		c.JSON(code, gin.H{"error": err.Error()})
		return nil
	}
	catalogEngine, modelID := assistantModelEngine(req.Model)
	var catalog assistantModelCatalog
	if catalogEngine == assistantEngineCodeBuddy {
		catalog = h.turnCatalog(c.Request.Context(), user, modelID)
	}
	if !runnerLogin {
		selected, err := assistantTurnCatalogModel(req.Model, catalog, user, req.RequireExactModel)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return nil
		}
		req.Model = selected
	}
	cliEngine, _ = assistantModelEngine(req.Model)
	req.Executor = cliEngine
	cliModel, err := h.resolveAssistantTurnModel(c.Request.Context(), user, req.Model, req.Effort, loginRunner)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return nil
	}
	executor := h.forkExecutor(c, old, user.ID)
	if refusal := assistantEngineSwitchRefusal(assistantConversationEngine(req.Messages, executor), req.Model); refusal != "" {
		c.JSON(409, gin.H{"error": refusal})
		return nil
	}

	return &assistantTurn{session: old, exists: exists, user: user, runner: loginRunner, model: cliModel, previousExecutor: executor}
}

// Direct calls timestamp user input here. Persisted generations stamp the
// accepted question when they claim the job. Never rewrite the saved prefix.
func bindAssistantAuthors(c *gin.Context, req *assistantRequest, old domain.AssistantSession, user domain.User, shared bool, mode assistantTurnMode) bool {
	if shared && old.ID != "" && !sharedTranscriptPrefix(old.Messages, req.Messages) {
		c.JSON(409, gin.H{"error": "共享会话已更新，请重新打开后发送"})
		return false
	}
	for i := len(old.Messages); i < len(req.Messages); i++ {
		message := &req.Messages[i]
		if shared && old.ID != "" {
			if message.Role != "user" {
				c.JSON(400, gin.H{"error": "不能伪造共享回复"})
				return false
			}
			message.AuthorID, message.AuthorName = user.ID, user.LoginName
			message.SpeakerName, message.SpeakerAgentID = "", ""
			if mode == backgroundTurn {
				message.Model = ""
				message.Usage = nil
			}
		}
		if mode == directTurn && message.Role == "user" && message.CreatedAt.IsZero() && (!shared || old.ID != "") {
			message.CreatedAt = time.Now().UTC()
		}
	}
	return true
}
