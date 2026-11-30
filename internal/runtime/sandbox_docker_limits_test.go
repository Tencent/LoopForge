package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestDockerSandboxResourceLimitConfig(t *testing.T) {
	const prefix = dockerSandboxLimitPrefix
	t.Setenv(prefix+"CPU_MILLICORES", "1250")
	t.Setenv(prefix+"MEMORY_MIB", "64")
	t.Setenv(prefix+"PIDS", "0")
	t.Setenv(prefix+"STORAGE_MIB", "2048")
	profile := domain.SandboxProfile{Driver: domain.SandboxDriverDocker}
	limits, err := readDockerSandboxLimits(profile)
	if err != nil || limits != (dockerSandboxLimits{cpuMillicores: 1250, memoryBytes: 64 << 20, storageBytes: 2048 << 20}) {
		t.Fatalf("limits = %+v, err = %v", limits, err)
	}
	if args := strings.Join(limits.createArgs(false), " "); !strings.HasPrefix(args, "--cpus 1.250 --memory 67108864 --storage-opt size=2147483648 --label ") {
		t.Fatalf("Docker flags = %s", args)
	}
	want := &dockerWorkspaceInspection{
		limitsLabel: limits.labelValue(false),
		limits:      dockerHostLimits{NanoCPUs: 1_250_000_000, Memory: 64 << 20, StorageOpt: map[string]string{"size": "2147483648"}},
	}
	if !limits.matches(want) || (dockerSandboxLimits{}).matches(want) {
		t.Fatal("Docker policy change should replace the old container")
	}
	want.limits.StorageOpt = nil
	if limits.matches(want) {
		t.Fatal("accepted a missing quota without a recorded fallback")
	}
	want.limitsLabel = limits.labelValue(true)
	if !limits.matches(want) {
		t.Fatal("an unsupported quota should allow reuse")
	}
	want.limits.Memory = 0
	if limits.matches(want) {
		t.Fatal("accepted a container without the requested memory constraint")
	}
	requested := profile
	requested.CPUMillicores = 750
	requested.MemoryMiB = 128
	requested.StorageMiB = 1024
	limits, err = readDockerSandboxLimits(requested)
	if err != nil || limits != (dockerSandboxLimits{cpuMillicores: 750, memoryBytes: 64 << 20, storageBytes: 1024 << 20}) {
		t.Fatalf("lower profile or machine limits = %+v, err = %v", limits, err)
	}
	for _, tc := range []struct{ key, value string }{
		{"CPU_MILLICORES", "9"},
		{"MEMORY_MIB", "5"},
		{"MEMORY_MIB", "8796093022208"},
		{"PIDS", "-1"},
		{"PIDS", "1.5"},
		{"STORAGE_MIB", "-1"},
		{"STORAGE_MIB", "8796093022208"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(prefix+tc.key, tc.value)
			if _, err := readDockerSandboxLimits(profile); err == nil || !strings.Contains(err.Error(), prefix+tc.key) {
				t.Fatalf("invalid limit accepted, err = %v", err)
			}
		})
	}
}

func TestDockerSandboxStorageQuotaCreation(t *testing.T) {
	for _, tc := range []struct {
		name, status, createError string
		wantQuotaAttempts         int
		wantFallback, wantError   bool
	}{
		{name: "supported", status: `[["Backing Filesystem","xfs"]]`, wantQuotaAttempts: 1},
		{
			name: "no project quota", status: `[["Backing Filesystem","xfs"]]`, wantQuotaAttempts: 1, wantFallback: true,
			createError: "Error response from daemon: --storage-opt is supported only for overlay over xfs with 'pquota' mount option",
		},
		{
			name: "no driver support", status: `null`, wantQuotaAttempts: 1, wantFallback: true,
			createError: "Error response from daemon: --storage-opt is not supported",
		},
		{name: "snapshotter", status: `[["driver-type","io.containerd.snapshotter.v1"]]`, wantFallback: true},
		{
			name: "creation error", status: `[["Backing Filesystem","xfs"]]`, wantQuotaAttempts: 1, wantError: true,
			createError: "Error response from daemon: no space left on device",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			callsFile := filepath.Join(bin, "calls")
			const script = `#!/bin/sh
case "$1" in
  info) printf '%s\n' "$QUOTA_DRIVER_STATUS" ;;
  create)
    printf '%s\n' "$*" >> "$QUOTA_DOCKER_CALLS"
    case "$*" in
      *" --storage-opt "*) if [ -n "$QUOTA_CREATE_ERROR" ]; then
        printf '%s\n' "$QUOTA_CREATE_ERROR" >&2
        exit 1
      fi ;;
    esac ;;
  *) exit 1 ;;
esac
`
			if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("QUOTA_DOCKER_CALLS", callsFile)
			t.Setenv("QUOTA_DRIVER_STATUS", tc.status)
			t.Setenv("QUOTA_CREATE_ERROR", tc.createError)

			limits := dockerSandboxLimits{cpuMillicores: 750, memoryBytes: 64 << 20, pids: 32, storageBytes: 16 << 20}
			skipStorage, err := limits.skipStorageQuota(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			err = limits.createContainer(t.Context(), "quota-test", []string{"test-image", "true"}, skipStorage)
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), tc.createError) {
					t.Fatalf("creation error = %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(callsFile)
			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSpace(string(data)), "\n")
			wantCalls := tc.wantQuotaAttempts
			if tc.wantFallback {
				wantCalls++
			}
			if len(calls) != wantCalls || strings.Count(string(data), "--storage-opt size=16777216") != tc.wantQuotaAttempts {
				t.Fatalf("unexpected Docker create attempts: %q", calls)
			}
			finalCall := calls[len(calls)-1]
			if !strings.Contains(finalCall, "--cpus 0.750 --memory 67108864 --pids-limit 32") ||
				!strings.Contains(finalCall, "--label "+dockerSandboxLimitsLabel+"="+limits.labelValue(tc.wantFallback)+" ") {
				t.Fatalf("unexpected Docker limits: %s", finalCall)
			}
		})
	}
}

