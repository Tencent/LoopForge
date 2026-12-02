package repo

import (
	"agentflow/internal/domain"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

var ErrAssistantSessionProjectChanged = errors.New("会话项目已变更，请重新打开会话")

var ErrAssistantExecutionLocked = errors.New("会话执行机器已固定，不能更换；请新建对话")

// SetAssistantRuntimeMode changes only the execution mode. The retained
// workspace and execution target survive returning to platform mode.
func (r *AssistantRepo) SetAssistantRuntimeMode(userID int64, id, projectID, mode string, generationID ...string) error {
	return r.setAssistantRuntimeMode(userID, id, projectID, mode, nil, generationID...)
}

// BindGrokWorkspaceMode atomically binds a verified existing LOOP and enters
// workspace mode. Reject changes to the session between API authorization and
// acquiring the row lock.
func (r *AssistantRepo) BindGrokWorkspaceMode(expected domain.AssistantSession, runID string) error {
	return r.setAssistantRuntimeMode(expected.UserID, expected.ID, expected.ProjectID, domain.AssistantModeWorkspace, func(item *domain.AssistantSession) error {
		if item.Shared || item.RunID != "" || item.ProjectID == "" || item.WorkspaceRunID != expected.WorkspaceRunID || item.Model != expected.Model || item.Executor != expected.Executor || item.Execution() != expected.Execution() || len(item.ProjectCredentialIDs) != 0 || strings.TrimSpace(runID) == "" {
			return fmt.Errorf("Grok workspace binding changed; reload the conversation")
		}
		item.WorkspaceRunID = runID
		return nil
	})
}

func (r *AssistantRepo) setAssistantRuntimeMode(userID int64, id, projectID, mode string, bind func(*domain.AssistantSession) error, generationID ...string) error {
	if mode != domain.AssistantModePlatform && mode != domain.AssistantModeWorkspace {
		return fmt.Errorf("无效的会话模式")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row assistantSessionRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", assistantRecordID(id), userID).Take(&row).Error; err != nil {
			return err
		}
		item := decodeAssistantSession(row)
		var active assistantGenerationRow
		err := tx.Where("session_id = ? AND status = ?", row.ID, "running").Take(&active).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && (len(generationID) == 0 || generationID[0] == "" || active.GenerationID != generationID[0] || active.CancelRequested) {
			return fmt.Errorf("请先停止当前生成再切换模式")
		}
		if strings.TrimSpace(item.ProjectID) != strings.TrimSpace(projectID) {
			return ErrAssistantSessionProjectChanged
		}
		if bind != nil {
			if err := bind(&item); err != nil {
				return err
			}
		}
		if mode == domain.AssistantModeWorkspace && item.WorkspaceRunID == "" && item.RunID == "" {
			return fmt.Errorf("请先打开工作区")
		}
		item.RuntimeMode = mode
		return tx.Model(&assistantSessionRow{}).Where("id = ? AND user_id = ?", row.ID, userID).Update("payload", encodeAssistantSession(item)).Error
	})
}
