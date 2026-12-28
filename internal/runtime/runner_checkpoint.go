package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
)

// Keep archives outside runs/ and the mutable working directory. A saved
// generation has no filesystem write API. The directory lock covers quota
// accounting, publication and GC, including during a daemon handover.
const runnerCheckpointDir = ".loopforge-checkpoints"

var ErrRunnerCheckpointQuota = errors.New("runner checkpoint quota exceeded; keep original workspace")

func openCheckpointDir(base string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(base, 0700); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		if err := root.Mkdir(runnerCheckpointDir, 0700); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	info, err := root.Lstat(runnerCheckpointDir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("Runner checkpoint directory must be private (0700)")
	}
	dir, err := root.OpenRoot(runnerCheckpointDir)
	if err != nil {
		return nil, err
	}
	actual, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		dir.Close()
		return nil, fmt.Errorf("Runner checkpoint directory changed")
	}
	if create {
		parent, err := root.Open(".")
		if err != nil {
			dir.Close()
			return nil, err
		}
		defer parent.Close()
		if err := parent.Sync(); err != nil {
			dir.Close()
			return nil, err
		}
	}
	return dir, nil
}

func checkpointFilename(runID, key string) string {
	return hex.EncodeToString([]byte(runID)) + "." + key + ".tgz"
}

// A full store can still acknowledge an unchanged archive. Stop writing as
// soon as the staging budget runs out, but finish the bounded hash pass.
type checkpointBudget struct {
	file *os.File
	left int64
	size int64
}

func (w *checkpointBudget) Write(p []byte) (int, error) {
	w.size += int64(len(p))
	w.left -= int64(len(p))
	if w.left < 0 {
		return len(p), nil
	}
	return w.file.Write(p)
}

func checkpointRemaining(ctx context.Context, dir *os.File, limit int64, runnerID string) (int64, int64, error) {
	// The limit belongs to the physical directory. A rebind must neither
	// reset that limit nor grant permission to discard the previous files.
	prefix := domain.RunnerCheckpointPrefix(runnerID)
	var otherBytes int64
	for {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		entries, err := dir.Readdir(256)
		for _, entry := range entries {
			if entry.Mode().IsRegular() {
				limit -= entry.Size()
				if _, key, ok := strings.Cut(entry.Name(), "."); ok && strings.HasPrefix(key, "rc1") && !strings.HasPrefix(key, prefix) {
					otherBytes += entry.Size()
				}
			}
		}
		if err == io.EOF {
			return limit, otherBytes, nil
		}
		if err != nil {
			return 0, 0, err
		}
	}
}

func SaveRunnerCheckpoint(ctx context.Context, base, workspace, runnerID, runID string, offer domain.WorkspaceCheckpointTransfer, limit int64) (domain.WorkspaceCheckpointTransfer, error) {
	var zero domain.WorkspaceCheckpointTransfer
	if runID == "" || len(runID) > 64 || !domain.OwnsRunnerCheckpoint(runnerID, offer.LocalKey) || limit <= 0 {
		return zero, fmt.Errorf("invalid Runner checkpoint offer")
	}
	dir, err := openCheckpointDir(base, true)
	if err != nil {
		return zero, err
	}
	defer dir.Close()
	lock, err := dir.Open(".")
	if err != nil {
		return zero, err
	}
	defer lock.Close()
	if err = flockExclusive(ctx, lock); err != nil {
		return zero, err
	}
	left, otherBytes, err := checkpointRemaining(ctx, lock, limit, runnerID)
	if err != nil {
		return zero, err
	}
	name := checkpointFilename(runID, offer.LocalKey)
	tmp := name + ".partial"
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return zero, err
	}
	defer func() { f.Close(); _ = dir.Remove(tmp) }()
	budget := &checkpointBudget{file: f, left: left}
	digest := sha256.New()
	if err = CreateWorkspaceCheckpointToContext(ctx, workspace, checkpointContextWriter{ctx, io.MultiWriter(budget, digest)}); err != nil {
		return zero, err
	}
	ref := domain.WorkspaceCheckpointTransfer{LocalKey: offer.LocalKey, Size: budget.size, SHA256: hex.EncodeToString(digest.Sum(nil))}
	if offer.SHA256 == ref.SHA256 && offer.Size == ref.Size && domain.OwnsRunnerCheckpoint(runnerID, offer.PreviousKey) {
		prior := ref
		prior.LocalKey = offer.PreviousKey
		if err := readRunnerCheckpoint(ctx, dir, runID, prior, nil); err == nil {
			return prior, nil
		}
	}
	if budget.left < 0 {
		if otherBytes > 0 {
			return zero, fmt.Errorf("%w (%d bytes from other Runner identities, check .loopforge-checkpoints and restore the original binding before cleanup)", ErrRunnerCheckpointQuota, otherBytes)
		}
		return zero, ErrRunnerCheckpointQuota
	}
	if err = f.Sync(); err != nil {
		return zero, err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return zero, err
	}
	// Apply the same full archive validation as the remote streaming path.
	hash := sha256.New()
	if err = ValidateWorkspaceCheckpointFrom(io.TeeReader(checkpointContextReader{ctx, f}, hash)); err != nil {
		return zero, err
	}
	if hex.EncodeToString(hash.Sum(nil)) != ref.SHA256 {
		return zero, fmt.Errorf("Runner checkpoint write checksum mismatch")
	}
	if err = f.Close(); err != nil {
		return zero, err
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	// Link is exclusive: a retried request can never overwrite a published key.
	if err = dir.Link(tmp, name); err != nil {
		return zero, err
	}
	if err = dir.Remove(tmp); err != nil {
		return zero, err
	}
	if err = lock.Sync(); err != nil {
		return zero, err
	}
	return ref, nil
}

