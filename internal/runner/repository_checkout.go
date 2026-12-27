package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

type repositoryCheckoutLockEntry struct {
	sem  chan struct{}
	refs int
}

type repositoryCheckoutLockTable struct {
	mu      sync.Mutex
	entries map[string]*repositoryCheckoutLockEntry
}

var repositoryCheckoutLocks = &repositoryCheckoutLockTable{
	entries: make(map[string]*repositoryCheckoutLockEntry),
}

// lockRepositoryCheckout serializes repository preparation (clone, fetch,
// branch checkout, baseline recording, and local git identity writes) per
// canonical target directory so parallel nodes sharing a checkout do not race
// on .git/index.lock or .git/config.lock. Waiting honors ctx cancellation, and
// idle entries are removed when the last holder or waiter leaves.
func lockRepositoryCheckout(ctx context.Context, workspace string) (func(), error) {
	return repositoryCheckoutLocks.lock(ctx, workspace)
}

func (t *repositoryCheckoutLockTable) lock(ctx context.Context, workspace string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := repositoryCheckoutLockKey(workspace)

	t.mu.Lock()
	if t.entries == nil {
		t.entries = make(map[string]*repositoryCheckoutLockEntry)
	}
	entry, ok := t.entries[key]
	if !ok {
		entry = &repositoryCheckoutLockEntry{sem: make(chan struct{}, 1)}
		t.entries[key] = entry
	}
	entry.refs++
	t.mu.Unlock()

	releaseRef := func() {
		t.mu.Lock()
		entry.refs--
		if entry.refs == 0 && t.entries[key] == entry {
			delete(t.entries, key)
		}
		t.mu.Unlock()
	}

	select {
	case entry.sem <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-entry.sem
			releaseRef()
			return nil, err
		}
	case <-ctx.Done():
		releaseRef()
		return nil, ctx.Err()
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			<-entry.sem
			releaseRef()
		})
	}, nil
}

func repositoryCheckoutLockKey(workspace string) string {
	return canonicalRepositoryCheckoutLockKey(workspace, isCaseInsensitiveOS(goruntime.GOOS))
}

func isCaseInsensitiveOS(goos string) bool {
	return goos == "darwin" || goos == "windows"
}

func canonicalRepositoryCheckoutLockKey(workspace string, caseInsensitive bool) string {
	key := filepath.Clean(strings.TrimSpace(workspace))
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	if resolved, err := filepath.EvalSymlinks(key); err == nil {
		key = filepath.Clean(resolved)
	} else if resolved, ok := resolveExistingAncestor(key); ok {
		key = resolved
	}
	if caseInsensitive {
		key = strings.ToLower(key)
	}
	return key
}

func resolveExistingAncestor(path string) (string, bool) {
	var tail []string
	cur := path
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, filepath.Clean(resolved))
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...), true
		}
	}
}

// checkoutRepositoryForPreparation prepares workspace for repository. Callers
// must hold lockRepositoryCheckout for workspace; internal helpers such as
// cloneRepository and refreshCleanRepository must not re-acquire the lock.
func checkoutRepositoryForPreparation(ctx context.Context, workspace string, repository *domain.RunnerRepository, refresh bool) error {
	if repository.RequireExistingWorkBranch && strings.TrimSpace(repository.WorkBranch) == "" {
		return fmt.Errorf("继续已有分支时必须指定工作分支")
	}
	if repository.CreateNewWorkBranch && repository.RequireExistingWorkBranch {
		return fmt.Errorf("工作分支不能既继续已有分支又新建")
	}
	if repository.PreserveCheckout {
		if !gitwork.HasWorkspaceExecutor(ctx) {
			return fmt.Errorf("shared checkout preparation requires the LOOP sandbox")
		}
		existing, err := gitwork.ExistingSOPCheckout(ctx, workspace, repository.CloneURL)
		if err != nil {
			return err
		}
		if existing && !repository.RequireExistingWorkBranch {
			if err := runtime.RestoreLegacyProjectAgentConfig(ctx, workspace); err != nil {
				return err
			}
			if repository.CreateNewWorkBranch {
				repoCtx := repositoryGitContext(ctx, *repository)
				if _, created := gitwork.RevParse(repoCtx, workspace, "refs/heads/"+repository.WorkBranch); !created {
					if err := gitwork.RequireNewRemoteWorkBranch(repoCtx, workspace, repository.WorkBranch); err != nil {
						return err
					}
				}
			}
			return gitwork.ContinueSOPCheckout(ctx, workspace, repository.WorkBranch)
		}
	}
	info, err := os.Lstat(filepath.Join(workspace, ".git"))
	if os.IsNotExist(err) {
		return cloneRepository(ctx, workspace, repository)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("repository .git is not a real directory")
	}
	if err := runtime.RestoreLegacyProjectAgentConfig(ctx, workspace); err != nil {
		return err
	}
	head, ok := gitwork.RevParse(ctx, workspace, "HEAD")
	if !ok {
		// A killed clone leaves .git before there are refs or checked-out files.
		// Never remove an index, refs or source files from a damaged checkout.
		if err := removeIncompleteClone(ctx, workspace); err != nil {
			return err
		}
		return cloneRepository(ctx, workspace, repository)
	}
	if repository.RequireExistingWorkBranch {
		return checkoutExistingRepositoryBranch(ctx, workspace, repository)
	}
	if repository.CreateNewWorkBranch {
		// The name was validated when this checkout was created; reusing it only
		// needs the local branch, because the remote copy is the one we pushed.
		return checkoutCreatedRepositoryBranch(ctx, workspace, repository)
	}
	ref, branch := strings.TrimSpace(repository.Ref), strings.TrimSpace(repository.WorkBranch)
	if ref != "" && branch != "" && branch != ref {
		repoCtx := repositoryGitContext(ctx, *repository)
		if _, created := gitwork.RevParse(repoCtx, workspace, "refs/heads/"+branch); !created {
			// An interrupted fresh clone can have a base checkout without the
			// generated branch. Finish it if it is still at the base.
			if base, _ := gitwork.RevParse(repoCtx, workspace, "refs/remotes/origin/"+ref); head == base {
				return checkoutGeneratedRepositoryBranch(repoCtx, workspace, branch, true)
			}
		}
	}
	if refresh {
		return refreshCleanRepository(ctx, workspace, repository)
	}
	return nil
}

