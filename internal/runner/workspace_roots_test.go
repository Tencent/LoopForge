package runner

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestOnlineWorkspaceRootPreservesTaskAndCheckpointPaths(t *testing.T) {
	ctx := t.Context()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldRoot := filepath.Join(base, "installed")
	firstRoot := filepath.Join(base, "first online root")
	secondRoot := filepath.Join(base, "second online root")
	completions := make(chan CompleteRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/complete") {
			var result CompleteRequest
			if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
				t.Error(err)
			}
			completions <- result
		}
		w.Write([]byte("{}"))
	}))
	defer server.Close()

	cfg := Config{ServerURL: server.URL, BootstrapToken: "local-test", StatePath: filepath.Join(base, "runner.json"), DefaultWorkspaceRoot: oldRoot}
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// This directory represents a checkout created before workspace bindings.
	old := filepath.Join(oldRoot, "runs", "existing", "workspace")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "marker"), []byte("legacy-"), 0o600); err != nil {
		t.Fatal(err)
	}

	setRoot := func(path string) domain.RunnerWorkspaceResponse {
		t.Helper()
		return d.readRunnerWorkspace(ctx, domain.RunnerWorkspaceRequest{
			Operation:             domain.RunnerWorkspaceOperationRootSettings,
			WorkspaceRootSettings: &domain.RunnerWorkspaceRootSettings{Path: path},
		})
	}
	runTask := func(task domain.RunnerTask) {
		t.Helper()
		if task.Action == "" {
			task.Command = "printf task >> marker"
		}
		d.executeTask(ctx, task)
		if result := <-completions; result.Status != domain.RunnerTaskSuccess {
			t.Fatalf("task %s: %+v", task.ID, result)
		}
	}
	info := func(runID, owner string) domain.RunnerWorkspaceResponse {
		t.Helper()
		return d.readRunnerWorkspace(ctx, domain.RunnerWorkspaceRequest{
			Operation: domain.RunnerWorkspaceOperationInfo, RunID: runID, WorkspaceRunID: owner,
			WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, IncludeHostPath: true,
		})
	}
	if response := setRoot(firstRoot); response.Status != http.StatusOK {
		t.Fatalf("first root: %+v", response)
	}
	if response := info("new", ""); response.Status != http.StatusNotFound {
		t.Fatalf("probing an unallocated workspace: %+v", response)
	}
	runTask(domain.RunnerTask{ID: "new-task", RunID: "new", Workspace: "runs/new/workspace"})
	first := filepath.Join(firstRoot, "runs", "new", "workspace")
	if response := info("new", ""); response.HostPath != first {
		t.Fatalf("first allocation = %+v, want %q", response, first)
	}

	if response := setRoot(filepath.Join(first, "nested")); response.Status != http.StatusBadRequest {
		t.Fatalf("accepted a root inside an existing checkout: %+v", response)
	}
	if response := setRoot(secondRoot); response.Status != http.StatusOK {
		t.Fatalf("second root: %+v", response)
	}
	d, err = New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.checkpointTransfers.Close()
	response := d.readRunnerWorkspace(ctx, domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationRootSettings})
	var settings domain.RunnerWorkspaceRootSettings
	if err := json.Unmarshal(response.Payload, &settings); err != nil || settings.Path != secondRoot {
		t.Fatalf("restarted Runner root = %+v (%v), want %q", response, err, secondRoot)
	}

	runTask(domain.RunnerTask{ID: "old-child-task", RunID: "old-child", Workspace: "runs/existing/workspace"})
	if data, err := os.ReadFile(filepath.Join(old, "marker")); err != nil || string(data) != "legacy-task" {
		t.Fatalf("legacy checkout after a child task = %q, %v", data, err)
	}
	if child := info("child", "new"); child.HostPath != first {
		t.Fatalf("child checkout after restart = %+v, want %q", child, first)
	}
	runTask(domain.RunnerTask{ID: "next-task", RunID: "next", Workspace: "runs/next/workspace"})
	next := filepath.Join(secondRoot, "runs", "next", "workspace")
	if response := info("next", ""); response.HostPath != next {
		t.Fatalf("next allocation = %+v, want %q", response, next)
	}
	conversation := domain.RunnerWorkspaceRequest{
		Operation: domain.RunnerWorkspaceOperationPrepare, RunID: "conversation",
		RunKind: domain.RunKindWorkspace, WorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
		Sandbox:  domain.RunnerSandbox(domain.SandboxProfile{Driver: domain.SandboxDriverNative}),
		Workflow: &domain.WorkflowDefinition{},
	}
	conversationRoot, err := d.runnerWorkspaceRoot(conversation)
	if err != nil {
		t.Fatal(err)
	}
	conversationTask, err := d.workspaceSandboxTask(conversationRoot, conversation)
	if expected := filepath.Join(secondRoot, "runs", "conversation", "workspace"); err != nil ||
		conversationRoot != expected || d.taskWorkspace(conversationTask) != expected {
		t.Fatalf("conversation allocation = %q, task = %q, error = %v", conversationRoot, d.taskWorkspace(conversationTask), err)
	}

	archive, err := runtime.CreateWorkspaceCheckpointContext(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	runTask(domain.RunnerTask{ID: "cleanup-task", RunID: "new", Workspace: "runs/new", Action: domain.RunnerTaskActionCleanupRun})
	if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup did not remove %q: %v", first, err)
	}
	upload := domain.RunnerWorkspaceRequest{
		Operation: domain.RunnerWorkspaceOperationCheckpointUpload, RunID: "new",
		WorkspaceLayout:    domain.RunnerWorkspaceLayoutShared,
		CheckpointTransfer: &domain.WorkspaceCheckpointTransfer{Size: int64(len(archive)), SHA256: fmt.Sprintf("%x", sha256.Sum256(archive))},
	}
	start := d.readRunnerWorkspace(ctx, upload)
	var manifest domain.WorkspaceCheckpointTransfer
	if err := json.Unmarshal(start.Payload, &manifest); err != nil || manifest.ID == "" {
		t.Fatalf("checkpoint upload = %+v, %v", start, err)
	}
	upload.Operation = domain.RunnerWorkspaceOperationCheckpointAppend
	upload.CheckpointTransfer = &domain.WorkspaceCheckpointTransfer{ID: manifest.ID, Data: archive}
	if appended := d.readRunnerWorkspace(ctx, upload); appended.Status != http.StatusOK {
		t.Fatalf("append checkpoint: %+v", appended)
	}
	upload.Operation = domain.RunnerWorkspaceOperationCheckpointCommit
	upload.CheckpointTransfer = &domain.WorkspaceCheckpointTransfer{ID: manifest.ID}
	if restored := d.readRunnerWorkspace(ctx, upload); restored.Status != http.StatusOK {
		t.Fatalf("commit checkpoint: %+v", restored)
	}
	legacy := "archived-before-update"
	restored := d.readRunnerWorkspace(ctx, domain.RunnerWorkspaceRequest{
		Operation: domain.RunnerWorkspaceOperationRestore, RunID: legacy,
		WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Checkpoint: archive,
	})
	if restored.Status != http.StatusOK {
		t.Fatalf("restore legacy checkpoint: %+v", restored)
	}
	for _, expected := range []string{first, filepath.Join(oldRoot, "runs", legacy, "workspace")} {
		if data, err := os.ReadFile(filepath.Join(expected, "marker")); err != nil || string(data) != "task" {
			t.Fatalf("restore at %q: %q, %v", expected, data, err)
		}
	}
}

