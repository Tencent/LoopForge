package gitwork

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/procwatch"
)

type repositoryCacheKey struct{}

type repositoryCacheBinding struct {
	root string
	host bool
}

// WithRepositoryCache lets clones in ctx start from the bare repository cache
// under root. The host fetches and copies reachable objects before running
// commands in the sandbox.
func WithRepositoryCache(ctx context.Context, root string) context.Context {
	if strings.TrimSpace(root) == "" {
		return ctx
	}
	return context.WithValue(ctx, repositoryCacheKey{}, repositoryCacheBinding{root: root, host: !HasWorkspaceExecutor(ctx)})
}

// RepositoryCacheFrom is the cache root WithRepositoryCache put in ctx.
func RepositoryCacheFrom(ctx context.Context) string {
	cache, _ := ctx.Value(repositoryCacheKey{}).(repositoryCacheBinding)
	return cache.root
}

var repositoryCacheName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// RepositoryCachePath is the bare cache of one repository record under root.
// Empty when the ID cannot be a directory name.
func RepositoryCachePath(root, repositoryID string) string {
	id := strings.TrimSpace(repositoryID)
	if strings.TrimSpace(root) == "" || !repositoryCacheName.MatchString(id) || strings.Contains(id, "..") {
		return ""
	}
	return filepath.Join(root, id+".git")
}

// CloneFromRepositoryCache authenticates to the remote and makes an
// independent checkout of branch using the refreshed cache as the transport.
// The destination must be empty. The cache is never needed at runtime.
func CloneFromRepositoryCache(ctx context.Context, root, repositoryID, remote, branch, workspace string, options CloneOptions, watch procwatch.Options) error {
	dir := RepositoryCachePath(root, repositoryID)
	if dir == "" {
		return fmt.Errorf("仓库 %q 不能用作缓存目录名", repositoryID)
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return fmt.Errorf("repository cache checkout requires a ref")
	}
	if err := ValidateRemoteURL(remote, true); err != nil {
		return err
	}
	if err := requireEmptyCloneDirectory(workspace); err != nil {
		return err
	}
	// Borrowed workspaces install their sandbox after selecting a host
	// cache. Only the cache transfer needs that host. A direct clone on
	// fallback and subsequent workspace commands retain the sandbox.
	if cache, _ := ctx.Value(repositoryCacheKey{}).(repositoryCacheBinding); cache.host && cache.root == root && HasWorkspaceExecutor(ctx) {
		ctx = WithWorkspaceExecutor(ctx, nil)
	}
	return procwatch.WithinTimeout(ctx, watch, func(ctx context.Context) (err error) {
		unlock, err := lockRepositoryCache(ctx, dir)
		if err != nil {
			return err
		}
		defer unlock()
		// A depth-one clone implies single-branch even on older Runners.
		// Only interpolate literal branch names into an explicit refspec.
		shallowBranch := ""
		if options.Shallow && domain.ValidGitBranchName(branch) {
			shallowBranch = branch
		}
		if err := refreshLockedCache(ctx, dir, remote, shallowBranch, watch); err != nil {
			return err
		}
		root, err := openEmptyCloneDirectory(workspace)
		if err != nil {
			return err
		}
		defer root.Close()
		// Keep the checked directory pinned through the clone so rollback can
		// only clear the directory whose emptiness was verified, never a new
		// directory that was moved to the same path afterwards.
		defer func() {
			if err != nil {
				_ = emptyOpenDirectory(root)
			}
		}()

		// Use Git's transport so the worktree gets its own objects and only
		// reaches the refs advertised in the authenticated fetch.
		args := options.command(true, "--branch", branch, "--", dir, ".")
		watch.Redact = func(line string) string {
			return redactContextGitSecrets(ctx, Redact(line, TokenFrom(ctx)))
		}
		tail, err := procwatch.Run(ctx, func(ctx context.Context) *exec.Cmd {
			return localGitCommand(ctx, "-C", workspace, args...)
		}, watch)
		if err != nil {
			return fmt.Errorf("git clone from repository cache: %w (%s)", err, tail)
		}
		if !cloneDirectoryStillPinned(workspace, root) {
			return fmt.Errorf("clone directory %s was replaced during checkout", workspace)
		}
		// Git versions differ in whether an explicit shallow --branch clone
		// materializes origin/HEAD. The cache already holds the authenticated
		// advertisement. Do not re-query the remote or assume a branch name.
		if shallowBranch != "" {
			if err := alignShallowOriginHEAD(ctx, dir, workspace, shallowBranch); err != nil {
				return err
			}
		}
		return localGit(ctx, "-C", workspace, "remote", "set-url", "origin", remote)
	})
}

