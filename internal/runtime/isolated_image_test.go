package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestIsolatedRuntimeImageReusesInstalledImage(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "loopforge-platform:tested")
	workspace := t.TempDir()
	logfile := filepath.Join(t.TempDir(), "docker.log")
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_TEST_LOG"
case "$*" in
  "image inspect loopforge-platform:tested") exit 0 ;;
  "inspect "*) echo 'Error: No such container' >&2; exit 1 ;;
  "exec "*) echo /workspace ;;
  "build "*) exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_TEST_LOG", logfile)
	definition := domain.DockerfileDefinition{Content: IsolatedDockerfile}
	if !NewManager(workspace).DockerImageCached(context.Background(), definition) {
		t.Fatal("installed runtime image is incorrectly reported as requiring a build")
	}
	image, err := dockerImageCache(workspace).ensureDockerImage(context.Background(), workspace, definition)
	if err != nil || image != "loopforge-platform:tested" {
		t.Fatalf("runtime image: %q %v", image, err)
	}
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
	for _, custom := range []domain.DockerfileDefinition{{Content: "FROM custom\n"}, {Content: IsolatedDockerfile, Files: map[string]string{"custom.txt": "keep"}}} {
		if isolatedRuntimeImage(custom) != "" {
			t.Fatal("custom environment replaced by platform runtime")
		}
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

func TestRunnerAdoptsLegacyCacheOutsidePlatformCollection(t *testing.T) {
	root := t.TempDir()
	recipe := domain.DockerfileDefinition{ID: "handoff", Content: "FROM scratch\n"}
	legacy := cachedDockerImageName(recipe)
	logfile := filepath.Join(root, "commands")
	t.Setenv("LEGACY_IMAGE", legacy)
	t.Setenv("DOCKER_TEST_LOG", logfile)
	bin := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_TEST_LOG"
case "$1 $2" in
  "image inspect") test "$3" = "$LEGACY_IMAGE" ;;
  "tag $LEGACY_IMAGE") exit 0 ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	sb, err := OpenRemoteSandbox(t.Context(), "refund", root, domain.SandboxProfile{Driver: "docker"}, SandboxRequirements{}, SandboxResources{Dockerfile: recipe})
	if err != nil {
		t.Fatal(err)
	}
	runner := sb.(*dockerSandbox)
	image, err := runner.imageCache.ensureDockerImage(t.Context(), root, recipe)
	if err != nil || image != "loopforge-runner/"+legacy {
		t.Fatalf("adopted runner image = %q, err = %v", image, err)
	}
	collector := dockerImageCache(t.TempDir())
	if stale := collector.staleCachedDockerImages([]string{image, legacy}, nil, nil); len(stale) != 0 {
		t.Fatalf("platform collector claimed runner or unowned images: %v", stale)
	}
	commands, err := os.ReadFile(logfile)
	if err != nil || !strings.Contains(string(commands), "tag "+legacy+" "+image+"\n") || strings.Contains(string(commands), "build ") {
		t.Fatalf("expected warm retag without a rebuild: %s, %v", commands, err)
	}
}
