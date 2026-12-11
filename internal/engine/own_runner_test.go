package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

func TestRunUserUsesOwnUnsharedMachineForProjectLOOP(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const owner, member = int64(42), int64(1)
	if err := st.PutProject(domain.Project{ID: "team", Name: "Team", OwnerID: member,
		Members: []domain.ProjectMember{{UserID: owner, Role: "member"}}}); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "own", Name: "Laptop", OwnerUserID: owner, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionDefaultSelection}
	if err := st.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultRunner(owner, machine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: st}
	var fallback *repo.RunnerDefaults
	target := func(userID int64) domain.TelemetryContext {
		ec := domain.TelemetryContext{ProjectID: "team", ResponsibleUserID: userID}
		_, fallback = e.selectSOPExecutionTarget(&ec, true)
		return ec
	}
	lang := locale.Language("")

	ownRun := target(owner)
	if ownRun.ExecutionRunnerID != machine.ID || ownRun.ExecutionMode != domain.ExecutionModeRunner {
		t.Fatalf("owner's run did not use the personal default: %+v", ownRun)
	}
	if notice := e.platformFallbackNotice(fallback, owner, lang); notice != "" {
		t.Fatalf("a run on the owner's machine reported a fallback: %s", notice)
	}

	// Another member cannot reach the machine without the share.
	if err := st.SetProjectDefaultRunner(member, "team", machine.ID); !errors.Is(err, repo.ErrRunnerProjectDenied) {
		t.Fatalf("member selected an unshared machine: %v", err)
	}
	memberRun := target(member)
	if memberRun.ExecutionRunnerID != "" || memberRun.ExecutionMode != domain.ExecutionModeCloud {
		t.Fatalf("member's run used the owner's unshared machine: %+v", memberRun)
	}
	if notice := e.platformFallbackNotice(fallback, member, lang); notice != "" {
		t.Fatalf("a user without a machine saw a fallback notice: %s", notice)
	}
	if err := st.PutRunner(domain.Runner{ID: "spare", OwnerUserID: member, Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	notice := e.platformFallbackNotice(fallback, member, lang)
	if !strings.Contains(notice, "已改用平台执行") {
		t.Fatalf("fallback notice = %q", notice)
	}
	failure := "需求责任人未配置 Claude Code API Key，请在个人配置中配置"
	run := domain.Run{Events: []domain.RunEvent{{Type: domain.RunEventPlatformFallback, Message: notice}}}
	if got := withPlatformFallbackHint(run, failure); !strings.HasPrefix(got, failure) || !strings.Contains(got, notice) {
		t.Fatalf("missing key failure = %q", got)
	}
	if got := withPlatformFallbackHint(run, "git clone failed"); got != "git clone failed" {
		t.Fatalf("unrelated failure = %q", got)
	}
	if got := withPlatformFallbackHint(domain.Run{}, failure); got != failure {
		t.Fatalf("failure without a fallback = %q", got)
	}

	// Automatic assignment and machine bindings still require the share.
	if slices.ContainsFunc(e.autoAssignCandidates(domain.TelemetryContext{ProjectID: "team", ResponsibleUserID: owner}, true),
		func(c autoAssignCandidate) bool { return c.runner.ID == machine.ID }) {
		t.Fatal("an unshared machine joined automatic assignment")
	}
	if err := e.requireWorkflowRunner("team", owner, machine.ID); err == nil {
		t.Fatal("an unshared machine satisfied a LOOP binding")
	}

	// The owner's project default survives the share being removed. The
	// member's is cleared with the grant.
	if err := st.SetProjectDefaultRunner(owner, "team", machine.ID); err != nil {
		t.Fatalf("owner could not select their own unshared machine: %v", err)
	}
	if err := st.SetRunnerSharedProjects(machine.ID, owner, []string{"team"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectDefaultRunner(member, "team", machine.ID); err != nil {
		t.Fatal(err)
	}
	if got := target(member); got.ExecutionRunnerID != machine.ID {
		t.Fatalf("member's run did not use the shared machine: %+v", got)
	}
	if err := st.SetRunnerSharedProjects(machine.ID, owner, nil); err != nil {
		t.Fatal(err)
	}
	if got := st.ProjectDefaultRunner(owner, "team"); got.ID != machine.ID {
		t.Fatalf("owner's project default = %q after unsharing", got.ID)
	}
	if got := st.ProjectDefaultRunner(member, "team"); got.ID != "" {
		t.Fatalf("member kept the revoked machine %q", got.ID)
	}

	// A project execution mode is a deliberate choice and stays silent.
	if err := st.SetProjectRunnerPreference(member, "team", "", domain.RunnerSelectionModePlatform); err != nil {
		t.Fatal(err)
	}
	target(member)
	if notice := e.platformFallbackNotice(fallback, member, lang); notice != "" {
		t.Fatalf("platform mode reported a fallback: %s", notice)
	}

	// Losing write access removes the owner's use of the machine in the project.
	project, _ := st.Project("team")
	project.Members = []domain.ProjectMember{{UserID: owner, Role: "viewer"}}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	if got := target(owner); got.ExecutionRunnerID != "" {
		t.Fatalf("a viewer's run used their machine in the project: %+v", got)
	}
}
