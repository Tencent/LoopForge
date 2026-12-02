package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
)

const (
	dependencyCacheDirectory = ".loopforge-dependency-cache"
	dependencyCacheMount     = "/loopforge-dependency-cache"
	dependencyCacheMaxAge    = 7 * 24 * time.Hour
)

var packageCacheEnvironment = map[string]string{
	"NPM_CONFIG_CACHE":     dependencyCacheMount + "/npm",
	"npm_config_store_dir": dependencyCacheMount + "/pnpm",
	// Preserve the project's cacheFolder and enableGlobalCache settings.
	"YARN_GLOBAL_FOLDER": dependencyCacheMount + "/yarn",
	"PIP_CACHE_DIR":      dependencyCacheMount + "/pip",
	"GOMODCACHE":         dependencyCacheMount + "/go-modules",
}

func (s *dockerSandbox) dependencyCacheDirectory(ctx context.Context, image string) string {
	root := s.requirements.dependencyCacheRoot
	if root == "" || !s.profile.DependencyCache || !s.profile.SupportsDependencyCache() || s.limits.storageBytes > 0 {
		return ""
	}
	if !usesLocalDependencyCacheDaemon(ctx) {
		return ""
	}
	// The cache mount is writable by the existing sandbox user. Never chmod
	// it to grant an explicitly different image user access.
	output, err := exec.CommandContext(ctx, "docker", "image", "inspect", "--format", "{{.Id}}|{{.Config.User}}", image).Output()
	if err != nil {
		return ""
	}
	imageID, user, valid := strings.Cut(strings.TrimSpace(string(output)), "|")
	if !valid || strings.TrimSpace(imageID) == "" || !dependencyCacheImageUser(user, os.Geteuid()) {
		return ""
	}
	path, err := prepareDependencyCache(root, imageID, s.profile)
	if err != nil {
		return ""
	}
	return path
}

func usesLocalDependencyCacheDaemon(ctx context.Context) bool {
	if host := strings.TrimSpace(os.Getenv("DOCKER_HOST")); host != "" && strings.TrimSpace(os.Getenv("DOCKER_CONTEXT")) == "" {
		return strings.HasPrefix(host, "unix://")
	}
	out, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "unix://")
}

func dependencyCacheImageUser(configured string, uid int) bool {
	user, _, _ := strings.Cut(strings.TrimSpace(configured), ":")
	// Default/root images are run as the service UID on a non-root host.
	return user == "" || user == "root" || user == "0" || user == fmt.Sprint(uid)
}

func dependencyCachePath(root, image string, profile domain.SandboxProfile) (string, error) {
	raw, err := json.Marshal(profile)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(append([]byte(image+"\x00"), raw...))
	path := filepath.Join(root, fmt.Sprintf("%x", hash[:16]))
	if !filepath.IsAbs(path) || strings.ContainsAny(path, ",\r\n") {
		return "", fmt.Errorf("unsupported dependency cache mount path")
	}
	return path, nil
}

func prepareDependencyCache(root, image string, profile domain.SandboxProfile) (string, error) {
	path, err := dependencyCachePath(root, image, profile)
	if err != nil {
		return "", err
	}
	for _, dir := range []string{filepath.Dir(root), root, path} {
		if err := makePrivateDependencyCacheDirectory(dir); err != nil {
			return "", err
		}
	}
	if err := touchDependencyCacheRoot(root); err != nil {
		return "", err
	}
	return path, nil
}

func touchDependencyCacheRoot(root string) error {
	parent, err := os.Lstat(filepath.Dir(root))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !privateDependencyCacheDirectory(parent) {
		return fmt.Errorf("dependency cache root must be private and service-owned")
	}
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !privateDependencyCacheDirectory(info) {
		return fmt.Errorf("dependency cache must be a private, service-owned directory")
	}
	now := time.Now()
	return os.Chtimes(root, now, now)
}

func makePrivateDependencyCacheDirectory(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !privateDependencyCacheDirectory(info) {
		return fmt.Errorf("dependency cache must be a private, service-owned directory")
	}
	return nil
}

func privateDependencyCacheDirectory(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.IsDir() && info.Mode().Perm() == 0700
}

func (s *dockerSandbox) matchesDependencyCacheMount(source, image string) bool {
	root := s.requirements.dependencyCacheRoot
	if source == "" || image == "" || root == "" || !s.profile.DependencyCache ||
		!s.profile.SupportsDependencyCache() || s.limits.storageBytes > 0 {
		return false
	}
	path, err := dependencyCachePath(root, image, s.profile)
	return err == nil && dockerBindMatchesWorkspace(source, path)
}

func (s *dockerSandbox) probeDependencyCache(ctx context.Context) bool {
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return exec.CommandContext(checkCtx, "docker", "exec", s.name, "sh", "-c",
		"test -d \"$1\" && test -w \"$1\" && test -x \"$1\"", "cache", dependencyCacheMount).Run() == nil
}

func (s *dockerSandbox) dependencyCacheEnvironment() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dependencyCacheReady {
		return nil
	}
	return packageCacheEnvironment
}

func (m *Manager) dependencyCacheRoot(workspace string) string {
	return filepath.Join(m.root, dependencyCacheDirectory, workspace)
}

func (m *Manager) DiscardRunDependencyCache(runID string) error {
	id := safeID(runID)
	if m == nil || strings.TrimSpace(m.root) == "" || id == "" {
		return nil
	}
	path := m.dependencyCacheRoot(id)
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lock, err := m.acquireLock(ctx, id)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unlockFile(lock)
	return removeDependencyCacheRoot(path)
}

func removeDependencyCacheRoot(path string) error {
	info, err := os.Lstat(filepath.Dir(path))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !privateDependencyCacheDirectory(info) {
		return fmt.Errorf("invalid dependency cache directory")
	}
	return RemoveWorkspaceTree(path)
}

// ReclaimDependencyCaches drops abandoned downloads as a fallback when a
// workspace never receives normal final cleanup. Busy and live runs keep them.
func (m *Manager) ReclaimDependencyCaches(liveRunIDs []string, now time.Time) error {
	if m == nil || strings.TrimSpace(m.root) == "" {
		return nil
	}
	cacheRoot := filepath.Join(m.root, dependencyCacheDirectory)
	rootInfo, err := os.Lstat(cacheRoot)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !privateDependencyCacheDirectory(rootInfo) {
		return fmt.Errorf("invalid dependency cache directory")
	}
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		return err
	}
	keep := make(map[string]bool, len(liveRunIDs))
	for _, id := range liveRunIDs {
		keep[safeID(id)] = true
	}
	var sweepErr error
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.IsDir() || keep[entry.Name()] || now.Sub(info.ModTime()) < dependencyCacheMaxAge {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		lock, err := m.acquireLock(ctx, entry.Name())
		if err != nil {
			continue
		}
		path := filepath.Join(cacheRoot, entry.Name())
		info, err = os.Lstat(path)
		if err == nil && info.IsDir() && now.Sub(info.ModTime()) >= dependencyCacheMaxAge {
			sweepErr = errors.Join(sweepErr, removeDependencyCacheRoot(path))
		}
		_ = unlockFile(lock)
	}
	return sweepErr
}
