package gitwork

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const cacheLeaseName = ".loopforge-cache-v1"

func cacheLease(dir string) []byte {
	return []byte("LoopForge disposable repository cache v1\n" + filepath.Base(dir) + "\n")
}

// Only called while holding the same per-repository lock as a checkout.
func touchCacheLease(dir string) error {
	path := filepath.Join(dir, cacheLeaseName)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // Legacy cache.
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid cache lease")
	}
	now := time.Now()
	return os.Chtimes(path, now, now)
}

// CacheCandidate describes a reconstructible bare mirror, never the workspace.
type CacheCandidate struct {
	RepositoryID   string    `json:"repositoryId"`
	LastUsed       time.Time `json:"lastUsed"`
	Bytes          int64     `json:"logicalBytes"`
	AllocatedBytes int64     `json:"allocatedBytes"`
}

// PruneRepositoryCaches is limited to the per-deployment cache root selected
// by runtime. A scan takes a nonblocking lock for each candidate. There is no
// scan-to-delete window in which an active checkout can be pruned.
func PruneRepositoryCaches(ctx context.Context, root string, idle time.Duration, apply bool) ([]CacheCandidate, error) {
	return pruneRepositoryCaches(ctx, root, idle, apply, 0)
}

// PruneRepositoryCachesToTarget stops at the first whole mirror that reaches
// the requested allocation, always subject to the same lease and ownership
// checks as the periodic collector. A shortfall never relaxes the idle limit.
func PruneRepositoryCachesToTarget(ctx context.Context, root string, idle time.Duration, apply bool, target int64) ([]CacheCandidate, error) {
	if target <= 0 {
		return nil, fmt.Errorf("target allocation must be positive")
	}
	return pruneRepositoryCaches(ctx, root, idle, apply, target)
}

func pruneRepositoryCaches(ctx context.Context, root string, idle time.Duration, apply bool, target int64) ([]CacheCandidate, error) {
	if root == "" || idle < 24*time.Hour {
		return nil, fmt.Errorf("private cache root and at least 24h of inactivity required")
	}
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return nil, fmt.Errorf("cache root must be private and owned by this user")
	}
	scope, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer scope.Close()
	opened, err := scope.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("cache root changed during inspection")
	}
	entries, err := fs.ReadDir(scope.FS(), ".")
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().Add(-idle)
	type mirror struct {
		id       string
		lastUsed time.Time
	}
	var order []mirror
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, ok := strings.CutSuffix(entry.Name(), ".git")
		if !ok || !entry.IsDir() || RepositoryCachePath(root, id) != filepath.Join(root, entry.Name()) {
			continue
		}
		m := mirror{id: id}
		if target > 0 {
			// This timestamp only determines order. Re-check everything under
			// the checkout lock before we consider the cache eligible.
			lease, err := scope.Lstat(filepath.Join(entry.Name(), cacheLeaseName))
			if err != nil || !lease.Mode().IsRegular() || !lease.ModTime().Before(cutoff) {
				continue
			}
			m.lastUsed = lease.ModTime()
		}
		order = append(order, m)
	}
	if target > 0 {
		// ReadDir is sorted by name. Stable sorting gives deterministic ties.
		slices.SortStableFunc(order, func(a, b mirror) int { return a.lastUsed.Compare(b.lastUsed) })
	}
	var results []CacheCandidate
	var allocated int64
	for _, m := range order {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		candidate, err := pruneRepositoryCache(ctx, scope, info, m.id, cutoff, apply)
		if err != nil {
			return results, err
		}
		if candidate.RepositoryID != "" {
			results = append(results, candidate)
			allocated += candidate.AllocatedBytes
			if target > 0 && allocated >= target {
				break
			}
		}
	}
	return results, nil
}

