package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// FR-003-04：对话沙箱驱动独立识别 Microsandbox，local 与未知值仍拒绝。
func TestConversationSandboxDriverRecognizesMicrosandbox(t *testing.T) {
	for _, driver := range []string{"microsandbox", "docker", "native", "seatbelt", "bwrap", " microsandbox "} {
		if !ConversationSandboxDriver(driver) {
			t.Errorf("ConversationSandboxDriver(%q) = false, want true", driver)
		}
	}
	for _, driver := range []string{"", "local", "podman", "unknown"} {
		if ConversationSandboxDriver(driver) {
			t.Errorf("ConversationSandboxDriver(%q) = true, want false", driver)
		}
	}
}

// FR-003-03：AI 助手偏好只接受空、microsandbox、docker、native。
func TestValidAssistantWorkspaceDriverMicrosandbox(t *testing.T) {
	for _, driver := range []string{"", "microsandbox", "docker", "native"} {
		if !ValidAssistantWorkspaceDriver(driver) {
			t.Errorf("ValidAssistantWorkspaceDriver(%q) = false, want true", driver)
		}
	}
	for _, driver := range []string{"seatbelt", "bwrap", "local", "invalid"} {
		if ValidAssistantWorkspaceDriver(driver) {
			t.Errorf("ValidAssistantWorkspaceDriver(%q) = true, want false", driver)
		}
	}
}

// FR-003-06 / AC-14：源与快照的 Environment 和 Dockerfile.Files 双向增删改互不影响。
func TestSandboxSnapshotDeepCopyIsolation(t *testing.T) {
	source := SandboxProfile{
		ID: "msb", Name: "Micro", Driver: SandboxDriverMicrosandbox,
		Environment:   map[string]string{"KEEP": "1", "EDIT": "old", "DROP": "x"},
		Dockerfile:    &SandboxDockerfile{Content: "FROM alpine:3.20\n", Files: map[string]string{"a.sh": "echo a", "del.sh": "x"}},
		CPUMillicores: 500, MemoryMiB: 512, StorageMiB: 1024, DependencyCache: true,
	}
	cloned := CloneSandboxProfile(source)
	spec := RunnerSandbox(source)
	if spec.Profile.Driver != SandboxDriverMicrosandbox || spec.Profile.CPUMillicores != 500 || spec.Profile.MemoryMiB != 512 || spec.Profile.StorageMiB != 1024 || !spec.Profile.DependencyCache {
		t.Fatalf("runner spec dropped fields: %+v", spec.Profile)
	}
	if spec.Dockerfile == nil || spec.Dockerfile.Content != source.Dockerfile.Content {
		t.Fatalf("runner spec dockerfile = %+v", spec.Dockerfile)
	}

	// Mutate source in both maps and the embedded Dockerfile pointer.
	source.Environment["KEEP"] = "changed"
	source.Environment["NEW"] = "src"
	delete(source.Environment, "DROP")
	source.Dockerfile.Files["a.sh"] = "echo changed"
	source.Dockerfile.Files["src-only"] = "1"
	delete(source.Dockerfile.Files, "del.sh")
	source.Dockerfile.Content = "FROM busybox\n"

	for name, got := range map[string]SandboxProfile{
		"clone":        cloned,
		"spec.Profile": spec.Profile,
	} {
		wantEnv := map[string]string{"KEEP": "1", "EDIT": "old", "DROP": "x"}
		if !reflect.DeepEqual(got.Environment, wantEnv) {
			t.Errorf("%s Environment = %v, want %v", name, got.Environment, wantEnv)
		}
	}
	wantFiles := map[string]string{"a.sh": "echo a", "del.sh": "x"}
	if !reflect.DeepEqual(cloned.Dockerfile.Files, wantFiles) {
		t.Errorf("clone Dockerfile.Files = %v, want %v", cloned.Dockerfile.Files, wantFiles)
	}
	if !reflect.DeepEqual(spec.Dockerfile.Files, wantFiles) {
		t.Errorf("spec Dockerfile.Files = %v, want %v", spec.Dockerfile.Files, wantFiles)
	}
	if spec.Profile.Dockerfile != nil {
		t.Fatal("runner spec should move Dockerfile to spec.Dockerfile")
	}

	// Mutate snapshot maps in reverse and ensure source is untouched.
	spec.Profile.Environment["KEEP"] = "snap"
	spec.Dockerfile.Files["a.sh"] = "snap"
	cloned.Environment["NEW"] = "clone"
	cloned.Dockerfile.Files["a.sh"] = "clone"
	if source.Environment["KEEP"] != "changed" || source.Dockerfile.Files["a.sh"] != "echo changed" {
		t.Fatalf("mutating snapshot leaked into source: %+v", source)
	}

	// nil maps stay nil, non-nil empty maps stay non-nil and unshared.
	nilMaps := CloneSandboxProfile(SandboxProfile{Driver: SandboxDriverMicrosandbox, Dockerfile: &SandboxDockerfile{Content: "FROM alpine"}})
	if nilMaps.Environment != nil || nilMaps.Dockerfile.Files != nil {
		t.Fatalf("nil maps became non-nil: %+v", nilMaps)
	}
	emptySrc := SandboxProfile{Environment: map[string]string{}, Dockerfile: &SandboxDockerfile{Files: map[string]string{}}}
	emptyClone := CloneSandboxProfile(emptySrc)
	emptyClone.Environment["k"] = "v"
	emptyClone.Dockerfile.Files["f"] = "v"
	if len(emptySrc.Environment) != 0 || len(emptySrc.Dockerfile.Files) != 0 {
		t.Fatal("mutating cloned empty maps leaked into source")
	}

	// Native environment is copied too (AC-14 system lightweight isolation).
	native := SandboxProfile{Driver: SandboxDriverNative, Environment: map[string]string{"A": "1"}}
	nativeSpec := RunnerSandbox(native)
	nativeSpec.Profile.Environment["A"] = "2"
	if native.Environment["A"] != "1" {
		t.Fatal("native environment shared between source and snapshot")
	}
}

