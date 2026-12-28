package domain

import (
	"reflect"
	"strings"
	"testing"
)

// AC-10：构建上下文路径合法性（Q18）。scripts/install.sh 可用；
// 绝对路径、越界、覆盖根目录 Dockerfile、规范化重复均拒绝。
func TestValidateSandboxBuildContext(t *testing.T) {
	valid := map[string]string{"scripts/install.sh": "#!/bin/sh\nset -e\n", "packages.txt": "git\n", "docs/dockerfile-notes.md": "notes\n"}
	if err := ValidateSandboxBuildContext(valid); err != nil {
		t.Fatalf("scripts/install.sh must be accepted: %v", err)
	}
	// 仅覆盖根目录 Dockerfile（Linux 构建区分大小写）：小写同名上下文文件不冲突。
	if err := ValidateSandboxBuildContext(map[string]string{"dockerfile": "notes\n"}); err != nil {
		t.Fatalf("a lowercase context file must not be treated as the recipe: %v", err)
	}
	for name, tc := range map[string]map[string]string{
		"parent escape":      {"../secret": "x"},
		"absolute path":      {"/etc/passwd": "x"},
		"root Dockerfile":    {"Dockerfile": "FROM alpine"},
		"nested Dockerfile":  {"Dockerfile": "FROM alpine", "scripts/install.sh": "#!/bin/sh"},
		"dot normalized dup": {"a/b": "x", "a/./b": "y"},
		"slash normalized":   {"a/b": "x", "a//b": "y"},
	} {
		if err := ValidateSandboxBuildContext(tc); err == nil {
			t.Errorf("%s: expected rejection, got none", name)
		} else if !strings.Contains(err.Error(), "上下文") && !strings.Contains(err.Error(), "path") {
			t.Errorf("%s: error should mention the context path: %v", name, err)
		}
	}
	if err := ValidateSandboxBuildContext(nil); err != nil {
		t.Fatalf("empty context must pass: %v", err)
	}
}

