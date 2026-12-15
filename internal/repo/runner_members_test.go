package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerMemberGrantsAndRevocation(t *testing.T) {
	s := newTestRunner(t)
	const project = "scoped"
	runner := domain.Runner{ID: "machine", OwnerUserID: 1, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionConversationCLI}
	if err := s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	p := domain.Project{ID: project, Name: project, OwnerID: 1, Members: []domain.ProjectMember{
		{UserID: 2, Role: "member"}, {UserID: 3, Role: "maintainer"}, {UserID: 4, Role: "viewer"},
	}}
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	grant := func(actor int64, ids ...int64) error {
		return s.SetRunnerSharing(runner.ID, actor, nil, map[string][]int64{project: ids})
	}
	if err := grant(2, 3); !errors.Is(err, ErrRunnerShareForbidden) {
		t.Fatal("non-owner changed sharing", err)
	}
	for _, ids := range [][]int64{nil, {1}, {4}, {99}, {2, 4}} {
		if err := grant(1, ids...); !errors.Is(err, ErrRunnerProjectDenied) {
			t.Fatal("invalid list accepted", ids, err)
		}
	}
	if err := s.SetRunnerSharedProjects(runner.ID, 1, []string{project}); err != nil {
		t.Fatal(err)
	}
	for _, uid := range []int64{2, 3} {
		if err := s.SetProjectDefaultRunner(uid, project, runner.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := grant(1, 2, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunnerSharedProjects(runner.ID, 1, []string{project}); !errors.Is(err, ErrRunnerSharingOutdated) {
		t.Fatal("old client widened grant", err)
	}
	if err := s.RegisterRunner(runner, true); err != nil {
		t.Fatal(err)
	}
	current, ok := s.Runner(runner.ID)
	if !ok || len(current.SharedProjectIDs) > 0 || len(current.ProjectMemberGrants[project]) != 1 {
		t.Fatalf("grants after renewal: %+v", current.ProjectMemberGrants)
	}
	for _, uid := range []int64{1, 2, 3, 4, 99} {
		want := uid == 1 || uid == 2
		if s.CanUseRunner(current, project, uid) != want || s.CanUseConversationRunner(current, project, uid) != want || (len(s.RunnersForUser(uid, project)) > 0) != want {
			t.Fatalf("unexpected access for %d", uid)
		}
		allowed, err := s.RunnersRepo.canAssignProjectRun(s.DB, domain.TelemetryContext{ProjectID: project, ResponsibleUserID: uid, ExecutionRunnerID: current.ID}, &current)
		if err != nil || allowed != want {
			t.Fatalf("admission for %d: %v %v", uid, allowed, err)
		}
	}
	delegated := domain.TelemetryContext{ProjectID: project, ResponsibleUserID: 2, DelegatedByUserID: 3, ExecutionRunnerID: runner.ID}
	if ok, err := s.RunnersRepo.canAssignProjectRun(s.DB, delegated, &current); err != nil || ok || s.CanRunOnSharedRunner(current, delegated) {
		t.Fatal("a non-grantee dispatched through a permitted member", err)
	}
	if s.ProjectDefaultRunner(2, project).ID != runner.ID || s.ProjectDefaultRunner(3, project).ID != "" {
		t.Fatal("wrong defaults after restriction")
	}
	if err := grant(1, 3); err != nil {
		t.Fatal(err)
	}
	if err := grant(1, 2); err != nil {
		t.Fatal(err)
	}
	if s.ProjectDefaultRunner(2, project).ID != "" {
		t.Fatal("revoked preference restored")
	}
	p, _ = s.Project(project)
	for i := range p.Members {
		if p.Members[i].UserID == 2 {
			p.Members[i].Role = "viewer"
		}
	}
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if s.CanUseRunner(current, project, 2) {
		t.Fatal("viewer retained grant")
	}
	if err := s.SetRunnerSharing(runner.ID, 1, nil, map[string][]int64{}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeregisterRunner(runner.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
}
