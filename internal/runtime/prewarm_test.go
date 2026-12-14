package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestPrewarmBuiltInImage(t *testing.T) {
	t.Setenv("AGENTFLOW_ISOLATED_IMAGE", "")
	bin := t.TempDir()
	t.Setenv("STAMP", filepath.Join(bin, "image"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
case "$1" in
    image) test -f "$STAMP" && grep -qx "$3" "$STAMP" ;;
    build) test -s "$4/Dockerfile" && echo "$3" >>"$STAMP" ;;
    *) exit 3 ;;
esac
`), 0755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	m := NewManager(root)
	ctx := t.Context()
	for _, recipe := range []domain.DockerfileDefinition{
		{Content: "FROM scratch"},
		{Content: IsolatedDockerfile, Files: map[string]string{"x": "test"}},
	} {
		if _, err := m.PrewarmBuiltInImage(ctx, recipe); !errors.Is(err, ErrCustomWorkspaceImage) {
			t.Fatalf("custom recipe: %v", err)
		}
	}
	recipe := domain.DockerfileDefinition{Content: isolatedDockerfileBase + seededIsolatedDockerfileCLIs}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := m.PrewarmBuiltInImage(canceled, recipe); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(os.Getenv("STAMP")); !os.IsNotExist(err) {
		t.Fatal("unexpected build")
	}
	for _, want := range []bool{false, true} {
		hit, err := m.PrewarmBuiltInImage(ctx, recipe)
		if err != nil || hit != want {
			t.Fatalf("hit=%t, want=%t err=%v", hit, want, err)
		}
	}
	if !m.DockerImageCached(ctx, recipe) {
		t.Fatal("not available to a real workspace")
	}
	rows, err := os.ReadFile(os.Getenv("STAMP"))
	if err != nil || strings.Count(string(rows), "\n") != 1 {
		t.Fatalf("duplicate builds %s %v", rows, err)
	}
	if tmp, _ := filepath.Glob(filepath.Join(root, ".prewarm-*")); len(tmp) != 0 {
		t.Fatal(tmp)
	}
}

func TestPrewarmWaitDoesNotHideProgressOrCancelOwner(t *testing.T) {
	installFakeDockerBuild(t, "exit 12")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	owner, err := lockDockerImage(ctx, "test-shared-wait")
	if err != nil {
		t.Fatal(err)
	}
	defer owner()
	var events []domain.WorkspaceImageBuildProgress
	waiter := WithDockerBuildProgress(ctx, func(e domain.WorkspaceImageBuildProgress) {
		events = append(events, e)
		if !e.Done {
			cancel()
		}
	})
	err = ensureDockerImage(waiter, t.TempDir(), slowDockerfile(), "test-shared-wait", "legacy")
	if !errors.Is(err, context.Canceled) || len(events) != 2 || events[0].Step != "正在等待共享镜像构建" || !events[1].Done || !events[1].Failed || events[0].ID != events[1].ID {
		t.Fatalf("%v %+v", err, events)
	}
	dockerImageLocks.Lock()
	defer dockerImageLocks.Unlock()
	if dockerImageLocks.active["test-shared-wait"] == nil {
		t.Fatal("owner released by waiter")
	}
}
