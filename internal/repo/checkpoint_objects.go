package repo

import (
	"context"
	"fmt"
	"time"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

func (c workspaceCheckpointChunk) objectID() string {
	return objectstore.Identity(c.RunID, fmt.Sprintf("%s-%d", c.ArchiveID, c.Sequence))
}

func (c *workspaceCheckpointChunk) stage(ctx context.Context, db *gorm.DB, s *objectstore.Store) error {
	if !s.Eligible(int64(len(c.Data))) {
		return nil
	}
	c.Digest = objectstore.Digest(c.Data)
	token, err := stageObject(ctx, db, s, c.RunID, c.objectID(), c.Digest, c.Data)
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

// Retire only the published generation before replacing its manifest.
// Provisional writes already have cleanup entries. No network operation
// runs inside this transaction, even after a storage configuration change.
func retireCheckpoint(tx *gorm.DB, runID string) error {
	var parts []workspaceCheckpointChunk
	if err := publishedParts(tx).Select("c.run_id,c.archive_id,c.sequence,c.object_token").Where("c.run_id=? AND c.object_token<>''", runID).Find(&parts).Error; err != nil {
		return err
	}
	if len(parts) == 0 {
		return nil
	}
	due := time.Now().UTC().Add(checkpointObjectGrace)
	records := make([]pendingObjectRow, 0, len(parts))
	for _, part := range parts {
		records = append(records, pendingObjectRow{Token: part.ObjectToken, RunID: runID, Identity: part.objectID(), Due: due, Retired: true})
	}
	return tx.CreateInBatches(records, 100).Error
}
