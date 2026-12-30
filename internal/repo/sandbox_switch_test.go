package repo

import (
	"testing"

	"agentflow/internal/domain"
)

func sandboxTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// dockerSwitchAsset is the docker source asset of a driver switch: it carries
// the Docker-only states a switch must clear and the compatible fields a
// switch must keep.
func dockerSwitchAsset() domain.SandboxProfile {
	return domain.SandboxProfile{
		ID: "switch-box", Name: "Switch box", ProjectID: "platform", Driver: domain.SandboxDriverDocker,
		Privileged: true, ReadOnlyRootFS: true, NetworkDisabled: true,
		CPUMillicores: 500, MemoryMiB: 512, StorageMiB: 1024,
		Toolchain:   "Go 1.22",
		Environment: map[string]string{"CI": "1"},
		Dockerfile:  &domain.SandboxDockerfile{Content: "FROM alpine:3.20", Files: map[string]string{"scripts/install.sh": "#!/bin/sh"}},
	}
}

func microsandboxSwitchAsset() domain.SandboxProfile {
	profile := dockerSwitchAsset()
	profile.Driver = domain.SandboxDriverMicrosandbox
	profile.Privileged, profile.ReadOnlyRootFS, profile.NetworkDisabled = false, false, false
	profile.DependencyCache = true
	return profile
}

// AC-11（服务端）：切换经 PutSandbox 过渡后按方向保留/清理，且重新校验。
func TestPutSandboxDriverSwitchTransitions(t *testing.T) {
	s := sandboxTestStore(t)

	t.Run("docker to microsandbox", func(t *testing.T) {
		if err := s.PutSandbox(dockerSwitchAsset()); err != nil {
			t.Fatal(err)
		}
		incoming := dockerSwitchAsset()
		incoming.Driver = domain.SandboxDriverMicrosandbox
		incoming.Privileged, incoming.ReadOnlyRootFS, incoming.NetworkDisabled = false, false, false
		incoming.DependencyCache = true
		if err := s.PutSandbox(incoming); err != nil {
			t.Fatalf("docker → microsandbox switch must save: %v", err)
		}
		stored, ok := s.Sandbox("switch-box")
		if !ok {
			t.Fatal("sandbox vanished")
		}
		if stored.Driver != domain.SandboxDriverMicrosandbox || stored.Privileged || stored.ReadOnlyRootFS || stored.NetworkDisabled {
			t.Fatalf("docker-only states must be cleared: %+v", stored)
		}
		if stored.Dockerfile == nil || stored.Dockerfile.Content != "FROM alpine:3.20" || !stored.DependencyCache || stored.CPUMillicores != 500 {
			t.Fatalf("compatible fields must be kept: %+v", stored)
		}
	})

	t.Run("microsandbox back to docker", func(t *testing.T) {
		if err := s.PutSandbox(microsandboxSwitchAsset()); err != nil {
			t.Fatal(err)
		}
		incoming := microsandboxSwitchAsset()
		incoming.Driver = domain.SandboxDriverDocker
		incoming.Privileged, incoming.ReadOnlyRootFS = true, true
		if err := s.PutSandbox(incoming); err != nil {
			t.Fatalf("microsandbox → docker switch must save: %v", err)
		}
		stored, _ := s.Sandbox("switch-box")
		if stored.Driver != domain.SandboxDriverDocker || stored.Privileged || stored.ReadOnlyRootFS {
			t.Fatalf("switching back must default both switches off: %+v", stored)
		}
		if stored.Dockerfile == nil || !stored.DependencyCache {
			t.Fatalf("compatible fields must be kept: %+v", stored)
		}
	})

	t.Run("native to microsandbox requires the dockerfile", func(t *testing.T) {
		native := domain.SandboxProfile{ID: "switch-native", Name: "Native box", ProjectID: "platform", Driver: domain.SandboxDriverNative}
		if err := s.PutSandbox(native); err != nil {
			t.Fatal(err)
		}
		incoming := native
		incoming.Driver = domain.SandboxDriverMicrosandbox
		if err := s.PutSandbox(incoming); err == nil {
			t.Fatal("native → microsandbox without a Dockerfile must be rejected")
		}
		incoming.Dockerfile = &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}
		if err := s.PutSandbox(incoming); err != nil {
			t.Fatalf("native → microsandbox with a Dockerfile must save: %v", err)
		}
		stored, _ := s.Sandbox("switch-native")
		if stored.Driver != domain.SandboxDriverMicrosandbox || stored.Dockerfile == nil {
			t.Fatalf("the recipe must be stored: %+v", stored)
		}
	})

	t.Run("microsandbox to native clears inapplicable fields", func(t *testing.T) {
		if err := s.PutSandbox(microsandboxSwitchAsset()); err != nil {
			t.Fatal(err)
		}
		incoming := microsandboxSwitchAsset()
		incoming.Driver = domain.SandboxDriverNative
		if err := s.PutSandbox(incoming); err != nil {
			t.Fatalf("microsandbox → native switch must save: %v", err)
		}
		stored, _ := s.Sandbox("switch-box")
		if stored.Driver != domain.SandboxDriverNative || stored.Dockerfile != nil || stored.DependencyCache ||
			stored.Privileged || stored.ReadOnlyRootFS || stored.CPUMillicores != 0 || stored.MemoryMiB != 0 || stored.StorageMiB != 0 {
			t.Fatalf("inapplicable fields must be cleared: %+v", stored)
		}
		if len(stored.Environment) != 1 || stored.Toolchain != "Go 1.22" {
			t.Fatalf("environment and toolchain must be kept: %+v", stored)
		}
	})
}

