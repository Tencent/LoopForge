package httpapi

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/workspaceview"
)

func TestRunWorkspaceFilesRemainBrowsableWhenConversationGitIsUnavailable(t *testing.T) {
	// The first profile fails during acquire. The second acquires a handle but
	// cannot start Docker when a Git view executes its first command.
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "missing.sock"))
	for _, tc := range []struct {
		name   string
		recipe *domain.DockerfileDefinition
	}{
		{"missing-recipe", nil},
		{"offline-daemon", &domain.DockerfileDefinition{Content: "FROM scratch"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cvBNewHTTPFixture(t)
			run := domain.Run{
				ID: "browse-" + tc.name, Kind: domain.RunKindWorkspace, Status: "waiting",
				ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID},
				WorkflowSnapshot: domain.WorkflowDefinition{
					ID: domain.ConversationWorkspaceWorkflowID, SandboxProfileID: "broken",
					SandboxSnapshot: &domain.RunnerSandboxSpec{
						Profile:    domain.SandboxProfile{ID: "broken", Driver: domain.SandboxDriverDocker},
						Dockerfile: tc.recipe,
					},
				},
			}
			if err := f.s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			checkout := filepath.Join(f.e.RunWorkspace(run.ID), "ledger")
			readme := filepath.Join(checkout, "README.md")
			mustWriteWorkspaceFile(t, readme, "original balance\n")
			mustRunWorkspaceGit(t, checkout, "init", "-q")
			mustRunWorkspaceGit(t, checkout, "add", "README.md")
			mustRunWorkspaceGit(t, checkout, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "initial balance")
			commit, err := exec.Command("git", "-C", checkout, "rev-parse", "HEAD").Output()
			if err != nil {
				t.Fatal(err)
			}
			head := strings.TrimSpace(string(commit))
			mustWriteWorkspaceFile(t, readme, "updated balance\n")
			get := func(t *testing.T, path string, status int, target any) {
				t.Helper()
				res := cvBRequest(t, f, http.MethodGet, "/api/runs/"+run.ID+"/workspace"+path, nil, true)
				if res.Code != status {
					t.Fatalf("GET %q = %d: %s", path, res.Code, res.Body.String())
				}
				if err := json.Unmarshal(res.Body.Bytes(), target); err != nil {
					t.Fatal(err)
				}
			}
			var info struct {
				Available, GitUnavailable bool
				Changes                   []workspaceview.Change
				Repositories              []string
				Warning                   string
			}
			get(t, "", http.StatusOK, &info)
			if !info.Available || !info.GitUnavailable || info.Warning == "" || len(info.Changes) != 0 || len(info.Repositories) != 1 || info.Repositories[0] != "ledger" {
				t.Errorf("workspace overview = %+v", info)
			}
			var tree struct{ Entries []workspaceview.Entry }
			get(t, "/tree?path=ledger", http.StatusOK, &tree)
			if len(tree.Entries) != 1 || tree.Entries[0].Path != "ledger/README.md" {
				t.Errorf("tree = %+v", tree)
			}
			var file struct{ Content string }
			get(t, "/file?path=ledger/README.md", http.StatusOK, &file)
			if file.Content != "updated balance\n" {
				t.Errorf("working file = %q", file.Content)
			}
			var search struct{ Results []workspaceview.SearchResult }
			get(t, "/search?q=updated", http.StatusOK, &search)
			if len(search.Results) != 1 || search.Results[0].Path != "ledger/README.md" {
				t.Errorf("search = %+v", search)
			}

			for _, path := range []string{"/log?repository=ledger", "/commit?repository=ledger&id=" + head, "/diff?path=ledger/README.md"} {
				t.Run(strings.Split(path[1:], "?")[0], func(t *testing.T) {
					var result struct {
						GitUnavailable bool
						Warning, Diff  string
						Commits        []workspaceview.Commit
						Files          []workspaceview.CommitFile
					}
					get(t, path, http.StatusOK, &result)
					if !result.GitUnavailable || result.Warning == "" || result.Diff != "" || len(result.Commits)+len(result.Files) != 0 {
						t.Errorf("Git view %s = %+v", path, result)
					}
				})
			}
			var recorded []gitwork.ReviewDiff
			get(t, "/diff?base=recorded", http.StatusOK, &recorded)
			if len(recorded) != 1 || recorded[0].Repository != "ledger" || recorded[0].Problem != "diff_unavailable" {
				t.Errorf("recorded diff = %+v", recorded)
			}
			var historical struct{ Error string }
			get(t, "/file?path=ledger/README.md&ref="+head, http.StatusServiceUnavailable, &historical)
			if historical.Error == "" {
				t.Error("missing historical file error")
			}
		})
	}
}
