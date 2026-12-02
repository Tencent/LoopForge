package runtime

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var ErrDockerSandboxCapacity = errors.New("Docker 沙箱数量已达到执行机器上限，请等待其他运行结束或释放空闲工作区后重试，也可调整 AGENTFLOW_DOCKER_SANDBOX_MAX_COUNT")

// lockDockerSandboxCapacity serializes container allocation across processes
// sharing one Docker daemon and lock directory. Running commands hold no lock.
func lockDockerSandboxCapacity(ctx context.Context) (int64, *os.File, error) {
	limit, err := readDockerSandboxLimit("MAX_COUNT", 1, math.MaxInt32)
	if err != nil || limit == 0 {
		return 0, nil, err
	}
	dir := strings.TrimSpace(os.Getenv("AGENTFLOW_DOCKER_SANDBOX_LOCK_DIR"))
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "loopforge-docker")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "loopforge-docker-capacity.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return 0, nil, err
	}
	if err := flockExclusive(ctx, lock); err != nil {
		_ = lock.Close()
		return 0, nil, err
	}
	return limit, lock, nil
}

func (s *dockerSandbox) createWorkspaceContainer(ctx context.Context, args []string, cachePath string, skipStorage, replacing bool) (string, error) {
	limit, lock, err := lockDockerSandboxCapacity(ctx)
	if err != nil {
		return "", err
	}
	defer unlockFile(lock)
	// A replacement frees its old slot while the allocation lock is held.
	if replacing {
		if err := removeDockerWorkspaceContainers(ctx, s.name); err != nil {
			return "", err
		}
	}
	if err := checkDockerSandboxCapacity(ctx, limit); err != nil {
		return "", err
	}
	createArgs := args
	if cachePath != "" {
		createArgs = append([]string{"--mount", "type=bind,src=" + cachePath + ",dst=" + dependencyCacheMount}, args...)
	}
	if err := s.limits.createContainer(ctx, s.name, createArgs, skipStorage); err != nil {
		if cachePath == "" || ctx.Err() != nil {
			return "", err
		}
		// The optional cache bind can fail when the daemon has a different
		// file system. Retry with only the workspace's required mounts.
		return "", s.limits.createContainer(ctx, s.name, args, skipStorage)
	}
	return cachePath, nil
}

func checkDockerSandboxCapacity(ctx context.Context, limit int64) error {
	if limit == 0 {
		return nil
	}
	// Stopped containers hold no CPU or memory. Created ones are reservations
	// made under the allocation lock and must still count.
	ids, err := exec.CommandContext(ctx, "docker", "ps", "-aq", "--filter", "name=^/"+dockerSandboxPrefix,
		"--filter", "status=created", "--filter", "status=running", "--filter", "status=restarting", "--filter", "status=paused").Output()
	if err != nil {
		return fmt.Errorf("count Docker sandboxes: %w", err)
	}
	// Both workspace and isolated gate sandboxes mount /workspace. Inspect
	// the bind so versions predating the resource-limit label count as well.
	mounts, err := collectDockerSandboxMounts(ctx, strings.Fields(string(ids)))
	if err != nil {
		return err
	}
	var count int64
	for _, line := range strings.Split(string(mounts), "\n") {
		if _, source, ok := strings.Cut(line, "\t"); ok && strings.TrimSpace(source) != "" {
			count++
		}
	}
	if count >= limit {
		return fmt.Errorf("%w（上限 %d）", ErrDockerSandboxCapacity, limit)
	}
	return nil
}

// A gated command reserves its own container before attaching to it, keeping
// the allocation lock independent of the duration of the command.
func prepareLimitedDockerGate(ctx context.Context, name string, args []string, stdin bool) ([]string, error) {
	limit, lock, err := lockDockerSandboxCapacity(ctx)
	if err != nil || limit == 0 {
		return args, err
	}
	defer unlockFile(lock)
	if err := checkDockerSandboxCapacity(ctx, limit); err != nil {
		return nil, err
	}
	args[0] = "create"
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("create isolated Docker gate: %w: %s", err, strings.TrimSpace(string(out)))
	}
	start := []string{"start", "-a"}
	if stdin {
		start = append(start, "-i")
	}
	return append(start, name), nil
}
