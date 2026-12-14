package repo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"

	"agentflow/internal/domain"
	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

func artifactObjectID(runID, id string) string { return objectstore.Identity("artifacts", runID, id) }

func (r *RunsRepo) saveRemoteArtifact(ctx context.Context, s *objectstore.Store, runID, id string, src io.Reader) (domain.ArtifactBlob, error) {
	if blob, err := r.ArtifactBlob(ctx, runID, id); err == nil || !errors.Is(err, gorm.ErrRecordNotFound) {
		return blob, err
	}
	data, err := io.ReadAll(io.LimitReader(src, domain.MaxSOPArtifactBytes+1))
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	if len(data) > domain.MaxSOPArtifactBytes {
		return domain.ArtifactBlob{}, domain.ErrArtifactTooLarge
	}
	if !s.Eligible(int64(len(data))) {
		return r.saveLocalArtifact(ctx, runID, id, bytes.NewReader(data))
	}
	row := runArtifactBlobRow{RunID: runID, ID: id, Size: int64(len(data)), Digest: objectstore.Digest(data)}
	row.ObjectToken, err = stageObject(ctx, r.DB, s, artifactObjectID(runID, id), row.Digest, data)
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return claimObject(tx, row.ObjectToken)
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return r.ArtifactBlob(ctx, runID, id)
	}
	return row.blob(), err
}

func queueRunObjects(tx *gorm.DB, runID string) error {
	var rows []runArtifactBlobRow
	if err := tx.Where("run_id = ? AND object_token <> ''", runID).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if err := queueObject(tx, artifactObjectID(row.RunID, row.ID), row.ObjectToken); err != nil {
			return err
		}
	}
	return nil
}

// TransferArtifact also covers generated artifacts initially committed in
// the same SQL transaction as their run. External I/O never holds run locks.
func (r *RunsRepo) TransferArtifact(ctx context.Context, runID, id, action string, apply bool) (int64, error) {
	var row runArtifactBlobRow
	db := r.DB.WithContext(ctx)
	if err := db.Where("run_id = ? AND id = ?", runID, id).Take(&row).Error; err != nil {
		return 0, err
	}
	if row.Size < 0 || row.Size > domain.MaxSOPArtifactBytes {
		return 0, domain.ErrArtifactTooLarge
	}
	s, err := objectstore.Required()
	if err != nil {
		return 0, err
	}
	identity := artifactObjectID(row.RunID, row.ID)
	var token string
	var data []byte
	switch action {
	case "verify":
		return row.Size, s.VerifyTo(ctx, identity, row.ObjectToken, row.Size, row.Digest, io.Discard)
	case "migrate":
		if row.ObjectToken != "" || !s.Eligible(row.Size) {
			return 0, os.ErrInvalid
		}
		if !apply {
			return row.Size, nil
		}
		_, body, err := r.OpenArtifactBlob(ctx, runID, id)
		if err != nil {
			return 0, err
		}
		data, err = io.ReadAll(body)
		_ = body.Close()
		if err != nil {
			return 0, err
		}
		if int64(len(data)) != row.Size {
			return 0, objectstore.ErrIntegrity
		}
		token, err = stageObject(ctx, db, s, identity, row.Digest, data)
		if err != nil {
			return 0, err
		}
	case "restore":
		if row.ObjectToken == "" {
			return 0, os.ErrInvalid
		}
		if !apply {
			return row.Size, nil
		}
		data, err = s.Bytes(ctx, identity, row.ObjectToken, row.Size, row.Digest)
		if err != nil {
			return 0, err
		}
	default:
		return 0, os.ErrInvalid
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&runArtifactBlobRow{}).Where("run_id = ? AND id = ? AND object_token = ? AND digest = ? AND size = ?", runID, id, row.ObjectToken, row.Digest, row.Size).Update("object_token", token)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if token != "" {
			if err := claimObject(tx, token); err != nil {
				return err
			}
			return tx.Where("run_id = ? AND blob_id = ?", runID, id).Delete(&runArtifactBlobChunk{}).Error
		}
		for seq := 0; len(data) > 0; seq++ {
			n := min(len(data), artifactBlobChunkBytes)
			if err := tx.Create(&runArtifactBlobChunk{RunID: row.RunID, BlobID: row.ID, Sequence: seq, Data: data[:n]}).Error; err != nil {
				return err
			}
			data = data[n:]
		}
		return queueObject(tx, identity, row.ObjectToken)
	})
	return row.Size, err
}
