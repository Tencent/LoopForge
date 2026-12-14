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
	if err := st.PutAgent(domain.AgentDefinition{ID: "tester", Name: "Tester", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "sop-planned", ProjectID: "beta", Tags: []string{"generic-source:sop-template"},
		Nodes:            []domain.WorkflowNode{{ID: "test", Type: "agent", AgentID: "tester"}},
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

// A stale plan entry without an executor, or one that only pins a model, must
// not turn a runnable template-role configuration into "please configure an
// executor" or move the node off its role's executor.
func TestStalePlanEntriesKeepRunnableTemplateRoles(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.PutGenericTemplate(repo.GenericTemplate{
		Workflow: domain.WorkflowDefinition{ID: "sop-template", Name: "Template"},
		Agents:   []domain.AgentDefinition{{ID: "tester"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "tester", Name: "Tester", ProjectID: "beta", ExecutorID: "opencode"}); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ID: "test", Type: "agent", AgentID: "tester"}
	role, _ := workflowAgent(st, domain.WorkflowDefinition{ID: "sop", ProjectID: "beta", Tags: []string{"generic-source:sop-template"}}, "tester")

	for name, defaults := range map[string]domain.AssistantDefaults{
		"empty plan entry":         {},
		"unconfigured stale entry": {Executor: ""},
	} {
		wf := domain.WorkflowDefinition{
			ID: "sop-stale", ProjectID: "beta", Tags: []string{"generic-source:sop-template"},
			Nodes:            []domain.WorkflowNode{node},
			ExecutorDefaults: map[string]domain.AssistantDefaults{"test": defaults},
		}
		executor, err := workflowNodeExecutor(st, wf, node, role)
		if err != nil {
			t.Fatalf("%s: %v; the runnable role must stay runnable", name, err)
		}
		if executor.Kind != "opencode" || executor.Model != "" {
			t.Fatalf("%s: executor = %+v, want the role's opencode executor", name, executor)
		}
		e := &Engine{repo: st}
		run := domain.Run{ID: "run-stale-" + name, WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "running"}
		if err := st.PutRun(run); err != nil {
			t.Fatal(err)
		}
		if _, err := e.resolveDeferredSOPExecutor(run, node); err != nil {
			t.Fatalf("%s: deferred resolution failed: %v", name, err)
		}
	}
}

// A plan that only carries a model for a template role still lets the role's
// explicit executor run, with that planned model.
func TestModelOnlyPlanEntryKeepsRoleExecutor(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.PutGenericTemplate(repo.GenericTemplate{
		Workflow: domain.WorkflowDefinition{ID: "sop-template", Name: "Template"},
		Agents:   []domain.AgentDefinition{{ID: "tester"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "tester", Name: "Tester", ProjectID: "beta", ExecutorID: "opencode"}); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ID: "test", Type: "agent", AgentID: "tester"}
	agent, _ := workflowAgent(st, domain.WorkflowDefinition{ID: "sop", ProjectID: "beta", Tags: []string{"generic-source:sop-template"}}, "tester")
	wf := domain.WorkflowDefinition{
		ID: "sop-model-only", ProjectID: "beta", Tags: []string{"generic-source:sop-template"},
		Nodes:            []domain.WorkflowNode{node},
		ExecutorDefaults: map[string]domain.AssistantDefaults{"test": {Model: "planned-model"}},
	}
	executor, err := workflowNodeExecutor(st, wf, node, agent)
	if err != nil {
		t.Fatal(err)
	}
	if executor.Kind != "opencode" || executor.Model != "planned-model" {
		t.Fatalf("executor = %+v, want opencode with the planned model", executor)
	}
}

// A template role with an explicit model or executor keeps the node's
// executor when the plan pins another one.
func TestExplicitTemplateRoleKeepsItsExecutor(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.PutGenericTemplate(repo.GenericTemplate{
		Workflow: domain.WorkflowDefinition{ID: "sop-template", Name: "Template"},
		Agents:   []domain.AgentDefinition{{ID: "tester"}, {ID: "pinned"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "tester", Name: "Tester", ProjectID: "beta", ExecutorID: "opencode"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "pinned", Name: "Pinned", ProjectID: "beta", ExecutorID: "opencode", Model: "explicit-model"}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "sop-explicit", ProjectID: "beta", Tags: []string{"generic-source:sop-template"}}
	for _, node := range []domain.WorkflowNode{{ID: "test", Type: "agent", AgentID: "tester"}, {ID: "pin", Type: "agent", AgentID: "pinned"}} {
		pinned := domain.WorkflowDefinition{
			ID: "sop-explicit", ProjectID: "beta", Tags: []string{"generic-source:sop-template"},
			Nodes:            []domain.WorkflowNode{node},
			ExecutorDefaults: map[string]domain.AssistantDefaults{node.ID: {Executor: "codebuddy"}},
		}
		role, _ := workflowAgent(st, wf, node.AgentID)
		executor, err := workflowNodeExecutor(st, pinned, node, role)
		if err != nil {
			t.Fatal(err)
		}
		if executor.Kind != "opencode" {
			t.Fatalf("node %s: executor = %+v, want the role's opencode executor", node.ID, executor)
		}
	}
}

// A plan that already names the current default executor without a model (a
// run queued before the user saved models) still gets the model; another
// node's plan for a different executor keeps every value it carries.
func TestPlannedDefaultExecutorWithoutModelBackfillsOnlyItsNode(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	defaults := domain.AssistantDefaults{Executor: "opencode"}
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{
			"opencode": {APIKey: "fixture-key", Models: &[]domain.CLIModel{{ID: "glm-5.3-flash"}}},
		},
		AssistantDefaults: &defaults,
	}); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "sop-planned-default", ProjectID: "beta",
		Nodes: []domain.WorkflowNode{
			{ID: "test", Type: "agent", AgentID: "plain-role"},
			{ID: "review", Type: "agent", AgentID: "plain-role"},
		},
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "plain-role", Name: "Test", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: st}
	execution := domain.TelemetryContext{ResponsibleUserID: 1}
	workflow.ExecutorDefaults = map[string]domain.AssistantDefaults{
		"test":   {Executor: "opencode"},
		"review": {Executor: "codex", Model: "kept-model"},
	}
	run := domain.Run{ID: "run-planned-default", WorkflowID: workflow.ID, WorkflowSnapshot: workflow, ExecutionContext: execution, Status: "running"}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	resolved, err := e.resolveDeferredSOPExecutor(run, workflow.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.WorkflowSnapshot.ExecutorDefaults["test"]; got.Executor != "opencode" || got.Model != "glm-5.3-flash" {
		t.Fatalf("planned default = %+v, want opencode with the first saved model", got)
	}
	if got := resolved.WorkflowSnapshot.ExecutorDefaults["review"]; got.Executor != "codex" || got.Model != "kept-model" {
		t.Fatalf("other node plan = %+v, want codex/kept-model untouched", got)
	}
	executor, err := workflowNodeExecutor(st, resolved.WorkflowSnapshot, workflow.Nodes[0], domain.AgentDefinition{ID: "plain-role"})
	if err != nil {
		t.Fatal(err)
	}
	if executor.Kind != "opencode" || executor.Model != "glm-5.3-flash" {
		t.Fatalf("node executor = %+v, want opencode with the first saved model", executor)
	}
}

// A custom (non-template) role that the plan pinned to another executor than
// the current default keeps that executor and gets its model; an explicit
// role model is never overridden.
func TestPlanPinnedExecutorOtherThanDefaultKeepsExecutorAndFillsModel(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	defaults := domain.AssistantDefaults{Executor: "opencode"}
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{
			"opencode": {APIKey: "fixture-key", Models: &[]domain.CLIModel{{ID: "glm-5.3-flash"}}},
			"zcode":    {APIKey: "fixture-key", Models: &[]domain.CLIModel{{ID: "zc-flash"}}},
		},
		AssistantDefaults: &defaults,
	}); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "sop-pinned", ProjectID: "beta",
		Nodes: []domain.WorkflowNode{
			{ID: "test", Type: "agent", AgentID: "plain-role"},
			{ID: "review", Type: "agent", AgentID: "explicit-role"},
		},
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "plain-role", Name: "Test", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "explicit-role", Name: "Test", ProjectID: "beta", ExecutorID: "codex", Model: "my-model"}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: st}
	execution := domain.TelemetryContext{ResponsibleUserID: 1}
	workflow.ExecutorDefaults = map[string]domain.AssistantDefaults{
		"test":   {Executor: "zcode"},
		"review": {Executor: "zcode"},
	}
	run := domain.Run{ID: "run-pinned", WorkflowID: workflow.ID, WorkflowSnapshot: workflow, ExecutionContext: execution, Status: "running"}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	resolved, err := e.resolveDeferredSOPExecutor(run, workflow.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.WorkflowSnapshot.ExecutorDefaults["test"]; got.Executor != "zcode" || got.Model != "zc-flash" {
		t.Fatalf("pinned plan = %+v, want zcode/zc-flash", got)
	}
	executor, err := workflowNodeExecutor(st, resolved.WorkflowSnapshot, workflow.Nodes[0], domain.AgentDefinition{ID: "plain-role"})
	if err != nil {
		t.Fatal(err)
	}
	if executor.Kind != "zcode" || executor.Model != "zc-flash" {
		t.Fatalf("node executor = %+v, want zcode/zc-flash", executor)
	}
	explicit, err := workflowNodeExecutor(st, resolved.WorkflowSnapshot, workflow.Nodes[1], domain.AgentDefinition{ID: "explicit-role", ExecutorID: "codex", Model: "my-model"})
	if err != nil {
		t.Fatal(err)
	}
	if explicit.Kind != "codex" || explicit.Model != "my-model" {
		t.Fatalf("explicit role executor = %+v, want codex/my-model", explicit)
	}
}

// Resolving again after the model was written back changes nothing and keeps
// the plan stable.
func TestDeferredResolutionIsIdempotent(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	defaults := domain.AssistantDefaults{Executor: "opencode"}
	if _, err := st.UpdateUserCredentials(1, repo.UserCredentialUpdate{
		AgentCLICredentials: map[string]repo.AgentCLICredentialUpdate{
			"opencode": {APIKey: "fixture-key", Models: &[]domain.CLIModel{{ID: "glm-5.3-flash"}}},
		},
		AssistantDefaults: &defaults,
	}); err != nil {
		t.Fatal(err)
	}
	workflow := domain.WorkflowDefinition{
		ID: "sop-idem", ProjectID: "beta",
		Nodes:            []domain.WorkflowNode{{ID: "test", Type: "agent", AgentID: "plain-role"}},
		ExecutorDefaults: map[string]domain.AssistantDefaults{"test": {Executor: "opencode"}},
	}
	if err := st.PutAgent(domain.AgentDefinition{ID: "plain-role", Name: "Test", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{repo: st}
	execution := domain.TelemetryContext{ResponsibleUserID: 1}
	run := domain.Run{ID: "run-idem", WorkflowID: workflow.ID, WorkflowSnapshot: workflow, ExecutionContext: execution, Status: "running"}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if _, err := e.resolveDeferredSOPExecutor(run, workflow.Nodes[0]); err != nil {
		t.Fatal(err)
	}
	first, _ := st.RunState(run.ID)
	again, err := e.resolveDeferredSOPExecutor(first, workflow.Nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := again.WorkflowSnapshot.ExecutorDefaults["test"]; got.Executor != "opencode" || got.Model != "glm-5.3-flash" {
		t.Fatalf("second resolution = %+v, want opencode/glm-5.3-flash", got)
	}
}
