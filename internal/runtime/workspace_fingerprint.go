package runtime

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Use the same ordered paths and exclusions on both sides of a restore. The
// transfer checksum still covers the original gzip bytes; this digest compares
// file content, link targets, executable bits and Git state, not host timestamps.
type workspaceDigest struct {
	ctx   context.Context
	h     hash.Hash
	files int
}

func (d *workspaceDigest) add(path string, header *tar.Header, r io.Reader) error {
	if err := d.ctx.Err(); err != nil {
		return err
	}
	fileHash := sha256.New()
	var execBits int64
	switch header.Typeflag {
	case tar.TypeReg:
		execBits = header.Mode & 0111
		if (path == ".git/index" || strings.HasSuffix(path, "/.git/index")) && header.Size <= checkpointGitOutputMaxBytes {
			raw, err := io.ReadAll(io.LimitReader(r, header.Size))
			if err != nil {
				return err
			}
			if int64(len(raw)) != header.Size {
				return io.ErrUnexpectedEOF
			}
			if entries, ok := stagedEntryDigest(d.ctx, raw); ok {
				fileHash.Write([]byte("index:"))
				fileHash.Write(entries)
			} else {
				// Unsupported (e.g. split) indexes remain byte-exact. Never
				// silently omit the index if local Git cannot interpret it.
				fileHash.Write([]byte("raw:"))
				fileHash.Write(raw)
			}
		} else if _, err := io.CopyN(fileHash, r, header.Size); err != nil {
			return err
		}
	case tar.TypeSymlink:
		fileHash.Write([]byte(header.Linkname))
	case tar.TypeDir:
	default:
		return fmt.Errorf("unsupported workspace entry %q", path)
	}
	d.files++
	fmt.Fprintf(d.h, "%d:%s:%d:%d:%x\n", len(path), path, header.Typeflag, execBits, fileHash.Sum(nil))
	return nil
}

func (d *workspaceDigest) result(err error) (string, error) {
	if err != nil {
		return "", err
	}
	if err := d.ctx.Err(); err != nil {
		return "", err
	}
	if d.files == 0 {
		return "", fmt.Errorf("未找到已有工作区文件，请先检查工作区")
	}
	return "content-v1:" + hex.EncodeToString(d.h.Sum(nil)), nil
}

func WorkspaceContentFingerprint(ctx context.Context, root string) (string, error) {
	d := workspaceDigest{ctx: ctx, h: sha256.New()}
	err := visitWorkspaceFiles(ctx, root, true, func(h *tar.Header, f *os.File) error { return d.add(h.Name, h, f) })
	return d.result(err)
}

func CheckpointContentFingerprint(ctx context.Context, archive io.Reader) (string, error) {
	d := workspaceDigest{ctx: ctx, h: sha256.New()}
	_, err := visitCheckpointArchive(archive, d.add)
	return d.result(err)
}

// Git may rewrite the index's stat cache just by opening an IDE. Compare its
// staged paths, modes, object IDs, conflict stages and skip/assume flags. Feed
// only the index to a disposable, offline repository, never the checkout's
// config, hooks, object alternates or working tree.
func stagedEntryDigest(ctx context.Context, raw []byte) ([]byte, bool) {
	if len(raw) < 12 || string(raw[:4]) != "DIRC" {
		return nil, false
	}
	dir, err := os.MkdirTemp("", "loopforge-index-")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"objects", "refs"} {
		if os.Mkdir(filepath.Join(dir, name), 0700) != nil {
			return nil, false
		}
	}
	if os.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/main\n"), 0600) != nil ||
		os.WriteFile(filepath.Join(dir, "index"), raw, 0600) != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--git-dir="+dir, "--work-tree="+dir, "ls-files", "--stage", "-v", "-z")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_OPTIONAL_LOCKS=0", "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0"}
	h := sha256.New()
	cmd.Stdout = h
	if cmd.Run() != nil {
		return nil, false
	}
	return h.Sum(nil), true
}