func alignShallowOriginHEAD(ctx context.Context, cache, workspace, branch string) error {
	head, err := localGitOutput(ctx, "--git-dir", cache, "symbolic-ref", "HEAD")
	if err != nil {
		return err
	}
	if head != "refs/heads/"+branch {
		return nil
	}
	target := "refs/remotes/origin/" + branch
	if err := localGit(ctx, "-C", workspace, "show-ref", "--verify", "--quiet", target); err != nil {
		return err
	}
	return localGit(ctx, "-C", workspace, "symbolic-ref", "refs/remotes/origin/HEAD", target)
}

// Retry only the interrupted fetch or HEAD lookup. All attempts, including
// backoff, remain under the caller's cache lock and shared clone deadline.
func cacheTransfer(ctx context.Context, dir string, watch procwatch.Options, args ...string) (string, error) {
	for attempt := 0; ; attempt++ {
		out, err := Watch(ctx, dir, watch, args...)
		if attempt >= 2 || transportFailure(err) != "network" {
			return out, err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(250 * time.Millisecond << attempt):
		}
	}
}

func refreshLockedCache(ctx context.Context, dir, remote, shallowBranch string, watch procwatch.Options) error {
	// The host lock is already held. On a cold cache a config subprocess
	// can only fail, consuming part of the transfer's shared time budget.
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		if err := ctx.Err(); err != nil {
			return err
		}
		return replaceLockedCache(ctx, dir, remote, shallowBranch, watch)
	}
	configured, err := localGitOutput(ctx, "--git-dir", dir, "config", "--local", "--get", "remote.origin.url")
	if err := ctx.Err(); err != nil {
		return err
	}
	if err != nil || configured != remote {
		return replaceLockedCache(ctx, dir, remote, shallowBranch, watch)
	}
	// Do not downgrade an existing full cache. Replacing it on every switch
	// between development and integration jobs would re-download all history.
	args := []string{"-C", dir, "fetch", "--progress", "--prune", "--force"}
	shallow, statErr := os.Stat(filepath.Join(dir, "shallow"))
	if statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}
	if shallow != nil {
		// Never use a truncated source for a full-history checkout. Keep only
		// one baseline per shallow cache. A depth fetch accumulates previous
		// boundaries (40 or 64 hex digits per line); periodically replace that
		// disposable cache rather than retaining stale objects indefinitely.
		ref := "refs/heads/" + shallowBranch
		const maxBoundaryBytes = 1024 // at most 25 SHA-1 or 15 SHA-256 entries
		if shallowBranch == "" || shallow.Size() > maxBoundaryBytes || localGit(ctx, "--git-dir", dir, "show-ref", "--verify", "--quiet", ref) != nil {
			return replaceLockedCache(ctx, dir, remote, shallowBranch, watch)
		}
		if err := resetShallowCacheTags(ctx, dir); err != nil {
			return err
		}
		args = append(args, "--depth=1", "--", remote, "+"+ref+":"+ref)
	} else {
		args = append(args, "--", remote, "+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*")
	}
	watch.Label = strings.Replace(watch.Label, "克隆", "更新", 1)
	if _, err := cacheTransfer(ctx, dir, watch, args...); err != nil {
		return fmt.Errorf("git fetch: %w", err)
	}
	return refreshCacheHEAD(ctx, dir, remote, shallow != nil, watch)
}

// resetShallowCacheTags only operates on the locked, private bare cache.
// Let fetch auto-follow the currently visible tags at depth one. An explicit
// tags refspec with --prune would pull objects from unrelated branches too.
// Failed fetches never serve this cache. No user checkout points here.
func resetShallowCacheTags(ctx context.Context, dir string) error {
	refs, err := localGitOutput(ctx, "--git-dir", dir, "for-each-ref", "--format=delete %(refname)", "refs/tags")
	if err != nil || refs == "" {
		return err
	}
	cmd := localGitCommand(ctx, "--git-dir", dir, "update-ref", "--no-deref", "--stdin")
	cmd.Stdin = strings.NewReader(refs + "\n")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("refresh cached tags: %w", err)
	}
	return nil
}

func refreshCacheHEAD(ctx context.Context, dir, remote string, shallow bool, watch procwatch.Options) error {
	// Fetch updates refs but leaves the bare repository's symbolic HEAD intact.
	// The subsequent clone uses it to construct origin/HEAD.
	advertised, err := cacheTransfer(ctx, dir, watch, "-C", dir, "ls-remote", "--symref", "--", remote, "HEAD")
	if err != nil {
		return fmt.Errorf("git ls-remote HEAD: %w", err)
	}
	for _, line := range strings.Split(advertised, "\n") {
		head, ok := strings.CutSuffix(line, "\tHEAD")
		if !ok || !strings.HasPrefix(head, "ref: refs/heads/") {
			continue
		}
		ref := strings.TrimPrefix(head, "ref: ")
		// A single-branch cache may legitimately lack the remote default.
		// Keep HEAD pointing at it so the checkout never invents origin/HEAD.
		if !shallow {
			if err := localGit(ctx, "--git-dir", dir, "show-ref", "--verify", "--quiet", ref); err != nil {
				return err
			}
		}
		return localGit(ctx, "--git-dir", dir, "symbolic-ref", "HEAD", ref)
	}
	return fmt.Errorf("remote does not advertise a symbolic HEAD")
}

