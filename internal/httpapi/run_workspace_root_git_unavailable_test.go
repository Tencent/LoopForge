package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestRunWorkspaceRootCheckoutDoesNotFallBackToHostGit(t *testing.T) {
	testRunWorkspaceGitIsolation(t, false, true)
}

func TestRunRepositoryFreeSOPCheckoutDoesNotFallBackToHostGit(t *testing.T) {
	testRunWorkspaceGitIsolation(t, false, false)
}

func TestRunWorkspaceBoundCheckoutDoesNotFallBackToHostGit(t *testing.T) {
	testRunWorkspaceGitIsolation(t, true, false)
}

func testRunWorkspaceGitIsolation(t *testing.T, bound, conversation bool) {
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "missing.sock"))
	f := cvBNewHTTPFixture(t)
	run := domain.Run{
		ID: "root-checkout", Kind: domain.RunKindWorkspace, Status: "waiting",
		ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID},
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID: domain.ConversationWorkspaceWorkflowID, SandboxProfileID: "broken",
			SandboxSnapshot: &domain.RunnerSandboxSpec{
				Profile: domain.SandboxProfile{ID: "broken", Driver: domain.SandboxDriverDocker},
			},
		},
	}
	repoDir, label := "", "workspace"
	if !conversation {
		run.Kind = ""
		run.WorkflowSnapshot.ID = "sop-run"
	}
	if bound {
		repoDir, label = "configured", "configured"
		run.Repositories = []domain.RepositoryContext{{RepositoryID: "configured", Name: "configured", WorkspaceDir: repoDir}}
	}
	readme := filepath.ToSlash(filepath.Join(repoDir, "README.md"))
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	checkout := filepath.Join(f.e.RunWorkspace(run.ID), repoDir)
	mustWriteWorkspaceFile(t, filepath.Join(checkout, "README.md"), "old\n")
	mustRunWorkspaceGit(t, checkout, "init", "-q")
	mustRunWorkspaceGit(t, checkout, "add", "README.md")
	mustRunWorkspaceGit(t, checkout, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "initial")
	head := cvBGit(t, checkout, "rev-parse", "HEAD")
	mustWriteWorkspaceFile(t, filepath.Join(checkout, "README.md"), "new\n")

	// Git status in an untrusted checkout can run core.fsmonitor. This benign
	// sentinel is on the host, not in the conversation workspace.
	host := t.TempDir()
	script := filepath.Join(host, "fsmonitor.sh")
	marker := script + ".ran"
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf ran > \"$0.ran\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustRunWorkspaceGit(t, checkout, "config", "core.fsmonitor", script)
	t.Cleanup(func() {
		if data, err := os.ReadFile(marker); err == nil {
			t.Errorf("host Git executed the configured fsmonitor: %q", data)
		}
	})

	get := func(path string, want int, target any) {
		t.Helper()
		res := cvBRequest(t, f, http.MethodGet, "/api/runs/"+run.ID+"/workspace"+path, nil, true)
		if res.Code != want {
			t.Errorf("GET %q = %d, want %d: %s", path, res.Code, want, res.Body.String())
		}
		if err := json.Unmarshal(res.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	var info struct {
		Available, GitUnavailable bool
		Changes                   []workspaceChange
		Repositories              []string
		Warning                   string
	}
	get("", http.StatusOK, &info)
	if !info.Available || !info.GitUnavailable || info.Warning == "" || len(info.Changes) != 0 || len(info.Repositories) != 1 || info.Repositories[0] != label {
		t.Errorf("workspace overview = %+v", info)
	}
	for _, path := range []string{
		"/log?repository=" + label, "/commit?repository=" + label + "&id=" + head,
		"/diff?path=" + readme,
	} {
		var result struct {
			GitUnavailable bool
			Warning, Diff  string
			Commits        []workspaceCommit
			Files          []workspaceCommitFile
		}
		get(path, http.StatusOK, &result)
		if !result.GitUnavailable || result.Warning == "" || result.Diff != "" || len(result.Commits)+len(result.Files) != 0 {
			t.Errorf("Git view %s = %+v", path, result)
		}
	}
	var historical struct{ Error string }
	get("/file?path="+readme+"&ref="+head, http.StatusServiceUnavailable, &historical)
	if historical.Error == "" {
		t.Error("missing historical file error")
	}
	var file struct{ Content string }
	get("/file?path="+readme, http.StatusOK, &file)
	if file.Content != "new\n" {
		t.Errorf("working file = %q", file.Content)
	}
}
