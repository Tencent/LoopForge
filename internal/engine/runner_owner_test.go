package engine

import (
	"encoding/json"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestOwnerRunnerNeedsAuthenticatedManualStart(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, nil)
	e.ConfigureExecution("", "", 0, false)
	project := domain.Project{ID: "manual-project", Name: "Manual", OwnerID: 7, Members: []domain.ProjectMember{{UserID: 8, Role: "member"}}}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "owned", OwnerUserID: 7, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionConversationCLI}
	if err := st.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultRunner(7, machine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	manual := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: 7, ManualRunnerUserID: 7}
	check := func(ec domain.TelemetryContext, want string) {
		t.Helper()
		e.selectSOPExecutionTarget(&ec, true)
		if ec.ExecutionRunnerID != want || (ec.PrivateRunnerOwnerID == 7) != (want == machine.ID) {
			t.Fatalf("selection %+v, want %q", ec, want)
		}
	}
	check(manual, machine.ID)
	if err := st.SetProjectDefaultRunner(7, project.ID, machine.ID); err != nil {
		t.Fatal(err)
	}
	check(manual, machine.ID)
	for _, actor := range []int64{0, 8} {
		other := manual
		other.ManualRunnerUserID = actor
		check(other, "")
	}
	scheduled := manual
	scheduled.ScheduleJobID = "timer"
	check(scheduled, "")
	var untrusted domain.TelemetryContext
	if err := json.Unmarshal([]byte(`{"projectId":"manual-project","responsibleUserId":7,"manualRunnerUserId":7}`), &untrusted); err != nil {
		t.Fatal(err)
	}
	check(untrusted, "")
	for _, candidate := range e.autoAssignCandidates(manual, true) {
		if candidate.runner.ID == machine.ID {
			t.Fatal("private runner in automatic pool")
		}
	}
	if err := e.requireWorkflowRunner(project.ID, 7, machine.ID); err == nil {
		t.Fatal("private runner accepted by reusable binding")
	}
	if err := st.SetProjectRunnerPreference(7, project.ID, "", domain.RunnerSelectionModePlatform); err != nil {
		t.Fatal(err)
	}
	check(manual, "")
}
