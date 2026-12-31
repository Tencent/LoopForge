package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/locale"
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
			input, record := issueRunInput(issue, "")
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

func TestIssueRunInputCarriesConversationClarification(t *testing.T) {
	const agreed = "问：限流按用户还是按 IP？\n答：按用户，每分钟 10 次"
	for _, tt := range []struct {
		name, status, summary, want string
	}{
		{name: "with saved summary", status: domain.ClarificationReady, summary: "final",
			want: "\n\nClarification summary:\nfinal\n\nClarification agreed with the user in the AI workspace conversation"},
		{name: "nothing saved", want: "\n\nClarification agreed with the user in the AI workspace conversation"},
		{name: "unfinished platform clarification", status: domain.ClarificationInProgress, summary: "incomplete",
			want: "Issue description\n\nClarification agreed with the user in the AI workspace conversation"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			issue := domain.Issue{Title: "Issue title", Description: "Issue description",
				Clarification: domain.ClarificationAssessment{Status: tt.status, Summary: tt.summary}}
			input, record := issueRunInput(issue, "  "+agreed+"\n")
			if record.Status != "included" || record.Source != "conversation" || record.Revision == "" {
				t.Fatalf("clarification evidence = %#v", record)
			}
			if !strings.Contains(input, tt.want) || !strings.HasSuffix(input, agreed) || strings.Contains(input, "incomplete") {
				t.Fatalf("input = %q", input)
			}
			_, saved := issueRunInput(issue, "")
			if saved.Source != "" || saved.Revision == record.Revision {
				t.Fatalf("saved-only evidence = %#v, conversation = %#v", saved, record)
			}
		})
	}
}

func TestConversationClarificationReachesDownstreamNodes(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	setTestDispatchRepository(t, st, "platform")
	role := domain.AgentDefinition{ID: "conversation-clarification-reader", Name: "Reader", ExecutorID: "mock", Prompt: "Work on the requirement."}
	if err := st.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "conversation-clarification", Name: "Conversation clarification", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "clarify", Name: "Clarify", Type: "agent", AgentID: role.ID, ExecutorID: role.ExecutorID},
			{ID: "design", Name: "Design", Type: "agent", AgentID: role.ID, ExecutorID: role.ExecutorID},
		},
		Edges: []domain.WorkflowEdge{{ID: "e-0", Source: "clarify", Target: "design", When: "success"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "test-conversation-clarification", Title: "Rate limit login", ProjectID: "platform", Kind: "issue", WorkflowID: wf.ID,
		Description: "Add a login rate limit."}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	h := New(st, eng, tracker.NewService(), "", "")
	echoPromptsOnRunner(t, st, eng, issue.ProjectID, role.ExecutorID)
	requestJSON[map[string]any](t, h, http.MethodPost, "/api/issues/"+issue.ID+"/dispatch",
		map[string]any{"clarification": strings.Repeat("x", maxDispatchClarificationBytes+1)}, http.StatusBadRequest)
	const answer = "问：限流按用户还是按 IP？\n答：按用户，每分钟 10 次"
	task := requestJSON[domain.Task](t, h, http.MethodPost, "/api/issues/"+issue.ID+"/dispatch",
		map[string]any{"clarification": answer}, http.StatusCreated)
	run := waitRunStatus(t, st, task.RunID, "succeeded")
	record := run.ExecutionContext.ClarificationInput
	if record == nil || record.Status != "included" || record.Source != "conversation" || record.Revision == "" {
		t.Fatalf("clarification evidence = %#v", record)
	}
	for _, node := range []string{"clarify", "design"} {
		if got := run.Nodes[node].Output; !strings.Contains(got, answer) {
			t.Fatalf("node %s did not receive the conversation answers: %q", node, got)
		}
	}
}

func TestDispatchedClarificationReachesRunnerAndRetry(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	setTestDispatchRepository(t, st, "platform")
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
		Description:   appendClarificationDescription(locale.Chinese, "Original description", frozen),
		Clarification: domain.ClarificationAssessment{Summary: frozen, Status: domain.ClarificationReady}}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))
	echoPromptsOnRunner(t, st, eng, issue.ProjectID, role.ExecutorID)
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
		current.Description = appendClarificationDescription(locale.Chinese, current.Description, updated)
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

// echoPromptsOnRunner runs every agent node on a test runner that answers
// with the task book the CLI would have received. Install it after New, which
// replaces the engine's runner notification.
func echoPromptsOnRunner(t *testing.T, st *repo.Store, eng *engine.Engine, projectID, executor string) {
	t.Helper()
	machine := domain.Runner{ID: "clarification-runner", OwnerUserID: 1, OS: "linux", NativeSandboxAvailable: true,
		Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionWorkspaceRootSettings,
		Runtimes: []domain.RunnerRuntime{{Provider: executor, Status: domain.RuntimeStatusOnline}}}
	if err := st.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunnerSharedProjects(machine.ID, machine.OwnerUserID, []string{projectID}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultRunner(machine.OwnerUserID, machine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	eng.SetRunnerDispatchNotify(func(provider string) {
		if provider != executor {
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
}