func replaceLockedCache(ctx context.Context, dir, remote, shallowBranch string, watch procwatch.Options) error {
	staging, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	args := []string{"clone", "--bare", "--no-local", "--progress"}
	if shallowBranch != "" {
		args = append(args, "--single-branch", "--depth=1", "--branch", shallowBranch)
	}
	if tail, err := Watch(ctx, filepath.Dir(dir), watch, append(args, "--", remote, staging)...); err != nil {
		if shallowBranch != "" && ctx.Err() == nil && !procwatch.Stopped(err) && shallowUnsupported(tail+"\n"+err.Error()) {
			return replaceLockedCache(ctx, dir, remote, "", watch)
		}
		return fmt.Errorf("git clone --bare: %w", err)
	}
	if shallowBranch != "" {
		if err := refreshCacheHEAD(ctx, staging, remote, true, watch); err != nil {
			return err
		}
	}
	// Use an explicit Git directory for hosts with safe.bareRepository=explicit.
	if err := localGit(ctx, "--git-dir", staging, "config", "gc.auto", "0"); err != nil {
		return err
	}
	if err := localGit(ctx, "--git-dir", staging, "config", "maintenance.auto", "false"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(staging, dir)
}

func requireEmptyCloneDirectory(dir string) error {
	root, err := openEmptyCloneDirectory(dir)
	if err != nil {
		return err
	}
	return root.Close()
}

// openEmptyCloneDirectory opens a pinned directory handle whose contents are
// empty. The caller owns the returned Root and must close it.
func openEmptyCloneDirectory(dir string) (*os.Root, error) {
	root, err := openCloneDirectory(dir)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	if len(entries) != 0 {
		_ = root.Close()
		return nil, fmt.Errorf("repository checkout directory is not empty")
	}
	return root, nil
}

// emptyDirectory removes the contents of dir but keeps dir itself, whose
// inode a sandbox may have bound. Children are removed through os.Root so a
// replaced path cannot escape the opened directory.
func emptyDirectory(dir string) error {
	root, err := openCloneDirectory(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return emptyOpenDirectory(root)
}

// cloneDirectoryStillPinned reports whether the path still resolves to the
// directory handle opened before checkout, so later path-based commands do not
// run against a replacement directory.
func cloneDirectoryStillPinned(dir string, root *os.Root) bool {
	pathInfo, err := os.Lstat(dir)
	if err != nil {
		return false
	}
	opened, err := root.Stat(".")
	if err != nil {
		return false
	}
	return os.SameFile(pathInfo, opened)
}

// emptyOpenDirectory removes the contents of an already pinned directory
// handle. It never resolves the original path again.
func emptyOpenDirectory(root *os.Root) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !filepath.IsLocal(name) {
			return fmt.Errorf("invalid directory entry %q", name)
		}
		if err := root.RemoveAll(name); err != nil {
			return err
		}
	}
	return nil
}

// openCloneDirectory pins dir to a real absolute directory. Relative paths,
// filesystem roots, paths with leading/trailing whitespace and symlink roots
// are rejected so clone and rollback always address the same directory name.
func openCloneDirectory(dir string) (*os.Root, error) {
	if dir == "" || strings.TrimSpace(dir) != dir {
		return nil, fmt.Errorf("refuse to use clone directory %q", dir)
	}
	cleaned := filepath.Clean(dir)
	if !filepath.IsAbs(cleaned) || cleaned == filepath.Dir(cleaned) {
		return nil, fmt.Errorf("refuse to use clone directory %q", dir)
	}
	info, err := os.Lstat(cleaned)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a directory: %s", cleaned)
	}
	root, err := os.OpenRoot(cleaned)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	if !os.SameFile(info, opened) {
		_ = root.Close()
		return nil, fmt.Errorf("%s was replaced while it was being opened", cleaned)
	}
	return root, nil
}

func localGit(ctx context.Context, dirOption, dir string, args ...string) error {
	_, err := localGitOutput(ctx, dirOption, dir, args...)
	return err
}

func localGitCommand(ctx context.Context, dirOption, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{dirOption, dir}, args...)...)
	cmd.Env = WithEnvValue(Env(""), "GIT_CONFIG_NOSYSTEM", "1")
	cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_GLOBAL", os.DevNull)
	cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_PARAMETERS", "")
	return cmd
}

func localGitOutput(ctx context.Context, dirOption, dir string, args ...string) (string, error) {
	out, err := localGitCommand(ctx, dirOption, dir, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", args[0], err, text)
	}
	return text, nil
}

func lockRepositoryCache(ctx context.Context, dir string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(dir+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
			_ = f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
