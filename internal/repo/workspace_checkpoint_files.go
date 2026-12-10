package repo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	workspaceCheckpointFilePrefix = "file-"
	workspaceCheckpointFileSuffix = ".tar.gz"
	workspaceCheckpointTempPrefix = "agentflow-checkpoint-save-"
	// A capture may still be running when its lease lapses. Publishing covers
	// the archive, not the capture, so the holder extends the lapsed lease by
	// this long first, the same way a heartbeat would.
	workspaceCheckpointFileLeaseExtension = 30 * time.Second
)

// ConfigureWorkspaceCheckpointDirectory is called before the server starts.
// Every platform process using the database must share the same archive directory.
func (r *RunsRepo) ConfigureWorkspaceCheckpointDirectory(dir, workspaceRoot string) error {
	if dir = strings.TrimSpace(dir); dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(workspaceRoot, 0o700); err != nil {
		return err
	}
	workspaceRoot, err = filepath.Abs(workspaceRoot)
	if err != nil {
		return err
	}
	workspaceRoot, err = filepath.EvalSymlinks(workspaceRoot)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(workspaceRoot, dir)
	if err != nil {
		return err
	}
	if filepath.IsLocal(rel) || rel == ".." || strings.HasSuffix(rel, string(filepath.Separator)+"..") {
		return fmt.Errorf("checkpoint directory must be separate from the workspace root")
	}
	r.checkpointDir = dir
	return nil
}

// SaveCapturedWorkspaceCheckpoint writes directly to a temporary file beside
// the final archive. Installations without a directory still use MySQL chunks.
func (r *RunsRepo) SaveCapturedWorkspaceCheckpoint(ctx context.Context, runID, token string, capture func(*os.File) error) error {
	file, err := os.CreateTemp(r.checkpointDir, workspaceCheckpointTempPrefix)
	if err != nil {
		return err
	}
	defer func() { file.Close(); os.Remove(file.Name()) }()
	if err := capture(file); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if r.checkpointDir == "" {
		return r.SaveWorkspaceCheckpointStream(runID, token, time.Now().UTC(), checkpointFileContextReader{ctx, file})
	}
	return r.publishWorkspaceCheckpointFile(ctx, runID, token, file)
}

// CreateWorkspaceCheckpointTempFile reserves a staging file in the same
// directory as the published archive, so publishing is an atomic rename.
func (r *RunsRepo) CreateWorkspaceCheckpointTempFile() (*os.File, error) {
	return os.CreateTemp(r.checkpointDir, workspaceCheckpointTempPrefix)
}

// PublishWorkspaceCheckpointFile publishes an already captured staging file
// as the current checkpoint. Installations without a directory still use
// MySQL chunks.
func (r *RunsRepo) PublishWorkspaceCheckpointFile(ctx context.Context, runID, token string, file *os.File) error {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if r.checkpointDir == "" {
		return r.SaveWorkspaceCheckpointStream(runID, token, time.Now().UTC(), checkpointFileContextReader{ctx, file})
	}
	return r.publishWorkspaceCheckpointFile(ctx, runID, token, file)
}

