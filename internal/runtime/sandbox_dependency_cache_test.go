package runtime

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestSandboxDependencyCacheSurvivesRecyclingAndFinalCleanup(t *testing.T) {
	manager := NewManager(t.TempDir())
	profile := domain.SandboxProfile{ID: "build", Driver: domain.SandboxDriverDocker, DependencyCache: true}
	if err := os.MkdirAll(manager.RunWorkspace("run-a"), 0700); err != nil {
		t.Fatal(err)
	}
	cache, err := prepareDependencyCache(manager.dependencyCacheRoot("run-a"), "sha256:one", profile)
	if err != nil {
		t.Fatal(err)
	}
	download := filepath.Join(cache, "package.tgz")
	if err := os.WriteFile(download, []byte("download"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.RecycleRun("run-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(manager.RunWorkspace("run-a")); !os.IsNotExist(err) {
		t.Fatalf("workspace remained after recycling: %v", err)
	}
	if _, err := manager.ReclaimExcept(nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := prepareDependencyCache(manager.dependencyCacheRoot("run-a"), "sha256:one", profile)
	if err != nil || reopened != cache {
		t.Fatalf("the same image did not reopen its workspace cache: %q %v", reopened, err)
	}
	if contents, err := os.ReadFile(download); err != nil || string(contents) != "download" {
		t.Fatalf("could not recover downloaded package: %q %v", contents, err)
	}
	for _, other := range []struct {
		id    string
		image string
	}{
		{"run-b", "sha256:one"},
		{"run-a", "sha256:two"},
	} {
		dir, err := prepareDependencyCache(manager.dependencyCacheRoot(other.id), other.image, profile)
		if err != nil || dir == cache {
			t.Fatalf("cache must distinguish workspaces and images: %q %v", dir, err)
		}
	}
	if err := manager.DestroyRun("run-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("final cleanup left dependency cache: %v", err)
	}
	if _, err := os.Stat(manager.dependencyCacheRoot("run-b")); err != nil {
		t.Fatalf("deleting another workspace removed this cache: %v", err)
	}
}

func TestSandboxDependencyCacheRejectsUnsafeDirectoriesAndUIDs(t *testing.T) {
	workspaceRoot := t.TempDir()
	manager := NewManager(workspaceRoot)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(workspaceRoot, dependencyCacheDirectory)); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareDependencyCache(manager.dependencyCacheRoot("run-a"), "sha256:one", domain.SandboxProfile{}); err == nil {
		t.Fatal("cache accepted a symlink at its parent directory")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("cache wrote outside its workspace root: %v %v", entries, err)
	}
	for _, test := range []struct {
		user string
		host int
		want bool
	}{
		{"", 0, true},
		{"root", 1000, true},
		{"0:0", 1000, true},
		{"1000:1001", 1000, true},
		{"1001:1001", 1000, false},
		{"named-user", 1000, false},
	} {
		if ok := dependencyCacheImageUser(test.user, test.host); ok != test.want {
			t.Errorf("dependencyCacheImageUser(%q,%d) = %t, want %t", test.user, test.host, ok, test.want)
		}
	}
}

func TestSandboxDependencyCacheDefaultsRequireAUsableDockerMount(t *testing.T) {
	bin := t.TempDir()
	docker := filepath.Join(bin, "docker")
	if err := os.WriteFile(docker, []byte(`#!/bin/sh
case "$1" in
  context) printf 'unix:///var/run/docker.sock\n' ;;
  image) printf 'sha256:build|%s\n' "$LOOPFORGE_TEST_CACHE_USER" ;;
  exec) test "$LOOPFORGE_TEST_CACHE_WRITABLE" = true ;;
  *) exit 1 ;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "")
	manager := NewManager(t.TempDir())
	sandbox := dockerSandbox{
		name:    "test-cache-sandbox",
		profile: domain.SandboxProfile{ID: "sample", Driver: domain.SandboxDriverDocker, DependencyCache: true},
		requirements: SandboxRequirements{
			dependencyCacheRoot: manager.dependencyCacheRoot("run-a"),
		},
	}
	t.Setenv("LOOPFORGE_TEST_CACHE_USER", "named-image-user")
	if got := sandbox.dependencyCacheDirectory(t.Context(), "image"); got != "" {
		t.Fatalf("enabled cache for an unverified image user: %q", got)
	}
	t.Setenv("LOOPFORGE_TEST_CACHE_USER", "root")
	source := sandbox.dependencyCacheDirectory(t.Context(), "image")
	if source == "" {
		t.Fatal("usable Docker image did not get a cache directory")
	}
	if !sandbox.matchesDependencyCacheMount(source, "sha256:build") || sandbox.matchesDependencyCacheMount(source, "sha256:other") {
		t.Fatal("warm container must match the exact image's cache")
	}
	sandbox.profile.Environment = map[string]string{"EXAMPLE": "1"}
	if sandbox.matchesDependencyCacheMount(source, "sha256:build") {
		t.Fatal("warm container cannot reuse another profile's cache")
	}
	t.Setenv("DOCKER_HOST", "ssh://example.invalid")
	if got := sandbox.dependencyCacheDirectory(t.Context(), "image"); got != "" {
		t.Fatalf("remote Docker unexpectedly got a local bind: %q", got)
	}
	t.Setenv("DOCKER_HOST", "")
	t.Setenv("LOOPFORGE_TEST_CACHE_WRITABLE", "false")
	sandbox.dependencyCacheReady = sandbox.probeDependencyCache(t.Context())
	if got := sandbox.dependencyCacheEnvironment(); len(got) != 0 {
		t.Fatalf("unwritable cache changed package-manager configuration: %v", got)
	}
	t.Setenv("LOOPFORGE_TEST_CACHE_WRITABLE", "true")
	sandbox.dependencyCacheReady = sandbox.probeDependencyCache(t.Context())
	cacheEnv := sandbox.dependencyCacheEnvironment()
	if got := cacheEnv["PIP_CACHE_DIR"]; got != dependencyCacheMount+"/pip" {
		t.Fatalf("writable cache did not configure package downloads: %q", got)
	}
	if cacheEnv["YARN_GLOBAL_FOLDER"] != dependencyCacheMount+"/yarn" {
		t.Fatalf("Yarn global downloads do not use the writable cache: %v", cacheEnv)
	}
	for _, setting := range []string{"YARN_CACHE_FOLDER", "YARN_ENABLE_GLOBAL_CACHE"} {
		if _, present := cacheEnv[setting]; present {
			t.Fatalf("%s overrides the project's Yarn cache", setting)
		}
	}
	sandbox.profile.Privileged = true
	if got := sandbox.dependencyCacheDirectory(t.Context(), "image"); got != "" {
		t.Fatalf("mounted package downloads in a privileged Docker sandbox: %q", got)
	}
}

func TestSandboxDependencyCacheSweepsExpiredInactiveWorkspaces(t *testing.T) {
	manager := NewManager(t.TempDir())
	now := time.Now()
	old := now.Add(-dependencyCacheMaxAge - time.Hour)
	for _, run := range []string{"active", "abandoned", "locked", "fresh"} {
		root := manager.dependencyCacheRoot(run)
		if _, err := prepareDependencyCache(root, "sha256:one", domain.SandboxProfile{}); err != nil {
			t.Fatal(err)
		}
		if run != "fresh" {
			if err := os.Chtimes(root, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	lock, err := manager.acquireLock(t.Context(), "locked")
	if err != nil {
		t.Fatal(err)
	}
	defer unlockFile(lock)
	if err := manager.ReclaimDependencyCaches([]string{"active"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(manager.dependencyCacheRoot("abandoned")); !os.IsNotExist(err) {
		t.Fatalf("cache sweep missed abandoned workspace: %v", err)
	}
	for _, run := range []string{"active", "locked", "fresh"} {
		if _, err := os.Stat(manager.dependencyCacheRoot(run)); err != nil {
			t.Fatalf("cache sweep deleted %q: %v", run, err)
		}
	}
}

func TestRunnerProjectCacheSurvivesCleanupAndSeparatesScopes(t *testing.T) {
	base := t.TempDir()
	cache := filepath.Join(base, "cache")
	manager := NewManager(filepath.Join(base, "work"))
	profile := domain.SandboxProfile{Driver: "docker", DependencyCache: true}
	root := func(server, machine, project string) string {
		return (SandboxRequirements{}).WithProjectCache(cache, server, machine, project).dependencyCacheRoot
	}
	first := root("server", "runner", "../project")
	if filepath.Dir(first) != cache {
		t.Fatalf("external project id escaped cache: %s", first)
	}
	dir, err := prepareDependencyCache(first, "image", profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "download"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.DestroyRun("run-a"); err != nil {
		t.Fatal(err)
	}
	if err := manager.ReclaimDependencyCaches(nil, time.Now().Add(2*dependencyCacheMaxAge)); err != nil {
		t.Fatal(err)
	}
	again, err := prepareDependencyCache(root("server", "runner", "../project"), "image", profile)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(again, "download")); err != nil || string(data) != "data" {
		t.Fatalf("lost download: %v", err)
	}
	for _, other := range []string{root("server", "runner", "project"), root("other", "runner", "../project"), root("server", "other", "../project")} {
		if other == first || other == "" {
			t.Fatalf("scope collision: %q", other)
		}
	}
	if root("server", "runner", "") != "" {
		t.Fatal("enabled cache without a project")
	}
}
