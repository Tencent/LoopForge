package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var disposableBuildCachePaths = []string{".next/cache", "node_modules/.cache"}

// PruneRunBuildCaches takes the workspace flock when the engine has no open
// handle protecting the workspace.
func (m *Manager) PruneRunBuildCaches(ctx context.Context, runID string, checkouts []string) error {
	id := safeID(runID)
	if m.Root() == "" || id == "" {
		return nil
	}
	lockCtx, cancel := context.WithCancel(ctx)
	cancel()
	lock, err := m.acquireLock(lockCtx, id)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unlockFile(lock)
	return PruneWorkspaceBuildCaches(ctx, m.RunWorkspace(runID), checkouts)
}

// PruneWorkspaceBuildCaches runs on an idle checkout retained after a failed
// final checkpoint. It clears Script scratch and Git-ignored cache files
// only. Installed dependencies, build outputs and provider homes may still
// be needed when executing or inspecting the retained checkout.
func PruneWorkspaceBuildCaches(ctx context.Context, workspace string, checkouts []string) error {
	info, err := os.Lstat(workspace)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return err
	}
	var pruneErr error
	scratch := filepath.Join(".agentflow", scriptTemporaryRoot)
	if rejectWorkspaceSymlinks(root, scratch) == nil {
		pruneErr = removeScriptTemporaryTree(root, scratch)
	}
	dirs := append([]string{"."}, checkouts...)
	slices.Sort(dirs)
	for _, dir := range slices.Compact(dirs) {
		if ctx.Err() != nil {
			return errors.Join(pruneErr, ctx.Err())
		}
		dir = filepath.Clean(dir)
		index := filepath.Join(dir, ".git", "index")
		if !filepath.IsLocal(dir) || rejectWorkspaceSymlinks(root, index) != nil {
			continue
		}
		if info, err := root.Lstat(index); err != nil || !info.Mode().IsRegular() {
			continue
		}
		for _, cache := range disposableBuildCachePaths {
			pruneErr = errors.Join(pruneErr, pruneIgnoredBuildCacheFiles(ctx, root, dir, cache))
		}
	}
	return pruneErr
}

func pruneIgnoredBuildCacheFiles(ctx context.Context, root *os.Root, dir, cache string) error {
	cachePath := filepath.Join(dir, filepath.FromSlash(cache))
	if rejectWorkspaceSymlinks(root, cachePath) != nil {
		return nil
	}
	info, err := root.Lstat(cachePath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return err
	}
	cacheRoot, err := root.OpenRoot(cachePath)
	if err != nil {
		return err
	}
	defer cacheRoot.Close()
	opened, err := cacheRoot.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return err
	}
	repoPath := filepath.Join(root.Name(), dir)
	// Record committed paths as well as index entries. A staged deletion
	// can make the surviving file eligible for ls-files --others.
	tracked := &checkpointLimitedBuffer{limit: checkpointGitOutputMaxBytes}
	head := workspaceIndexCommand(ctx, repoPath, "ls-tree", "-rz", "--name-only", "HEAD", "--", cache)
	head.Env = append(head.Env, "GIT_NO_LAZY_FETCH=1")
	head.Stdout = tracked
	if err := head.Run(); err != nil || tracked.overflow {
		return nil
	}
	inHead := strings.Split(tracked.buf.String(), "\x00")
	slices.Sort(inHead)
	ignored := &checkpointLimitedBuffer{limit: checkpointGitOutputMaxBytes}
	cmd := workspaceIndexCommand(ctx, repoPath,
		"-c", "core.excludesFile="+os.DevNull, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--", cache)
	cmd.Stdout = ignored
	if err := cmd.Run(); err != nil || ignored.overflow {
		return nil
	}
	var pruneErr error
	for path := range strings.SplitSeq(ignored.buf.String(), "\x00") {
		if ctx.Err() != nil {
			return errors.Join(pruneErr, ctx.Err())
		}
		subpath, underCache := strings.CutPrefix(path, cache+"/")
		rel := filepath.FromSlash(subpath)
		// ls-files represents nested repositories with a trailing slash.
		// Work on individual regular files, and never remove a directory.
		if !underCache || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel ||
			checkpointPathHasComponent(path, []string{".git", ".agentflow"}) {
			continue
		}
		if _, committed := slices.BinarySearch(inHead, path); committed {
			continue
		}
		if rejectWorkspaceSymlinks(cacheRoot, rel) != nil {
			continue
		}
		if info, err := cacheRoot.Lstat(rel); err == nil && info.Mode().IsRegular() {
			if err := cacheRoot.Remove(rel); err != nil && !os.IsNotExist(err) && pruneErr == nil {
				pruneErr = err
			}
		}
	}
	return pruneErr
}