func (r *RunsRepo) publishWorkspaceCheckpointFile(ctx context.Context, runID, token string, file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() <= 0 || info.Size() > workspaceCheckpointArchiveBytes {
		return fmt.Errorf("invalid workspace checkpoint size: %d", info.Size())
	}
	checksum := sha256.New()
	size, err := io.Copy(checksum, io.LimitReader(checkpointFileContextReader{ctx, file}, workspaceCheckpointArchiveBytes+1))
	if err != nil {
		return err
	}
	if size != info.Size() {
		return fmt.Errorf("workspace checkpoint changed while hashing")
	}
	digest := hex.EncodeToString(checksum.Sum(nil))
	previous, _ := r.WorkspaceCheckpoint(runID)
	reuse := previous.ArchiveBytes == size && previous.SHA256 == digest && r.workspaceCheckpointFileIntact(ctx, previous)
	archiveID := previous.ArchiveID
	if !reuse {
		raw := make([]byte, 24)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		archiveID = workspaceCheckpointFilePrefix + hex.EncodeToString(raw)
		if err := file.Sync(); err != nil {
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := r.takeRunForUpdate(tx, runID); err != nil {
			return err
		}
		publishNow := time.Now().UTC()
		now := publishNow
		var current WorkspaceCheckpoint
		err := r.locking(tx).Omit("archive").Where("run_id = ? AND lease_token = ? AND lease_until > ?", runID, token, now).Take(&current).Error
		// A capture can outlive its lease heartbeat. Publishing covers the
		// archive, not the capture, so the holder extends its lapsed lease
		// and keeps the publish, as HandleWorkspaceUse does. Once another
		// holder takes over, the token no longer matches and the late
		// publish receives ErrWorkspaceInUse. Every other lookup error still
		// refuses the publish, so a transient failure cannot write a stale
		// tree over the current checkpoint.
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = r.advanceExpiredWorkspaceLease(tx, runID, token, publishNow)
			if err == nil {
				err = r.locking(tx).Omit("archive").Where("run_id = ? AND lease_token = ?", runID, token).Take(&current).Error
			}
		}
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && reuse && current.ArchiveID != archiveID {
			return ErrWorkspaceInUse
		}
		if err != nil {
			return err
		}
		if !reuse {
			if err := r.installStoredFile(file.Name(), archiveID+workspaceCheckpointFileSuffix, now); err != nil {
				return err
			}
		}
		retireChunks := current.ArchiveID != "" && !isWorkspaceCheckpointFileID(current.ArchiveID)
		if err := tx.Model(&current).Updates(map[string]any{
			"archive": nil, "archive_id": archiveID, "archive_bytes": size, "archive_chunks": 0,
			"sha256": digest, "saved_at": now, "error": "", "save_failures": 0, "save_retry_at": nil,
		}).Error; err != nil {
			return err
		}
		if retireChunks {
			return tx.Where("run_id = ?", runID).Delete(&workspaceCheckpointChunk{}).Error
		}
		return nil
	})
}

