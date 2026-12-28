package domain

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ValidateSandboxBuildContext checks the build context entries of an embedded
// Dockerfile (Q18): every path must be a legal relative path, the root
// Dockerfile cannot be overwritten (the embedded content is the only recipe)
// and two entries that normalize to the same path are a conflict. Callers
// validate before writing, so a mixed invalid batch never partially lands.
func ValidateSandboxBuildContext(files map[string]string) error {
	normalized := make(map[string]string, len(files))
	for name := range files {
		if err := ValidateRelativeFilePath(name); err != nil {
			return err
		}
		clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(name)))
		if clean == "Dockerfile" {
			// Linux 构建区分大小写：只有同名条目会覆盖内嵌配方。
			return fmt.Errorf("构建上下文不能包含根目录 Dockerfile，请把内容写入 Dockerfile 正文")
		}
		if previous, conflict := normalized[clean]; conflict {
			return fmt.Errorf("构建上下文路径规范化后重复：%s 与 %s", previous, name)
		}
		normalized[clean] = name
	}
	return nil
}

// SandboxDriverKey normalizes a driver value for comparisons: the legacy
// seatbelt / bwrap / local values read as native. Callers compare drivers
// through this mapping instead of repeating it.
func SandboxDriverKey(driver string) string {
	switch strings.TrimSpace(driver) {
	case SandboxDriverSeatbelt, SandboxDriverBwrap, SandboxDriverLocal:
		return SandboxDriverNative
	default:
		return strings.TrimSpace(driver)
	}
}

// SwitchSandboxProfile transitions a sandbox profile between drivers and
// returns the profile ready to store. incoming wins for every field the
// target driver keeps; fields the target driver cannot use are cleared so a
// switch never fails because of leftovers. existing only steers the
// direction-specific rules (Q3/Q13); a nil existing means the asset is new.
// Validation of the returned profile is the caller's job (PutSandbox).
func SwitchSandboxProfile(existing *SandboxProfile, incoming SandboxProfile) (SandboxProfile, error) {
	out := incoming
	out.Driver = SandboxDriverKey(out.Driver)
	out.DockerfileID = ""
	if existing != nil && SandboxDriverKey(existing.Driver) == out.Driver {
		return out, nil // same-driver edit: keep the incoming values as-is
	}
	switch out.Driver {
	case SandboxDriverMicrosandbox:
		// Switching into Microsandbox clears the Docker-only states of the
		// stored asset: privileged and read-only rootfs are dropped with the
		// old driver (Q13) and the network stays enabled. Same-driver saves
		// never reach this branch, so an incoming true there is still rejected
		// by validation (Q12). A new asset (existing == nil) is not a switch:
		// its incoming values are left for validation so privileged:true is
		// rejected instead of silently stored as false.
		out.NetworkDisabled = false
		if existing != nil {
			out.Privileged = false
			out.ReadOnlyRootFS = false
		}
	case SandboxDriverDocker:
		// 切回 Docker：特权与只读默认关闭，由维护者重新打开。
		if existing != nil && SandboxDriverKey(existing.Driver) == SandboxDriverMicrosandbox {
			out.Privileged = false
			out.ReadOnlyRootFS = false
		}
	default:
		// native target: only the environment (and toolchain copy) survive.
		out.Dockerfile = nil
		out.Privileged = false
		out.ReadOnlyRootFS = false
		out.DependencyCache = false
		if existing != nil && SandboxDriverKey(existing.Driver) == SandboxDriverMicrosandbox {
			// Microsandbox → 系统轻量隔离：确认保存后清理全部不适用字段（Q3）。
			out.CPUMillicores, out.MemoryMiB, out.StorageMiB = 0, 0, 0
			out.NetworkDisabled = false
		}
	}
	return out, nil
}
