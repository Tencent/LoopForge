package repo

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type assistantRunCompletionRow struct {
	SessionID  string `gorm:"primaryKey;size:64;index:idx_assistant_run_completion_time,priority:1"`
	RunID      string `gorm:"primaryKey;size:64"`
	Sequence   int64  `gorm:"primaryKey;autoIncrement:false"`
	OwnerID    int64
	ProjectID  string    `gorm:"size:64"`
	FinishedAt time.Time `gorm:"index:idx_assistant_run_completion_time,priority:2"`
	Payload    []byte    `gorm:"type:json"`
}

func (assistantRunCompletionRow) TableName() string { return "assistant_run_completions" }

// recordRunCompletion commits the report alongside the terminal run event.
// The report has its own record so a running chat turn keeps its transcript.
func (r *AssistantRepo) recordRunCompletion(tx *gorm.DB, run domain.Run, event domain.RunEvent, seq int64) error {
	exec := run.ExecutionContext
	origin := exec.AssistantOrigin
	if origin == nil || exec.ParentRunID != "" || exec.IsEvolutionReplay() || run.IsWorkspace() {
		return nil
	}
	var status string
	switch event.Type {
	case "run.succeeded":
		status = "succeeded"
	case "run.failed":
		status = "failed"
	case "run.cancelled":
		status = "cancelled"
	default:
		return nil
	}
	var session assistantSessionRow
	err := r.locking(tx.Select("id").Where("id = ? AND user_id = ? AND COALESCE(project_id, '') = ?", origin.SessionID, origin.OwnerID, exec.ProjectID)).Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	completion := domain.AssistantRunCompletion{
		RunID: run.ID, Sequence: seq, Status: status, FinishedAt: event.Timestamp,
		WorkflowName: domain.NotificationText(run.WorkflowSnapshot.Name, 160),
		Total:        len(run.WorkflowSnapshot.Nodes),
	}
	for _, def := range run.WorkflowSnapshot.Nodes {
		node := run.Nodes[def.ID]
		if node == nil {
			continue
		}
		switch node.Status {
		case "succeeded":
			completion.Completed++
			result, plain, generated := domain.ParseNotificationResult(node.Output)
			if generated && result.Summary != "" {
				plain = result.Summary
			}
			if node.GateResult != nil && node.GateResult.Summary != "" {
				plain = node.GateResult.Summary
			}
			if text := domain.NotificationText(gitwork.Redact(plain), 520); text != "" {
				completion.Result = text
			}
		case "skipped":
			completion.Skipped++
		case "failed":
			completion.FailedNodes = append(completion.FailedNodes, domain.NotificationText(def.Name, 80))
		}
	}
	row := assistantRunCompletionRow{SessionID: origin.SessionID, OwnerID: origin.OwnerID, ProjectID: exec.ProjectID,
		RunID: run.ID, Sequence: seq, FinishedAt: event.Timestamp, Payload: mustJSON(completion)}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func (r *AssistantRepo) AssistantRunCompletions(ctx context.Context, session domain.AssistantSession) ([]domain.AssistantRunCompletion, error) {
	out := []domain.AssistantRunCompletion{}
	if session.RunID != "" || session.Shared {
		return out, nil
	}
	var rows []struct {
		Payload      []byte
		RunAvailable bool
	}
	if err := r.DB.WithContext(ctx).Table("assistant_run_completions AS report").
		Select("report.payload, runs.id IS NOT NULL AS run_available").
		Joins("LEFT JOIN runs ON runs.id = report.run_id").
		Where("report.session_id = ? AND report.owner_id = ? AND report.project_id = ?", session.ID, session.UserID, session.ProjectID).
		Order("report.finished_at DESC, report.run_id DESC, report.sequence DESC").Limit(30).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		var completion domain.AssistantRunCompletion
		if err := json.Unmarshal(row.Payload, &completion); err != nil {
			return nil, err
		}
		completion.RunAvailable = row.RunAvailable
		out = append(out, completion)
	}
	slices.Reverse(out)
	return out, nil
}
