package engine

import (
	"errors"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestRunnerRechecksMemberGrantBeforeDispatch(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e := New(s, nil)
	project := domain.Project{ID: "sample", Name: "Sample", OwnerID: 1, Members: []domain.ProjectMember{
		{UserID: 2, Role: "member"}, {UserID: 3, Role: "member"},
	}}
	if err := s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "test-machine", OwnerUserID: 1, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionConversationCLI}
	if err := s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	grant := func(id int64) {
		t.Helper()
		if err := s.SetRunnerSharing(machine.ID, 1, nil, map[string][]int64{project.ID: {id}}); err != nil {
			t.Fatal(err)
		}
	}
	grant(2)
	ec := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: 2, ExecutionRunnerID: machine.ID, ExecutionMode: domain.ExecutionModeRunner}
	if err := e.checkRunnerShare(ec); err != nil {
		t.Fatal(err)
	}
	ec.DelegatedByUserID = 3
	if err := e.checkRunnerShare(ec); !errors.Is(err, repo.ErrRunnerProjectDenied) {
		t.Fatal("delegated access", err)
	}
	for _, candidate := range e.autoAssignCandidates(ec, true) {
		if candidate.runner.ID == machine.ID {
			t.Fatal("unauthorized candidate")
		}
	}
	ec.DelegatedByUserID = 0
	grant(3)
	if _, err := e.runnerSandboxSpec(domain.Run{ExecutionContext: ec}); !errors.Is(err, repo.ErrRunnerProjectDenied) {
		t.Fatal("revoked grant", err)
	}
}
