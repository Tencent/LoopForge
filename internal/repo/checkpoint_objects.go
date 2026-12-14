package repo

import (
	"context"
	"fmt"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

func (c workspaceCheckpointChunk) objectID() string {
	return objectstore.Identity("checkpoints", c.RunID, fmt.Sprintf("%s-%d", c.ArchiveID, c.Sequence))
}
func (c *workspaceCheckpointChunk) stage(ctx context.Context, db *gorm.DB, s *objectstore.Store) error {
	if !s.Eligible(int64(len(c.Data))) {
		return nil
	}
	c.Digest = objectstore.Digest(c.Data)
	token, err := stageObject(ctx, db, s, c.objectID(), c.Digest, c.Data)
	if err != nil {
		return err
	}
	c.ObjectToken = token
	c.Data = nil
	return nil
}
func (c *workspaceCheckpointChunk) hydrate(ctx context.Context, size int64) error {
	if c.ObjectToken == "" {
		return nil
	}
	s, err := objectstore.Required()
	if err != nil {
		return err
	}
	c.Data, err = s.Bytes(ctx, c.objectID(), c.ObjectToken, size, c.Digest)
	return err
}

// Only retire the currently published archive. Provisional generations from
// concurrent or interrupted writers already have a pending deletion record.
// Do not delete a concurrent writer's staging rows at publication.
func retireCheckpoint(tx *gorm.DB, runID string) error {
	var current WorkspaceCheckpoint
	if err := tx.Model(&WorkspaceCheckpoint{}).Select("archive_id").Where("run_id = ?", runID).Limit(1).Find(&current).Error; err != nil {
		return err
	}
	if current.ArchiveID == "" {
		return nil
	}
	var parts []workspaceCheckpointChunk
	src := tx.Model(&workspaceCheckpointChunk{}).Where("run_id = ? AND archive_id = ?", runID, current.ArchiveID)
	if err := src.Select("run_id", "archive_id", "sequence", "object_token").Where("object_token <> ''").Find(&parts).Error; err != nil {
		return err
	}
	for _, part := range parts {
		if err := queueObject(tx, part.objectID(), part.ObjectToken); err != nil {
			return err
		}
	}
	return tx.Where("run_id = ? AND archive_id = ?", runID, current.ArchiveID).Delete(&workspaceCheckpointChunk{}).Error
}
