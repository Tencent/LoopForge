package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestRunnerUnboundWorkspaceRootCheckoutRequiresSandbox(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "runs", "root-checkout", "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	request := domain.RunnerWorkspaceRequest{
		RunID: "root-checkout", RunKind: domain.RunKindWorkspace, RunStatus: "waiting",
		WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Operation: domain.RunnerWorkspaceOperationInfo,
	}
	ctx := context.Background()
	empty := d.readRunnerWorkspace(ctx, request)
	var info struct {
		Available    bool
		Repositories []string
		Changes      []runnerWorkspaceChange
		Warning      string
	}
	if empty.Error != "" || json.Unmarshal(empty.Payload, &info) != nil || !info.Available || len(info.Changes)+len(info.Repositories) != 0 || info.Warning != "" {
		t.Fatalf("empty workspace should remain browsable: %+v, %+v", empty, info)
	}
	cvRGit(t, workspace, "init", "-q")
	cvRGit(t, workspace, "add", "README.md")
	cvRGit(t, workspace, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "initial")
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	host := t.TempDir()
	script := filepath.Join(host, "fsmonitor.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf ran > \"$0.ran\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cvRGit(t, workspace, "config", "core.fsmonitor", script)
	t.Cleanup(func() {
		if data, err := os.ReadFile(script + ".ran"); err == nil {
			t.Errorf("runner host Git executed the configured fsmonitor: %q", data)
		}
	})

	if response := d.readRunnerWorkspace(ctx, request); response.Status != http.StatusServiceUnavailable || response.Error == "" {
		t.Errorf("root checkout Git overview without sandbox = %+v", response)
	}
	request.Operation = domain.RunnerWorkspaceOperationLog
	request.Path = "workspace"
	if response := d.readRunnerWorkspace(ctx, request); response.Status != http.StatusServiceUnavailable || response.Error == "" {
		t.Errorf("root checkout history without sandbox = %+v", response)
	}
	request.Operation = domain.RunnerWorkspaceOperationFile
	request.Path = "README.md"
	response := d.readRunnerWorkspace(ctx, request)
	var file struct{ Content string }
	if response.Error != "" || json.Unmarshal(response.Payload, &file) != nil || file.Content != "new\n" {
		t.Fatalf("working file should remain browsable: %+v, %+v", response, file)
	}
}