func TestDockerPIDLimitFailureDoesNotInvalidateWorkspace(t *testing.T) {
	stderr := "OCI runtime exec failed: unable to start container process: resource temporarily unavailable"
	if isDockerCwdUnsafe(stderr, errors.New("exit status 126")) {
		t.Fatal("PID limit failure was treated as an invalid workspace mount")
	}
}

func TestDockerSandboxResourceLimitsOnLiveDaemon(t *testing.T) {
	if os.Getenv("AGENTFLOW_SANDBOX_SMOKE") != "1" {
		t.Skip("set AGENTFLOW_SANDBOX_SMOKE=1 for live Docker sandbox verification")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	version, err := exec.CommandContext(ctx, "docker", "info", "--format", "{{.CgroupVersion}}").Output()
	if err != nil || strings.TrimSpace(string(version)) != "2" {
		t.Skip("Docker with cgroup v2 is required")
	}
	const image = "alpine:3.20"
	if !dockerImageExists(ctx, image) {
		t.Skip("load alpine:3.20 in the local Docker daemon")
	}
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", image)
	// Docker VMs can mount the checkout even when the system temp directory is private.
	root, err := os.MkdirTemp(".", ".sandbox-limits-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	workspace, err := filepath.Abs(filepath.Join(root, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_DOCKER_NETWORK", "")
	id := fmt.Sprintf("test-limits-%d", time.Now().UnixNano())
	name := dockerContainerName(id)
	t.Cleanup(func() { _ = removeDockerContainer(context.Background(), name) })
	profile := domain.SandboxProfile{Driver: domain.SandboxDriverDocker}
	resources := SandboxResources{Dockerfile: domain.DockerfileDefinition{Content: IsolatedDockerfile}}
	open := func(profile domain.SandboxProfile) Sandbox {
		t.Helper()
		sandbox, err := OpenRemoteSandbox(ctx, id, workspace, profile, SandboxRequirements{}, resources)
		if err != nil {
			t.Fatal(err)
		}
		return sandbox
	}
	execute := func(sandbox Sandbox, args ...string) string {
		t.Helper()
		output, err := sandbox.Exec(ctx, CommandSpec{Argv: args}, nil)
		if err != nil {
			t.Fatalf("sandbox Exec: %v %s", err, output)
		}
		return output
	}
	containerID := func() string {
		t.Helper()
		output, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.Id}}", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(output)
	}
	t.Setenv(dockerSandboxLimitPrefix+"CPU_MILLICORES", "")
	t.Setenv(dockerSandboxLimitPrefix+"MEMORY_MIB", "")
	t.Setenv(dockerSandboxLimitPrefix+"PIDS", "")
	t.Setenv(dockerSandboxLimitPrefix+"STORAGE_MIB", "")
	execute(open(profile), "sh", "-c", "touch /workspace/checkout")
	original := containerID()
	t.Setenv(dockerSandboxLimitPrefix+"CPU_MILLICORES", "500")
	t.Setenv(dockerSandboxLimitPrefix+"PIDS", "32")
	limited := profile
	limited.CPUMillicores, limited.MemoryMiB = 250, 64
	limited.StorageMiB = 16
	output := execute(open(limited), "cat", "/sys/fs/cgroup/cpu.max", "/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/pids.max")
	if output != "25000 100000\n67108864\n32\n" || containerID() == original {
		t.Fatalf("capped container limits = %q", output)
	}
	capped := containerID()
	inspection, err := inspectDockerWorkspace(ctx, name)
	if err != nil || inspection == nil {
		t.Fatalf("inspect capped sandbox: %+v, %v", inspection, err)
	}
	probe := open(limited)
	const writeFile = `dd if=/dev/zero of=/tmp/loopforge-quota-probe bs=1048576 count=24; result=$?; rm -f /tmp/loopforge-quota-probe; exit "$result"`
	output, err = probe.Exec(ctx, CommandSpec{Argv: []string{"sh", "-c", writeFile}}, nil)
	if size := inspection.limits.StorageOpt["size"]; size != "" {
		quotaExceeded := strings.Contains(output, "Disk quota exceeded") || strings.Contains(output, "No space left on device")
		if size != "16777216" || err == nil || !quotaExceeded {
			t.Fatalf("expected a 16 MiB disk quota: size=%s, output=%q, err=%v", size, output, err)
		}
		t.Logf("Docker rejected an oversized write with the %s-byte quota applied", size)
	} else if err != nil {
		t.Fatalf("Docker without quota support could not write: %q, %v", output, err)
	}
	execute(open(limited), "test", "-f", "/workspace/checkout")
	if containerID() != capped {
		t.Fatal("reopening the sandbox with identical limits replaced the container")
	}
	t.Setenv(dockerSandboxLimitPrefix+"CPU_MILLICORES", "0")
	t.Setenv(dockerSandboxLimitPrefix+"PIDS", "0")
	execute(open(profile), "test", "-f", "/workspace/checkout")
	if containerID() == capped {
		t.Fatal("clearing the configured limits retained the capped container")
	}
}