func removeIncompleteClone(ctx context.Context, workspace string) error {
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() != ".git" {
			return fmt.Errorf("repository checkout is incomplete but contains files; preserving workspace %s", workspace)
		}
	}
	for _, name := range []string{"index", "agentflow-baseline"} {
		if _, err := os.Lstat(filepath.Join(workspace, ".git", name)); !os.IsNotExist(err) {
			return fmt.Errorf("repository checkout is incomplete but has %s; preserving workspace %s", name, workspace)
		}
	}
	refs, err := gitwork.C(ctx, workspace, "for-each-ref", "--format=%(objectname)")
	if err != nil || strings.TrimSpace(refs) != "" {
		return fmt.Errorf("repository checkout is incomplete but refs cannot be safely discarded; preserving workspace %s", workspace)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(".git")
}

// A clean working tree can still contain local commits or a stash. Only a
// checkout still at its original baseline, with no other files or commits,
// may be replaced. Ignored files count too so dependencies and local settings
// are retained rather than silently discarded.
func repositoryCanRefresh(ctx context.Context, workspace string, repository *domain.RunnerRepository) (bool, error) {
	status, err := gitwork.C(ctx, workspace, "status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching")
	if err != nil || status != "" {
		return false, err
	}
	head, ok := gitwork.RevParse(ctx, workspace, "HEAD")
	if !ok {
		return false, fmt.Errorf("resolve repository HEAD before refreshing")
	}
	// Keep marker access inside the checkout even if symlinks change between
	// checking the file and reading it.
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return false, err
	}
	defer root.Close()
	baseline := ""
	const path = ".git/agentflow-baseline"
	if info, err := root.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("repository baseline is not a regular file")
		}
		raw, err := root.ReadFile(path)
		if err != nil {
			return false, err
		}
		baseline = strings.TrimSpace(string(raw))
	} else if !os.IsNotExist(err) {
		return false, err
	} else if ref := strings.TrimSpace(repository.Ref); ref != "" {
		baseline, _ = gitwork.RevParse(ctx, workspace, "refs/remotes/origin/"+ref)
	}
	if baseline == "" || head != baseline {
		return false, nil
	}
	refs, err := gitwork.C(ctx, workspace, "for-each-ref", "--format=%(objectname)", "refs/stash")
	if err != nil || refs != "" {
		return false, err
	}
	commits, err := gitwork.C(ctx, workspace, "rev-list", "--max-count=1", "--branches", "--not", baseline)
	return err == nil && commits == "", err
}

func refreshCleanRepository(ctx context.Context, workspace string, repository *domain.RunnerRepository) error {
	clean, err := repositoryCanRefresh(ctx, workspace, repository)
	if err != nil || !clean {
		return err
	}
	replacement, err := os.MkdirTemp(filepath.Dir(workspace), ".agentflow-checkout-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(replacement)
	if err := cloneRepository(ctx, replacement, repository); err != nil {
		return err // The original checkout is still intact.
	}
	if clean, err = repositoryCanRefresh(ctx, workspace, repository); err != nil || !clean {
		return err
	}
	return replaceCheckoutContents(workspace, replacement)
}

// Keep the workspace directory inode: it may already be a Docker bind mount.
// Retain a recoverable old checkout until every replacement entry is in place.
func replaceCheckoutContents(workspace, replacement string) error {
	backup, err := os.MkdirTemp(filepath.Dir(workspace), ".agentflow-checkout-backup-")
	if err != nil {
		return err
	}
	move := func(from, to string) error {
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := os.Rename(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if err := move(workspace, backup); err != nil {
		if rollback := move(backup, workspace); rollback != nil {
			return fmt.Errorf("checkout refresh failed; original files retained at %s: %w", backup, errors.Join(err, rollback))
		}
		_ = os.Remove(backup)
		return err
	}
	if err := move(replacement, workspace); err != nil {
		rollback := move(workspace, replacement)
		rollback = errors.Join(rollback, move(backup, workspace))
		if rollback != nil {
			return fmt.Errorf("checkout refresh failed; original files retained at %s: %w", backup, errors.Join(err, rollback))
		}
		_ = os.Remove(backup)
		return err
	}
	return os.RemoveAll(backup)
}
