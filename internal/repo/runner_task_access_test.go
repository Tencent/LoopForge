package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerLeaseRechecksGrantAndProjectRole(t *testing.T) {
	s := newTestRunner(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := domain.Project{ID: "shop", Name: "Shop", OwnerID: 1, Members: []domain.ProjectMember{{UserID: 2, Role: "member"}, {UserID: 3, Role: "member"}}}
	check(s.PutProject(p))
	m := domain.Runner{ID: "owned", OwnerUserID: 1, Status: "online"}
	check(s.PutRunner(m))
	run := domain.Run{ID: "lease-run", Status: "running", ExecutionContext: domain.TelemetryContext{ProjectID: p.ID, ExecutionRunnerID: m.ID, ExecutionMode: domain.ExecutionModeRunner, ResponsibleUserID: 2}}
	check(s.PutRun(run))
	share := func(uid int64) { check(s.SetRunnerSharing(m.ID, 1, nil, map[string][]int64{p.ID: {uid}})) }
	queue := func(id string) {
		check(s.PutRunnerTask(domain.RunnerTask{ID: id, RunnerID: m.ID, RunID: run.ID, Provider: "terminal"}))
	}
	claim := func(want bool) {
		t.Helper()
		_, got, err := s.ClaimRunnerTask(m.ID, []string{"terminal"}, time.Now(), time.Minute)
		check(err)
		if got != want {
			t.Fatalf("claim=%t, want %t", got, want)
		}
	}
	failed := func(id string) {
		t.Helper()
		if task, ok := s.RunnerTask(id); !ok || task.Status != domain.RunnerTaskFailed || task.LeaseOwner != "" || task.Error != ErrRunnerProjectDenied.Error() {
			t.Fatalf("grant denial not persisted: %+v", task)
		}
	}
	share(2)
	queue("queued")
	share(3)
	claim(false)
	failed("queued")
	share(2)
	queue("leased")
	claim(true)
	share(3)
	if err := s.StartRunnerTask("leased", m.ID, time.Now()); !errors.Is(err, ErrRunnerTaskLeaseLost) {
		t.Fatal(err)
	}
	failed("leased")
	share(2)
	queue("viewer")
	claim(true)
	p, _ = s.Project(p.ID)
	for i := range p.Members {
		if p.Members[i].UserID == 2 {
			p.Members[i].Role = "viewer"
		}
	}
	check(s.PutProject(p))
	if err := s.StartRunnerTask("viewer", m.ID, time.Now()); !errors.Is(err, ErrRunnerTaskLeaseLost) {
		t.Fatal(err)
	}
	failed("viewer")
}

func TestRunnerTriggerIdentity(t *testing.T) {
	p := domain.Project{ID: "p", OwnerID: 1, Members: []domain.ProjectMember{{UserID: 2, Role: "member"}, {UserID: 3, Role: "member"}}}
	m := domain.Runner{ID: "m", OwnerUserID: 1, ProjectMemberGrants: map[string][]int64{"p": {2}}}
	ec := domain.TelemetryContext{ProjectID: p.ID, ResponsibleUserID: 2, ExecutionRunnerID: m.ID, ScheduleJobID: "timer"}
	for _, actor := range []int64{0, 1, 2, 3} {
		ec.RunnerTriggerUserID = actor
		if runnerAllowsDispatch(m, p, ec) != (actor == 1 || actor == 2) {
			t.Fatal("unexpected timer grant", actor)
		}
	}
	ec.ScheduleJobID = ""
	ec.RunnerTriggerUserID = 0
	ec.UnattributedDispatch = true
	if runnerAllowsDispatch(m, p, ec) {
		t.Fatal("dependency borrowed a grant")
	}
	m.ProjectMemberGrants = nil
	m.SharedProjectIDs = []string{"p"}
	if !runnerAllowsDispatch(m, p, ec) {
		t.Fatal("whole-project sharing lost")
	}
	ec.ResponsibleUserID = 1
	m.SharedProjectIDs = nil
	if runnerAllowsRun(m, p, domain.Run{ExecutionContext: ec}) {
		t.Fatal("automated run used owner exemption")
	}
	ec.UnattributedDispatch = false
	ec.PrivateRunnerOwnerID = 1
	if !runnerAllowsRun(m, p, domain.Run{ExecutionContext: ec}) {
		t.Fatal("interactive private run denied")
	}
}