// FR-003-06 / R6.3：Microsandbox 配额快照可解冻，特权/只读根 FS 与 local 拒绝。
func TestValidateFrozenSandboxMicrosandbox(t *testing.T) {
	ok := SandboxProfile{ID: "msb", Driver: SandboxDriverMicrosandbox, CPUMillicores: 500, MemoryMiB: 512, StorageMiB: 1024}
	if err := ValidateFrozenSandbox(ok); err != nil {
		t.Fatalf("valid microsandbox frozen snapshot rejected: %v", err)
	}
	privileged := ok
	privileged.Privileged = true
	if err := ValidateFrozenSandbox(privileged); err == nil {
		t.Fatal("microsandbox privileged frozen snapshot accepted")
	}
	readOnly := ok
	readOnly.ReadOnlyRootFS = true
	if err := ValidateFrozenSandbox(readOnly); err == nil {
		t.Fatal("microsandbox read-only rootfs frozen snapshot accepted")
	}
	nativeQuota := SandboxProfile{ID: "n", Driver: SandboxDriverNative, MemoryMiB: 512}
	if err := ValidateFrozenSandbox(nativeQuota); err == nil || !strings.Contains(err.Error(), "Docker 或 Microsandbox") {
		t.Fatalf("native quota error = %v, want mention of Docker or Microsandbox", err)
	}
	local := SandboxProfile{ID: "l", Driver: SandboxDriverLocal}
	if err := ValidateFrozenSandbox(local); err == nil {
		t.Fatal("local frozen snapshot accepted")
	}
}

// FR-003-04 / D1：microsandbox 反序列化不得合并旧 environment.variables 资产变量。
func TestRunnerSandboxUnmarshalMicrosandboxSkipsLegacyEnvironment(t *testing.T) {
	raw := `{
		"profile":{"driver":"microsandbox","environment":{"HTTPS_PROXY":"inline"}},
		"environment":{"id":"tools","variables":{"JAVA_HOME":"/opt/java","HTTPS_PROXY":"legacy"}}
	}`
	var spec RunnerSandboxSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"HTTPS_PROXY": "inline"}
	if !reflect.DeepEqual(spec.Profile.Environment, want) {
		t.Fatalf("microsandbox environment = %v, want %v", spec.Profile.Environment, want)
	}
}

func TestDomainNativeSandboxDriver(t *testing.T) {
	for _, d := range []string{"native", "seatbelt", "bwrap", " native "} {
		if !NativeSandboxDriver(d) {
			t.Errorf("NativeSandboxDriver(%q) = false, want true", d)
		}
	}
	for _, d := range []string{"microsandbox", "docker", "local", ""} {
		if NativeSandboxDriver(d) {
			t.Errorf("NativeSandboxDriver(%q) = true, want false", d)
		}
	}
}
