package repo

import (
	"bytes"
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

const artifactObjectThreshold = 1 << 20

// ArtifactObjectStore holds immutable large-file bytes. RunsRepo still owns
// the blob manifest and authorizes reads through the existing run endpoints.
type ArtifactObjectStore interface {
	Put(context.Context, string, io.ReadSeeker, int64) error
	Open(context.Context, string, int64) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

// SetArtifactObjectStore installs the deployment adapter before serving requests.
func (r *RunsRepo) SetArtifactObjectStore(store ArtifactObjectStore) { r.artifactObjects = store }

type runArtifactObjectCleanupRow struct {
	ObjectKey string    `gorm:"primaryKey;size:128"`
	DeleteAt  time.Time `gorm:"index"`
}

func (runArtifactObjectCleanupRow) TableName() string { return "run_artifact_object_cleanup" }

func (r *RunsRepo) saveArtifactWithObjectStorage(ctx context.Context, runID, id string, source io.Reader) (domain.ArtifactBlob, error) {
	blob, err := r.ArtifactBlob(ctx, runID, id)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return blob, err
	}
	initial, err := io.ReadAll(io.LimitReader(source, artifactObjectThreshold+1))
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	source = io.MultiReader(bytes.NewReader(initial), source)
	if len(initial) <= artifactObjectThreshold {
		return r.saveArtifactChunks(ctx, runID, id, source)
	}
	body, err := os.CreateTemp("", "loopforge-artifact-*")
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	defer os.Remove(body.Name())
	defer body.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(body, hash), io.LimitReader(source, domain.MaxSOPArtifactBytes+1))
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	if size > domain.MaxSOPArtifactBytes {
		return domain.ArtifactBlob{}, domain.ErrArtifactTooLarge
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return domain.ArtifactBlob{}, err
	}
	row := runArtifactBlobRow{RunID: runID, ID: id, Size: size, Digest: hex.EncodeToString(hash.Sum(nil)),
		ObjectKey: hexSHA256(runID) + "/" + rand.Text()}
	return r.commitArtifactObject(ctx, row, body)
}

func (r *RunsRepo) commitArtifactObject(ctx context.Context, row runArtifactBlobRow, body io.ReadSeeker) (domain.ArtifactBlob, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	// Every attempt owns its own key, so a concurrent retry cannot overwrite
	// the winner. An interrupted attempt leaves a durable cleanup ticket.
	ticket := runArtifactObjectCleanupRow{ObjectKey: row.ObjectKey, DeleteAt: time.Now().UTC().Add(10 * time.Minute)}
	if err := r.DB.WithContext(ctx).Create(&ticket).Error; err != nil {
		return domain.ArtifactBlob{}, err
	}
	if err := r.artifactObjects.Put(ctx, row.ObjectKey, body, row.Size); err != nil {
		return domain.ArtifactBlob{}, fmt.Errorf("store artifact object: %w", err)
	}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize publishing the pointer with run deletion. Network I/O is
		// already complete, so neither operation holds this lock while uploading.
		if _, err := r.takeRunForUpdate(tx, row.RunID); err != nil {
			return err
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return tx.Delete(&ticket).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return r.ArtifactBlob(ctx, row.RunID, row.ID)
	}
	if err != nil {
		return domain.ArtifactBlob{}, err
	}
	return row.blob(), nil
}

func retireArtifactObjects(tx *gorm.DB, runID string) error {
	var keys []string
	if err := tx.Model(&runArtifactBlobRow{}).Where("run_id = ? AND object_key <> ''", runID).Pluck("object_key", &keys).Error; err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, key := range keys {
		if err := tx.Create(&runArtifactObjectCleanupRow{ObjectKey: key, DeleteAt: now}).Error; err != nil {
			return err
		}
	}
	return nil
}

// SweepArtifactObjects retries deletion after the owning database transaction
// committed. Object deletion is idempotent across worker replicas.
func (r *RunsRepo) SweepArtifactObjects(ctx context.Context) error {
	if r.artifactObjects == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var tickets []runArtifactObjectCleanupRow
	if err := r.DB.WithContext(ctx).Where("delete_at <= ?", time.Now().UTC()).Order("delete_at").Limit(20).Find(&tickets).Error; err != nil {
		return err
	}
	var result error
	for _, ticket := range tickets {
		if err := r.artifactObjects.Delete(ctx, ticket.ObjectKey); err != nil {
			result = errors.Join(result, err)
			// Retry later so a persistently failing key cannot hold the batch.
			_ = r.DB.WithContext(ctx).Model(&ticket).Update("delete_at", time.Now().UTC().Add(10*time.Minute)).Error
			continue
		}
		if err := r.DB.WithContext(ctx).Delete(&ticket).Error; err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}
