package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/schedule"
)

// setTestDispatchRepository provides an offline repository for tests that exercise
// successful dispatches for reasons unrelated to repository selection.
func setTestDispatchRepository(t *testing.T, store *repo.Store, projectID string) {
	t.Helper()
	project, ok := store.Project(projectID)
	if !ok {
		t.Fatalf("missing project %q", projectID)
	}
	local := t.TempDir()
	cvBGit(t, local, "init", "-q", "-b", "main")
	cvBGit(t, local, "-c", "user.name=Test", "-c", "user.email=test@example.test", "commit", "-q", "--allow-empty", "-m", "Fixture baseline")
	repository := domain.Repository{ID: projectID + "-dispatch-fixture", ProjectID: projectID, Name: "Dispatch fixture",
		Provider: domain.RepositoryProviderHTTPS, LocalPath: local, DefaultBranch: "main"}
	if err := store.PutRepository(repository); err != nil {
		t.Fatal(err)
	}
	project.DefaultRepositoryID = repository.ID
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}
}

func TestIssueDispatchRequiresRepository(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	f.e.ConfigureExecution("", "", 0, false)
	d := &deps{repo: f.s, engine: f.e}
	workflow := domain.WorkflowDefinition{
		ID: "repository-required", Name: "Repository required", ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval"}},
	}
	if err := f.s.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	project, _ := f.s.Project(workflow.ProjectID)
	project.DefaultRepositoryID = ""
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "missing-dispatch-repo", Number: 100, ProjectID: project.ID, WorkflowID: workflow.ID,
		Title: "Synced requirement", Source: "tapd", Status: "todo", AssigneeUserID: f.user.ID}
	if err := f.s.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	path := "/api/issues/" + issue.ID + "/dispatch"
	check := requestJSON[engine.SOPRunPreflight](t, f.h, http.MethodPost, path+"-preflight", nil, http.StatusOK)
	if check.WorkflowID != workflow.ID || !strings.Contains(check.Blocker, "绑定代码仓库") {
		t.Fatalf("expected a repository blocker for the selected workflow, got %+v", check)
	}
	manual := requestJSON[map[string]string](t, f.h, http.MethodPost, path, nil, http.StatusConflict)
	if manual["error"] != check.Blocker || manual["code"] != domain.IssueDispatchRepositoryRequiredCode {
		t.Fatalf("manual dispatch error = %v, want %q with a missing repository code", manual, check.Blocker)
	}
	jobs := scheduleHandlers{deps: d}
	job := domain.ScheduleJob{ID: "repository-required-job", ProjectID: project.ID, WorkflowID: workflow.ID, MaxDispatch: 1}
	if runID, err := jobs.dispatchScheduledRun(job, issue, "timer"); runID != "" || err == nil || err.Error() != check.Blocker {
		t.Fatalf("scheduled dispatch = %q, %v, want %q without a run", runID, err, check.Blocker)
	}
	prerequisite := domain.Issue{ID: "completed-prerequisite", ProjectID: project.ID, Title: "Completed", Status: "done"}
	if err := f.s.PutIssue(prerequisite); err != nil {
		t.Fatal(err)
	}
	before, err := f.s.PatchIssue(issue.ID, func(current *domain.Issue) error {
		current.DependsOn = []string{prerequisite.ID}
		current.AutoDispatch = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	issues := issuesHandlers{deps: d}
	reported := map[string]string{}
	if started := issues.dispatchReadyDependents(reported); len(started) != 0 || reported[issue.ID] != check.Blocker {
		t.Fatalf("dependency dispatch = %v, reported = %v", started, reported)
	}
	after, _ := f.s.Issue(issue.ID)
	if len(f.s.Tasks()) != 0 || len(f.s.Runs()) != 0 || after.Status != before.Status || after.LatestTaskID != "" {
		t.Fatalf("rejected dispatch modified execution state: status=%s, latest task=%s", after.Status, after.LatestTaskID)
	}

	repository := domain.Repository{ID: "default-dispatch-repo", Name: "Default code", ProjectID: project.ID,
		Provider: domain.RepositoryProviderHTTPS, CloneURL: "https://git.example.test/code.git", DefaultBranch: "main"}
	if err := f.s.PutRepository(repository); err != nil {
		t.Fatal(err)
	}
	// An earlier missing binding must not consume the limit or stop the batch.
	bound := domain.Issue{ID: "bound-dispatch-repo", Number: 99, ProjectID: project.ID, WorkflowID: workflow.ID,
		Title: "Bound requirement", Status: "todo", RepositoryID: repository.ID, AssigneeUserID: f.user.ID}
	if err := f.s.PutIssue(bound); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	scheduler := schedule.New(f.s, nil, jobs.dispatchScheduled)
	scheduler.SetRunDispatcher(jobs.dispatchScheduledRun)
	result, err := scheduler.RunJob(job.ID)
	if err == nil || result.LastStatus != "failed" || result.LastDispatched != 1 || !strings.Contains(result.LastError, check.Blocker) {
		t.Fatalf("mixed schedule = status %q, dispatched %d, message %q, err %v", result.LastStatus, result.LastDispatched, result.LastError, err)
	}
	if tasks := f.s.Tasks(); len(tasks) != 1 || tasks[0].IssueID != bound.ID || tasks[0].RunID == "" {
		t.Fatalf("mixed schedule should start only the bound issue, got %v", tasks)
	}

	// Having a default is sufficient; the same issue is still eligible on the next sweep.
	project.DefaultRepositoryID = repository.ID
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	started := issues.dispatchReadyDependents(reported)
	if len(started) != 1 || started[0].Repository.RepositoryID != repository.ID {
		t.Fatalf("expected a dispatch using the project default, got %v", started)
	}
	run, ok := f.s.RunState(started[0].RunID)
	if repos := run.RepositoryContexts(); !ok || len(repos) != 1 || repos[0].RepositoryID != repository.ID {
		t.Fatalf("run repository snapshot = %v (found=%v)", repos, ok)
	}

	// A new dispatch for an existing lane still needs a current repository.
	project.DefaultRepositoryID = ""
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	rerun := requestJSON[map[string]string](t, f.h, http.MethodPost, path, map[string]bool{"rerun": true}, http.StatusConflict)
	if rerun["code"] != domain.IssueDispatchRepositoryRequiredCode || len(f.s.Tasks()) != 2 || len(f.s.Runs()) != 2 {
		t.Fatalf("missing repository should block rerun without new records: %v", rerun)
	}
}

func TestIssueDispatchRequiresRepositoryRegardlessOfStepScope(t *testing.T) {
	for _, conditional := range []bool{false, true} {
		name := "repository-free"
		if conditional {
			name = "conditional-repository"
		}
		t.Run(name, func(t *testing.T) {
			f := cvBNewHTTPFixture(t)
			f.e.ConfigureExecution("", "", 0, false)
			project, _ := f.s.Project("platform")
			project.DefaultRepositoryID = ""
			if err := f.s.PutProject(project); err != nil {
				t.Fatal(err)
			}
			workflow := domain.WorkflowDefinition{
				ID: name, Name: name, ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
				Nodes: []domain.WorkflowNode{{ID: "route", Type: "script", Script: "true"}},
			}
			if conditional {
				workflow.Nodes = append(workflow.Nodes, domain.WorkflowNode{
					ID: "index", Name: "Build index", Type: "script", Script: "true", ExecutionScope: domain.ExecutionScopeRepositories,
				})
				workflow.Edges = []domain.WorkflowEdge{{
					ID: "route-index", Source: "route", Target: "index",
					Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"index"}},
				}}
			}
			if err := f.s.PutWorkflow(workflow); err != nil {
				t.Fatal(err)
			}
			issue := domain.Issue{ID: name, ProjectID: project.ID, WorkflowID: workflow.ID,
				Title: name, Status: "todo", AssigneeUserID: f.user.ID}
			if err := f.s.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			path := "/api/issues/" + issue.ID + "/dispatch"
			check := requestJSON[engine.SOPRunPreflight](t, f.h, http.MethodPost, path+"-preflight", nil, http.StatusOK)
			if !strings.Contains(check.Blocker, "绑定代码仓库") {
				t.Fatalf("expected a repository blocker, got %+v", check)
			}
			rejected := requestJSON[map[string]string](t, f.h, http.MethodPost, path, nil, http.StatusConflict)
			if rejected["error"] != check.Blocker || rejected["code"] != domain.IssueDispatchRepositoryRequiredCode {
				t.Fatalf("dispatch rejection did not match preflight: %v", rejected)
			}
			if len(f.s.Tasks()) != 0 || len(f.s.Runs()) != 0 {
				t.Fatal("rejected dispatch created a Task or Run")
			}

			// Standalone LOOP runs are not subject to the issue dispatch guard.
			start := map[string]any{"workflowId": workflow.ID, "projectId": project.ID}
			direct := requestJSON[engine.SOPRunPreflight](t, f.h, http.MethodPost, "/api/runs/preflight", start, http.StatusOK)
			if direct.Blocker != "" || (conditional && (len(direct.Warnings) != 1 || !strings.Contains(direct.Warnings[0], "Build index"))) {
				t.Fatalf("standalone preflight changed: %+v", direct)
			}
			run := requestJSON[domain.Run](t, f.h, http.MethodPost, "/api/runs", start, http.StatusCreated)
			if run.ID == "" || len(run.RepositoryContexts()) != 0 {
				t.Fatalf("expected a standalone run without repositories, got %+v", run)
			}
		})
	}
}
