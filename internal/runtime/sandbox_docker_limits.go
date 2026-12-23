package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

const (
	dockerSandboxLimitPrefix = "AGENTFLOW_DOCKER_SANDBOX_"
	dockerSandboxLimitsLabel = "agentflow.sandbox-limits"
)

// Docker limits combine profile settings with caps set by the execution
// machine. Command environment values cannot change the container limits.
type dockerSandboxLimits struct {
	cpuMillicores int64
	memoryBytes   int64
	pids          int64
	storageBytes  int64
}

type dockerHostLimits struct {
	NanoCPUs   int64 `json:"NanoCpus"`
	Memory     int64
	PidsLimit  int64
	StorageOpt map[string]string
}

func (l dockerSandboxLimits) storageSize() string {
	return strconv.FormatInt(l.storageBytes, 10)
}

func (l dockerSandboxLimits) labelValue(skipStorage bool) string {
	if l == (dockerSandboxLimits{}) {
		return ""
	}
	label := fmt.Sprintf("%d/%d/%d", l.cpuMillicores, l.memoryBytes, l.pids)
	if l.storageBytes != 0 {
		label += "/" + l.storageSize()
		if skipStorage {
			label += "/unsupported"
		}
	}
	return label
}

func dockerCPUValue(millicores int64) string {
	return fmt.Sprintf("%d.%03d", millicores/1000, millicores%1000)
}

func (l dockerSandboxLimits) createArgs(skipStorage bool) []string {
	var args []string
	if l.cpuMillicores != 0 {
		args = append(args, "--cpus", dockerCPUValue(l.cpuMillicores))
	}
	if l.memoryBytes != 0 {
		args = append(args, "--memory", strconv.FormatInt(l.memoryBytes, 10))
	}
	if l.pids != 0 {
		args = append(args, "--pids-limit", strconv.FormatInt(l.pids, 10))
	}
	if l.storageBytes != 0 && !skipStorage {
		args = append(args, "--storage-opt", "size="+l.storageSize())
	}
	// Override any label inherited from the image, including for an empty policy.
	return append(args, "--label", dockerSandboxLimitsLabel+"="+l.labelValue(skipStorage))
}

func (l dockerSandboxLimits) matches(metadata *dockerWorkspaceInspection) bool {
	if metadata == nil {
		return false
	}
	storageSize := metadata.limits.StorageOpt["size"]
	// The label records a deliberate fallback so the sandbox can be reused.
	return metadata.limitsLabel == l.labelValue(storageSize == "") &&
		(l.cpuMillicores == 0 || metadata.limits.NanoCPUs == l.cpuMillicores*1_000_000) &&
		(l.memoryBytes == 0 || metadata.limits.Memory == l.memoryBytes) &&
		(l.pids == 0 || metadata.limits.PidsLimit == l.pids) &&
		(l.storageBytes == 0 || storageSize == "" || storageSize == l.storageSize())
}

func (l dockerSandboxLimits) skipStorageQuota(ctx context.Context) (bool, error) {
	if l.storageBytes == 0 {
		return false, nil
	}
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "docker", "info", "--format", "{{json .DriverStatus}}")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("inspect Docker storage driver: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var status [][2]string
	if err := json.Unmarshal(out, &status); err != nil {
		return false, fmt.Errorf("decode Docker storage driver status: %w", err)
	}
	// Docker's containerd image store accepts the option in HostConfig but
	// does not use it when preparing a writable snapshot.
	return slices.Contains(status, [2]string{"driver-type", "io.containerd.snapshotter.v1"}), nil
}

func (l dockerSandboxLimits) createContainer(ctx context.Context, name string, args []string, skipStorage bool) error {
	create := func(skip bool) ([]byte, error) {
		createArgs := append([]string{"create", "--name", name}, l.createArgs(skip)...)
		return exec.CommandContext(ctx, "docker", append(createArgs, args...)...).CombinedOutput()
	}
	if skipStorage {
		log.Printf("Docker sandbox %s: storage quota skipped because the containerd image store ignores storage options", name)
	}
	out, err := create(skipStorage)
	if err != nil && l.storageBytes != 0 && !skipStorage && dockerStorageQuotaUnsupported(string(out)) {
		log.Printf("Docker sandbox %s: storage quota skipped: %s", name, strings.TrimSpace(string(out)))
		out, err = create(true)
	}
	if err != nil {
		return fmt.Errorf("docker create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func dockerStorageQuotaUnsupported(output string) bool {
	msg := strings.ToLower(output)
	return strings.Contains(msg, "--storage-opt is supported only for overlay") ||
		strings.Contains(msg, "--storage-opt is not supported") ||
		strings.Contains(msg, "filesystem does not support or has not enabled quotas") ||
		strings.Contains(msg, "filesystem does not support, or has not enabled quotas") ||
		(strings.Contains(msg, "failed to enable btrfs quota") && strings.Contains(msg, "operation not supported"))
}

func readDockerSandboxLimits(profile domain.SandboxProfile) (dockerSandboxLimits, error) {
	if err := profile.ValidateResourceLimits(); err != nil {
		return dockerSandboxLimits{}, err
	}
	cpu, err := readDockerSandboxLimit("CPU_MILLICORES", domain.DockerSandboxMinCPUMillicores, domain.DockerSandboxMaxCPUMillicores)
	if err != nil {
		return dockerSandboxLimits{}, err
	}
	memory, err := readDockerSandboxLimit("MEMORY_MIB", domain.DockerSandboxMinMemoryMiB, domain.DockerSandboxMaxMemoryMiB)
	if err != nil {
		return dockerSandboxLimits{}, err
	}
	pids, err := readDockerSandboxLimit("PIDS", 1, math.MaxInt32)
	if err != nil {
		return dockerSandboxLimits{}, err
	}
	storage, err := readDockerSandboxLimit("STORAGE_MIB", 1, domain.DockerSandboxMaxStorageMiB)
	if err != nil {
		return dockerSandboxLimits{}, err
	}
	return dockerSandboxLimits{
		cpuMillicores: lowerDockerLimit(cpu, profile.CPUMillicores),
		memoryBytes:   lowerDockerLimit(memory, profile.MemoryMiB) << 20,
		pids:          pids,
		storageBytes:  lowerDockerLimit(storage, profile.StorageMiB) << 20,
	}, nil
}

func lowerDockerLimit(host, profile int64) int64 {
	switch {
	case host == 0:
		return profile
	case profile == 0:
		return host
	default:
		return min(host, profile)
	}
}

func readDockerSandboxLimit(key string, min, max int64) (int64, error) {
	return readDockerLimit(dockerSandboxLimitPrefix+key, min, max)
}

func readDockerLimit(name string, min, max int64) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value != 0 && (value < min || value > max) {
		return 0, fmt.Errorf("%s must be 0 or an integer between %d and %d", name, min, max)
	}
	return value, nil
}
