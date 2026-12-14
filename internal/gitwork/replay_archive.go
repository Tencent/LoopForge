package gitwork

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Never interpret a branch name, short SHA, tag or rev expression as a pin.
var fullCommit = regexp.MustCompile("^(?:[a-f0-9]{40}|[a-f0-9]{64})$")

func IsPinnedCommit(sha string) bool {
	return fullCommit.MatchString(sha) && strings.Trim(sha, "0") != ""
}

const (
	maxReplayFiles = 100000
	maxReplayBytes = 512 << 20
)

// CheckReplayCommit runs before spending a model call on an unusable sample.
// Materialization checks again under the same cache lock.
func CheckReplayCommit(ctx context.Context, cacheRoot, repoID, remote, commit string) error {
	return withReplayCommit(ctx, cacheRoot, repoID, remote, commit, nil)
}

func withReplayCommit(ctx context.Context, cacheRoot, repoID, remote, commit string, export func(*exec.Cmd) error) error {
	cached := RepositoryCachePath(cacheRoot, repoID)
	if cached == "" || remote == "" || !IsPinnedCommit(commit) {
		return errors.New("缺少安全的固定提交或回放目录")
	}
	info, err := os.Lstat(cached)
	if err != nil || !info.IsDir() {
		return errors.New("当前机器没有该仓库的可信缓存，请重新采集样本")
	}
	release, err := lockRepositoryCache(ctx, cached)
	if err != nil {
		return err
	}
	defer release()
	configured, err := localGitOutput(ctx, "--git-dir", cached, "config", "--local", "--get", "remote.origin.url")
	if err != nil || configured != remote {
		return errors.New("仓库来源已变化，拒绝回放")
	}
	// Do not follow replacement refs, partial clone lazy fetches or global
	// attributes. No Git transport is enabled for either operation.
	safeCommand := func(args ...string) *exec.Cmd {
		cmd := localGitCommand(ctx, "--git-dir", cached, append([]string{"--no-replace-objects", "-c", "core.attributesFile=" + os.DevNull}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		return cmd
	}
	kind, err := safeCommand("cat-file", "-t", commit).Output()
	if err != nil || strings.TrimSpace(string(kind)) != "commit" {
		return errors.New("固定提交已不在缓存中，请重新采集样本")
	}

	if export == nil {
		return nil
	}
	return export(safeCommand("archive", "--format=tar", commit))
}

// ExportReplayTree exclusively reads a trusted, project-scoped bare cache.
// It never fetches, clones, inherits caller credentials, or exposes .git to
// the model. A missing old shallow commit must not fall back to branch HEAD.
func ExportReplayTree(ctx context.Context, cacheRoot, repoID, remote, commit, workspace, dir string) error {
	if !fs.ValidPath(dir) || dir == "." || strings.ContainsAny(dir, "/\\") || strings.EqualFold(dir, ".git") {
		return errors.New("回放目录不安全")
	}
	return withReplayCommit(ctx, cacheRoot, repoID, remote, commit, func(cmd *exec.Cmd) error {
		// Only rename a newly exported directory into an unused workspace path.
		// A restarted replay cannot silently consume an edited or partial tree.
		dest := filepath.Join(workspace, dir)
		if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
			return errors.New("回放目录已存在，请重新发起隔离回放")
		}
		staging, err := os.MkdirTemp(workspace, ".replay-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(staging)

		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err = cmd.Start(); err != nil {
			return err
		}
		err = unpackReplayTree(staging, out)
		if err != nil {
			_ = cmd.Process.Kill()
		} else {
			_, err = io.Copy(io.Discard, out)
		}
		waited := cmd.Wait()
		if err != nil {
			return err
		}
		if waited != nil {
			return fmt.Errorf("无法导出固定提交：%w", waited)
		}
		return os.Rename(staging, dest)
	})
}

func unpackReplayTree(dir string, r io.Reader) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	tr := tar.NewReader(r)
	var bytes int64
	for count := 0; ; count++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		} // git archive embeds the commit as a global PAX comment
		file := strings.TrimSuffix(h.Name, "/")
		if !fs.ValidPath(file) || file == "." || strings.Contains(file, "\\") {
			return errors.New("回放文件路径越界")
		}
		if count >= maxReplayFiles || h.Size < 0 || h.Size > maxReplayBytes-bytes {
			return errors.New("回放样本超出文件数量或容量上限")
		}
		bytes += h.Size
		for _, part := range strings.Split(strings.ToLower(file), "/") {
			switch part {
			case ".git", ".gitmodules", ".ssh", ".netrc", ".npmrc", ".env", "id_rsa", "id_ed25519", ".git-credentials":
				return errors.New("提交含敏感配置或子模块，请使用已脱敏的独立样本")
			}
			if strings.HasPrefix(part, ".env.") || strings.HasSuffix(part, ".pem") || strings.HasSuffix(part, ".key") {
				return errors.New("提交含可能的凭据文件，请使用已脱敏的独立样本")
			}
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err = root.MkdirAll(file, 0700); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err = root.MkdirAll(path.Dir(file), 0700); err != nil {
				return err
			}
			f, err := root.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600|fs.FileMode(h.Mode&0100))
			if err != nil {
				return err
			}
			_, err = io.CopyN(f, tr, h.Size)
			closed := f.Close()
			if err != nil {
				return err
			}
			if closed != nil {
				return closed
			}
		default:
			return errors.New("回放不支持符号链接或特殊文件")
		}
	}
}
