package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestIsolatedRuntimeImageReusesInstalledImage(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "loopforge-platform:tested")
	t.Setenv("AGENTFLOW_SKIP_CODEBUDDY_INSTALL", "")
	workspace := t.TempDir()
	manager := NewManager(workspace)
	logfile := filepath.Join(t.TempDir(), "docker.log")
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_TEST_LOG"
case "$*" in
  "image inspect loopforge-platform:tested"|"image inspect --format "*) exit 0 ;;
  "image inspect $DOCKER_TEST_CACHED_IMAGE") exit 0 ;;
  "image inspect "*) exit 1 ;;
  "images "*) printf '%s\n' "$DOCKER_TEST_CACHED_IMAGE" ;;
  "inspect "*) echo 'Error: No such container' >&2; exit 1 ;;
  "exec "*) echo /workspace ;;
  "build "*|"rmi "*) exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_TEST_LOG", logfile)
	// Stored recipes and frozen run snapshots can still have the pre-gh package list.
	const oldBase = "FROM node:22-bookworm\nRUN apt-get update && apt-get install -y --no-install-recommends git openssh-client python3 ripgrep ca-certificates curl && rm -rf /var/lib/apt/lists/*\n"
	const seed = isolatedDockerfileBase + seededIsolatedDockerfileCLIs
	for _, recipe := range []struct{ name, stored, current string }{
		{"built-in", IsolatedDockerfile, IsolatedDockerfile},
		{"seeded", seed, seed},
		{"old built-in", oldBase + isolatedDockerfileCLIs, IsolatedDockerfile},
		{"old seeded", oldBase + seededIsolatedDockerfileCLIs, seed},
	} {
		t.Run(recipe.name, func(t *testing.T) {
			definition := domain.DockerfileDefinition{Content: recipe.stored}
			if !manager.DockerImageCached(t.Context(), definition) {
				t.Fatal("installed runtime image is incorrectly reported as requiring a build")
			}
			image, release, err := manager.imageCache.acquire(t.Context(), workspace, definition)
			if err != nil || image != "loopforge-platform:tested" {
				t.Fatalf("runtime image: %q %v", image, err)
			}
			release()
			if got := effectiveIsolatedDockerfile(definition).Content; got != recipe.current {
				t.Fatalf("standalone build recipe = %q, want %q", got, recipe.current)
			}
		})
	}
	definition := domain.DockerfileDefinition{Content: IsolatedDockerfile}
	sandbox := &dockerSandbox{id: "reuse-test", name: "agentflow-reuse-test", workspace: workspace, dockerfile: definition}
	if err := sandbox.ensureStarted(context.Background()); err != nil {
		t.Fatal(err)
	}
	commands, err := os.ReadFile(logfile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(commands), "build ") || !strings.Contains(string(commands), "--entrypoint sh loopforge-platform:tested -lc") {
		t.Fatalf("unexpected sandbox commands: %s", commands)
	}
	for _, custom := range []domain.DockerfileDefinition{
		{Content: oldBase + seededIsolatedDockerfileCLIs + "RUN echo custom\n"},
		{Content: oldBase + seededIsolatedDockerfileCLIs, Files: map[string]string{"custom.txt": "keep"}},
	} {
		if isolatedRuntimeImage(custom) != "" {
			t.Fatal("custom environment replaced by platform runtime")
		}
		if effectiveIsolatedDockerfile(custom).Content != custom.Content {
			t.Fatal("custom Dockerfile changed for a standalone build")
		}
	}
	t.Run("keep the standalone image for a stored recipe", func(t *testing.T) {
		t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "")
		digest := dockerImageDigest(domain.DockerfileDefinition{Content: seed})
		legacy := legacyDockerImagePrefix + digest
		t.Setenv("DOCKER_TEST_CACHED_IMAGE", legacy)
		stored := domain.DockerfileDefinition{Content: oldBase + seededIsolatedDockerfileCLIs}
		if !manager.DockerImageCached(t.Context(), stored) {
			t.Fatal("standalone image is incorrectly reported as requiring a rebuild")
		}
		scoped := manager.imageCache.prefix + digest
		image, release, err := manager.imageCache.acquire(t.Context(), workspace, stored)
		if err != nil || image != scoped {
			t.Fatalf("legacy cache was not reused as a scoped image: %q %v", image, err)
		}
		release()
		if log, err := os.ReadFile(logfile); err != nil || !strings.Contains(string(log), "tag "+legacy+" "+scoped) {
			t.Fatalf("expected legacy image to be retagged: %s %v", log, err)
		}
		t.Setenv("DOCKER_TEST_CACHED_IMAGE", scoped)
		if removed, err := manager.ReclaimCachedDockerImages(t.Context(), []domain.DockerfileDefinition{stored}); err != nil || removed != 0 {
			t.Fatalf("cache cleanup removed %d images, error: %v", removed, err)
		}
	})
}

