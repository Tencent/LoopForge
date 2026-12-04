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
	testRunnerWorkspaceGitIsolation(t, domain.RunnerWorkspaceLayoutShared, false, true)
}

func TestRunnerRepositoryFreeSOPCheckoutRequiresSandbox(t *testing.T) {
	testRunnerWorkspaceGitIsolation(t, domain.RunnerWorkspaceLayoutShared, false, false)
}

func TestRunnerBoundCheckoutRequiresSandbox(t *testing.T) {
	for _, layout := range []string{domain.RunnerWorkspaceLayoutShared, ""} {
		name := layout
		if name == "" {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) { testRunnerWorkspaceGitIsolation(t, layout, true, false) })
	}
}

func testRunnerWorkspaceGitIsolation(t *testing.T, layout string, bound, conversation bool) {
	root := t.TempDir()
	workspace := filepath.Join(root, "runs", "root-checkout")
	if layout == domain.RunnerWorkspaceLayoutShared {
		workspace = filepath.Join(workspace, "workspace")
	}
	repoDir, label := "", "workspace"
	if bound {
		repoDir, label = "configured", "configured"
	}
	checkout := filepath.Join(workspace, repoDir)
	readme := filepath.ToSlash(filepath.Join(repoDir, "README.md"))
	if err := os.MkdirAll(checkout, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "README.md"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	request := domain.RunnerWorkspaceRequest{
		RunID: "root-checkout", RunKind: domain.RunKindWorkspace, RunStatus: "waiting",
		WorkspaceLayout: layout, Operation: domain.RunnerWorkspaceOperationInfo,
	}
	if !conversation {
		request.RunKind = ""
	}
	if bound {
		request.Repositories = []domain.RepositoryContext{{RepositoryID: "configured", Name: "configured", WorkspaceDir: repoDir}}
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
	cvRGit(t, checkout, "init", "-q")
	cvRGit(t, checkout, "add", "README.md")
	cvRGit(t, checkout, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "initial")
	if err := os.WriteFile(filepath.Join(checkout, "README.md"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	host := t.TempDir()
	script := filepath.Join(host, "fsmonitor.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf ran > \"$0.ran\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cvRGit(t, checkout, "config", "core.fsmonitor", script)
	t.Cleanup(func() {
		if data, err := os.ReadFile(script + ".ran"); err == nil {
			t.Errorf("runner host Git executed the configured fsmonitor: %q", data)
		}
	})

	overview := d.readRunnerWorkspace(ctx, request)
	var unavailable struct {
		Available, GitUnavailable bool
		Changes                   []runnerWorkspaceChange
		Warning                   string
	}
	if overview.Status != http.StatusOK || overview.Error != "" || json.Unmarshal(overview.Payload, &unavailable) != nil ||
		!unavailable.Available || !unavailable.GitUnavailable || unavailable.Warning == "" || len(unavailable.Changes) != 0 {
		t.Errorf("root checkout Git overview without sandbox = %+v, parsed %+v", overview, unavailable)
	}
	request.Operation = domain.RunnerWorkspaceOperationLog
	request.Path = label
	if response := d.readRunnerWorkspace(ctx, request); response.Status != http.StatusServiceUnavailable || response.Error == "" {
		t.Errorf("root checkout history without sandbox = %+v", response)
	}
	request.Operation = domain.RunnerWorkspaceOperationFile
	request.Path = readme
	response := d.readRunnerWorkspace(ctx, request)
	var file struct{ Content string }
	if response.Error != "" || json.Unmarshal(response.Payload, &file) != nil || file.Content != "new\n" {
		t.Fatalf("working file should remain browsable: %+v, %+v", response, file)
	}
}
