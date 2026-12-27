package repo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"time"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

const workspaceCheckpointChunkBytes = 4 << 20
const workspaceCheckpointArchiveBytes = 512 << 20
const workspaceCheckpointInlineBytes = 12 << 20

type workspaceCheckpointChunk struct {
	RunID       string `gorm:"primaryKey;size:64"`
	ArchiveID   string `gorm:"primaryKey;size:64"`
	Sequence    int    `gorm:"primaryKey"`
	ObjectToken string `gorm:"size:64"`
	Digest      string `gorm:"size:64"`
	Data        []byte `gorm:"type:mediumblob"`
	CreatedAt   time.Time
}

func (workspaceCheckpointChunk) TableName() string { return "run_workspace_checkpoint_chunks" }

// Stage bounded rows, then publish the manifest by lease CAS. A failed save
// cannot replace the previous archive. Crashed staging rows expire on the next
// save; deleting a run also deletes all its chunks.
func (r *RunsRepo) SaveWorkspaceCheckpointStream(runID, token string, now time.Time, source io.Reader) error {
	return r.SaveWorkspaceCheckpointStreamContext(context.Background(), runID, token, now, source)
}

// Canceling a database/sql transaction can discard its connection. On
// single-connection in-memory SQLite it would also drop the entire database.
// Check for cancellation between writes and before commit there. Keep MySQL
// lock waits and object transfers interruptible.
func checkpointWriteDB(ctx context.Context, db *gorm.DB) *gorm.DB {
	if db.Dialector.Name() == "sqlite" {
		return db
	}
	return db.WithContext(ctx)
}

func (r *RunsRepo) SaveWorkspaceCheckpointStreamContext(ctx context.Context, runID, token string, now time.Time, source io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	db := checkpointWriteDB(ctx, r.DB)
	storage, err := objectstore.Configured()
	if err != nil {
		return err
	}
	var staged []string
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	id := hex.EncodeToString(raw)
	commitMayHavePublished := false
	defer func() {
		if !commitMayHavePublished {
			r.DB.Where("run_id = ? AND archive_id = ?", runID, id).Delete(&workspaceCheckpointChunk{})
		}
	}()
	if err := db.Where("run_id = ? AND created_at < ? AND archive_id NOT IN (?)", runID, time.Now().UTC().Add(-time.Hour),
		r.DB.Model(&WorkspaceCheckpoint{}).Select("COALESCE(archive_id, '')").Where("run_id = ?", runID)).Delete(&workspaceCheckpointChunk{}).Error; err != nil {
		return err
	}
	hash := sha256.New()
	var size int64
	count := 0
	buffer := make([]byte, workspaceCheckpointChunkBytes)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(source, buffer)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return err
		}
		if n == 0 {
			break
		}
		size += int64(n)
		if size > workspaceCheckpointArchiveBytes {
			return fmt.Errorf("workspace checkpoint exceeds archive size limit")
		}
		var active int64
		if err := db.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_token = ? AND lease_until > ?", runID, token, time.Now().UTC()).Count(&active).Error; err != nil {
			return err
		}
		if active != 1 {
			return ErrWorkspaceInUse
		}
		chunk := workspaceCheckpointChunk{RunID: runID, ArchiveID: id, Sequence: count, Data: buffer[:n], CreatedAt: time.Now().UTC()}
		if err := chunk.stage(ctx, r.DB, storage); err != nil {
			return err
		}
		if chunk.ObjectToken != "" {
			staged = append(staged, chunk.ObjectToken)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := db.Create(&chunk).Error; err != nil {
			return err
		}
		hash.Write(buffer[:n])
		count++
		if err == io.ErrUnexpectedEOF {
			break
		}
	}
	if size == 0 {
		return fmt.Errorf("empty workspace checkpoint")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if _, err := r.takeRunForUpdate(tx, runID); err != nil {
			return err
		}
		if err := retireCheckpoint(tx, runID); err != nil {
			return err
		}
		var ready int64
		if err := tx.Model(&workspaceCheckpointChunk{}).Where("run_id = ? AND archive_id = ?", runID, id).Count(&ready).Error; err != nil {
			return err
		}
		if ready != int64(count) {
			return ErrWorkspaceInUse
		}
		result := tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_token = ? AND lease_until > ?", runID, token, time.Now().UTC()).Updates(map[string]any{
			"archive": nil, "archive_id": id, "archive_bytes": size, "archive_chunks": count,
			"sha256": hex.EncodeToString(hash.Sum(nil)), "saved_at": now, "error": "", "save_failures": 0, "save_retry_at": nil,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrWorkspaceInUse
		}
		if err := claimObjects(tx, staged); err != nil {
			return err
		}
		// Remove obsolete and abandoned SQL staging rows. A competing
		// writer must prove all its chunks still exist under the run lock.
		if err := tx.Where("run_id = ? AND archive_id <> ?", runID, id).Delete(&workspaceCheckpointChunk{}).Error; err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		// A lost commit reply does not prove that the manifest was rolled back.
		commitMayHavePublished = true
		return nil
	})
}

