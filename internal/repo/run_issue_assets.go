package repo

import (
	"errors"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// RunIssueAsset is a frozen issue attachment or legacy issue image.
type RunIssueAsset struct {
	ID          string `gorm:"primaryKey;size:32"`
	LegacyImage bool   `gorm:"primaryKey"`
	Name        string `gorm:"size:255"`
	Kind        string `gorm:"size:16"`
	MediaType   string `gorm:"size:128"`
	Data        []byte `gorm:"type:mediumblob"`
}

type runIssueAssetRow struct {
	RunID         string `gorm:"primaryKey;size:64"`
	RunIssueAsset `gorm:"embedded"`
	Position      int
}

func (runIssueAssetRow) TableName() string { return "run_issue_assets" }

func (r *RunsRepo) RunIssueAssets(runID string) ([]RunIssueAsset, error) {
	var assets []RunIssueAsset
	err := r.DB.Model(&runIssueAssetRow{}).Where("run_id = ?", runID).
		Order("legacy_image DESC, position, id").Find(&assets).Error
	return assets, err
}

func (r *RunsRepo) RunIssueAsset(runID, assetID string, legacyImage bool) (RunIssueAsset, error) {
	var row runIssueAssetRow
	err := r.DB.Where("run_id = ? AND id = ? AND legacy_image = ?", runID, assetID, legacyImage).Take(&row).Error
	return row.RunIssueAsset, err
}

// freezeRunIssueAssets runs in the admission transaction before any worker
// can claim the run. A sub-LOOP uses the inputs its parent was started with.
func (r *RunsRepo) freezeRunIssueAssets(tx *gorm.DB, run domain.Run) error {
	if run.IsWorkspace() || run.ExecutionContext.IssueID == "" {
		return nil
	}
	if parentID := run.ExecutionContext.ParentRunID; parentID != "" {
		return tx.Exec(`INSERT INTO run_issue_assets (run_id, id, legacy_image, name, kind, media_type, data, position)
			SELECT ?, id, legacy_image, name, kind, media_type, data, position FROM run_issue_assets WHERE run_id = ?`,
			run.ID, parentID).Error
	}

	issueID := run.ExecutionContext.IssueID
	if err := r.issues.lockIssueAttachmentOwner(tx, issueID); err != nil {
		if errors.Is(err, ErrIssueNotFound) {
			return nil
		}
		return err
	}
	if err := tx.Exec(`INSERT INTO run_issue_assets (run_id, id, legacy_image, name, kind, media_type, data, position)
		SELECT ?, id, ?, name, ?, media_type, data, position FROM issue_images WHERE issue_id = ?`,
		run.ID, true, IssueAttachmentKindImage, issueID).Error; err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO run_issue_assets (run_id, id, legacy_image, name, kind, media_type, data, position)
		SELECT ?, id, ?, name, kind, media_type, data, position FROM issue_attachments WHERE issue_id = ?`,
		run.ID, false, issueID).Error
}
