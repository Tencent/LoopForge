package repo

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Platform requirement numbers are a per-project sequence shown as
// <project key>-<number>. Moving a requirement into another project must take
// the next number there instead of duplicating an existing key.
func TestPutIssueRenumbersRequirementMovedToAnotherProject(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, issue := range []domain.Issue{
		{ID: "a-1", ProjectID: "pa", Title: "a1"},
		{ID: "a-2", ProjectID: "pa", Title: "a2"},
		{ID: "b-1", ProjectID: "pb", Title: "b1"},
		{ID: "b-2", ProjectID: "pb", Title: "b2"},
	} {
		if err := s.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}

	moved, _ := s.Issue("a-2")
	if moved.Number != 2 {
		t.Fatalf("setup number: %+v", moved)
	}
	moved.ProjectID = "pb" // The editor echoes the stored number back.
	if err := s.PutIssue(moved); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Issue("a-2")
	if got.ProjectID != "pb" || got.Number != 3 {
		t.Fatalf("moved requirement must take the next number in the target project, got %s-%d", got.ProjectID, got.Number)
	}
	if other, _ := s.Issue("b-2"); other.Number != 2 {
		t.Fatalf("existing requirement renumbered: %+v", other)
	}

	// Saving again inside the same project keeps the new number.
	got.Title = "renamed"
	if err := s.PutIssue(got); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Issue("a-2"); again.Number != 3 {
		t.Fatalf("edit inside a project changed the number: %d", again.Number)
	}

	// Moving back allocates again; the old number may have been reused meanwhile.
	if err := s.PutIssue(domain.Issue{ID: "a-3", ProjectID: "pa", Title: "a3"}); err != nil {
		t.Fatal(err)
	}
	if reused, _ := s.Issue("a-3"); reused.Number != 2 {
		t.Fatalf("new requirement in the source project: %+v", reused)
	}
	back, _ := s.Issue("a-2")
	back.ProjectID = "pa"
	if err := s.PutIssue(back); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Issue("a-2"); got.Number != 3 {
		t.Fatalf("moving back must not collide with pa-2, got pa-%d", got.Number)
	}

	// PatchIssue (clarification jobs, assistant edits) goes through the same rule.
	patched, err := s.PatchIssue("b-1", func(issue *domain.Issue) error {
		issue.ProjectID = "pa"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if patched.Number != 4 {
		t.Fatalf("patched move must renumber, got pa-%d", patched.Number)
	}
	counts := map[int]int{}
	for _, issue := range s.Issues() {
		if issue.ProjectID == "pa" {
			counts[issue.Number]++
		}
	}
	for number, n := range counts {
		if n > 1 {
			t.Fatalf("duplicate key pa-%d: %v", number, counts)
		}
	}
}

// 工蜂 / GitHub issues keep the tracker iid in Number; their key is #iid, so a
// move must not replace it with a platform sequence number.
func TestPutIssueKeepsTrackerNumberWhenMoved(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	issue := domain.Issue{ID: "gh-repo-42", ProjectID: "pa", Source: "github", Title: "tracker", Number: 42,
		ExternalRef: &domain.ExternalRef{Source: "github", ExternalIID: 42, ExternalState: "open"}}
	if err := s.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	if err := s.PutIssue(domain.Issue{ID: "b-1", ProjectID: "pb", Title: "b1"}); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.Issue(issue.ID)
	stored.ProjectID = "pb"
	if err := s.PutIssue(stored); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Issue(issue.ID); got.ProjectID != "pb" || got.Number != 42 {
		t.Fatalf("tracker number must survive a move: %s #%d", got.ProjectID, got.Number)
	}
}

// Multiple repository instances have independent mutexes, as separate API processes do.
func TestIssueNumbersAcrossMySQLInstances(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires MySQL or MariaDB")
	}
	store, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	prefix := fmt.Sprintf("move-test-%d", time.Now().UnixNano())
	from, to := prefix+"-from", prefix+"-to"
	t.Cleanup(func() {
		store.DB.Where("id LIKE ?", prefix+"%").Delete(&issueRow{})
		store.DB.Where("id IN ?", []string{from, to}).Delete(&projectRow{})
	})
	for _, id := range []string{from, to} {
		if err := store.PutProject(domain.Project{ID: id, Key: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
	const writers = 8
	issues := make([]domain.Issue, writers)
	instances := make([]*IssuesRepo, writers)
	for i := range issues {
		issue := domain.Issue{ID: fmt.Sprintf("%s-%d", prefix, i), Title: "Number allocation", ProjectID: to, Source: "local"}
		if i%2 == 0 {
			issue.ProjectID = from
			if err := store.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			issue, _ = store.Issue(issue.ID)
			issue.ProjectID = to
		}
		issues[i] = issue
		instances[i] = newStore(store.DB).IssuesRepo
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, writers)
	for i, issue := range issues {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if i%4 == 1 {
				results <- instances[i].CreateIssueWithImages(issue, nil)
				return
			}
			results <- instances[i].PutIssue(issue)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	numbers := map[int]bool{}
	for _, issue := range issues {
		saved, ok := store.Issue(issue.ID)
		if !ok || saved.ProjectID != to || saved.Number <= 0 || numbers[saved.Number] {
			t.Fatalf("missing or duplicate target number for %s: %d", issue.ID, saved.Number)
		}
		numbers[saved.Number] = true
	}
}
