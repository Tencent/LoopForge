package repo

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestPutIssueWithRelationsChecksTheGraphTheSaveBeforeItWrote(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	a := domain.Issue{ID: "rel-a", ProjectID: "platform", Title: "A", Status: "backlog"}
	b := domain.Issue{ID: "rel-b", ProjectID: "platform", Title: "B", Status: "backlog"}
	for _, issue := range []domain.Issue{a, b} {
		if err := st.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}
	validate := func(v *domain.Issue, projectIssues []domain.Issue) error {
		return domain.ValidateIssueRelations(*v, projectIssues, locale.Chinese)
	}

	entered, release := make(chan struct{}, 2), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		a.DependsOn = []string{b.ID}
		first <- st.PutIssueWithRelations(a, nil, nil, func(v *domain.Issue, projectIssues []domain.Issue) error {
			entered <- struct{}{}
			<-release
			return validate(v, projectIssues)
		})
	}()
	<-entered
	second := make(chan error, 1)
	go func() {
		b.DependsOn = []string{a.ID}
		second <- st.PutIssueWithRelations(b, nil, nil, func(v *domain.Issue, projectIssues []domain.Issue) error {
			entered <- struct{}{}
			return validate(v, projectIssues)
		})
	}()
	select {
	case <-entered:
		t.Fatal("the second save read the graph before the first one wrote")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := <-second; err == nil || !strings.Contains(err.Error(), "循环等待") {
		t.Fatalf("second save = %v, want the cycle the first save completes", err)
	}
	if stored, _ := st.Issue(b.ID); len(stored.DependsOn) != 0 {
		t.Fatalf("the rejected save was written: %+v", stored.DependsOn)
	}
}

// An edit that sets status=closed follows CloseIssue's rule under the save's
// project lock: active work rejects it, settled work and closed issues save.
func TestPutIssueWithRelationsRejectsClosingActiveWork(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			var s *Store
			var err error
			if driver == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("MySQL DSN not set")
				}
				s, err = Open(dsn)
			} else {
				s, err = OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			const project = "edit-close-guard"
			if err := s.PutProject(domain.Project{ID: project, Key: "ECG", Name: "Edit close guard"}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.DB.Exec("DELETE FROM projects WHERE id=?", project) })
			noRelations := func(*domain.Issue, []domain.Issue) error { return nil }
			for _, status := range []string{"running", "waiting", "queued", "analyzing", "succeeded", "failed", "cancelled", "already-closed"} {
				t.Run(status, func(t *testing.T) {
					id := "edit-close-guard-" + status
					issue := domain.Issue{ID: id, ProjectID: project, Title: "edit close guard", Status: "in_progress"}
					switch status {
					case "analyzing":
						issue.Clarification.Status = status
					case "already-closed":
						issue.Status, issue.CloseSource = "closed", "manual"
					}
					if err := s.PutIssue(issue); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						s.DB.Exec("DELETE FROM tasks WHERE issue_id=?", id)
						s.DB.Exec("DELETE FROM runs WHERE id=?", id+"-run")
						s.DB.Exec("DELETE FROM issues WHERE id=?", id)
					})
					if status == "running" || status == "waiting" || status == "succeeded" || status == "failed" || status == "cancelled" || status == "already-closed" {
						runStatus := status
						if status == "already-closed" {
							runStatus = "running"
						}
						if err := s.PutRun(domain.Run{ID: id + "-run", Status: runStatus, ExecutionContext: domain.TelemetryContext{IssueID: id}}); err != nil {
							t.Fatal(err)
						}
					}
					if status == "queued" {
						if err := s.PutTask(domain.Task{ID: id + "-task", IssueID: id, Status: status}); err != nil {
							t.Fatal(err)
						}
					}
					edit := issue
					edit.Status, edit.CloseSource, edit.Title = "closed", "", "edited"
					err := s.PutIssueWithRelations(edit, nil, nil, noRelations)
					saved, _ := s.Issue(id)
					busy := status == "running" || status == "waiting" || status == "queued" || status == "analyzing"
					if busy {
						if !errors.Is(err, ErrIssueCloseBusy) {
							t.Fatalf("closing active work: err = %v, want ErrIssueCloseBusy", err)
						}
						if saved.Status != "in_progress" || saved.Title != issue.Title {
							t.Fatalf("rejected edit was saved: %+v", saved)
						}
						return
					}
					if err != nil {
						t.Fatalf("closing settled work: %v", err)
					}
					if saved.Status != "closed" || saved.CloseSource != "manual" || saved.Title != "edited" {
						t.Fatalf("closed edit = %q/%q/%q", saved.Status, saved.CloseSource, saved.Title)
					}
				})
			}
		})
	}
}