// AC-11（服务端）：驱动切换按方向保留兼容字段、清理不适用字段（Q3/Q13）。
func TestSwitchSandboxProfile(t *testing.T) {
	base := SandboxProfile{
		ID: "box", Name: "Box", ProjectID: "p", Toolchain: "Go 1.22",
		Environment: map[string]string{"CI": "1"}, CPUMillicores: 500, MemoryMiB: 512, StorageMiB: 1024,
	}
	dockerAsset := base
	dockerAsset.Driver = SandboxDriverDocker
	dockerAsset.Privileged = true
	dockerAsset.ReadOnlyRootFS = true
	dockerAsset.NetworkDisabled = true
	dockerAsset.DependencyCache = true
	dockerAsset.Dockerfile = &SandboxDockerfile{Content: "FROM alpine:3.20"}

	msbAsset := base
	msbAsset.Driver = SandboxDriverMicrosandbox
	msbAsset.DependencyCache = true
	msbAsset.Dockerfile = &SandboxDockerfile{Content: "FROM alpine:3.20"}

	t.Run("docker to microsandbox keeps compatible fields and clears docker-only states", func(t *testing.T) {
		incoming := dockerAsset
		incoming.Driver = SandboxDriverMicrosandbox
		// Q12/Q13：前端切入 Microsandbox 不提交两个开关（即 false），原 Docker
		// 存储的 true 状态随之清除；显式 true 不在过渡中静默清除，交由校验拒绝。
		incoming.Privileged, incoming.ReadOnlyRootFS = false, false
		out, err := SwitchSandboxProfile(&dockerAsset, incoming)
		if err != nil {
			t.Fatal(err)
		}
		if out.Privileged || out.ReadOnlyRootFS {
			t.Fatalf("restricted switches must be cleared on switch-in: %+v", out)
		}
		if out.NetworkDisabled {
			t.Fatal("networkDisabled is docker-only and must be cleared")
		}
		if out.Dockerfile == nil || out.Dockerfile.Content != "FROM alpine:3.20" {
			t.Fatalf("the embedded Dockerfile must be kept: %+v", out)
		}
		if !out.DependencyCache || out.CPUMillicores != 500 || out.MemoryMiB != 512 || out.StorageMiB != 1024 {
			t.Fatalf("compatible quotas and cache must be kept: %+v", out)
		}
		if out.Environment["CI"] != "1" || out.Toolchain != "Go 1.22" {
			t.Fatalf("environment and toolchain must be kept: %+v", out)
		}
		if out.DockerfileID != "" {
			t.Fatalf("stored profiles must not carry a dockerfileId: %+v", out)
		}
	})

	t.Run("docker to microsandbox keeps incoming restricted true visible for validation", func(t *testing.T) {
		for _, field := range []string{"privileged", "readOnlyRootFS"} {
			incoming := dockerAsset
			incoming.Driver = SandboxDriverMicrosandbox
			incoming.Privileged = field == "privileged"
			incoming.ReadOnlyRootFS = field == "readOnlyRootFS"
			out, err := SwitchSandboxProfile(&dockerAsset, incoming)
			if err != nil {
				t.Fatal(err)
			}
			if out.Privileged != incoming.Privileged || out.ReadOnlyRootFS != incoming.ReadOnlyRootFS {
				t.Fatalf("%s: switch must not silently drop incoming restricted switches: %+v", field, out)
			}
			if err := ValidateSandboxAssets(out); err == nil {
				t.Fatalf("%s: true must be rejected when switching into Microsandbox (Q12/Q13)", field)
			}
		}
	})

	t.Run("microsandbox to docker defaults the restricted switches off", func(t *testing.T) {
		incoming := msbAsset
		incoming.Driver = SandboxDriverDocker
		incoming.Privileged = true
		incoming.ReadOnlyRootFS = true
		out, err := SwitchSandboxProfile(&msbAsset, incoming)
		if err != nil {
			t.Fatal(err)
		}
		if out.Privileged || out.ReadOnlyRootFS {
			t.Fatalf("switching back to docker defaults both switches off: %+v", out)
		}
		if out.Dockerfile == nil || !out.DependencyCache {
			t.Fatalf("compatible fields must be kept: %+v", out)
		}
	})

	t.Run("microsandbox to native clears inapplicable fields", func(t *testing.T) {
		incoming := msbAsset
		incoming.Driver = SandboxDriverNative
		incoming.CPUMillicores, incoming.MemoryMiB, incoming.StorageMiB = 500, 512, 1024
		out, err := SwitchSandboxProfile(&msbAsset, incoming)
		if err != nil {
			t.Fatal(err)
		}
		if out.Dockerfile != nil || out.DependencyCache || out.Privileged || out.ReadOnlyRootFS {
			t.Fatalf("inapplicable fields must be cleared: %+v", out)
		}
		if out.CPUMillicores != 0 || out.MemoryMiB != 0 || out.StorageMiB != 0 || out.NetworkDisabled {
			t.Fatalf("quotas are native-inapplicable and must be cleared: %+v", out)
		}
		if !reflect.DeepEqual(out.Environment, base.Environment) {
			t.Fatalf("environment must be kept: %+v", out)
		}
		if out.Driver != SandboxDriverNative {
			t.Fatalf("native target stays native: %+v", out)
		}
	})

	t.Run("docker to native keeps the legacy behavior", func(t *testing.T) {
		incoming := dockerAsset
		incoming.Driver = SandboxDriverNative
		out, err := SwitchSandboxProfile(&dockerAsset, incoming)
		if err != nil {
			t.Fatal(err)
		}
		if out.Dockerfile != nil || out.Privileged || out.DependencyCache || out.ReadOnlyRootFS {
			t.Fatalf("docker-only fields must be cleared: %+v", out)
		}
		if out.Environment["CI"] != "1" {
			t.Fatalf("environment must be kept: %+v", out)
		}
	})

	t.Run("legacy drivers normalize to native", func(t *testing.T) {
		incoming := dockerAsset
		incoming.Driver = SandboxDriverBwrap
		out, err := SwitchSandboxProfile(nil, incoming)
		if err != nil {
			t.Fatal(err)
		}
		if out.Driver != SandboxDriverNative || out.Dockerfile != nil {
			t.Fatalf("bwrap must normalize to native without a recipe: %+v", out)
		}
		incoming.Driver = SandboxDriverLocal
		if out, err = SwitchSandboxProfile(nil, incoming); err != nil || out.Driver != SandboxDriverNative {
			t.Fatalf("local must normalize to native: %+v, %v", out, err)
		}
	})

	t.Run("same-driver edits keep incoming values", func(t *testing.T) {
		incoming := msbAsset
		incoming.Privileged = true // stays visible to validation, which rejects it
		out, err := SwitchSandboxProfile(&msbAsset, incoming)
		if err != nil {
			t.Fatal(err)
		}
		if !out.Privileged {
			t.Fatal("same-driver edits must not silently drop incoming values")
		}
	})
}

// 切换后重新校验：切入 Microsandbox 的结果必须能通过 ValidateSandboxAssets。
func TestSwitchSandboxProfileOutputPassesValidation(t *testing.T) {
	dockerAsset := SandboxProfile{
		ID: "box", Name: "Box", ProjectID: "p", Driver: SandboxDriverDocker,
		Privileged: true, ReadOnlyRootFS: true, DependencyCache: true,
		CPUMillicores: 1500, MemoryMiB: 256, StorageMiB: 1,
		Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20", Files: map[string]string{"scripts/install.sh": "#!/bin/sh"}},
	}
	incoming := dockerAsset
	incoming.Driver = SandboxDriverMicrosandbox
	incoming.Privileged, incoming.ReadOnlyRootFS = false, false
	out, err := SwitchSandboxProfile(&dockerAsset, incoming)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSandboxAssets(out); err != nil {
		t.Fatalf("the switched microsandbox profile must validate: %v", err)
	}
	if out.Privileged || out.ReadOnlyRootFS {
		t.Fatalf("restricted switches must be gone after the switch: %+v", out)
	}
	if out.CPUMillicores != 1500 || out.MemoryMiB != 256 || out.StorageMiB != 1 {
		t.Fatalf("quotas must be re-validated and kept: %+v", out)
	}
}
