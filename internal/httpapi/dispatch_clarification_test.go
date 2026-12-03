package httpapi

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestIssueRunInputClarificationStatus(t *testing.T) {
	for _, tt := range []struct {
		name, status, structured, embedded, want, summary string
	}{
		{name: "ready", status: domain.ClarificationReady, structured: "final", embedded: "stale", want: "included", summary: "final"},
		{name: "legacy description", embedded: "legacy", want: "included", summary: "legacy"},
		{name: "legacy record", structured: "previously finalized", want: "included", summary: "previously finalized"},
		{name: "draft", status: domain.ClarificationInProgress, structured: "incomplete", embedded: "stale", want: "not_ready"},
		{name: "missing", want: "missing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			issue := domain.Issue{Title: "Issue title", Description: "Issue description",
				Clarification: domain.ClarificationAssessment{Status: tt.status, Summary: tt.structured}}
			if tt.embedded != "" {
				issue.Description += "\n\n" + legacyClarificationHeading + "\r\n\r\n" + tt.embedded
			}
			input, record := issueRunInput(nil, issue)
			if record.Status != tt.want || (record.Revision != "") != (tt.summary != "") {
				t.Fatalf("clarification evidence = %#v", record)
			}
			wantInput := "Issue title\n\nIssue description"
			if tt.summary != "" {
				wantInput += "\n\nClarification summary:\n" + tt.summary
			}
			if input != wantInput {
				t.Fatalf("input = %q, want %q", input, wantInput)
			}
		})
	}
}

func TestDispatchedClarificationReachesRunnerAndRetry(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	role := domain.AgentDefinition{ID: "clarification-reader", Name: "Clarification reader", ExecutorID: "mock", Prompt: "Review the requirement."}
	if err := st.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "clarification-demo", Name: "Clarification demo", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "review", Name: "Review", Type: "agent", AgentID: role.ID, ExecutorID: role.ExecutorID}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	const frozen = "Preserve application ordering when the literal {{repository}} appears."
	issue := domain.Issue{ID: "test-clarification-input", Title: "Sample requirement", ProjectID: "platform", Kind: "issue", WorkflowID: wf.ID,
		Description:   appendClarificationDescription("Original description", frozen),
		Clarification: domain.ClarificationAssessment{Summary: frozen, Status: domain.ClarificationReady}}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "clarification-runner", OwnerUserID: 1, OS: "linux", NativeSandboxAvailable: true,
		Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings,
		Runtimes: []domain.RunnerRuntime{{Provider: role.ExecutorID, Status: domain.RuntimeStatusOnline}}}
	if err := st.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunnerSharedProjects(machine.ID, machine.OwnerUserID, []string{issue.ProjectID}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultRunner(machine.OwnerUserID, machine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	eng.SetRunnerDispatchNotify(func(provider string) {
		if provider != role.ExecutorID {
			return
		}
		task, ok, err := st.ClaimRunnerTask(machine.ID, []string{provider}, time.Now(), time.Minute)
		if err != nil || !ok {
			t.Errorf("claim runner task: ok=%t, err=%v", ok, err)
			return
		}
		// Echo the payload that would reach the CLI. No external model or
		// sandbox process is needed to verify dispatch and engine retry.
		outputs := &domain.RunnerTaskOutputs{Files: map[string]string{
			task.Invocation.GateResultPath: `{"decision":"pass","reason":"verified dispatch"}`,
		}}
		if err := st.CompleteRunnerTask(task.ID, machine.ID, domain.RunnerTaskSuccess, nil, task.Prompt, "", nil, outputs, time.Now()); err != nil {
			t.Error(err)
			return
		}
		eng.NotifyRunnerTaskChanged(task.ID)
	})
	deps := &deps{repo: st, engine: eng, sync: tracker.NewService()}
	task, err := dispatchIssue(deps, dispatchRequest{IssueID: issue.ID})
	if err != nil {
		t.Fatal(err)
	}
	run := waitRunStatus(t, st, task.RunID, "succeeded")
	record := run.ExecutionContext.ClarificationInput
	if record == nil || record.Status != "included" || record.Revision == "" || strings.Count(run.Input, frozen) != 1 || strings.Count(run.Nodes["review"].Output, frozen) != 1 {
		t.Fatalf("original dispatch did not preserve a single final conclusion: %#v, %q, %q", record, run.Input, run.Nodes["review"].Output)
	}
	const updated = "Allow application reordering."
	if _, err := st.PatchIssue(issue.ID, func(current *domain.Issue) error {
		current.Clarification.Summary = updated
		current.Description = appendClarificationDescription(current.Description, updated)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := eng.Retry(run.ID, "review", "retry the same run", ""); err != nil {
		t.Fatal(err)
	}
	retried := waitRunStatus(t, st, run.ID, "succeeded")
	output := retried.Nodes["review"].Output
	if retried.Nodes["review"].Attempt <= run.Nodes["review"].Attempt || retried.ExecutionContext.ClarificationInput == nil || *retried.ExecutionContext.ClarificationInput != *record || strings.Count(output, frozen) != 1 || strings.Contains(output, updated) {
		t.Fatalf("retry read beyond its frozen clarification: %#v, %q", retried.ExecutionContext.ClarificationInput, output)
	}
}