// AC-03 / Q12 / Q13：从 Docker 切入 Microsandbox 时显式携带 privileged:true /
// readOnlyRootFS:true 必须拒绝且原 Docker 资产不变；省略或 false 则清除原状态。
func TestPutSandboxSwitchToMicrosandboxRejectsRestrictedTrue(t *testing.T) {
	for _, field := range []string{"privileged", "readOnlyRootFS"} {
		t.Run(field+" true rejected atomically", func(t *testing.T) {
			s := sandboxTestStore(t)
			if err := s.PutSandbox(dockerSwitchAsset()); err != nil {
				t.Fatal(err)
			}
			incoming := dockerSwitchAsset()
			incoming.Driver = domain.SandboxDriverMicrosandbox
			incoming.NetworkDisabled = false
			incoming.Privileged = field == "privileged"
			incoming.ReadOnlyRootFS = field == "readOnlyRootFS"
			if err := s.PutSandbox(incoming); err == nil {
				t.Fatalf("%s:true on switch into Microsandbox must be rejected", field)
			}
			stored, ok := s.Sandbox("switch-box")
			if !ok || stored.Driver != domain.SandboxDriverDocker || !stored.Privileged || !stored.ReadOnlyRootFS || !stored.NetworkDisabled {
				t.Fatalf("rejected switch must leave the original Docker asset untouched: %+v", stored)
			}
		})
	}
	t.Run("omitted switches clear the stored Docker states", func(t *testing.T) {
		s := sandboxTestStore(t)
		if err := s.PutSandbox(dockerSwitchAsset()); err != nil {
			t.Fatal(err)
		}
		incoming := dockerSwitchAsset()
		incoming.Driver = domain.SandboxDriverMicrosandbox
		incoming.NetworkDisabled = false
		incoming.Privileged, incoming.ReadOnlyRootFS = false, false
		if err := s.PutSandbox(incoming); err != nil {
			t.Fatalf("omitted/false switches must save: %v", err)
		}
		stored, _ := s.Sandbox("switch-box")
		if stored.Driver != domain.SandboxDriverMicrosandbox || stored.Privileged || stored.ReadOnlyRootFS {
			t.Fatalf("stored Docker restricted states must be cleared after switch: %+v", stored)
		}
	})
}

// AC-10（原子性）：混合上下文输入整体拒绝，原有上下文不部分写入。
func TestPutSandboxBuildContextAtomic(t *testing.T) {
	s := sandboxTestStore(t)
	original := dockerSwitchAsset()
	original.Privileged, original.ReadOnlyRootFS, original.NetworkDisabled = false, false, false
	if err := s.PutSandbox(original); err != nil {
		t.Fatal(err)
	}
	invalid := dockerSwitchAsset()
	invalid.Privileged, invalid.ReadOnlyRootFS, invalid.NetworkDisabled = false, false, false
	invalid.Dockerfile = &domain.SandboxDockerfile{
		Content: "FROM alpine:3.20",
		Files: map[string]string{
			"scripts/install.sh": "#!/bin/sh\nset -e\n", // 合法条目
			"../secret":          "x",                   // 越界
		},
	}
	if err := s.PutSandbox(invalid); err == nil {
		t.Fatal("mixed context input must be rejected as a whole")
	}
	stored, ok := s.Sandbox("switch-box")
	if !ok {
		t.Fatal("sandbox vanished")
	}
	if stored.Dockerfile == nil || stored.Dockerfile.Files["scripts/install.sh"] != "#!/bin/sh" || len(stored.Dockerfile.Files) != 1 {
		t.Fatalf("the original context must stay untouched: %+v", stored.Dockerfile.Files)
	}
}
