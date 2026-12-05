package repo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

const (
	runArtifactFilePrefix = "artifact-"
	runArtifactFileSuffix = ".blob"
	runArtifactTempPrefix = "agentflow-artifact-upload-"
)

func (r *RunsRepo) saveArtifactFile(ctx context.Context, runID, id string, source io.Reader) (domain.ArtifactBlob, error) {
	existing, err := r.ArtifactBlob(ctx, runID, id)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return existing, err
	}
	file, err := os.CreateTemp(r.checkpointDir, runArtifactTempPrefix)
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	defer func() { file.Close(); os.Remove(file.Name()) }()
	hash := sha256.New()
	bounded := io.LimitReader(checkpointFileContextReader{ctx, source}, domain.MaxSOPArtifactBytes+1)
	size, err := io.Copy(io.MultiWriter(file, hash), bounded)
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	if size > domain.MaxSOPArtifactBytes {
		return domain.ArtifactBlob{}, domain.ErrArtifactTooLarge
	}
	if err := file.Sync(); err != nil {
		return domain.ArtifactBlob{}, err
	}
	if err := file.Close(); err != nil {
		return domain.ArtifactBlob{}, err
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return domain.ArtifactBlob{}, err
	}
	row := runArtifactBlobRow{RunID: runID, ID: id, Size: size, Digest: hex.EncodeToString(hash.Sum(nil)), FileID: runArtifactFilePrefix + hex.EncodeToString(raw)}
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Deletion and concurrent uploads serialize on the run. Streaming and
		// file sync happen outside the lock, before publishing the manifest.
		if _, err := r.takeRunForUpdate(tx, runID); err != nil {
			return err
		}
		var prior runArtifactBlobRow
		err := r.locking(tx).Where("run_id = ? AND id = ?", runID, id).Take(&prior).Error
		if err == nil {
			row = prior
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := r.installStoredFile(file.Name(), row.FileID+runArtifactFileSuffix, time.Now().UTC()); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return r.ArtifactBlob(ctx, runID, id)
	}
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	return row.blob(), nil
}

func (r *RunsRepo) openArtifactFile(row runArtifactBlobRow) (io.ReadCloser, error) {
	if r.checkpointDir == "" {
		return nil, fmt.Errorf("AGENTFLOW_WORKSPACE_CHECKPOINT_DIR is required to read this artifact")
	}
	if !isStoredFileID(row.FileID, runArtifactFilePrefix) || row.Size < 0 || row.Size > domain.MaxSOPArtifactBytes || len(row.Digest) != sha256.Size*2 {
		return nil, fmt.Errorf("invalid artifact file manifest")
	}
	return r.openStoredFile(row.FileID+runArtifactFileSuffix, row.Size, row.Digest)
}
