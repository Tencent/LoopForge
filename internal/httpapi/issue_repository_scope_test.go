package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestIssueWorkspaceRepositoryScope(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	ids := putIssueBranchRepositories(t, st)
	p, _ := st.Project("platform")
	p.DefaultRepositoryID = ids[1]
	if err := st.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "other", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRepository(domain.Repository{ID: "outside", ProjectID: "other", Name: "outside"}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "scoped", Name: "Review", ProjectID: p.ID, SandboxProfileID: repo.GenericDockerSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "check", Name: "Check", Type: "script", Script: "true"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("api-only", "test", 30*time.Second, false)
	api := New(st, e, tracker.NewService(), "", "")
	create := func(t *testing.T, selected []string, skipDefault bool, status int) domain.Issue {
		t.Helper()
		return requestJSON[domain.Issue](t, api, http.MethodPost, "/api/issues", map[string]any{
			"projectId": p.ID, "title": "Scope", "workflowId": wf.ID, "repositoryIds": selected,
			"skipDefaultRepository": skipDefault,
		}, status)
	}
	for _, selected := range [][]string{{"missing"}, {ids[0], "outside"}} {
		create(t, selected, false, http.StatusBadRequest)
		requestJSON[map[string]any](t, api, http.MethodPost, "/api/chat-clarify", map[string]any{
			"projectId": p.ID, "message": "check", "repositoryIds": selected,
		}, http.StatusBadRequest)
	}
	for _, tc := range []struct {
		name        string
		selected    []string
		skipDefault bool
		want        []string
	}{
		{"legacy", nil, false, ids[1:2]},
		{"none", []string{}, true, nil},
		{"one", ids[:1], false, ids[:1]},
		{"some", []string{ids[2], ids[0], ids[2]}, false, []string{ids[2], ids[0]}},
		{"all", ids, false, ids},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issue := create(t, tc.selected, tc.skipDefault, http.StatusOK)
			stored, ok := st.Issue(issue.ID)
			if !ok || !slices.Equal(st.IssueRepositoryIDs(stored), tc.want) || stored.SkipDefaultRepository != tc.skipDefault {
				t.Fatalf("stored selection = %#v, skip default = %t", stored.RepositoryIDs, stored.SkipDefaultRepository)
			}
			task := requestJSON[domain.Task](t, api, http.MethodPost, "/api/issues/"+issue.ID+"/dispatch", map[string]string{}, http.StatusCreated)
			run, ok := st.RunState(task.RunID)
			repositories := run.RepositoryContexts()
			if !ok || len(repositories) != len(tc.want) {
				t.Fatalf("run %q has contexts %#v, want %v", run.ID, repositories, tc.want)
			}
			for i, rc := range repositories {
				if rc.RepositoryID != tc.want[i] || rc.WorkspaceDir == "" || rc.WorkBranch == "" {
					t.Fatalf("expected a checkout and work branch for %s, got %+v", tc.want[i], rc)
				}
			}
			for _, id := range ids {
				if strings.Contains(run.Input, id) != slices.Contains(tc.want, id) {
					t.Fatalf("prompt scope for %s did not match %v: %s", id, tc.want, run.Input)
				}
			}
		})
	}

	t.Run("reference validation and delivery isolation", func(t *testing.T) {
		for _, ref := range []string{"outside", ids[0], "missing", " "} {
			requestJSON[map[string]any](t, api, http.MethodPost, "/api/issues", map[string]any{
				"projectId": p.ID, "title": "unsafe", "repositoryIds": ids[:1], "referenceRepositoryIds": []string{ref},
			}, http.StatusBadRequest)
			requestJSON[map[string]any](t, api, http.MethodPost, "/api/chat-clarify", map[string]any{
				"projectId": p.ID, "message": "unsafe", "repositoryIds": ids[:1], "referenceRepositoryIds": []string{ref},
			}, http.StatusBadRequest)
		}
		requestJSON[map[string]any](t, api, http.MethodPost, "/api/issues", map[string]any{
			"projectId": p.ID, "title": "branch override", "repositoryIds": ids[:1], "referenceRepositoryIds": ids[1:2],
			"repositoryBranches": map[string]string{ids[1]: "feature/forbidden"},
		}, http.StatusBadRequest)
		for _, writable := range [][]string{nil, ids[:1]} {
			created := requestJSON[domain.Issue](t, api, http.MethodPost, "/api/issues", map[string]any{
				"projectId": p.ID, "title": "References", "workflowId": wf.ID, "repositoryIds": writable,
				"referenceRepositoryIds": []string{" " + ids[1], ids[1]},
			}, http.StatusOK)
			if !slices.Equal(created.ReferenceRepositoryIDs, ids[1:2]) || !slices.Equal(st.IssueRepositoryIDs(created), writable) {
				t.Fatalf("wrong scope: %+v", created)
			}
			updated := requestJSON[domain.Issue](t, api, http.MethodPut, "/api/issues", map[string]any{
				"id": created.ID, "title": "Keep reference",
			}, http.StatusOK)
			if !slices.Equal(updated.ReferenceRepositoryIDs, ids[1:2]) {
				t.Fatal("lost reference on partial update")
			}
			job := requestJSON[domain.Task](t, api, http.MethodPost, "/api/issues/"+created.ID+"/dispatch", map[string]string{}, http.StatusCreated)
			run, ok := st.RunState(job.RunID)
			contexts := run.RepositoryContexts()
			if !ok || len(contexts) != len(writable)+1 || len(run.TargetRepositoryContexts()) != len(writable) {
				t.Fatalf("wrong execution scope: %+v", contexts)
			}
			ref := contexts[len(writable)]
			if ref.RepositoryID != ids[1] || !ref.ReadOnly || !ref.ReferenceOnly || ref.WorkBranch != "" || ref.IntegrateBranch != "" || ref.BaseBranch != "release/main-1" || !strings.Contains(run.Input, "reference only: "+ids[1]) {
				t.Fatalf("reference made writable: %+v / %s", ref, run.Input)
			}
			if len(writable) > 0 && contexts[0].WorkBranch == "" {
				t.Fatal("missing development branch")
			}
			if _, ok := (&scheduleHandlers{deps: &deps{repo: st}}).issueRepository(updated); ok != (len(writable) > 0) {
				t.Fatal("unexpected scheduled alignment")
			}
			cleared := requestJSON[domain.Issue](t, api, http.MethodPut, "/api/issues", map[string]any{
				"id": created.ID, "repositoryIds": writable, "referenceRepositoryIds": []string{}, "skipDefaultRepository": len(writable) == 0,
			}, http.StatusOK)
			if len(cleared.ReferenceRepositoryIDs) != 0 || !slices.Equal(st.IssueRepositoryIDs(cleared), writable) {
				t.Fatalf("cannot clear references: %+v", cleared)
			}
		}
	})
	legacy := requestJSON[domain.Issue](t, api, http.MethodPost, "/api/issues", map[string]any{
		"projectId": p.ID, "title": "Legacy", "repositoryId": ids[0], "baseBranch": "feature/existing",
	}, http.StatusOK)
	for _, patch := range []map[string]any{
		{"id": legacy.ID, "repositoryIds": []string{}, "skipDefaultRepository": true},
		{"id": legacy.ID, "title": "A partial edit"},
	} {
		edited := requestJSON[domain.Issue](t, api, http.MethodPut, "/api/issues", patch, http.StatusOK)
		if !edited.SkipDefaultRepository || len(st.IssueRepositoryIDs(edited)) != 0 || edited.BaseBranch != "" || len(edited.RepositoryBranches) != 0 {
			t.Fatalf("cleared selection inherited a repository or branch: %+v", edited)
		}
		if _, ok := (&scheduleHandlers{deps: &deps{repo: st}}).issueRepository(edited); ok {
			t.Fatal("scheduled alignment would touch the default repository")
		}
	}
	rebound := requestJSON[domain.Issue](t, api, http.MethodPut, "/api/issues", map[string]any{"id": legacy.ID, "repositoryIds": ids}, http.StatusOK)
	if rebound.SkipDefaultRepository || !slices.Equal(rebound.RepositoryIDs, ids) {
		t.Fatalf("select all failed after clearing: %+v", rebound)
	}
}