func pruneRepositoryCache(ctx context.Context, scope *os.Root, parent fs.FileInfo, id string, cutoff time.Time, apply bool) (CacheCandidate, error) {
	var skip CacheCandidate
	name := id + ".git"
	// Checkouts create and keep their lock files. Do not create or unlink
	// locks in a maintenance command, including a dry run.
	lockInfo, err := scope.Lstat(name + ".lock")
	if err != nil || !lockInfo.Mode().IsRegular() {
		return skip, nil
	}
	lock, err := scope.OpenFile(name+".lock", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ELOOP) {
		return skip, nil
	}
	if err != nil {
		return skip, err
	}
	defer lock.Close()
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return skip, nil
	}
	if err != nil {
		return skip, err
	}
	info, err := scope.Lstat(name)
	if err != nil || !info.IsDir() {
		return skip, nil
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Dev != parent.Sys().(*syscall.Stat_t).Dev || int(stat.Uid) != os.Geteuid() {
		return skip, nil
	}
	cache, err := scope.OpenRoot(name)
	if err != nil {
		return skip, err
	}
	defer cache.Close()
	opened, err := cache.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return skip, nil
	}
	lease, err := cache.Lstat(cacheLeaseName)
	if err != nil || !lease.Mode().IsRegular() || !lease.ModTime().Before(cutoff) || lease.Size() != int64(len(cacheLease(name))) {
		return skip, nil
	}
	body, err := cache.ReadFile(cacheLeaseName)
	if err != nil || !bytes.Equal(body, cacheLease(name)) {
		return skip, nil
	}
	size, allocated, err := cacheContentsSize(ctx, cache.FS(), info)
	if errors.Is(err, errForeignCacheFile) {
		return skip, nil
	}
	if err != nil {
		return skip, err
	}
	bare, err := localGitOutput(ctx, "--git-dir", filepath.Join(scope.Name(), name), "config", "--local", "--bool", "--get", "core.bare")
	if err != nil || bare != "true" {
		return skip, ctx.Err()
	}
	if apply {
		current, err := scope.Lstat(name)
		if err != nil || !os.SameFile(info, current) {
			return skip, nil
		}
		if err := ctx.Err(); err != nil {
			return skip, err
		}
		if err := scope.RemoveAll(name); err != nil {
			return skip, err
		}
	}
	return CacheCandidate{RepositoryID: id, LastUsed: lease.ModTime(), Bytes: size, AllocatedBytes: allocated}, nil
}

var errForeignCacheFile = errors.New("foreign file in cache")

func cacheContentsSize(ctx context.Context, cache fs.FS, root fs.FileInfo) (int64, int64, error) {
	// Reject foreign layouts (including .git, worktrees, alternates and
	// symlinks) instead of trying to repair them or follow their targets.
	var size, allocated int64
	rootStat := root.Sys().(*syscall.Stat_t)
	err := fs.WalkDir(cache, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == "." {
			return nil
		}
		if path == "objects/info/alternates" || d.Type()&os.ModeSymlink != 0 {
			return errForeignCacheFile
		}
		if !strings.Contains(path, "/") {
			switch path {
			case "HEAD", "FETCH_HEAD", "config", "description", "packed-refs", "shallow", cacheLeaseName:
				if !d.Type().IsRegular() {
					return errForeignCacheFile
				}
			case "objects", "refs", "logs", "info", "hooks", "branches":
				if !d.IsDir() {
					return errForeignCacheFile
				}
			default:
				return errForeignCacheFile
			}
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		stat := fi.Sys().(*syscall.Stat_t)
		if stat.Dev != rootStat.Dev || stat.Uid != rootStat.Uid {
			return errForeignCacheFile
		}
		if fi.IsDir() {
			return nil
		}
		// LoopForge uses --no-local. A linked file may belong to a checkout
		// elsewhere and its blocks would not be reclaimed by removing this name.
		if !fi.Mode().IsRegular() || stat.Nlink != 1 {
			return errForeignCacheFile
		}
		size += fi.Size()
		allocated += stat.Blocks * 512
		return nil
	})
	return size, allocated, err
}
