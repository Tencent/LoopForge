package repo

import (
	"testing"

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
