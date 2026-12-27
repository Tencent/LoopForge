package repo

import (
	"context"
	"errors"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

func publishedParts(db *gorm.DB) *gorm.DB {
	return db.Table("run_workspace_checkpoint_chunks AS c").Joins("INNER JOIN run_workspace_checkpoints AS m ON m.run_id=c.run_id AND m.archive_id=c.archive_id")
}

type CheckpointStorageReport struct {
	SQLBytes       int64 `json:"sqlBytes"`
	SQLParts       int64 `json:"sqlParts"`
	ObjectParts    int64 `json:"objectParts"`
	PendingCleanup int64 `json:"pendingCleanup"`
}

func (r *RunsRepo) CheckpointStorage(ctx context.Context) (CheckpointStorageReport, error) {
	var out CheckpointStorageReport
	db := r.DB.WithContext(ctx)
	query := publishedParts(db).Select(`COALESCE(SUM(LENGTH(c.data)),0) AS sql_bytes,
 COALESCE(SUM(CASE WHEN COALESCE(c.object_token,'')='' THEN 1 ELSE 0 END),0) AS sql_parts,
 COALESCE(SUM(CASE WHEN COALESCE(c.object_token,'')<>'' THEN 1 ELSE 0 END),0) AS object_parts`)
	if err := query.Scan(&out).Error; err != nil {
		return out, err
	}
	err := db.Model(&pendingObjectRow{}).Count(&out.PendingCleanup).Error
	return out, err
}

// MoveCheckpointParts migrates only chunks of the current manifest, one at a
// time. Mixed generations of SQL and remote parts are readable throughout.
// Preview reads metadata only. Repeating a command resumes remaining work.
func (r *RunsRepo) MoveCheckpointParts(ctx context.Context, restore bool, limit int, apply bool) (int, error) {
	if limit < 1 || limit > 100 {
		return 0, errors.New("limit must be between 1 and 100")
	}
	s, err := objectstore.Required()
	if err != nil {
		return 0, err
	}
	if restore == s.Writable() {
		return 0, errors.New("offload requires write mode and restore requires drain mode")
	}
	db := r.DB.WithContext(ctx)
	query := publishedParts(db).Select("c.run_id,c.archive_id,c.sequence,c.object_token,c.digest,m.archive_bytes").Order("c.run_id,c.archive_id,c.sequence").Limit(limit)
	if restore {
		query = query.Where("c.object_token LIKE ?", s.TokenPrefix()+"%")
	} else {
		query = query.Where("COALESCE(c.object_token,'')='' AND LENGTH(c.data) >= ?", s.MinimumBytes())
	}
	var refs []struct {
		RunID        string
		ArchiveID    string
		Sequence     int
		ObjectToken  string
		Digest       string
		ArchiveBytes int64
	}
	if err := query.Scan(&refs).Error; err != nil {
		return 0, err
	}
	if !apply {
		return len(refs), nil
	}
	n := 0
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		c := workspaceCheckpointChunk{RunID: ref.RunID, ArchiveID: ref.ArchiveID, Sequence: ref.Sequence, ObjectToken: ref.ObjectToken, Digest: ref.Digest}
		const match = "run_id = ? AND archive_id = ? AND sequence = ?"
		args := []any{ref.RunID, ref.ArchiveID, ref.Sequence}
		expected := min(int64(workspaceCheckpointChunkBytes), ref.ArchiveBytes-int64(ref.Sequence)*workspaceCheckpointChunkBytes)
		if expected < 1 || ref.Sequence < 0 {
			return n, objectstore.ErrIntegrity
		}
		if restore {
			data, err := s.Bytes(ctx, c.objectID(), c.ObjectToken, expected, c.Digest)
			if err != nil {
				return n, err
			}
			c.Data = data
		} else {
			var part workspaceCheckpointChunk
			if err := db.Where(match, args...).Take(&part).Error; err != nil {
				return n, err
			}
			if part.ObjectToken != "" {
				continue
			}
			if int64(len(part.Data)) != expected {
				return n, objectstore.ErrIntegrity
			}
			c.Data = part.Data
			if err := c.stage(ctx, db, s); err != nil {
				return n, err
			}
			if c.ObjectToken == "" {
				return n, objectstore.ErrConfig
			}
		}
		// No storage request is made with a SQL transaction open. Compare against
		// the same generation and token to avoid overwriting a replacement.
		err := db.Transaction(func(tx *gorm.DB) error {
			if _, err := r.takeRunForUpdate(tx, ref.RunID); err != nil {
				return err
			}
			var live int64
			if err := tx.Model(&WorkspaceCheckpoint{}).Where("run_id=? AND archive_id=?", ref.RunID, ref.ArchiveID).Count(&live).Error; err != nil {
				return err
			}
			if live != 1 {
				return ErrWorkspaceInUse
			}
			values := map[string]any{"data": nil, "object_token": c.ObjectToken, "digest": c.Digest}
			if restore {
				values = map[string]any{"data": c.Data, "object_token": "", "digest": ""}
			}
			change := tx.Model(&workspaceCheckpointChunk{}).Where(match, args...).Where("COALESCE(object_token,'') = ?", ref.ObjectToken).Updates(values)
			if change.Error != nil {
				return change.Error
			}
			if change.RowsAffected != 1 {
				return ErrWorkspaceInUse
			}
			if restore {
				return queueObject(tx, c.RunID, c.objectID(), c.ObjectToken)
			}
			return claimObjects(tx, []string{c.ObjectToken})
		})
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
