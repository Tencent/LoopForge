package repo

import (
	"time"

	"gorm.io/gorm"
)

// RefreshVerifiedWorkspaceCheckpoint records a fresh export whose bytes
// matched a verified, published chunk archive. Do not use this for a reclaim
// retry: in that case the original publication time must be preserved.
func (r *RunsRepo) RefreshVerifiedWorkspaceCheckpoint(item WorkspaceCheckpoint, now time.Time) error {
	if item.LeaseToken == "" || item.ArchiveID == "" || item.SHA256 == "" || item.SavedAt == nil {
		return ErrWorkspaceInUse
	}
	match := func(db *gorm.DB) *gorm.DB {
		return db.Model(&WorkspaceCheckpoint{}).
			Where("run_id = ? AND lease_token = ? AND lease_until > ?", item.RunID, item.LeaseToken, now).
			Where("archive_id = ? AND sha256 = ? AND saved_at IS NOT NULL", item.ArchiveID, item.SHA256)
	}
	result := match(r.DB).Updates(map[string]any{"saved_at": now, "error": "", "save_failures": 0, "save_retry_at": nil})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}
	// MySQL can report zero changed rows for two saves in the same
	// timestamp tick. Distinguish that case from a lost lease or a new ID.
	var count int64
	if err := match(r.DB).Where("error = '' AND save_failures = 0 AND save_retry_at IS NULL").Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrWorkspaceInUse
	}
	return nil
}