// A blank target verifies an existing generation without restoring it.
func ReadRunnerCheckpoint(ctx context.Context, base, workspace, runnerID, runID string, ref domain.WorkspaceCheckpointTransfer) error {
	var restore func(io.Reader) error
	if workspace != "" {
		restore = func(source io.Reader) error { return RestoreWorkspaceCheckpointFrom(workspace, source) }
	}
	return withRunnerCheckpoint(ctx, base, runnerID, runID, ref, restore)
}

// RunnerCheckpointFingerprint uses the same verified file as a restore.
// Neither the archive nor a filesystem path crosses the Runner connection.
func RunnerCheckpointFingerprint(ctx context.Context, base, runnerID, runID string, ref domain.WorkspaceCheckpointTransfer) (string, error) {
	var digest string
	err := withRunnerCheckpoint(ctx, base, runnerID, runID, ref, func(source io.Reader) error {
		var err error
		digest, err = CheckpointContentFingerprint(ctx, source)
		return err
	})
	return digest, err
}

func withRunnerCheckpoint(ctx context.Context, base, runnerID, runID string, ref domain.WorkspaceCheckpointTransfer, visit func(io.Reader) error) error {
	if !domain.OwnsRunnerCheckpoint(runnerID, ref.LocalKey) || runID == "" || len(runID) > 64 || ref.Size <= 0 || ref.Size > WorkspaceCheckpointArchiveMaxBytes || len(ref.SHA256) != 64 {
		return fmt.Errorf("invalid Runner checkpoint reference")
	}
	dir, err := openCheckpointDir(base, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	return readRunnerCheckpoint(ctx, dir, runID, ref, visit)
}

func readRunnerCheckpoint(ctx context.Context, dir *os.Root, runID string, ref domain.WorkspaceCheckpointTransfer, visit func(io.Reader) error) error {
	name := checkpointFilename(runID, ref.LocalKey)
	// os.Root can resolve in-root links before applying open flags. Check
	// the directory entry itself and match the descriptor to its inode.
	entry, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !entry.Mode().IsRegular() || entry.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("invalid Runner checkpoint file")
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(entry, stat) || !stat.Mode().IsRegular() || stat.Size() != ref.Size {
		return fmt.Errorf("invalid Runner checkpoint file")
	}
	digest := sha256.New()
	n, err := io.Copy(digest, checkpointContextReader{ctx, io.LimitReader(f, ref.Size+1)})
	if err != nil {
		return err
	}
	if n != ref.Size || hex.EncodeToString(digest.Sum(nil)) != ref.SHA256 {
		return fmt.Errorf("Runner checkpoint checksum mismatch")
	}
	if visit == nil {
		return nil
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return visit(checkpointContextReader{ctx, f})
}

func checkpointCandidate(name, runnerID string) (domain.RunnerCheckpointCandidate, bool) {
	var candidate domain.RunnerCheckpointCandidate
	raw, key, ok := strings.Cut(strings.TrimSuffix(name, ".tgz"), ".")
	if !ok || !strings.HasSuffix(name, ".tgz") || raw == "" || len(raw) > 128 || !domain.OwnsRunnerCheckpoint(runnerID, key) {
		return candidate, false
	}
	id, err := hex.DecodeString(raw)
	if err != nil || checkpointFilename(string(id), key) != name {
		return candidate, false
	}
	return domain.RunnerCheckpointCandidate{RunID: string(id), Key: key}, true
}

// Try-lock only: maintenance must never delay a heartbeat behind compression.
func tryCheckpointSweepLock(dir *os.Root) *os.File {
	f, err := dir.Open(".")
	if err != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil
	}
	return f
}

const checkpointOrphanGrace = time.Hour
