package repo

import (
	"testing"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

func TestIssueStarterRolesAtomicAndConcurrent(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.PutProject(domain.Project{ID: "fresh", Name: "Fresh", OwnerID: 1}))
	must(s.PutIssue(domain.Issue{ID: "task", ProjectID: "fresh", Title: "Role setup"}))
	must(s.DB.Exec("DELETE FROM agents").Error)
	setup := func() error { return s.CreateIssueStarterRoles(t.Context(), "task", "fresh", 1, false) }
	// Reject the second INSERT after the first succeeds, inside an isolated DB.
	must(s.DB.Exec("CREATE TRIGGER reject_starter BEFORE INSERT ON agents WHEN NEW.name = '测试验收' BEGIN SELECT RAISE(ABORT, 'simulated failure'); END").Error)
	if err := setup(); err == nil || len(s.Agents()) != 0 {
		t.Fatal("partial role creation")
	}
	must(s.DB.Exec("DROP TRIGGER reject_starter").Error)
	roles := starterRoles("fresh", time.Now())
	conflicting := domain.AgentDefinition{ID: roles[1].ID, Name: "private role", ProjectID: "other"}
	must(s.PutAgent(conflicting))
	if err := setup(); err == nil {
		t.Fatal("overwrote ID")
	}
	if got, ok := s.Agent(conflicting.ID); !ok || got.Name != conflicting.Name || len(s.Agents()) != 1 {
		t.Fatal("other project modified")
	}
	must(s.DeleteAgent(conflicting.ID))
	results := make(chan error, 5)
	for range cap(results) {
		go func() { results <- setup() }()
	}
	created := 0
	for range cap(results) {
		err := <-results
		if err == nil {
			created++
			continue
		}
		if e, ok := apperr.As(err); !ok || e.Kind != apperr.Conflict {
			t.Fatal(err)
		}
	}
	if created != 1 || len(s.Agents()) != 2 {
		t.Fatal("concurrent creation was not idempotent")
	}
}
