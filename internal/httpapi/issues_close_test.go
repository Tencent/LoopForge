package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestCloseAndFilterIssues(t *testing.T) {
	root := t.TempDir()
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := engine.New(st, runtime.NewManager(filepath.Join(root, "workspaces")))
	h := New(st, e, tracker.NewService(), "", "")

	now := time.Now().UTC()
	if err := st.PutProject(domain.Project{ID: "filter-proj", Name: "Filter Test Project", OwnerID: 0}); err != nil {
		t.Fatal(err)
	}

	iss1 := domain.Issue{
		ID:             "iss-close-1",
		ProjectID:      "filter-proj",
		Number:         101,
		Title:          "待规划任务1",
		Status:         "backlog",
		AssigneeUserID: 42,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	iss2 := domain.Issue{
		ID:        "iss-close-2",
		ProjectID: "filter-proj",
		Number:    102,
		Title:     "未指派任务2",
		Status:    "todo",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := st.PutIssue(iss1); err != nil {
		t.Fatalf("put issue 1: %v", err)
	}
	if err := st.PutIssue(iss2); err != nil {
		t.Fatalf("put issue 2: %v", err)
	}

	// 1. 测试按照 assignee 筛选
	filtered42 := requestJSON[[]domain.Issue](t, h, http.MethodGet, "/api/issues?projectId=filter-proj&assignee=42", nil, http.StatusOK)
	if len(filtered42) != 1 || filtered42[0].ID != "iss-close-1" {
		t.Fatalf("expected 1 issue for assignee=42, got %d", len(filtered42))
	}
	filteredUnassigned := requestJSON[[]domain.Issue](t, h, http.MethodGet, "/api/issues?projectId=filter-proj&assignee=unassigned", nil, http.StatusOK)
	if len(filteredUnassigned) != 1 || filteredUnassigned[0].ID != "iss-close-2" {
		t.Fatalf("expected 1 unassigned issue, got %d", len(filteredUnassigned))
	}

	// 2. 测试按照 status 筛选
	backlogIssues := requestJSON[[]domain.Issue](t, h, http.MethodGet, "/api/issues?projectId=filter-proj&status=backlog", nil, http.StatusOK)
	if len(backlogIssues) != 1 || backlogIssues[0].ID != "iss-close-1" {
		t.Fatalf("expected 1 backlog issue, got %d", len(backlogIssues))
	}
	todoIssues := requestJSON[[]domain.Issue](t, h, http.MethodGet, "/api/issues?projectId=filter-proj&status=todo", nil, http.StatusOK)
	if len(todoIssues) != 1 || todoIssues[0].ID != "iss-close-2" {
		t.Fatalf("expected 1 todo issue, got %d", len(todoIssues))
	}

	// 3. 测试手动关闭 POST /api/issues/:id/close
	closed := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues/"+iss1.ID+"/close", map[string]any{}, http.StatusOK)
	if closed.Status != "closed" {
		t.Fatalf("expected closed status to be closed, got %s", closed.Status)
	}
	if closed.CloseSource != "manual" {
		t.Fatalf("manual close source = %q, want manual", closed.CloseSource)
	}
	if closed.AutomationState != "ignored" {
		t.Fatalf("expected automation state ignored, got %s", closed.AutomationState)
	}
	if closed.DeliveryState != "" {
		t.Fatalf("manual close must not forge delivery state, got %s", closed.DeliveryState)
	}
	if closed.DeliveryMRState != "" {
		t.Fatalf("manual close must not forge MR state, got %s", closed.DeliveryMRState)
	}
	if closed.DeliveryLockedLabel() != "关闭" {
		t.Fatalf("expected delivery locked label '关闭', got %s", closed.DeliveryLockedLabel())
	}
	if len(closed.Operations) != 1 || closed.Operations[0].Action != "close" {
		t.Fatalf("expected one close operation, got %+v", closed.Operations)
	}

	// 验证已关闭与已完成使用不同的数据库状态。
	doneIssues := requestJSON[[]domain.Issue](t, h, http.MethodGet, "/api/issues?projectId=filter-proj&status=done", nil, http.StatusOK)
	if len(doneIssues) != 0 {
		t.Fatalf("expected no closed issue in done status query, got %d", len(doneIssues))
	}
	closedIssues := requestJSON[[]domain.Issue](t, h, http.MethodGet, "/api/issues?projectId=filter-proj&status=closed", nil, http.StatusOK)
	if len(closedIssues) != 1 || closedIssues[0].ID != iss1.ID {
		t.Fatalf("expected 1 issue in closed status query, got %d", len(closedIssues))
	}

	// 4. 测试关闭后可以重新打开 POST /api/issues/:id/reopen
	reopened := requestJSON[domain.Issue](t, h, http.MethodPost, "/api/issues/"+iss1.ID+"/reopen", map[string]any{}, http.StatusOK)
	if reopened.Status != "todo" {
		t.Fatalf("expected reopened status to be todo, got %s", reopened.Status)
	}
	if reopened.CloseSource != "" {
		t.Fatalf("reopen must clear close source, got %q", reopened.CloseSource)
	}
	if reopened.DeliveryState != "" {
		t.Fatalf("reopening an undelivered issue must not forge delivery state, got %s", reopened.DeliveryState)
	}
	if len(reopened.Operations) != 2 || reopened.Operations[0].Action != "close" || reopened.Operations[1].Action != "reopen" {
		t.Fatalf("expected close then reopen operations, got %+v", reopened.Operations)
	}
}

func TestCloseIssueRejectsActiveWork(t *testing.T) {
	for _, status := range []string{"running", "waiting", "queued", "analyzing", "failed", "cancelled", "succeeded"} {
		t.Run(status, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			issue := domain.Issue{ID: "close-boundary", ProjectID: "platform", Title: "closure boundary", Status: "backlog"}
			if status == "analyzing" {
				issue.Clarification.Status = "analyzing"
				// Startup recovery resumes the interrupted round; keep it
				// running so the issue stays busy for the whole check.
				setClarifyExecForTest(func(ctx context.Context, _ domain.Issue, _ chatClarifyRequest, _ func(string, any)) (any, string, map[string]any, error) {
					<-ctx.Done()
					return nil, "", nil, ctx.Err()
				})
				t.Cleanup(func() { setClarifyExecForTest(nil) })
			}
			if err := st.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			if status != "analyzing" {
				task := domain.Task{ID: "close-task", IssueID: issue.ID, Status: status}
				if status != "queued" {
					task.RunID = "close-run"
					if err := st.PutRun(domain.Run{ID: task.RunID, Status: status}); err != nil {
						t.Fatal(err)
					}
				}
				if err := st.PutTask(task); err != nil {
					t.Fatal(err)
				}
			}
			h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "ws"))), tracker.NewService(), "", "")
			busy := status == "running" || status == "waiting" || status == "queued" || status == "analyzing"
			detail := requestJSON[struct {
				Issue issueDeletionView `json:"issue"`
			}](t, h, http.MethodGet, "/api/issues/close-boundary", nil, http.StatusOK)
			if detail.Issue.ClosureAllowed == busy {
				t.Fatal("incorrect close visibility")
			}
			expected := http.StatusOK
			if busy {
				expected = http.StatusConflict
			}
			requestJSON[map[string]any](t, h, http.MethodPost, "/api/issues/close-boundary/close", map[string]any{}, expected)
			saved, _ := st.Issue(issue.ID)
			if busy {
				if saved.Status != issue.Status || saved.CloseSource != "" {
					t.Fatal("rejected closure changed issue")
				}
			} else if saved.Status != "closed" || saved.CloseSource != "manual" {
				t.Fatal("settled issue not closed")
			}
		})
	}
}

