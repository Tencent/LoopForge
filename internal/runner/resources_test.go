package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestResourceReleaseHonorsWorkspaceFence(t *testing.T) {
	d := &Daemon{}
	gate := d.workspaceGate("run-test")
	gate.RLock()
	defer gate.RUnlock()
	reply := d.handleResources(t.Context(), &domain.ResourceQuery{Release: "run-test", IDs: []string{"old"}})
	if reply.Status != 409 {
		t.Fatal(reply)
	}
	d.runSandboxes = map[string]*runSandbox{"active": {runID: "run-test", active: 1}}
	w := domain.WorkspaceUsage{RunID: "run-test"}
	d.annotateResources(&w)
	if !w.Busy {
		t.Fatal("active sandbox should be protected")
	}
}

func TestResourceInventoryDocker(t *testing.T) {
	if os.Getenv("LOOPFORGE_RESOURCE_DOCKER_TEST") != "1" {
		t.Skip("requires a local Docker daemon with alpine:3.22")
	}
	root := t.TempDir()
	id := fmt.Sprintf("run-%d", time.Now().UnixNano())
	dir := filepath.Join(root, "runs", id, "workspace")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "keep")
	if err := os.WriteFile(marker, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	name := "agentflow-rt-run-" + id + "-abcdef123456"
	docker := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v", out, err)
		}
		return strings.TrimSpace(string(out))
	}
	create := func(n, path string) string {
		cid := docker("run", "--pull=never", "-d", "--name", n, "-v", path+":/workspace", "alpine:3.22", "sleep", "120")
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", cid).Run() })
		return cid
	}
	main := create(name, dir)
	browser := create(name+"-browser", dir)
	other := create(name+"-other", t.TempDir())
	docker("stop", "-t", "0", browser)
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	call := func(q *domain.ResourceQuery) domain.RunnerWorkspaceResponse {
		ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
		defer stop()
		return d.readRunnerWorkspace(ctx, domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationResources, Resources: q})
	}
	var m domain.MachineUsage
	reply := call(&domain.ResourceQuery{Sizes: true})
	if err := json.Unmarshal(reply.Payload, &m); err != nil || len(m.Workspaces) != 1 {
		t.Fatalf("%s %v", reply.Payload, err)
	}
	w := m.Workspaces[0]
	if w.Bytes == nil || *w.Bytes != 4 || len(w.Containers) != 2 {
		t.Fatalf("inventory: %s", reply.Payload)
	}
	for _, c := range w.Containers {
		if c.Writable == nil || c.ID == main && (c.Memory == nil || c.CPU == nil) || c.ID == browser && c.State != "exited" {
			t.Fatalf("stats: %s", reply.Payload)
		}
	}
	if r := call(&domain.ResourceQuery{Release: id, IDs: []string{main, other}}); r.Status != 409 {
		t.Fatal("stale or foreign container accepted")
	}
	if r := call(&domain.ResourceQuery{Release: id, IDs: []string{main, browser}}); r.Status != 200 {
		t.Fatal(r)
	}
	if docker("inspect", "-f", "{{.State.Status}}", other) != "running" {
		t.Fatal("unrelated container touched")
	}
	if got := docker("ps", "-aq", "--filter", "id="+main, "--filter", "id="+browser); got != "" {
		t.Fatal("residual containers", got)
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != "keep" {
		t.Fatal("workspace modified")
	}
}

func TestResourceSharedCheckoutOwnership(t *testing.T) {
	d := Daemon{}
	for _, tc := range []struct {
		name string
		busy bool
	}{
		{"agentflow-rt-run-run-a-0123456789ab", false},
		{"agentflow-rt-run-run-a-0123456789ab-browser", false},
		{"agentflow-rt-run-run-a-child-0123456789ab", true},
		{"agentflow-rt-run-run-a-wrong", true},
		{"agentflow-rt-task-123", true},
	} {
		w := domain.WorkspaceUsage{RunID: "run-a", Containers: []domain.ContainerUsage{{Name: tc.name}}}
		d.annotateResources(&w)
		if w.Busy != tc.busy {
			t.Errorf("name %q, busy %v", tc.name, w.Busy)
		}
	}
}
