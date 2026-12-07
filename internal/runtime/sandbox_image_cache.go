package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"agentflow/internal/domain"
)

const (
	legacyDockerImagePrefix = "agentflow-img-"
	dockerImageCachePrefix  = "agentflow-cache-"
	runnerDockerImagePrefix = dockerImageCachePrefix + "runner-"
)

// A platform owns a namespace on its Docker daemon. Runner sandboxes use the
// zero value, whose tags are outside every platform's reclamation scope.
// Platform processes sharing a daemon and namespace must share the workspace
// filesystem and its locks.
type dockerImageCache struct {
	prefix  string
	lockDir string
}

func newDockerImageCache(root, database string) dockerImageCache {
	if strings.TrimSpace(root) == "" {
		return dockerImageCache{}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return dockerImageCache{}
	}
	namespace := sha256.Sum256([]byte(root + "\x00" + database))
	return dockerImageCache{
		prefix:  dockerImageCachePrefix + hex.EncodeToString(namespace[:8]) + "-",
		lockDir: filepath.Join(root, sandboxLockDir, "images"),
	}
}

func (c dockerImageCache) imagePrefix() string {
	if c.prefix != "" {
		return c.prefix
	}
	return runnerDockerImagePrefix
}

func dockerImageDigest(dockerfile domain.DockerfileDefinition) string {
	sum := sha256.Sum256(dockerImageCacheKey(dockerfile))
	return hex.EncodeToString(sum[:8])
}

func dockerImageCacheKey(dockerfile domain.DockerfileDefinition) []byte {
	var b strings.Builder
	b.WriteString(dockerfile.Content)
	b.WriteByte(0)
	names := make([]string, 0, len(dockerfile.Files))
	for name := range dockerfile.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		b.WriteString(name)
		b.WriteByte(0)
		b.WriteString(dockerfile.Files[name])
		b.WriteByte(0)
	}
	return []byte(b.String())
}

// acquire protects the tag from reclamation until the caller creates its
// container. Other users of the same image can hold this protection in parallel.
func (c dockerImageCache) acquire(ctx context.Context, workspace string, dockerfile domain.DockerfileDefinition) (string, func(), error) {
	if image := isolatedRuntimeImage(dockerfile); image != "" {
		if !dockerImageExists(ctx, image) {
			return "", nil, fmt.Errorf("isolated runtime image %q is not available in the sandbox Docker daemon", image)
		}
		return image, func() {}, nil
	}
	dockerfile = effectiveIsolatedDockerfile(dockerfile)
	digest := dockerImageDigest(dockerfile)
	image := c.imagePrefix() + digest
	release, err := c.retain(ctx, image)
	if err != nil {
		return "", nil, err
	}
	if err := ensureDockerImage(ctx, workspace, dockerfile, image, legacyDockerImagePrefix+digest); err != nil {
		release()
		return "", nil, err
	}
	return image, release, nil
}

func (c dockerImageCache) isCached(ctx context.Context, dockerfile domain.DockerfileDefinition) bool {
	if strings.TrimSpace(dockerfile.Content) == "" {
		return false
	}
	if image := isolatedRuntimeImage(dockerfile); image != "" {
		return dockerImageExists(ctx, image)
	}
	digest := dockerImageDigest(effectiveIsolatedDockerfile(dockerfile))
	return dockerImageExists(ctx, c.imagePrefix()+digest) || dockerImageExists(ctx, legacyDockerImagePrefix+digest)
}

func (c dockerImageCache) openLock(image string) (*os.File, error) {
	if err := os.MkdirAll(c.lockDir, 0o700); err != nil {
		return nil, fmt.Errorf("create image lock directory: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(c.lockDir, image+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock for Docker image %s: %w", image, err)
	}
	return f, nil
}

func (c dockerImageCache) retain(ctx context.Context, image string) (func(), error) {
	if !c.owns(image) {
		return func() {}, nil
	}
	f, err := c.openLock(image)
	if err != nil {
		return nil, err
	}
	if err := flock(ctx, f, syscall.LOCK_SH); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = unlockFile(f) }, nil
}

func (c dockerImageCache) owns(image string) bool {
	if c.prefix == "" {
		return false
	}
	digest, ok := strings.CutPrefix(image, c.prefix)
	if !ok || len(digest) != 16 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func (c dockerImageCache) reclaim(ctx context.Context, keep map[string]struct{}) (int, error) {
	out, err := exec.CommandContext(ctx, "docker", "images", "--format", "{{.Repository}}", "--filter", "reference="+c.prefix+"*:latest").Output()
	if err != nil {
		return 0, fmt.Errorf("docker images for %s: %w", c.prefix, err)
	}
	seen := make(map[string]struct{})
	removed := 0
	var failures []error
	for _, image := range strings.Fields(string(out)) {
		if !c.owns(image) {
			continue
		}
		if _, ok := keep[image]; ok {
			continue
		}
		if _, ok := seen[image]; ok {
			continue
		}
		seen[image] = struct{}{}
		deleted, err := c.removeUnused(ctx, image)
		if err != nil {
			failures = append(failures, err)
			if ctx.Err() != nil {
				break
			}
		}
		if deleted {
			removed++
		}
	}
	return removed, errors.Join(failures...)
}

func (c dockerImageCache) removeUnused(ctx context.Context, image string) (bool, error) {
	f, err := c.openLock(image)
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Check after acquiring the lock: an in-flight sandbox may have created a
	// container since the sweep listed the tags. The ancestor filter resolves
	// image IDs too, even if a container was created from a different tag.
	out, err := exec.CommandContext(ctx, "docker", "ps", "-aq", "--filter", "ancestor="+image).Output()
	if err != nil {
		return false, fmt.Errorf("docker ps for %s: %w", image, err)
	}
	if strings.TrimSpace(string(out)) != "" {
		return false, nil
	}
	out, err = exec.CommandContext(ctx, "docker", "rmi", image).CombinedOutput()
	if err != nil {
		if strings.Contains(strings.ToLower(string(out)), "no such image") {
			return false, nil
		}
		return false, fmt.Errorf("docker rmi %s: %w: %s", image, err, strings.TrimSpace(string(out)))
	}
	return true, nil
}
