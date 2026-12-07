package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// fakeDocker answers only the probes the image-plan helpers make. Everything
// else fails, so a test cannot accidentally rely on a real daemon.
func fakeDocker(t *testing.T, present ...string) {
	t.Helper()
	bin := t.TempDir()
	var script = "#!/bin/sh\ncase \"$*\" in\n"
	for _, image := range present {
		script += "  \"image inspect " + image + "\") exit 0 ;;\n"
	}
	script += "  \"image inspect \"*) exit 1 ;;\n  exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func isolatedSnapshot() *domain.RunnerSandboxSpec {
	return &domain.RunnerSandboxSpec{Dockerfile: &domain.DockerfileDefinition{ID: "generic-docker", Content: runtime.IsolatedDockerfile}}
}

// The built-in recipe never builds: it reuses AGENTFLOW_ISOLATED_IMAGE. Asking
// to "build" it made the first LOOP node announce a multi-minute build and then
// fail instantly because the preloaded image was missing from the daemon.
func TestDockerImagePlanDistinguishesPreloadedRuntimeImage(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "loopforge-platform:tested")

	fakeDocker(t)
	e := &Engine{}
	if !runtime.DockerfileReusesRuntimeImage(runtime.IsolatedDockerfile) {
		t.Fatal("built-in recipe does not report the preloaded platform image")
	}
	if e.dockerImageNeedsBuild(context.Background(), isolatedSnapshot()) {
		t.Fatal("a missing preloaded image is a configuration error, not a build")
	}
	if runtime.DockerfileReusesRuntimeImage("FROM debian:bookworm\n") {
		t.Fatal("custom recipe claimed the platform image")
	}

	fakeDocker(t, "loopforge-platform:tested")
	if e.dockerImageNeedsBuild(context.Background(), isolatedSnapshot()) {
		t.Fatal("preloaded runtime image produces no build, so no build notice")
	}

	// A custom Dockerfile still builds even when the platform image is present.
	custom := &domain.RunnerSandboxSpec{Dockerfile: &domain.DockerfileDefinition{ID: "custom", Content: "FROM debian:bookworm\n"}}
	if !e.dockerImageNeedsBuild(context.Background(), custom) {
		t.Fatal("uncached custom image must announce its build")
	}
}

type bindingSandbox struct {
	runtime.Sandbox
	err   error
	binds int
}

func (s *bindingSandbox) BindWorkspace(context.Context) error {
	s.binds++
	return s.err
}

// The sandbox decides whether the preloaded image matters: a running container
// keeps serving later nodes after the tag is removed, and only a container that
// must be created reports the missing image.
func TestBindDockerWorkspaceLeavesPreloadedImageToSandbox(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "loopforge-platform:tested")
	fakeDocker(t)

	e, id := checkpointFixture(t)
	running := &bindingSandbox{}
	if err := e.bindDockerWorkspace(context.Background(), id, "clarify", isolatedSnapshot(), &runEnvironment{sandbox: running}); err != nil {
		t.Fatalf("running sandbox stopped at the missing image tag: %v", err)
	}
	if running.binds != 1 {
		t.Fatalf("running sandbox was bound %d times", running.binds)
	}

	creating := &bindingSandbox{err: runtime.RuntimeImageMissingError("loopforge-platform:tested")}
	err := e.bindDockerWorkspace(context.Background(), id, "review", isolatedSnapshot(), &runEnvironment{sandbox: creating})
	if err == nil || !strings.Contains(err.Error(), "loopforge-platform:tested") || !strings.Contains(err.Error(), "AGENTFLOW_ISOLATED_IMAGE") {
		t.Fatalf("error does not name the image and its setting: %v", err)
	}
	for _, taken := range e.takePendingObservations(id) {
		if taken.event.Name == "sandbox.image.building" {
			t.Fatal("a preloaded image must not be announced as a build")
		}
	}
}
