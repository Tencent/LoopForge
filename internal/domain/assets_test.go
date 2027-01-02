package domain

import (
	"reflect"
	"testing"
)

func TestValidateSandboxAssets(t *testing.T) {
	docker := func(d *SandboxDockerfile) SandboxProfile {
		return SandboxProfile{ID: "box", Driver: SandboxDriverDocker, Dockerfile: d}
	}
	for _, tc := range []struct {
		name    string
		profile SandboxProfile
		valid   bool
	}{
		{"docker", docker(&SandboxDockerfile{Content: "FROM debian", Files: map[string]string{"etc/a.conf": "x"}}), true},
		{"docker without dockerfile", docker(nil), false},
		{"docker blank dockerfile", docker(&SandboxDockerfile{Content: " "}), false},
		{"docker context escape", docker(&SandboxDockerfile{Content: "FROM debian", Files: map[string]string{"../escape": "x"}}), false},
		{"native", SandboxProfile{Driver: SandboxDriverNative, Environment: map[string]string{"PHP_VERSION": "8.3.0"}}, true},
		{"native with dockerfile", SandboxProfile{Driver: SandboxDriverNative, Dockerfile: &SandboxDockerfile{Content: "FROM x"}}, false},
		{"native bad variable", SandboxProfile{Driver: SandboxDriverNative, Environment: map[string]string{"BAD=NAME": "1"}}, false},
		{"native with limits", SandboxProfile{Driver: SandboxDriverNative, CPUMillicores: 1000}, false},
		{"docker with limits", SandboxProfile{Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM debian"}, CPUMillicores: 1250, MemoryMiB: 768, StorageMiB: 16384}, true},
		{"docker CPU too low", SandboxProfile{Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM debian"}, CPUMillicores: 9}, false},
		{"docker memory overflow", SandboxProfile{Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM debian"}, MemoryMiB: DockerSandboxMaxMemoryMiB + 1}, false},
		{"docker storage negative", SandboxProfile{Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM debian"}, StorageMiB: -1}, false},
		{"docker storage overflow", SandboxProfile{Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM debian"}, StorageMiB: DockerSandboxMaxStorageMiB + 1}, false},
		{"local", SandboxProfile{Driver: SandboxDriverLocal}, false},
		{"unknown driver", SandboxProfile{Driver: "vm"}, false},
		{"native writable paths", SandboxProfile{Driver: SandboxDriverNative, NativeWritablePaths: []string{"/opt/build-cache", "/srv/output"}}, true},
		{"native relative writable path", SandboxProfile{Driver: SandboxDriverNative, NativeWritablePaths: []string{"build-cache"}}, false},
		{"native writable path with newline", SandboxProfile{Driver: SandboxDriverNative, NativeWritablePaths: []string{"/srv/a\n/srv/b"}}, false},
	} {
		if err := ValidateSandboxAssets(tc.profile); (err == nil) != tc.valid {
			t.Errorf("%s: err = %v, want valid %v", tc.name, err, tc.valid)
		}
	}
}

func TestNormalizeNativeWritablePathsDropsBlanksAndRepeats(t *testing.T) {
	got := NormalizeNativeWritablePaths([]string{" /opt/cache ", "", "/srv/out", "/opt/cache", "   "})
	if want := []string{"/opt/cache", "/srv/out"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized = %q, want %q", got, want)
	}
	if got := NormalizeNativeWritablePaths(nil); got != nil {
		t.Fatalf("nil stays nil, got %q", got)
	}
}

func TestRunnerSandboxNamesTheRecipeAfterTheSandbox(t *testing.T) {
	spec := RunnerSandbox(SandboxProfile{ID: "go", Name: "Go", ProjectID: "p", Driver: SandboxDriverDocker, Dockerfile: &SandboxDockerfile{Content: "FROM golang", Files: map[string]string{"a": "b"}}})
	if spec.Dockerfile == nil || spec.Dockerfile.ID != "go" || spec.Dockerfile.Name != "Go" || spec.Dockerfile.Content != "FROM golang" || spec.Dockerfile.Files["a"] != "b" || spec.Profile.DockerfileID != "go" {
		t.Fatalf("docker spec = %+v", spec)
	}
	if spec.Profile.Dockerfile != nil {
		t.Fatalf("the spec profile must not carry the embedded recipe: %+v", spec.Profile)
	}
	if spec := RunnerSandbox(SandboxProfile{ID: "bare", Driver: SandboxDriverNative, Environment: map[string]string{"A": "1"}}); spec.Dockerfile != nil || spec.Profile.Environment["A"] != "1" {
		t.Fatalf("a native sandbox = %+v", spec)
	}
}

func TestRunnerSandboxLeavesCatalogDescriptionBehind(t *testing.T) {
	profile := SandboxProfile{ID: "go", Name: "Go", Description: "团队 Go 构建环境", Driver: SandboxDriverNative}
	spec := RunnerSandbox(profile)
	if spec.Profile.Description != "" {
		t.Fatalf("the runner spec must not carry catalog copy: %+v", spec.Profile)
	}
	if profile.Description != "团队 Go 构建环境" {
		t.Fatalf("RunnerSandbox must not mutate the stored profile: %+v", profile)
	}
	plain := RunnerSandbox(SandboxProfile{ID: "go", Name: "Go", Driver: SandboxDriverNative})
	if !reflect.DeepEqual(spec, plain) {
		t.Fatalf("editing a description changed the execution spec:\n%+v\n%+v", spec, plain)
	}
}

func TestValidateMCPPathEntries(t *testing.T) {
	valid := MCPServerDefinition{ID: "custom", Name: "Custom", Transport: "stdio", Command: "zg", PathEntries: []string{"tools/bin"}}
	if err := ValidateMCPServer(valid); err != nil {
		t.Fatal(err)
	}
	valid.PathEntries = []string{"../escape"}
	if err := ValidateMCPServer(valid); err == nil {
		t.Fatal("path traversal in MCP pathEntries should be rejected")
	}
	valid.PathEntries = []string{"/usr/local/bin"}
	if err := ValidateMCPServer(valid); err == nil {
		t.Fatal("absolute MCP pathEntries should be rejected")
	}
}

func TestValidateMCPServerRejectsPlatformReservedNames(t *testing.T) {
	for _, reserved := range []string{"agentflow", " AgentFlow ", "AGENTFLOW-PLATFORM", "platform"} {
		for _, server := range []MCPServerDefinition{
			{ID: reserved, Name: "Custom", Transport: "stdio", Command: "zg"},
			{ID: "custom", Name: reserved, Transport: "stdio", Command: "zg"},
		} {
			if err := ValidateMCPServer(server); err == nil {
				t.Fatalf("reserved platform MCP name %q should be rejected: %+v", reserved, server)
			}
		}
	}
	valid := MCPServerDefinition{ID: "custom-platform", Name: "Custom Platform", Transport: "stdio", Command: "zg"}
	if err := ValidateMCPServer(valid); err != nil {
		t.Fatalf("similar non-reserved names should stay valid: %v", err)
	}
}