func (r *RunsRepo) OpenWorkspaceCheckpointArchive(runID string) (io.ReadCloser, error) {
	return r.OpenWorkspaceCheckpointArchiveContext(context.Background(), runID)
}

func (r *RunsRepo) OpenWorkspaceCheckpointArchiveContext(ctx context.Context, runID string) (io.ReadCloser, error) {
	var item WorkspaceCheckpoint
	if err := r.DB.WithContext(ctx).Where("run_id = ?", runID).Take(&item).Error; err != nil {
		return nil, err
	}
	if item.ArchiveID == "" {
		if len(item.Archive) == 0 {
			return nil, fmt.Errorf("该任务尚无可恢复的工作区快照；未保存的历史文件无法恢复")
		}
		sum := sha256.Sum256(item.Archive)
		if hex.EncodeToString(sum[:]) != item.SHA256 {
			return nil, fmt.Errorf("工作区快照校验失败")
		}
		return io.NopCloser(bytes.NewReader(item.Archive)), nil
	}
	if item.ArchiveBytes <= 0 || item.ArchiveBytes > workspaceCheckpointArchiveBytes || item.ArchiveChunks != int((item.ArchiveBytes+workspaceCheckpointChunkBytes-1)/workspaceCheckpointChunkBytes) || len(item.SHA256) != 64 {
		return nil, fmt.Errorf("工作区快照校验失败：invalid manifest")
	}
	reader := &workspaceCheckpointReader{ctx: ctx, repo: r, manifest: item, hash: sha256.New()}
	return io.NopCloser(reader), nil
}

type workspaceCheckpointReader struct {
	ctx      context.Context
	repo     *RunsRepo
	manifest WorkspaceCheckpoint
	hash     hash.Hash
	err      error
	next     int
	read     int64
	buffer   []byte
}

func (r *workspaceCheckpointReader) Read(data []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if len(data) == 0 {
		return 0, nil
	}
	if len(r.buffer) == 0 {
		if r.read == r.manifest.ArchiveBytes {
			return 0, io.EOF
		}
		var chunk workspaceCheckpointChunk
		if err := r.repo.DB.WithContext(r.ctx).Where("run_id = ? AND archive_id = ? AND sequence = ?", r.manifest.RunID, r.manifest.ArchiveID, r.next).Take(&chunk).Error; err != nil {
			return 0, fmt.Errorf("read checkpoint chunk %d: %w", r.next, err)
		}
		expected := min(int64(workspaceCheckpointChunkBytes), r.manifest.ArchiveBytes-r.read)
		if err := chunk.hydrate(r.ctx, expected); err != nil {
			return 0, err
		}
		if int64(len(chunk.Data)) != expected {
			return 0, fmt.Errorf("invalid checkpoint chunk size")
		}
		r.buffer = chunk.Data
		r.next++
	}
	n := copy(data, r.buffer)
	r.hash.Write(data[:n])
	r.buffer = r.buffer[n:]
	r.read += int64(n)
	if r.read == r.manifest.ArchiveBytes && hex.EncodeToString(r.hash.Sum(nil)) != r.manifest.SHA256 {
		r.err = fmt.Errorf("工作区快照校验失败")
		return n, r.err
	}
	return n, nil
}
