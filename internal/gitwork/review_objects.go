package gitwork

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// linkedReviewSnapshot exposes only the linked repository's local object files
// to the host Git diff. Git never loads the workspace's config, worktree
// settings, attributes, replacement refs, or object store alternates.
func linkedReviewSnapshot(ctx context.Context, workspace *os.Root, metadata checkoutMetadata, baseline string) (dir, head string, err error) {
	head, err = linkedReviewHEAD(workspace, metadata)
	if err != nil || len(head) != len(baseline) {
		return "", "", fmt.Errorf("linked worktree HEAD is unavailable")
	}
	// Start on the checkout's filesystem so a large pack can be reused by
	// link even when the workspace lives on a different device from /tmp.
	dir, err = os.MkdirTemp(filepath.Dir(workspace.Name()), ".loopforge-review-")
	if err != nil {
		dir, err = os.MkdirTemp("", "loopforge-review-")
	}
	if err != nil {
		return "", "", err
	}
	objects := filepath.Join(metadata.common, "objects")
	if err = createReviewSnapshot(ctx, workspace, objects, dir, head); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	return dir, head, nil
}

func linkedReviewHEAD(workspace *os.Root, metadata checkoutMetadata) (string, error) {
	value, err := readMetadataFile(workspace, filepath.Join(metadata.dir, "HEAD"), 8192)
	if err != nil {
		return "", err
	}
	head := strings.TrimSpace(value)
	if isObjectID(head) {
		return head, nil
	}
	ref, ok := strings.CutPrefix(head, "ref: ")
	if !ok || !strings.HasPrefix(ref, "refs/heads/") || !filepath.IsLocal(ref) || filepath.Clean(ref) != ref || strings.ContainsAny(ref, "\x00\r\n") {
		return "", fmt.Errorf("invalid HEAD in linked worktree")
	}
	value, err = readMetadataFile(workspace, filepath.Join(metadata.common, ref), 80)
	if err == nil && isObjectID(strings.TrimSpace(value)) {
		return strings.TrimSpace(value), nil
	}
	if !os.IsNotExist(err) {
		return "", fmt.Errorf("invalid linked worktree ref")
	}
	packedRefs, err := readMetadataFile(workspace, filepath.Join(metadata.common, "packed-refs"), 4<<20)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(packedRefs, "\n") {
		if oid, name, ok := strings.Cut(line, " "); ok && name == ref && isObjectID(oid) {
			return oid, nil
		}
	}
	return "", fmt.Errorf("linked worktree ref is unavailable")
}

func createReviewSnapshot(ctx context.Context, workspace *os.Root, source, target, head string) error {
	if err := realWorkspaceDirectory(workspace, source); err != nil {
		return err
	}
	objects := filepath.Join(target, "objects")
	for _, dir := range []string{objects, filepath.Join(target, "refs")} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(target, "HEAD"), []byte(head+"\n"), 0o600); err != nil {
		return err
	}
	config := "[core]\nattributesFile = " + os.DevNull + "\n"
	if len(head) == 64 {
		config += "repositoryformatversion = 1\n[extensions]\nobjectformat = sha256\n"
	}
	if err := os.WriteFile(filepath.Join(target, "config"), []byte(config), 0o600); err != nil {
		return err
	}
	dirs, err := readReviewObjectDir(workspace, source)
	if err != nil {
		return err
	}
	// Linking from an open descriptor keeps large packs cheap. A bounded copy
	// also supports machines where that link is unavailable or crosses disks.
	copyRemaining := int64(128 << 20)
	for _, entry := range dirs {
		prefix := entry.Name()
		if prefix != "pack" && (len(prefix) != 2 || !isObjectID(prefix+strings.Repeat("0", len(head)-2))) {
			continue
		}
		if !entry.IsDir() {
			return fmt.Errorf("invalid Git object directory")
		}
		files, err := readReviewObjectDir(workspace, filepath.Join(source, prefix))
		if err != nil {
			return err
		}
		destination := filepath.Join(objects, prefix)
		if err := os.Mkdir(destination, 0o700); err != nil {
			return err
		}
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := file.Name()
			if !isReviewObjectName(prefix, name, len(head)) {
				continue
			}
			if err := snapshotReviewObject(workspace, filepath.Join(source, prefix, name), filepath.Join(destination, name), &copyRemaining); err != nil {
				return err
			}
		}
	}
	return nil
}

func readReviewObjectDir(workspace *os.Root, path string) ([]os.DirEntry, error) {
	file, err := workspace.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.ReadDir(-1)
}

func isReviewObjectName(prefix, file string, size int) bool {
	if prefix != "pack" {
		return len(prefix)+len(file) == size && isObjectID(prefix+file)
	}
	base, ext, ok := strings.Cut(file, ".")
	oid, isPack := strings.CutPrefix(base, "pack-")
	return ok && isPack && len(oid) == size && isObjectID(oid) && (ext == "pack" || ext == "idx")
}

func snapshotReviewObject(workspace *os.Root, source, target string, remaining *int64) error {
	file, err := workspace.OpenFile(source, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("invalid Git object file")
	}
	if runtime.GOOS == "linux" {
		fdPath := "/proc/self/fd/" + strconv.FormatUint(uint64(file.Fd()), 10)
		if err := unix.Linkat(unix.AT_FDCWD, fdPath, unix.AT_FDCWD, target, unix.AT_SYMLINK_FOLLOW); err == nil {
			return nil
		}
	}
	if info.Size() > *remaining {
		return fmt.Errorf("Git object snapshot exceeds the workspace review limit")
	}
	destination, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(destination, io.LimitReader(file, *remaining+1))
	closeErr := destination.Close()
	*remaining -= written
	if copyErr != nil || *remaining < 0 {
		return fmt.Errorf("failed to prepare Git object snapshot")
	}
	return closeErr
}