func TestWorkspaceAllowlistChecksSettingsTasksAndWorkspaceRequests(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(base, "runner.json")
	allowlistPath := filepath.Join(statePath+".workspaces", "allowlist.json")
	approved := filepath.Join(base, "approved")
	current := filepath.Join(approved, "initial")
	outside := filepath.Join(base, "approved-other")
	for _, directory := range []string{filepath.Dir(allowlistPath), filepath.Join(current, "runs"), outside} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := json.Marshal([]string{approved})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(allowlistPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(current, "runs", "outside")
	if err := os.Symlink(outside, alias); err != nil {
		t.Fatal(err)
	}

	completed := make(chan CompleteRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/lease/renew"):
		case strings.HasSuffix(r.URL.Path, "/complete"):
			var result CompleteRequest
			if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
				t.Error(err)
			}
			completed <- result
		default:
			t.Errorf("disallowed workspace reached %s", r.URL.Path)
		}
		w.Write([]byte("{}"))
	}))
	defer server.Close()
	cfg := Config{ServerURL: server.URL, BootstrapToken: "local-test", StatePath: statePath, DefaultWorkspaceRoot: current}
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	settings := domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationRootSettings}
	response := d.readRunnerWorkspace(ctx, settings)
	var result domain.RunnerWorkspaceRootSettings
	if err := json.Unmarshal(response.Payload, &result); err != nil || result.Path != current || len(result.AllowedRoots) != 1 || result.AllowedRoots[0] != approved {
		t.Fatalf("settings = %+v, response = %+v, error = %v", result, response, err)
	}
	settings.WorkspaceRootSettings = &domain.RunnerWorkspaceRootSettings{Path: outside}
	if response := d.readRunnerWorkspace(ctx, settings); response.Status != http.StatusBadRequest {
		t.Fatalf("disallowed default root: %+v", response)
	}
	settings.WorkspaceRootSettings.Path = filepath.Join(approved, "new workspace")
	if response := d.readRunnerWorkspace(ctx, settings); response.Status != http.StatusOK {
		t.Fatalf("allowed new default root: %+v", response)
	}
	request := domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationInfo, RunID: "outside"}
	if response := d.readRunnerWorkspace(ctx, request); !strings.Contains(response.Error, errWorkspaceOutsideAllowlist.Error()) {
		t.Fatalf("workspace request through outside alias: %+v", response)
	}
	for _, path := range []string{outside, alias, filepath.Join(current, "..", "..", "approved-other")} {
		d.executeTask(ctx, domain.RunnerTask{ID: "task", Workspace: path, Command: "printf marker > marker"})
		if result := <-completed; result.Status != domain.RunnerTaskFailed || !strings.Contains(result.Error, errWorkspaceOutsideAllowlist.Error()) {
			t.Errorf("task workspace %q: %+v", path, result)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "marker")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disallowed workspace received a marker: %v", err)
	}

	if err := os.WriteFile(allowlistPath, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg); err == nil {
		t.Fatal("empty configured allowlist disabled the restriction")
	}
}