// Removing the preloaded tag must not strand a sandbox whose container is
// already running: only creating a container needs the image.
func TestRunningSandboxOutlivesMissingRuntimeImage(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "loopforge-platform:tested")
	workspace := t.TempDir()
	name := "agentflow-missing-image-test"
	gitTools, err := dockerGitToolsDirectory(workspace, name)
	if err != nil {
		t.Fatal(err)
	}
	container, err := json.Marshal(map[string]any{
		"mounts": []map[string]any{
			{"Destination": "/workspace", "Source": workspace, "RW": true},
			{"Destination": dockerGitToolsMount, "Source": gitTools, "RW": false},
		},
		"imageID": "sha256:untagged", "cgroupnsMode": "private",
		"limits": map[string]any{"NanoCpus": 0, "Memory": 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	logfile := filepath.Join(t.TempDir(), "docker.log")
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_TEST_LOG"
case "$*" in
  "image inspect "*) exit 1 ;;
  "inspect "*)
    if [ -z "$DOCKER_TEST_CONTAINER" ]; then echo 'Error: No such container' >&2; exit 1; fi
    printf '%s\n' "$DOCKER_TEST_CONTAINER" ;;
  "start "*) exit 0 ;;
  "exec "*) echo /workspace ;;
  *) exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_TEST_LOG", logfile)
	t.Setenv("DOCKER_TEST_CONTAINER", string(container))
	definition := domain.DockerfileDefinition{Content: IsolatedDockerfile}

	running := &dockerSandbox{id: "missing-image-test", name: name, workspace: workspace, dockerfile: definition}
	if err := RefreshWorkspaceGitTools(t.Context(), running); err != nil {
		t.Fatalf("refreshing a running sandbox needed the image: %v", err)
	}
	if err := running.BindWorkspace(t.Context()); err != nil {
		t.Fatalf("binding a running sandbox needed the image: %v", err)
	}
	commands, err := os.ReadFile(logfile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(commands), "image inspect") || strings.Contains(string(commands), "run ") {
		t.Fatalf("running sandbox touched the image: %s", commands)
	}

	t.Setenv("DOCKER_TEST_CONTAINER", "")
	fresh := &dockerSandbox{id: "missing-image-test", name: name, workspace: workspace, dockerfile: definition}
	err = fresh.BindWorkspace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "loopforge-platform:tested") || !strings.Contains(err.Error(), "AGENTFLOW_ISOLATED_IMAGE") {
		t.Fatalf("creating a container without the image should name the setting: %v", err)
	}
}

// A stopped container that lacks the git tools mount would normally be
// rebuilt. Without the preloaded image it is started as it is instead, unless
// it does not enforce the current limits or privilege boundary.
func TestStoppedSandboxStartsWithoutRuntimeImageWhenRebuildIsOptional(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "loopforge-platform:tested")
	workspace := t.TempDir()
	name := "agentflow-missing-image-rebuild-test"
	inspection := func(privileged bool) string {
		raw, err := json.Marshal(map[string]any{
			"mounts":  []map[string]any{{"Destination": "/workspace", "Source": workspace, "RW": true}},
			"imageID": "sha256:untagged", "cgroupnsMode": "private", "privileged": privileged,
			"limits": map[string]any{"NanoCpus": 0, "Memory": 0},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	logfile := filepath.Join(t.TempDir(), "docker.log")
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_TEST_LOG"
case "$*" in
  "image inspect "*) exit 1 ;;
  *"len .ExecIDs"*) echo 0 ;;
  "inspect "*) printf '%s\n' "$DOCKER_TEST_CONTAINER" ;;
  "start "*) exit 0 ;;
  "exec "*) echo /workspace ;;
  *) exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_TEST_LOG", logfile)
	definition := domain.DockerfileDefinition{Content: IsolatedDockerfile}

	t.Setenv("DOCKER_TEST_CONTAINER", inspection(false))
	stopped := &dockerSandbox{id: "missing-image-rebuild-test", name: name, workspace: workspace, dockerfile: definition}
	if err := RefreshWorkspaceGitTools(t.Context(), stopped); err != nil {
		t.Fatalf("a stopped container without git tools needed the image to start: %v", err)
	}
	commands, err := os.ReadFile(logfile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(commands), "start "+name) || strings.Contains(string(commands), "\nrun ") {
		t.Fatalf("the existing container was not reused: %s", commands)
	}

	limited := &dockerSandbox{id: "missing-image-rebuild-test", name: name, workspace: workspace, dockerfile: definition, limits: dockerSandboxLimits{memoryBytes: 1 << 30}}
	err = limited.BindWorkspace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "AGENTFLOW_ISOLATED_IMAGE") {
		t.Fatalf("a container without the required limits must be rebuilt: %v", err)
	}

	t.Setenv("DOCKER_TEST_CONTAINER", inspection(true))
	privileged := &dockerSandbox{id: "missing-image-rebuild-test", name: name, workspace: workspace, dockerfile: definition}
	err = privileged.BindWorkspace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "AGENTFLOW_ISOLATED_IMAGE") {
		t.Fatalf("a container with a different privilege boundary must be rebuilt: %v", err)
	}
}

func TestInheritedPlatformEntrypoint(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  "image inspect --format {{json .Config.Entrypoint}} derived") echo '["/app/bin/agentflow"]' ;;
  "image inspect --format {{json .Config.Entrypoint}} wrapped") echo '["/usr/local/bin/init-workspace"]' ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !inheritsPlatformEntrypoint(context.Background(), "derived") || inheritsPlatformEntrypoint(context.Background(), "wrapped") {
		t.Fatal("only the inherited platform server needs a shell entrypoint")
	}
}
