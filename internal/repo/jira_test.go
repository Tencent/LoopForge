package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestImportJiraAtomicAndPreservesLocal(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	actor, _ := s.User(1)
	now := time.Now().UTC()
	if err := s.PutProject(domain.Project{ID: "jira-test", Name: "Jira", OwnerID: actor.ID}); err != nil {
		t.Fatal(err)
	}
	v := domain.Issue{ProjectID: "jira-test", Source: "jira", ID: "jira-x", Title: "first", Status: "backlog", ExternalRef: &domain.ExternalRef{ExternalID: "APP-1", JiraUpdatedAt: now, Source: "jira", SourceContentHash: domain.JiraBodyHash("first", "")}}
	importRows := func(rows ...domain.Issue) JiraImportResult {
		t.Helper()
		res, err := s.ImportJira(t.Context(), "jira-test", actor, rows)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := importRows(v); res.Created != 1 {
		t.Fatal(res)
	}
	if res := importRows(v); res.Unchanged != 1 {
		t.Fatal(res)
	}
	saved, _ := s.Issue(v.ID)
	if saved.Number != 1 || !saved.WithoutSOP() || saved.AutomationState != "ignored" || len(s.IssueRepositoryIDs(saved)) != 0 {
		t.Fatal(saved)
	}
	saved.Status = "in_review"
	saved.RepositoryID = "local"
	saved.Priority = "low"
	if err := s.PutIssue(saved); err != nil {
		t.Fatal(err)
	}
	v.Title = "second"
	v.ExternalRef.JiraUpdatedAt = now.Add(time.Minute)
	v.ExternalRef.SourceContentHash = domain.JiraBodyHash("second", "")
	if res := importRows(v); res.Updated != 1 {
		t.Fatal(res)
	}
	saved, _ = s.Issue(v.ID)
	if saved.Title != "second" || saved.Status != "in_review" || saved.Priority != "low" || saved.RepositoryID != "local" {
		t.Fatal(saved)
	}
	if len(saved.Operations) != 2 || saved.Operations[0].Action != "create" || saved.Operations[1].Action != "update" || saved.Operations[1].ActorUserID != actor.ID || saved.Operations[1].Actor != actor.LoginName {
		t.Fatal("missing actor or duplicate audit")
	}
	v.ExternalRef.JiraUpdatedAt = now.Add(3 * time.Minute)
	if res := importRows(v); res.Unchanged != 1 {
		t.Fatal(res)
	}
	v.ExternalRef.JiraUpdatedAt = now.Add(2 * time.Minute)
	if _, err := s.ImportJira(t.Context(), "jira-test", actor, []domain.Issue{v}); err != ErrJiraStale {
		t.Fatal("accepted older snapshot", err)
	}
	saved, _ = s.Issue(v.ID)
	if len(saved.Operations) != 2 || !saved.ExternalRef.JiraUpdatedAt.Equal(now.Add(3*time.Minute)) {
		t.Fatal("remote watermark not advanced")
	}
	saved.Description = "clarified"
	if err := s.PutIssue(saved); err != nil {
		t.Fatal(err)
	}
	if res := importRows(v); len(res.Conflicts) != 1 {
		t.Fatal(res)
	}
	saved, _ = s.Issue(v.ID)
	if saved.Description != "clarified" {
		t.Fatal(saved)
	}
	if err := s.PutIssue(domain.Issue{ID: "taken", ProjectID: "jira-test", Title: "local"}); err != nil {
		t.Fatal(err)
	}
	v.ID = "pending"
	bad := v
	bad.ID = "taken"
	if _, err := s.ImportJira(t.Context(), "jira-test", actor, []domain.Issue{v, bad}); err != ErrJiraConflict {
		t.Fatal(err)
	}
	if _, ok := s.Issue("pending"); ok {
		t.Fatal("partial commit")
	}
}

func TestImportJiraRechecksMembershipAndAccount(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.PutUser(domain.User{LoginName: "jira-member"}); err != nil {
		t.Fatal(err)
	}
	actor, _ := s.UserByLoginName("jira-member")
	const project = "jira-check"
	if err := s.CreateProject(domain.Project{ID: project, Name: "Project", Key: "JTEST", OwnerID: 1, Members: []domain.ProjectMember{{UserID: actor.ID, Role: domain.ProjectRoleMember}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckJiraAccess(t.Context(), project, actor); err != nil {
		t.Fatal(err)
	}
	row := domain.Issue{ProjectID: project, ID: "jira-1", Title: "One", Source: "jira", ExternalRef: &domain.ExternalRef{Source: "jira", ExternalID: "APP-1", SourceContentHash: domain.JiraBodyHash("One", ""), JiraUpdatedAt: time.Now().UTC()}}
	denied := func() {
		t.Helper()
		if _, err := s.ImportJira(t.Context(), project, actor, []domain.Issue{row}); err != ErrJiraPermission {
			t.Fatalf("expected authorization failure, got %v", err)
		}
		if _, ok := s.Issue(row.ID); ok {
			t.Fatal("unauthorized write")
		}
	}
	p, _ := s.Project(project)
	p.Members = []domain.ProjectMember{}
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	denied()
	if err := s.SetUserPlatformRole(actor.ID, domain.PlatformRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckJiraAccess(t.Context(), project, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetUserDisabled(actor.ID, true, "test"); err != nil {
		t.Fatal(err)
	}
	denied()
}
