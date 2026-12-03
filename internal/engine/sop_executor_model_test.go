package engine

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A role that follows the responsible user's default executor only names the
// executor. OpenCode and ZCode refuse to start without a model, so a run must
// resolve the same first saved model a manual start uses instead of failing
// the node with "需要指定模型".
func TestUnpinnedRoleResolvesFirstSavedModelOfDefaultExecutor(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	defaults := domain.AssistantDefaults{Executor: "opencode"}
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{
			"opencode": {APIKey: "fixture-key", Models: &[]domain.CLIModel{{ID: "glm-5.3-flash"}, {ID: "glm-4.6"}}},
		},
		AssistantDefaults: &defaults,
	}); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "sop-opencode", ProjectID: "beta",
		Nodes: []domain.WorkflowNode{{ID: "test", Type: "agent", AgentID: "opencode-role"}},
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "opencode-role", Name: "Test", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: st}
	execution := domain.TelemetryContext{ResponsibleUserID: 1}
	workflow.ExecutorDefaults, _, err = e.planSOPExecutors(workflow, execution, false)
	if err != nil {
		t.Fatal(err)
	}
	// A plan that predates the saved models only names the executor. The node
	// must still resolve the model a manual start would use.
	workflow.ExecutorDefaults = map[string]domain.AssistantDefaults{"test": {Executor: "opencode"}}
	run := domain.Run{ID: "run-model", WorkflowID: workflow.ID, WorkflowSnapshot: workflow, ExecutionContext: execution, Status: "running"}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	resolved, err := e.resolveDeferredSOPExecutor(run, workflow.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.WorkflowSnapshot.ExecutorDefaults["test"]; got.Executor != "opencode" || got.Model != "glm-5.3-flash" {
		t.Fatalf("deferred default = %+v, want opencode with the first saved model", got)
	}
	stored, ok := st.RunState(run.ID)
	if !ok {
		t.Fatal("run not found")
	}
	if got := stored.WorkflowSnapshot.ExecutorDefaults["test"]; got.Model != "glm-5.3-flash" {
		t.Fatalf("stored plan = %+v, want the model persisted", got)
	}
	executor, err := workflowNodeExecutor(st, stored.WorkflowSnapshot, workflow.Nodes[0], domain.AgentDefinition{ID: "opencode-role"})
	if err != nil {
		t.Fatal(err)
	}
	if executor.Kind != "opencode" || executor.Model != "glm-5.3-flash" {
		t.Fatalf("node executor = %+v, want opencode with the first saved model", executor)
	}
}

// An explicit model (role or planned choice) always wins over the saved
// default; a user without saved models keeps the planned value untouched.
func TestDefaultExecutorModelKeepsExplicitChoices(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{"opencode": {APIKey: "fixture-key"}},
	}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: st}
	ec := domain.TelemetryContext{ResponsibleUserID: 1}
	if got := e.defaultExecutorModel(ec, "opencode"); got != "" {
		t.Fatalf("saved models absent: got %q, want no forced model", got)
	}
	if got := e.defaultExecutorModel(ec, "codebuddy"); got != "" {
		t.Fatalf("configured CLI without saved models: got %q", got)
	}
	if got := e.defaultExecutorModel(ec, ""); got != "" {
		t.Fatalf("empty kind: got %q", got)
	}
}

// A template role planned on another executor than the current default keeps
// that executor. A retry after the user saved a model for it fills the model,
// so the node no longer fails with "需要指定模型".
func TestPlannedTemplateRoleKeepsExecutorAndFillsItsModel(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	defaults := domain.AssistantDefaults{Executor: "codebuddy"}
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{
		CodeBuddyAPIKey: "fixture-key",
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{
			"opencode": {APIKey: "fixture-key", Models: &[]domain.CLIModel{{ID: "glm-5.3-flash"}}},
		},
		AssistantDefaults: &defaults,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutGenericTemplate(repo.GenericTemplate{
		Workflow: domain.WorkflowDefinition{ID: "sop-template", Name: "Template"},
		Agents:   []domain.AgentDefinition{{ID: "tester"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "tester", Name: "Tester", ProjectID: "beta", ExecutorID: "opencode"}); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "sop-planned", ProjectID: "beta", Tags: []string{"generic-source:sop-template"},
		Nodes:          []domain.WorkflowNode{{ID: "test", Type: "agent", AgentID: "tester"}},
		ExecutorDefaults: map[string]domain.AssistantDefaults{"test": {Executor: "opencode"}},
	}
	e := &Engine{repo: st}
	execution := domain.TelemetryContext{ResponsibleUserID: 1}
	run := domain.Run{ID: "run-planned", WorkflowID: workflow.ID, WorkflowSnapshot: workflow, ExecutionContext: execution, Status: "running"}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	resolved, err := e.resolveDeferredSOPExecutor(run, workflow.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.WorkflowSnapshot.ExecutorDefaults["test"]; got.Executor != "opencode" || got.Model != "glm-5.3-flash" {
		t.Fatalf("planned role = %+v, want opencode with the saved model", got)
	}
	role, _ := workflowAgent(st, resolved.WorkflowSnapshot, "tester")
	executor, err := workflowNodeExecutor(st, resolved.WorkflowSnapshot, workflow.Nodes[0], role)
	if err != nil || executor.Kind != "opencode" || executor.Model != "glm-5.3-flash" {
		t.Fatalf("node executor = %+v, err = %v; want opencode with the saved model", executor, err)
	}
}