// A run that just succeeded leaves its Task "running" until the next sync, and
// the list endpoint may have used the 2s sync window moments earlier. Closing
// must still see the settled run instead of answering 409.
func TestCloseIssueSeesRunThatJustSucceeded(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	issue := domain.Issue{ID: "close-after-run", ProjectID: "platform", Title: "close after run", Status: "in_progress"}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRun(domain.Run{ID: "close-after-run-run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutTask(domain.Task{ID: "close-after-run-task", IssueID: issue.ID, RunID: "close-after-run-run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "ws"))), tracker.NewService(), "", "")
	requestJSON[[]any](t, h, http.MethodGet, "/api/issues?projectId=platform", nil, http.StatusOK)
	if err := st.PutRun(domain.Run{ID: "close-after-run-run", Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	requestJSON[map[string]any](t, h, http.MethodPost, "/api/issues/close-after-run/close", map[string]any{}, http.StatusOK)
	if saved, _ := st.Issue(issue.ID); saved.Status != "closed" {
		t.Fatalf("issue status = %q, want closed", saved.Status)
	}
}

// Deleting right after the run was cancelled must not wait for a list call to
// sync the Task: the run is settled, so the requirement is deletable.
func TestDeleteIssueSeesRunThatWasJustCancelled(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	issue := domain.Issue{ID: "delete-after-cancel", ProjectID: "platform", Title: "delete after cancel", Status: "in_progress"}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRun(domain.Run{ID: "delete-after-cancel-run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutTask(domain.Task{ID: "delete-after-cancel-task", IssueID: issue.ID, RunID: "delete-after-cancel-run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "ws"))), tracker.NewService(), "", "")
	requestJSON[[]any](t, h, http.MethodGet, "/api/issues?projectId=platform", nil, http.StatusOK)
	if err := st.PutRun(domain.Run{ID: "delete-after-cancel-run", Status: "cancelled"}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/issues/delete-after-cancel?force=true", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete right after cancel: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := st.Issue(issue.ID); ok {
		t.Fatal("issue still stored")
	}
}

