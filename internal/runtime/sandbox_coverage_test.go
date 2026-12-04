package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func sandboxCoverageArgsHave(args []string, sequence ...string) bool {
	for i := 0; i+len(sequence) <= len(args); i++ {
		if slices.Equal(args[i:i+len(sequence)], sequence) {
			return true
		}
	}
	return false
}

// A CLI sandbox has a different HOME from the host, but must only inherit the
// selected Docker endpoint, never the host's registry credential files.
func TestSandboxCoverageDockerContextEndpointIsolated(t *testing.T) {
	home := t.TempDir()
	childHome := filepath.Join(t.TempDir(), "private-cli-home")
	t.Setenv("HOME", home)
	configDir := filepath.Join(home, ".docker")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeConfig := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	child := []string{"HOME=" + childHome}
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{"already set DOCKER_HOST", []string{"HOME=" + childHome, "DOCKER_HOST=unix:///explicit.sock"}},
		{"already set DOCKER_CONFIG", []string{"HOME=" + childHome, "DOCKER_CONFIG=/isolated/config"}},
		{"host HOME unchanged", []string{"HOME=" + home}},
		{"missing child HOME", []string{"PATH=/usr/bin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := processDockerHost(tc.env); got != "" {
				t.Fatalf("must not override explicitly controlled Docker environment: %q", got)
			}
		})
	}
	// No config, invalid JSON, default context and unknown context must never
	// make an unverified endpoint available inside the process sandbox.
	if got := processDockerHost(child); got != "" {
		t.Fatalf("missing Docker config supplied endpoint %q", got)
	}
	writeConfig("{not-json")
	if got := processDockerHost(child); got != "" {
		t.Fatalf("malformed Docker config supplied endpoint %q", got)
	}
	writeConfig(`{"currentContext":"default"}`)
	if got := processDockerHost(child); got != "" {
		t.Fatalf("default Docker context supplied endpoint %q", got)
	}
	const contextName = "user-defined-local"
	const socket = "unix:///tmp/loopforge-test-docker.sock"
	writeConfig(`{"currentContext":"user-defined-local","auths":{"registry.example":{"auth":"secret-must-not-escape"}}}`)
	if got := processDockerHost(child); got != "" {
		t.Fatalf("missing Docker context metadata supplied endpoint %q", got)
	}
	sum := sha256.Sum256([]byte(contextName))
	metaDir := filepath.Join(configDir, "contexts", "meta", hex.EncodeToString(sum[:]))
	if err := os.MkdirAll(metaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(metaDir, "meta.json")
	if err := os.WriteFile(metaPath, []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := processDockerHost(child); got != "" {
		t.Fatalf("malformed Docker context metadata supplied endpoint %q", got)
	}
	if err := os.WriteFile(metaPath, []byte(`{"Endpoints":{"docker":{"Host":"`+socket+`"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := processDockerHost(child); got != socket {
		t.Fatalf("selected Docker context endpoint = %q, want %q", got, socket)
	}
	// Explicit context selection must work even without reading config.json.
	writeConfig("{invalid")
	if got := processDockerHost(append(slices.Clone(child), "DOCKER_CONTEXT="+contextName)); got != socket {
		t.Fatalf("explicit Docker context endpoint = %q, want %q", got, socket)
	}
}

func TestSandboxCoverageBwrapGitHelpersStayPrivate(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native bwrap mounting is a Linux feature")
	}
	cacheRoot := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	root, err := nativeGitToolsRoot()
	if err != nil {
		t.Fatal(err)
	}
	// Unbound commands still mask the cache under bwrap's host root.
	masked, err := bwrapGitTools([]string{"--ro-bind", "/", "/", "--"}, nil)
	if err != nil || !sandboxCoverageArgsHave(masked, "--tmpfs", root) ||
		!sandboxCoverageArgsHave(masked, "--remount-ro", root, "--") {
		t.Fatalf("unbound Git cache not hidden read-only: args=%q, err=%v", masked, err)
	}
	allowed := filepath.Join(root, "runner-test", "credential")
	if err := os.MkdirAll(allowed, 0o700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		workspaceGitBinsEnv: filepath.Join(allowed, "git"),
		SessionGatewayEnv:   "http://127.0.0.1:1",
	}
	bound, err := bwrapGitTools([]string{"--"}, env)
	if err != nil || !sandboxCoverageArgsHave(bound, "--ro-bind", allowed, allowed) {
		t.Fatalf("bound Git tools not mounted under selected runner: args=%q err=%v", bound, err)
	}
	for _, outside := range []string{
		filepath.Join(t.TempDir(), "git"),
		filepath.Join(root, "not-runner", "credential", "git"),
		filepath.Join(root, "runner-test", "untrusted", "git"),
	} {
		env[workspaceGitBinsEnv] = outside
		if args, err := bwrapGitTools([]string{"--"}, env); err == nil || args != nil {
			t.Fatalf("unsafe Git helper path %q accepted: args=%q err=%v", outside, args, err)
		}
	}
	// An inaccessible cache may be ignored by an unbound process, never by
	// a command requesting private Git credential helpers.
	badCache := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(badCache, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", badCache)
	if args, err := bwrapGitTools([]string{"--"}, nil); err != nil || !slices.Equal(args, []string{"--"}) {
		t.Fatalf("unbound helper cache should remain optional: %q %v", args, err)
	}
	if args, err := bwrapGitTools([]string{"--"}, env); err == nil || args != nil {
		t.Fatalf("bound helper cache must fail closed: %q %v", args, err)
	}
}

func TestSandboxCoverageProcessCommandMasksHostAndHonorsWorkspace(t *testing.T) {
	workspace := t.TempDir()
	privateDir := filepath.Join(t.TempDir(), "private-auth")
	if err := os.MkdirAll(privateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	privateFile := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(privateFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	install := filepath.Join(t.TempDir(), "managed-cli")
	if err := os.MkdirAll(install, 0o700); err != nil {
		t.Fatal(err)
	}
	login := &runnerLoginLease{protected: []string{privateDir, privateFile, filepath.Join(workspace, "missing")}}
	input := CommandSpec{
		Argv:              []string{"sh", "-c", "true"},
		WorkingDir:        filepath.Join(workspace, "nested"),
		OwnProcessGroup:   true,
		privateBinds:      []string{privateDir},
		managedCLIInstall: install,
		runnerLogin:       login,
		environment:       map[string]string{"RUNTIME_ONLY": "ok"},
	}
	if _, err := (&processSandbox{driver: "bwrap", workspace: workspace}).command(t.Context(), CommandSpec{}, nil); err == nil {
		t.Fatal("empty argv accepted")
	}
	if _, err := (&processSandbox{driver: "unknown", workspace: workspace}).command(t.Context(), input, nil); err == nil || !strings.Contains(err.Error(), "unsupported process sandbox") {
		t.Fatalf("unknown isolation driver accepted: %v", err)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	sb := &processSandbox{driver: "bwrap", workspace: workspace, binary: "/usr/bin/true"}
	cmd, err := sb.command(context.Background(), input, []string{"RUNTIME_ONLY=old", "TMPDIR=/host/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir != workspace || lookupEnvSlice(cmd.Env, "PWD") != input.WorkingDir ||
		lookupEnvSlice(cmd.Env, "TMPDIR") != "/tmp" || lookupEnvSlice(cmd.Env, "RUNTIME_ONLY") != "ok" {
		t.Fatalf("unsafe bwrap process environment: Dir=%q, env=%q", cmd.Dir, cmd.Env)
	}
	for _, seq := range [][]string{
		{"--bind", privateDir, privateDir},
		{"--ro-bind", install, install},
		{"--tmpfs", privateDir, "--remount-ro", privateDir},
		{"--ro-bind", "/dev/null", privateFile},
		{"--chdir", input.WorkingDir},
	} {
		if !sandboxCoverageArgsHave(cmd.Args, seq...) {
			t.Fatalf("bwrap args missing required isolation %q: %q", seq, cmd.Args)
		}
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid || cmd.Cancel == nil {
		t.Fatal("conversation process not placed in cancelable process group")
	}
	if err := cmd.Cancel(); err != nil {
		t.Fatalf("cancel before process start should be harmless: %v", err)
	}
	seatbelt := &processSandbox{driver: "seatbelt", workspace: workspace, binary: "/usr/bin/true"}
	native, err := seatbelt.command(t.Context(), input, []string{"RUNTIME_ONLY=old"})
	if err != nil {
		t.Fatal(err)
	}
	if native.Dir != input.WorkingDir || lookupEnvSlice(native.Env, "RUNTIME_ONLY") != "ok" {
		t.Fatalf("seatbelt command did not preserve working directory and scoped env: %+v", native)
	}
	if len(native.Args) < 3 || native.Args[1] != "-p" || !strings.Contains(native.Args[2], "deny file-read* file-write*") {
		t.Fatalf("seatbelt profile did not mask private credentials: %q", native.Args)
	}
	if err := native.Cancel(); err != nil {
		t.Fatalf("seatbelt process-group cancel before start: %v", err)
	}
}

func TestSandboxCoveragePrivilegedDockerPolicyFailsClosed(t *testing.T) {
	ctx := WithPrivilegedSandboxSetting(context.Background(), func(context.Context) (bool, error) { return true, nil })
	lookup, _ := ctx.Value(privilegedSandboxSettingKey{}).(privilegedSandboxSettingLookup)
	if err := checkPrivilegedSandbox(ctx, lookup); err != nil {
		t.Fatalf("explicit trusted approval was rejected: %v", err)
	}
	if err := checkPrivilegedSandbox(ctx, nil); err == nil {
		t.Fatal("missing privileged policy lookup must deny")
	}
	deny := func(context.Context) (bool, error) { return false, nil }
	if err := checkPrivilegedSandbox(ctx, deny); err == nil {
		t.Fatal("disabled privileged Docker accepted")
	}
	failure := errors.New("platform setting unavailable")
	if err := checkPrivilegedSandbox(ctx, func(context.Context) (bool, error) { return false, failure }); !errors.Is(err, failure) {
		t.Fatalf("policy lookup error must deny and preserve cause: %v", err)
	}
}
