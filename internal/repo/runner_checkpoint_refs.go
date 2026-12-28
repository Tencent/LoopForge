package repo

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var ErrRunnerHasCheckpoints = errors.New("执行机器仍保存工作区快照，请先迁移快照或删除对应的运行")
var ErrCheckpointExpired = errors.New("工作区快照已按保留策略过期，无法恢复原文件")

const expiredCheckpoint = "expired"

func (c WorkspaceCheckpoint) RunnerLocal() bool {
	return strings.HasPrefix(c.ArchiveID, "rc1")
}

func (c WorkspaceCheckpoint) Expired() bool { return c.ArchiveID == expiredCheckpoint }

// Publish only after the Runner has fsynced an immutable generation. Lock the
// machine against deregistration and fence the manifest with the save lease.
// Never undo the file write on an ambiguous SQL commit.
func (r *RunsRepo) PublishRunnerCheckpoint(runID, runnerID, token string, receipt domain.WorkspaceCheckpointTransfer, now time.Time) error {
	if token == "" || !domain.OwnsRunnerCheckpoint(runnerID, receipt.LocalKey) || len(receipt.SHA256) != 64 ||
		receipt.Size <= 0 || receipt.Size > workspaceCheckpointArchiveBytes {
		return fmt.Errorf("invalid Runner checkpoint manifest")
	}
	if _, err := hex.DecodeString(receipt.SHA256); err != nil {
		return err
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := r.runners.lockRunner(tx, runnerID); err != nil {
			return err
		}
		row, err := r.takeRunForUpdate(tx, runID)
		if err != nil {
			return err
		}
		var target domain.TelemetryContext
		if json.Unmarshal(row.ExecutionContext, &target) != nil || target.ExecutionMode != domain.ExecutionModeRunner || target.ExecutionRunnerID != runnerID {
			return ErrWorkspaceInUse
		}
		result := tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_token = ? AND lease_until > ?", runID, token, time.Now().UTC()).
			Updates(map[string]any{"archive": nil, "archive_id": receipt.LocalKey, "archive_bytes": receipt.Size, "archive_chunks": 0,
				"sha256": receipt.SHA256, "saved_at": now, "error": "", "save_failures": 0, "save_retry_at": nil})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrWorkspaceInUse
		}
		return tx.Where("run_id = ?", runID).Delete(&workspaceCheckpointChunk{}).Error
	})
}

// RunnerCheckpointGarbage answers one bounded, primary-key lookup. A missed
// heartbeat, a read failure or an in-flight publication never permits deletion.
func (r *RunsRepo) RunnerCheckpointGarbage(ctx context.Context, runnerID string, batch []domain.RunnerCheckpointCandidate, now time.Time, retention time.Duration) ([]string, error) {
	if len(batch) == 0 || len(batch) > domain.RunnerCheckpointBatch {
		return nil, nil
	}
	ids := make([]string, 0, len(batch))
	for _, c := range batch {
		if c.RunID == "" || len(c.RunID) > 64 || !domain.OwnsRunnerCheckpoint(runnerID, c.Key) {
			return nil, nil
		}
		ids = append(ids, c.RunID)
	}
	var rows []WorkspaceCheckpoint
	if err := r.DB.WithContext(ctx).Select("run_id, archive_id, lease_until, last_used_at, saved_at, follow_up").Where("run_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	active := make(map[string]WorkspaceCheckpoint, len(rows))
	for _, row := range rows {
		active[row.RunID] = row
	}
	var garbage []string
	for _, c := range batch {
		row, exists := active[c.RunID]
		if exists && row.LeaseUntil != nil && row.LeaseUntil.After(now) {
			continue
		}
		if !exists || row.ArchiveID != c.Key {
			garbage = append(garbage, c.Key)
			continue
		}
		if retention <= 0 || row.FollowUp || row.SavedAt == nil || !row.SavedAt.Before(now.Add(-retention)) || !row.LastUsedAt.Before(now.Add(-retention)) {
			continue
		}
		expired, err := r.expireRunnerCheckpoint(ctx, c, now.Add(-retention), now)
		if err != nil {
			return nil, err
		}
		if expired {
			garbage = append(garbage, c.Key)
		}
	}
	return garbage, nil
}

// Live references are retained by default. An explicit retention window
// applies only to successfully finished, already reclaimed standalone runs.
// Leave a tombstone so callers cannot mistake lost history for a fresh run.
func (r *RunsRepo) expireRunnerCheckpoint(ctx context.Context, c domain.RunnerCheckpointCandidate, cutoff, now time.Time) (bool, error) {
	expired := false
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row runRow
		err := r.locking(tx).Select("id, status, kind, updated_at, workspace_cleaned_at, workspace_cleanup_not_before, lease_until, workspace_edit_until, quota_parent_run_id").Where("id = ?", c.RunID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.Kind == domain.RunKindWorkspace || row.Status != "succeeded" || row.WorkspaceCleaned == nil || !row.WorkspaceCleaned.Before(cutoff) ||
			row.Updated == nil || !row.Updated.Before(cutoff) || row.QuotaParentRunID != nil && *row.QuotaParentRunID != "" ||
			row.CleanupNotBefore != nil && row.CleanupNotBefore.After(now) || row.WorkspaceEditUntil != nil && row.WorkspaceEditUntil.After(now) ||
			row.LeaseUntil != nil && row.LeaseUntil.After(now) {
			return nil
		}
		var count int64
		if err := tx.Model(&assistantSessionRow{}).Where("id = ?", RunAssistantSessionID(c.RunID)).Count(&count).Error; err != nil || count > 0 {
			return err
		}
		result := tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND archive_id = ? AND saved_at < ? AND last_used_at < ?", c.RunID, c.Key, cutoff, cutoff).
			Where("follow_up = ? AND (lease_until IS NULL OR lease_until <= ?) AND save_retry_at IS NULL AND (error IS NULL OR error = '')", false, now).
			Updates(map[string]any{"archive_id": expiredCheckpoint, "archive_bytes": 0, "sha256": "", "error": ErrCheckpointExpired.Error()})
		expired = result.RowsAffected == 1
		return result.Error
	})
	return expired, err
}
