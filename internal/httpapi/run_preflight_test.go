package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestWorkflowRunPreflightIsReadOnly(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	workflow := domain.WorkflowDefinition{
		ID: "preflight-flow", Name: "Delivery", ProjectID: "platform",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{
			ID: "build", Name: "Build each repository", Type: "script", ScriptLanguage: "shell",
			Script: "true", ExecutionScope: domain.ExecutionScopeRepositories,
		}},
	}
	if err := store.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	project, _ := store.Project("platform")
	project.DefaultRepositoryID = ""
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "preflight-issue", ProjectID: project.ID, Title: "Delivery request", WorkflowID: workflow.ID, Status: "todo"}
	if err := store.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	execution := engine.New(store, runtime.NewManager(t.TempDir()))
	execution.ConfigureExecution("", "", 0, false)
	handler := New(store, execution, tracker.NewService(), "", "")

	req := map[string]any{"workflowId": workflow.ID, "projectId": project.ID, "repositoryId": ""}
	blocked := requestJSON[engine.SOPRunPreflight](t, handler, http.MethodPost, "/api/runs/preflight", req, http.StatusOK)
	if !strings.Contains(blocked.Blocker, "Build each repository") {
		t.Fatalf("missing repository should identify the step: %+v", blocked)
	}
	repository := domain.Repository{
		ID: "preflight-code", ProjectID: project.ID, Name: "示例仓库",
		Provider: domain.RepositoryProviderHTTPS, CloneURL: "https://git.example.test/code.git", DefaultBranch: "main",
	}
	if err := store.PutRepository(repository); err != nil {
		t.Fatal(err)
	}
	project.DefaultRepositoryID = repository.ID
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	// Simulate a legacy issue without a saved assignee. Preflight can resolve
	// the project owner without writing it back.
	if err := store.DB.Table("issues").Where("id = ?", issue.ID).Update("assignee_user_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	originalIssue, _ := store.Issue(issue.ID)
	if originalIssue.AssigneeUserID != 0 {
		t.Fatalf("legacy issue has an assignee: %d", originalIssue.AssigneeUserID)
	}
	req["repositoryId"] = repository.ID
	manual := requestJSON[engine.SOPRunPreflight](t, handler, http.MethodPost, "/api/runs/preflight", req, http.StatusOK)
	issueCheck := requestJSON[engine.SOPRunPreflight](t, handler, http.MethodPost, "/api/issues/"+issue.ID+"/dispatch-preflight", nil, http.StatusOK)
	for tool, args := range map[string]any{
		"issues_dispatch_preflight": map[string]any{"path": map[string]string{"id": issue.ID}},
		"runs_preflight":            map[string]any{"body": req},
	} {
		var rpc struct {
			Result struct {
				Content struct {
					Status int                    `json:"status"`
					Data   engine.SOPRunPreflight `json:"data"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
		request := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(call))
		request.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request)
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rpc.Result.Content.Status != 200 || rpc.Result.Content.Data.WorkflowID != workflow.ID || rpc.Result.Content.Data.Blocker != "" {
			t.Fatalf("%s preflight: %s", tool, rec.Body.String())
		}
	}
	for _, check := range []engine.SOPRunPreflight{manual, issueCheck} {
		if check.Blocker != "" || check.WorkflowID != workflow.ID || check.ResponsibleUser == "" || len(check.Repositories) != 1 || check.Repositories[0] != repository.Name || len(check.Warnings) == 0 {
			t.Fatalf("wrong readiness for selected repository: %+v", check)
		}
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	english := httptest.NewRequest(http.MethodPost, "/api/runs/preflight", bytes.NewReader(raw))
	english.Header.Set("Content-Type", "application/json")
	english.Header.Set("Accept-Language", "en-US")
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, english)
	if reply.Code != http.StatusOK {
		t.Fatalf("English preflight status: %d, response: %s", reply.Code, reply.Body)
	}
	var check engine.SOPRunPreflight
	if err := json.Unmarshal(reply.Body.Bytes(), &check); err != nil {
		t.Fatal(err)
	}
	if check.Blocker != "" || len(check.Repositories) != 1 || check.Repositories[0] != repository.Name ||
		len(check.Warnings) != 1 || !strings.Contains(check.Warnings[0], "Repository \"示例仓库\" has no Git token for its host.") {
		t.Fatalf("wrong English preflight or lost user content: %+v", check)
	}
	savedWorkflow, _ := store.Workflow(workflow.ID)
	draft := savedWorkflow
	draft.Nodes = []domain.WorkflowNode{{ID: "gate", Name: "Draft gate", Type: "approval"}}
	req["draft"] = draft
	preview := requestJSON[engine.SOPRunPreflight](t, handler, http.MethodPost, "/api/runs/preflight", req, http.StatusOK)
	if preview.Blocker != "" || len(preview.Steps) != 1 || preview.Steps[0].Name != "Draft gate" {
		t.Fatalf("preflight did not inspect the unsaved steps: %+v", preview)
	}
	requestJSON[map[string]string](t, handler, http.MethodPost, "/api/runs", req, http.StatusBadRequest)
	draft.ProjectID = "another-project"
	req["draft"] = draft
	requestJSON[map[string]string](t, handler, http.MethodPost, "/api/runs/preflight", req, http.StatusBadRequest)
	storedWorkflow, _ := store.Workflow(workflow.ID)
	if storedWorkflow.Revision != savedWorkflow.Revision || storedWorkflow.Nodes[0].ID != "build" {
		t.Fatalf("draft preflight modified the saved workflow: %+v", storedWorkflow)
	}
	storedIssue, _ := store.Issue(issue.ID)
	if storedIssue.Status != originalIssue.Status || storedIssue.AssigneeUserID != originalIssue.AssigneeUserID ||
		!storedIssue.UpdatedAt.Equal(originalIssue.UpdatedAt) || storedIssue.LatestTaskID != "" || len(store.Runs()) > 0 || len(store.Tasks()) > 0 {
		t.Fatalf("preflight modified execution state: %+v", storedIssue)
	}
}

func TestWorkflowArchiveRetainsDefinitionAndBlocksNewRuns(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	workflow := domain.WorkflowDefinition{
		ID: "archive-flow", Name: "Archive me", ProjectID: "platform",
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "gate", Name: "Confirm", Type: "approval"}},
	}
	if err := store.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	execution := engine.New(store, runtime.NewManager(t.TempDir()))
	execution.ConfigureExecution("", "", 0, false)
	handler := New(store, execution, tracker.NewService(), "", "")
	workflow, _ = store.Workflow(workflow.ID)
	workflow.Status = "archived"
	project, _ := store.Project("platform")
	previousDefault := project.WorkflowID
	project.WorkflowID = workflow.ID
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	requestJSON[map[string]string](t, handler, http.MethodPut, "/api/workflows", workflow, http.StatusConflict)
	project.WorkflowID = previousDefault
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
	archived := requestJSON[domain.WorkflowDefinition](t, handler, http.MethodPut, "/api/workflows", workflow, http.StatusOK)
	if archived.Status != "archived" || len(archived.Nodes) != 1 || archived.Revision <= workflow.Revision {
		t.Fatalf("wrong archived definition: %+v", archived)
	}
	requestJSON[map[string]any](t, handler, http.MethodPost, "/api/runs", map[string]string{
		"workflowId": workflow.ID, "projectId": project.ID,
	}, http.StatusConflict)
	archived.Status = "draft"
	restored := requestJSON[domain.WorkflowDefinition](t, handler, http.MethodPut, "/api/workflows", archived, http.StatusOK)
	if restored.Status != "draft" || len(restored.Nodes) != 1 {
		t.Fatalf("wrong restored definition: %+v", restored)
	}
}

func TestIssueBaseBranchPreflightChecksRemoteHead(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	remote := t.TempDir()
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "baseline"},
		{"branch", "release/1.0"},
		{"tag", "tag-only"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", remote}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	repository := domain.Repository{ID: "baseline-code", ProjectID: "platform", Name: "service", LocalPath: remote, DefaultBranch: "main"}
	if err := store.PutRepository(repository); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{ID: "baseline-preflight", Name: "Check", ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval"}}}
	if err := store.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "baseline-preflight-issue", ProjectID: "platform", Title: "Release fix", WorkflowID: workflow.ID, RepositoryID: repository.ID}
	handler := New(store, engine.New(store, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")
	for _, branch := range []string{"release/1.0", "tag-only", "release/missing"} {
		issue.RepositoryBaseBranches = map[string]string{repository.ID: branch}
		if err := store.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
		check := requestJSON[engine.SOPRunPreflight](t, handler, http.MethodPost, "/api/issues/"+issue.ID+"/dispatch-preflight", nil, http.StatusOK)
		if branch != "release/1.0" {
			if !strings.Contains(check.Blocker, repository.Name) || !strings.Contains(check.Blocker, branch) {
				t.Fatalf("missing branch should block with repository and branch: %+v", check)
			}
		} else if check.Blocker != "" || len(check.RepositoryBranches) != 1 ||
			check.RepositoryBranches[0].StartBranch != branch || check.RepositoryBranches[0].TargetBranch != branch {
			t.Fatalf("unexpected branch preview: %+v", check)
		}
		if store.IssueHasTask(issue.ID) {
			t.Fatal("preflight created a task")
		}
	}
}
