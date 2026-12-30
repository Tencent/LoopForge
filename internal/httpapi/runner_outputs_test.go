package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestValidateRunnerTaskOutputsRejectsEscapingPaths(t *testing.T) {
	for _, bad := range []string{"../x.md", "/etc/passwd", "a/../../x", "a\\..\\x", "."} {
		if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{Files: map[string]string{bad: "x"}}); msg == "" {
			t.Fatalf("file path %q accepted", bad)
		}
		if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{FreshOutputFiles: []string{bad}}); msg == "" {
			t.Fatalf("fresh output path %q accepted", bad)
		}
	}
	if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{Patches: map[string]string{"../svc": "x"}}); msg == "" {
		t.Fatal("patch dir escaping the workspace accepted")
	}
	big := strings.Repeat("x", 1<<20+1)
	if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{Files: map[string]string{"a.md": big}}); msg == "" {
		t.Fatal("oversized file accepted")
	}
	ok := &domain.RunnerTaskOutputs{
		Files:   map[string]string{"svc/notes.md": "x"},
		Patches: map[string]string{"": "p", "svc": "p"},
		WorkBranches: []domain.RunnerWorkBranchState{
			{RepositoryID: "repo-a", Dir: "svc", WorkBranch: "feature/a", WorkBranchEstablished: true, WorkBranchHead: strings.Repeat("a", 40)},
			{RepositoryID: "repo-b", Dir: "", WorkBranch: "feature/b", WorkBranchEstablished: true, WorkBranchHead: strings.Repeat("B", 64)},
		},
	}
	if msg := validateRunnerTaskOutputs(ok); msg != "" {
		t.Fatalf("valid outputs rejected: %s", msg)
	}
	if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{WorkBranches: []domain.RunnerWorkBranchState{{Dir: "../bad"}}}); msg == "" {
		t.Fatal("work branch dir escaping the workspace accepted")
	}
	if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{WorkBranches: []domain.RunnerWorkBranchState{{WorkBranchHead: "not-a-sha"}}}); msg == "" {
		t.Fatal("invalid work branch commit SHA accepted")
	}
	if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{WorkBranches: []domain.RunnerWorkBranchState{{WorkBranch: strings.Repeat("x", 257)}}}); msg == "" {
		t.Fatal("oversized work branch name accepted")
	}
	tooMany := make([]domain.RunnerWorkBranchState, 65)
	if msg := validateRunnerTaskOutputs(&domain.RunnerTaskOutputs{WorkBranches: tooMany}); msg == "" {
		t.Fatal("too many work branch states accepted")
	}
}

func TestLegacyRunnerCanCompleteWithMultipleInlineArtifacts(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	eng := engine.New(store, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	handler := New(store, eng, tracker.NewService(), "", "")
	id, session := registerTestRunner(t, handler)
	task := domain.RunnerTask{ID: "legacy-outputs", RunnerID: id, Provider: "mock", Status: domain.RunnerTaskQueued}
	if err := store.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.ClaimRunnerTask(id, []string{"mock"}, time.Now().UTC(), time.Minute); !ok || err != nil {
		t.Fatalf("could not claim legacy task: %v", err)
	}
	file := strings.Repeat("x", domain.MaxInlineRunnerArtifactBytes)
	result := requestWithHeaders(t, handler, http.MethodPost, "/api/runners/tasks/"+task.ID+"/complete", map[string]any{
		"status": domain.RunnerTaskSuccess, "outputs": domain.RunnerTaskOutputs{Files: map[string]string{"one.md": file, "two.md": file}},
	}, map[string]string{"Authorization": "Bearer " + session})
	if result.Code != http.StatusOK {
		t.Fatalf("complete: HTTP %d %s", result.Code, result.Body)
	}
	saved, ok := store.RunnerTask(task.ID)
	if !ok || saved.Status != domain.RunnerTaskSuccess || saved.Outputs == nil || saved.Outputs.Files["one.md"] != file || saved.Outputs.Files["two.md"] != file {
		t.Fatal("task did not persist both inline artifacts")
	}
}
