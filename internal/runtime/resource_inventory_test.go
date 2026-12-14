package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestResourceCheckoutRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "runs")
	dir := filepath.Join(root, "run-a", "workspace")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	rr := ResourceRoots{Roots: []string{root}, RunnerBase: func(string) string { return base }}
	name := "agentflow-rt-run-run-a-123456abcdef"
	if got := rr.owner(name, dir); got != "run-a" {
		t.Fatal(got)
	}
	for _, path := range []string{dir + "/nested", filepath.Dir(dir), filepath.Join(root, "run-a", "other"), filepath.Join(base, "runs-2", "run-a", "workspace")} {
		if got := rr.owner(name, path); got != "" {
			t.Fatal(path, got)
		}
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	if got := rr.owner(name, dir); got != "" {
		t.Fatal("followed symlink", got)
	}
}

func TestResourceSelectionDocker(t *testing.T) {
	if os.Getenv("LOOPFORGE_RESOURCE_DOCKER_TEST") != "1" {
		t.Skip("requires Docker and alpine:3.22")
	}
	docker := func(args ...string) string {
		t.Helper()
		b, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, b)
		}
		return strings.TrimSpace(string(b))
	}
	create := func(name string) string {
		id := docker("create", "--pull=never", "--network", "none", "--name", name, "alpine:3.22", "true")
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
		return id
	}
	name := fmt.Sprintf("agentflow-run-selection-%d", time.Now().UnixNano())
	old := create(name)
	ctx := WithSelectedContainers(t.Context(), []domain.ContainerUsage{{ID: old, Name: name}})
	docker("rm", old)
	replacement := create(name)
	browser := create(name + "-browser")
	if err := removeDockerWorkspaceContainers(ctx, name); err != nil {
		t.Fatal(err)
	}
	if docker("inspect", "--format", "{{.Id}}", name) != replacement || docker("inspect", "--format", "{{.Id}}", name+"-browser") != browser {
		t.Fatal("removed a new or unselected container")
	}
}