func (r *RunsRepo) advanceExpiredWorkspaceLease(tx *gorm.DB, runID, token string, now time.Time) error {
	// The row lock serializes this with BeginWorkspaceUse and other saves, so
	// the lease cannot change between the lookup and the update. A holder
	// that still started the capture therefore keeps the publish; once
	// another holder takes over the token no longer matches.
	result := tx.Model(&WorkspaceCheckpoint{}).Where("run_id = ? AND lease_token = ?", runID, token).
		Update("lease_until", now.Add(workspaceCheckpointFileLeaseExtension))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *RunsRepo) installStoredFile(staging, name string, now time.Time) error {
	dir, err := os.Open(r.checkpointDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := os.Chtimes(staging, now, now); err != nil {
		return err
	}
	if err := os.Rename(staging, filepath.Join(r.checkpointDir, name)); err != nil {
		return err
	}
	// The file and directory entry must be durable before MySQL can publish
	// the pointer. An ambiguous commit leaves the file for reference-aware GC.
	return dir.Sync()
}

func (r *RunsRepo) workspaceCheckpointFileIntact(ctx context.Context, item WorkspaceCheckpoint) bool {
	if !isWorkspaceCheckpointFileID(item.ArchiveID) {
		return false
	}
	file, err := r.openWorkspaceCheckpointFile(item)
	if err != nil {
		return false
	}
	defer file.Close()
	_, err = io.Copy(io.Discard, checkpointFileContextReader{ctx, file})
	return err == nil
}

func isWorkspaceCheckpointFileID(id string) bool {
	return isStoredFileID(id, workspaceCheckpointFilePrefix)
}

func isStoredFileID(id, prefix string) bool {
	value, ok := strings.CutPrefix(id, prefix)
	if !ok || len(value) != 48 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (r *RunsRepo) openWorkspaceCheckpointFile(item WorkspaceCheckpoint) (io.ReadCloser, error) {
	if r.checkpointDir == "" {
		return nil, fmt.Errorf("AGENTFLOW_WORKSPACE_CHECKPOINT_DIR is required to restore this checkpoint")
	}
	if item.ArchiveBytes <= 0 || item.ArchiveBytes > workspaceCheckpointArchiveBytes || item.ArchiveChunks != 0 || len(item.SHA256) != 64 {
		return nil, fmt.Errorf("工作区快照校验失败：invalid file manifest")
	}
	source, err := r.openStoredFile(item.ArchiveID+workspaceCheckpointFileSuffix, item.ArchiveBytes, item.SHA256)
	if err != nil {
		return nil, fmt.Errorf("工作区快照校验失败：%w", err)
	}
	return source, nil
}

func (r *RunsRepo) openStoredFile(name string, size int64, digest string) (io.ReadCloser, error) {
	root, err := os.OpenRoot(r.checkpointDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != size {
		return nil, fmt.Errorf("invalid stored file size or mode")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || opened.Size() != size {
		file.Close()
		return nil, fmt.Errorf("stored file changed while opening")
	}
	return &storedFileReader{file: file, remaining: size, checksum: sha256.New(), digest: digest}, nil
}

type storedFileReader struct {
	file      *os.File
	remaining int64
	checksum  hash.Hash
	digest    string
	err       error
}

func (r *storedFileReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	n, err := r.file.Read(p[:min(int64(len(p)), r.remaining)])
	r.checksum.Write(p[:n])
	r.remaining -= int64(n)
	if r.remaining == 0 && (err == nil || err == io.EOF) {
		err = io.EOF
		if hex.EncodeToString(r.checksum.Sum(nil)) != r.digest {
			err = fmt.Errorf("stored file checksum mismatch")
		}
	} else if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	r.err = err
	return n, err
}

func (r *storedFileReader) Close() error { return r.file.Close() }

type checkpointFileContextReader struct {
	ctx context.Context
	io.Reader
}

// PruneRunStorageFiles removes abandoned staging files and unreferenced
// archives and artifacts. The age cutoff exceeds the checkpoint save and lease budgets.
// A failed manifest query must preserve the files in that batch.
func (r *RunsRepo) PruneRunStorageFiles(ctx context.Context, now time.Time) error {
	if r.checkpointDir == "" {
		return nil
	}
	root, err := os.OpenRoot(r.checkpointDir)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	cutoff := now.Add(-time.Hour)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, readErr := dir.ReadDir(256)
		if err := r.pruneRunStorageFileBatch(ctx, root, entries, cutoff); err != nil {
			return err
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (r *RunsRepo) pruneRunStorageFileBatch(ctx context.Context, root *os.Root, entries []os.DirEntry, cutoff time.Time) error {
	var archiveIDs, artifactIDs, remove []string
	for _, entry := range entries {
		id, hasSuffix := strings.CutSuffix(entry.Name(), workspaceCheckpointFileSuffix)
		archive := hasSuffix && isWorkspaceCheckpointFileID(id)
		artifactID, hasSuffix := strings.CutSuffix(entry.Name(), runArtifactFileSuffix)
		artifact := hasSuffix && isStoredFileID(artifactID, runArtifactFilePrefix)
		staging := strings.HasPrefix(entry.Name(), workspaceCheckpointTempPrefix) || strings.HasPrefix(entry.Name(), runArtifactTempPrefix)
		if !archive && !artifact && !staging {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
			continue
		}
		if archive {
			archiveIDs = append(archiveIDs, id)
		} else if artifact {
			artifactIDs = append(artifactIDs, artifactID)
		} else {
			remove = append(remove, entry.Name())
		}
	}
	var err error
	remove, err = r.appendUnreferencedStorageFiles(ctx, remove, archiveIDs, &WorkspaceCheckpoint{}, "archive_id", workspaceCheckpointFileSuffix)
	if err != nil {
		return err
	}
	remove, err = r.appendUnreferencedStorageFiles(ctx, remove, artifactIDs, &runArtifactBlobRow{}, "file_id", runArtifactFileSuffix)
	if err != nil {
		return err
	}
	for _, name := range remove {
		if err := root.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (r *RunsRepo) appendUnreferencedStorageFiles(ctx context.Context, names, ids []string, model any, column, suffix string) ([]string, error) {
	if len(ids) == 0 {
		return names, nil
	}
	var referenced []string
	if err := r.DB.WithContext(ctx).Model(model).Where(column+" IN ?", ids).Pluck(column, &referenced).Error; err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(referenced))
	for _, id := range referenced {
		keep[id] = true
	}
	for _, id := range ids {
		if !keep[id] {
			names = append(names, id+suffix)
		}
	}
	return names, nil
}

func (r checkpointFileContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}