// Board drag, the edit form and API clients close a requirement by saving it
// with status=closed. That must follow the close endpoint's rule instead of
// closing a requirement whose LOOP is still running.
func TestIssueEditCannotCloseActiveWork(t *testing.T) {
	for _, status := range []string{"running", "waiting", "queued", "analyzing", "failed", "cancelled", "succeeded"} {
		t.Run(status, func(t *testing.T) {
			st, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			issue := domain.Issue{ID: "edit-close", ProjectID: "platform", Title: "edit close boundary", Status: "in_progress"}
			if status == "analyzing" {
				issue.Clarification.Status = "analyzing"
				setClarifyExecForTest(func(ctx context.Context, _ domain.Issue, _ chatClarifyRequest, _ func(string, any)) (any, string, map[string]any, error) {
					<-ctx.Done()
					return nil, "", nil, ctx.Err()
				})
				t.Cleanup(func() { setClarifyExecForTest(nil) })
			}
			if err := st.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			if status != "analyzing" {
				task := domain.Task{ID: "edit-close-task", IssueID: issue.ID, Status: status}
				if status != "queued" {
					task.RunID = "edit-close-run"
					if err := st.PutRun(domain.Run{ID: task.RunID, Status: status}); err != nil {
						t.Fatal(err)
					}
				}
				if err := st.PutTask(task); err != nil {
					t.Fatal(err)
				}
			}
			h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "ws"))), tracker.NewService(), "", "")
			busy := status == "running" || status == "waiting" || status == "queued" || status == "analyzing"
			expected := http.StatusOK
			if busy {
				expected = http.StatusConflict
			}
			edit := map[string]any{"id": issue.ID, "projectId": issue.ProjectID, "title": issue.Title, "status": "closed"}
			requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues", edit, expected)
			saved, _ := st.Issue(issue.ID)
			if busy {
				if saved.Status != issue.Status || saved.CloseSource != "" || saved.AutomationState == "ignored" {
					t.Fatalf("rejected edit changed issue: %+v", saved)
				}
				// Other edits of active work still save.
				edit["status"], edit["title"] = issue.Status, "renamed while running"
				requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues", edit, http.StatusOK)
				if saved, _ := st.Issue(issue.ID); saved.Title != "renamed while running" {
					t.Fatalf("title edit not saved: %q", saved.Title)
				}
			} else if saved.Status != "closed" || saved.CloseSource != "manual" {
				t.Fatalf("settled issue not closed: %+v", saved)
			}
		})
	}
}

// An already closed requirement stays editable, and a run that just finished
// is settled before the edit is checked, as the close endpoint does.
func TestIssueEditClosesRunThatJustSucceeded(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	issue := domain.Issue{ID: "edit-close-after-run", ProjectID: "platform", Title: "edit close after run", Status: "in_progress"}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRun(domain.Run{ID: "edit-close-after-run-run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutTask(domain.Task{ID: "edit-close-after-run-task", IssueID: issue.ID, RunID: "edit-close-after-run-run", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "ws"))), tracker.NewService(), "", "")
	requestJSON[[]any](t, h, http.MethodGet, "/api/issues?projectId=platform", nil, http.StatusOK)
	if err := st.PutRun(domain.Run{ID: "edit-close-after-run-run", Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	edit := map[string]any{"id": issue.ID, "projectId": issue.ProjectID, "title": issue.Title, "status": "closed"}
	requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues", edit, http.StatusOK)
	if saved, _ := st.Issue(issue.ID); saved.Status != "closed" || saved.CloseSource != "manual" {
		t.Fatalf("issue = %q/%q, want closed/manual", saved.Status, saved.CloseSource)
	}
	edit["title"] = "renamed after close"
	requestJSON[map[string]any](t, h, http.MethodPut, "/api/issues", edit, http.StatusOK)
	if saved, _ := st.Issue(issue.ID); saved.Title != "renamed after close" || saved.Status != "closed" {
		t.Fatalf("closed issue edit = %+v", saved)
	}
}
