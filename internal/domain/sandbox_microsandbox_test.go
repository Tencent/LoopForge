package domain

import "testing"

// AC-04 / AC-05 / AC-06：保存期配额校验（Q1/Q4/Q11/Q16）。
func TestValidateSandboxQuotas(t *testing.T) {
	docker := func(mods func(*SandboxProfile)) SandboxProfile {
		p := SandboxProfile{ID: "box", Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20"}}
		mods(&p)
		return p
	}
	msb := func(mods func(*SandboxProfile)) SandboxProfile {
		p := SandboxProfile{ID: "box", Driver: SandboxDriverMicrosandbox, Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20"}}
		mods(&p)
		return p
	}
	for _, tc := range []struct {
		name    string
		profile SandboxProfile
		valid   bool
	}{
		// 所有配额留空：通过（使用运行时默认）。
		{"docker all blank", docker(func(*SandboxProfile) {}), true},
		{"microsandbox all blank", msb(func(*SandboxProfile) {}), true},
		// AC-04 内存：留空与 256 通过，255 拒绝。
		{"docker memory 256", docker(func(p *SandboxProfile) { p.MemoryMiB = 256 }), true},
		{"microsandbox memory 256", msb(func(p *SandboxProfile) { p.MemoryMiB = 256 }), true},
		{"docker memory 255", docker(func(p *SandboxProfile) { p.MemoryMiB = 255 }), false},
		{"microsandbox memory 255", msb(func(p *SandboxProfile) { p.MemoryMiB = 255 }), false},
		// AC-05 CPU：0.01/0.5/1.5 核 = 10/500/1500 毫核；9 毫核（0.009 核）拒绝。
		{"docker cpu 10 millicores", docker(func(p *SandboxProfile) { p.CPUMillicores = 10 }), true},
		{"docker cpu 500 millicores", docker(func(p *SandboxProfile) { p.CPUMillicores = 500 }), true},
		{"docker cpu 1500 millicores", docker(func(p *SandboxProfile) { p.CPUMillicores = 1500 }), true},
		{"microsandbox cpu 10 millicores", msb(func(p *SandboxProfile) { p.CPUMillicores = 10 }), true},
		{"docker cpu 9 millicores", docker(func(p *SandboxProfile) { p.CPUMillicores = 9 }), false},
		{"microsandbox cpu negative", msb(func(p *SandboxProfile) { p.CPUMillicores = -10 }), false},
		// AC-06 存储：1 MiB 通过，显式 0 与负数拒绝。
		{"docker storage 1", docker(func(p *SandboxProfile) { p.StorageMiB = 1 }), true},
		{"microsandbox storage 1", msb(func(p *SandboxProfile) { p.StorageMiB = 1 }), true},
		{"docker storage negative", docker(func(p *SandboxProfile) { p.StorageMiB = -1 }), false},
		{"docker memory negative", docker(func(p *SandboxProfile) { p.MemoryMiB = -256 }), false},
		// 越界上限沿用常量。
		{"docker memory overflow", docker(func(p *SandboxProfile) { p.MemoryMiB = DockerSandboxMaxMemoryMiB + 1 }), false},
		{"docker storage overflow", docker(func(p *SandboxProfile) { p.StorageMiB = DockerSandboxMaxStorageMiB + 1 }), false},
		// 仅 docker / microsandbox 可配置配额（native 沿用既有拒绝语义）。
		{"native with memory", SandboxProfile{ID: "box", Driver: SandboxDriverNative, MemoryMiB: 256}, false},
		{"native with cpu", SandboxProfile{ID: "box", Driver: SandboxDriverNative, CPUMillicores: 500}, false},
		{"native with storage", SandboxProfile{ID: "box", Driver: SandboxDriverNative, StorageMiB: 1}, false},
	} {
		if err := tc.profile.ValidateSandboxQuotas(); (err == nil) != tc.valid {
			t.Errorf("%s: err = %v, want valid %v", tc.name, err, tc.valid)
		}
	}
}

// AC-03：受限开关接口三分支——省略与 false 通过，true 拒绝（Q2/Q12/Q13）。
func TestValidateSandboxAssetsMicrosandboxRestrictedSwitches(t *testing.T) {
	msb := func(mods func(*SandboxProfile)) SandboxProfile {
		p := SandboxProfile{ID: "box", Driver: SandboxDriverMicrosandbox, Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20"}}
		mods(&p)
		return p
	}
	for _, tc := range []struct {
		name    string
		profile SandboxProfile
		valid   bool
	}{
		{"switches omitted", msb(func(*SandboxProfile) {}), true},
		{"privileged false", msb(func(p *SandboxProfile) { p.Privileged = false }), true},
		{"readOnlyRootFS false", msb(func(p *SandboxProfile) { p.ReadOnlyRootFS = false }), true},
		{"both false", msb(func(p *SandboxProfile) { p.Privileged = false; p.ReadOnlyRootFS = false }), true},
		{"privileged true", msb(func(p *SandboxProfile) { p.Privileged = true }), false},
		{"readOnlyRootFS true", msb(func(p *SandboxProfile) { p.ReadOnlyRootFS = true }), false},
		{"microsandbox without dockerfile", SandboxProfile{ID: "box", Driver: SandboxDriverMicrosandbox}, false},
		{"microsandbox blank dockerfile", SandboxProfile{ID: "box", Driver: SandboxDriverMicrosandbox, Dockerfile: &SandboxDockerfile{Content: " "}}, false},
	} {
		if err := ValidateSandboxAssets(tc.profile); (err == nil) != tc.valid {
			t.Errorf("%s: err = %v, want valid %v", tc.name, err, tc.valid)
		}
	}
}

// AC-14：依赖缓存默认关闭、可独立开关（Q5 取消与只读的互斥联动；Q9）。
func TestSupportsDependencyCacheIndependentOfReadOnlyRootFS(t *testing.T) {
	msb := SandboxProfile{ID: "box", Driver: SandboxDriverMicrosandbox, Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20"}, DependencyCache: true}
	if err := ValidateSandboxAssets(msb); err != nil {
		t.Fatalf("microsandbox with dependency cache should save: %v", err)
	}
	docker := SandboxProfile{ID: "box", Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20"}, ReadOnlyRootFS: true, DependencyCache: true}
	if err := ValidateSandboxAssets(docker); err != nil {
		t.Fatalf("docker read-only rootfs must no longer block the cache: %v", err)
	}
	if !(SandboxProfile{Driver: SandboxDriverMicrosandbox}).SupportsDependencyCache() {
		t.Fatal("microsandbox should support the dependency cache")
	}
	if (SandboxProfile{Driver: SandboxDriverDocker, Privileged: true}).SupportsDependencyCache() {
		t.Fatal("privileged docker must keep refusing the dependency cache")
	}
	if (SandboxProfile{Driver: SandboxDriverDocker, NetworkDisabled: true}).SupportsDependencyCache() {
		t.Fatal("offline docker must keep refusing the dependency cache")
	}
	if err := ValidateSandboxAssets(SandboxProfile{ID: "box", Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM alpine:3.20"}, Privileged: true, DependencyCache: true}); err == nil {
		t.Fatal("docker privileged with cache must still be rejected")
	}
}

// AC-18：历史冻结快照沿用旧下限（ValidateResourceLimits 保留历史数值下限，仅放行 Microsandbox 配额驱动）。
func TestValidateFrozenSandboxKeepsHistoricalLimits(t *testing.T) {
	frozen := SandboxProfile{ID: "old", Driver: SandboxDriverDocker, MemoryMiB: 128, StorageMiB: 0, DockerfileID: "old"}
	if err := ValidateFrozenSandbox(frozen); err != nil {
		t.Fatalf("historical frozen docker snapshot with 128 MiB must stay valid: %v", err)
	}
}
