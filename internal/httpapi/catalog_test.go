package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestPutAgentValidatesEffortLevel(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "gslb", Key: "GSLB", Name: "GSLB"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	saved := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", domain.AgentDefinition{
		ID: "effort-role", Name: "Effort", Version: 1, ProjectID: "gslb", ExecutorID: "codex", Effort: "xhigh",
	}, http.StatusOK)
	if saved.Effort != "xhigh" {
		t.Fatalf("saved effort = %q, want xhigh", saved.Effort)
	}
	errBody := requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", domain.AgentDefinition{
		ID: "effort-role", Name: "Effort", Version: 2, ProjectID: "gslb", ExecutorID: "codex", Effort: "ultracode",
	}, http.StatusBadRequest)
	if !strings.Contains(errBody["error"], "思考强度") {
		t.Fatalf("error = %#v", errBody)
	}
}

func TestPutAgentRequiresExplicitModelForFixedCLI(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	for _, executorID := range []string{"pi", "opencode", "kimi"} {
		t.Run(executorID, func(t *testing.T) {
			role := domain.AgentDefinition{ID: "role-" + executorID, Name: "Role", ProjectID: "platform", ExecutorID: executorID}
			for _, model := range []string{"", "   ", " default "} {
				role.Model = model
				rejected := requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", role, http.StatusBadRequest)
				if !strings.Contains(rejected["error"], "需要指定模型") {
					t.Fatalf("model %q returned %q", model, rejected["error"])
				}
			}
			if _, exists := s.Agent(role.ID); exists {
				t.Fatal("an invalid role was stored")
			}
			role.Model = " example-model "
			saved := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", role, http.StatusOK)
			if saved.ExecutorID != executorID || saved.Model != "example-model" {
				t.Fatalf("unexpected saved executor and model: %q / %q", saved.ExecutorID, saved.Model)
			}
		})
	}

	follow := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", domain.AgentDefinition{
		ID: "follow-owner", Name: "Follow owner", ProjectID: "platform", Model: "default",
	}, http.StatusOK)
	if follow.ExecutorID != "" || follow.Model != "" {
		t.Fatalf("following the responsible user's default stored %q / %q", follow.ExecutorID, follow.Model)
	}
}

func TestExecutorModelsCatalogListsPerCLI(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_MODEL", "")
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", "fast-model,test-model")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	// The catalog is a public, non-sensitive list served without login.
	catalogs := requestEmptyJSON[map[string]executorModelCatalog](t, h, http.MethodGet, "/api/executor-models", http.StatusOK)
	cb, ok := catalogs["codebuddy"]
	if !ok || len(cb.Models) == 0 || cb.Default == "" {
		t.Fatalf("codebuddy catalog = %+v", cb)
	}
	if cb.Models[0].Credits != "" {
		t.Fatal("unconfigured public model must not claim a private price")
	}
	for _, model := range cb.Models {
		if model.ID == assistantDefaultModel {
			t.Fatal("the CodeBuddy CLI default must not be listed as a model")
		}
	}
	if cb.Models[0].ID != "fast-model" || cb.Models[0].Family != "codebuddy" {
		t.Fatalf("CodeBuddy routing model = %+v", cb.Models[0])
	}
	codex := catalogs["codex"]
	if len(codex.Models) < 2 || codex.Models[0].ID != "gpt-6.1-sol" || codex.Models[1].ID != "gpt-6.1-terra" || codex.Models[1].Name != "GPT-6.1 Terra" {
		t.Fatalf("codex catalog = %+v", codex.Models)
	}
	codexNames := make(map[string]string, len(codex.Models))
	for _, model := range codex.Models {
		codexNames[model.ID] = model.Name
	}
	for id, name := range map[string]string{"gpt-6.2-sol": "GPT-6.2 Sol", "gpt-6.2-astra": "GPT-6.2 Astra"} {
		if got := codexNames[id]; got != name {
			t.Errorf("Codex model %s has name %q, want %q", id, got, name)
		}
	}
	claude := catalogs["claude"]
	if len(claude.Models) < 2 || claude.Models[0].ID != "claude-fable-5-1" ||
		claude.Models[1].ID != "claude-fable-5-2" || claude.Models[1].Name != "Claude Fable 5.2" {
		t.Fatalf("claude catalog = %+v", claude.Models)
	}
	haiku := -1
	for i, model := range claude.Models {
		if model.ID == "claude-haiku-5-5" {
			haiku = i
		}
	}
	if haiku < 0 || haiku+1 >= len(claude.Models) || claude.Models[haiku].Name != "Claude Haiku 5.5" || claude.Models[haiku+1].ID != "claude-haiku-4-5" {
		t.Fatalf("claude catalog = %+v", claude.Models)
	}
}

func TestEnvironmentAssetsAreFilteredByProjectAndSharedScope(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, project := range []domain.Project{{ID: "alpha", Key: "ALPHA", Name: "Alpha"}, {ID: "beta", Key: "BETA", Name: "Beta"}} {
		if err := s.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	recipe := &domain.SandboxDockerfile{Content: "FROM alpine"}
	for _, item := range []domain.SandboxProfile{
		{ID: "alpha-box", Name: "Alpha", ProjectID: "alpha", Driver: "docker", Dockerfile: recipe},
		{ID: "beta-shared-box", Name: "Beta shared", ProjectID: "beta", Shared: true, Driver: "docker", Dockerfile: recipe},
		{ID: "beta-private-box", Name: "Beta private", ProjectID: "beta", Driver: "docker", Dockerfile: recipe},
	} {
		if err := s.PutSandbox(item); err != nil {
			t.Fatal(err)
		}
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	items := requestEmptyJSON[[]domain.SandboxProfile](t, h, http.MethodGet, "/api/sandboxes?projectId=alpha", http.StatusOK)
	visible := map[string]bool{}
	for _, item := range items {
		visible[item.ID] = true
		if item.ID == "beta-shared-box" && (item.Dockerfile == nil || item.Dockerfile.Content != "FROM alpine") {
			t.Fatalf("a shared sandbox carries its Dockerfile: %+v", item)
		}
	}
	if !visible["alpha-box"] || !visible["beta-shared-box"] || visible["beta-private-box"] {
		t.Fatalf("unexpected project catalog visibility: %#v", visible)
	}
}

func TestWorkflowAgentsAreFilteredAndValidatedByProject(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, project := range []domain.Project{{ID: "alpha", Key: "ALPHA", Name: "Alpha"}, {ID: "beta", Key: "BETA", Name: "Beta"}} {
		if err := s.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	for _, agent := range []domain.AgentDefinition{
		{ID: "alpha-role", Name: "Alpha role", ProjectID: "alpha", Version: 1},
		{ID: "beta-shared-role", Name: "Beta shared", ProjectID: "beta", Shared: true, Version: 1},
		{ID: "beta-private-role", Name: "Beta private", ProjectID: "beta", Version: 1},
		{ID: "legacy-role", Name: "Legacy global", Version: 1},
	} {
		if err := s.PutAgent(agent); err != nil {
			t.Fatal(err)
		}
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	agents := requestEmptyJSON[[]domain.AgentDefinition](t, h, http.MethodGet, "/api/agents?projectId=alpha", http.StatusOK)
	visible := map[string]bool{}
	for _, agent := range agents {
		visible[agent.ID] = true
	}
	if !visible["alpha-role"] || !visible["beta-shared-role"] || visible["beta-private-role"] || visible["legacy-role"] {
		t.Fatalf("unexpected workflow role visibility: %#v", visible)
	}

	invalid := domain.WorkflowDefinition{
		ID: "alpha-flow", Name: "Alpha flow", ProjectID: "alpha", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work", Type: "agent", AgentID: "beta-private-role"}},
	}
	requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", invalid, http.StatusBadRequest)
	invalid.Nodes[0].AgentID = "beta-shared-role"
	saved := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", invalid, http.StatusOK)
	if saved.Nodes[0].AgentID != "beta-shared-role" {
		t.Fatalf("shared role was not saved: %+v", saved.Nodes)
	}
	legacyPayload := map[string]any{
		"id": "legacy-node-gate", "name": "Legacy node gate", "projectId": "alpha", "sandboxProfileId": "test-native",
		"nodes": []any{map[string]any{
			"id": "work", "name": "Work", "type": "agent", "agentId": "alpha-role",
			"verification": []any{map[string]any{"id": "obsolete", "mode": "command", "commands": []string{"false"}}},
		}},
	}
	stored := requestJSON[map[string]any](t, h, http.MethodPut, "/api/workflows", legacyPayload, http.StatusOK)
	nodes, _ := stored["nodes"].([]any)
	node, _ := nodes[0].(map[string]any)
	if _, exists := node["verification"]; exists {
		t.Fatalf("workflow API retained removed node verification: %#v", node)
	}
}

// The sandbox editor sends a description like every other catalog asset; it
// must survive the save, a reload of the list and a share toggle that PUTs the
// listed item back.
func TestSandboxDescriptionRoundTrips(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/sandboxes", map[string]any{
		"id": "alpha-native", "name": "Alpha native", "description": "前端构建用，含 Node 22", "projectId": "alpha", "driver": "native",
	}, http.StatusOK)
	find := func() domain.SandboxProfile {
		t.Helper()
		for _, item := range requestEmptyJSON[[]domain.SandboxProfile](t, h, http.MethodGet, "/api/sandboxes?projectId=alpha", http.StatusOK) {
			if item.ID == "alpha-native" {
				return item
			}
		}
		t.Fatal("saved sandbox is missing from the list")
		return domain.SandboxProfile{}
	}
	listed := find()
	if listed.Description != "前端构建用，含 Node 22" {
		t.Fatalf("description lost on save: %+v", listed)
	}
	listed.Shared = true
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/sandboxes", listed, http.StatusOK)
	if shared := find(); !shared.Shared || shared.Description != "前端构建用，含 Node 22" {
		t.Fatalf("description lost on share toggle: %+v", shared)
	}
	if spec := domain.RunnerSandbox(find()); spec.Profile.Description != "" {
		t.Fatalf("runner spec carries the description: %+v", spec.Profile)
	}
}

func TestSharedWorkflowRequiresSharedSandbox(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/sandboxes", domain.SandboxProfile{
		ID: "alpha-process", Name: "Alpha process", ProjectID: "alpha", Driver: "bwrap",
	}, http.StatusOK)
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", domain.WorkflowDefinition{
		ID: "alpha-flow", Name: "Alpha flow", ProjectID: "alpha", Shared: true, SandboxProfileID: "alpha-process",
	}, http.StatusBadRequest)
	if profile, _ := s.Sandbox("alpha-process"); profile.Shared {
		t.Fatalf("rejected workflow unexpectedly shared its sandbox: %+v", profile)
	}
}

func TestSharedWorkflowSharesDirectRolesAndBlocksRoleUnshare(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, project := range []domain.Project{
		{ID: "alpha", Key: "ALPHA", Name: "Alpha"},
		{ID: "beta", Key: "BETA", Name: "Beta"},
	} {
		if err := s.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutRule(domain.RuleDefinition{ID: "alpha-rule", Name: "Alpha rule", ProjectID: "alpha", Content: "check"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSkill(domain.SkillDefinition{ID: "alpha-skill", Name: "Alpha skill", ProjectID: "alpha", Content: "# Skill"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{
		ID: "alpha-reviewer", Name: "Alpha reviewer", ProjectID: "alpha", Version: 1,
		Rules: []string{"alpha-rule"}, Skills: []string{"alpha-skill"},
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	wf := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", domain.WorkflowDefinition{
		ID: "alpha-shared-flow", Name: "Alpha shared flow", ProjectID: "alpha", Shared: true,
		SandboxProfileID: repo.TestNativeSandboxID,
		Nodes:            []domain.WorkflowNode{{ID: "review", Name: "Review", Type: "agent", AgentID: "alpha-reviewer"}},
	}, http.StatusOK)
	if !wf.Shared {
		t.Fatalf("expected saved workflow to be shared: %+v", wf)
	}

	role, _ := s.Agent("alpha-reviewer")
	rule, _ := s.Rule("alpha-rule")
	skill, _ := s.Skill("alpha-skill")
	if !role.Shared || !rule.Shared || !skill.Shared {
		t.Fatalf("sharing workflow did not share direct role and its assets: role=%v rule=%v skill=%v", role.Shared, rule.Shared, skill.Shared)
	}

	// Unsharing a role still referenced by a shared LOOP must be rejected.
	unshareAttempt := role
	unshareAttempt.Shared = false
	conflict := requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", unshareAttempt, http.StatusConflict)
	if !strings.Contains(conflict["error"], "共享 LOOP") {
		t.Fatalf("unexpected conflict message: %+v", conflict)
	}

	// Restoring an earlier unshared revision of the role must also be rejected.
	revs := s.Revisions("agent", role.ID)
	if len(revs) == 0 {
		t.Fatal("expected pre-share agent revision to exist")
	}
	restoreConflict := requestJSON[map[string]string](t, h, http.MethodPost, "/api/agents/"+role.ID+"/revisions/"+revs[0].ID+"/restore", map[string]any{}, http.StatusConflict)
	if !strings.Contains(restoreConflict["error"], "共享 LOOP") {
		t.Fatalf("unexpected restore conflict message: %+v", restoreConflict)
	}

	// Another project can see the shared role, clone the shared LOOP, and save it.
	betaAgents := requestEmptyJSON[[]domain.AgentDefinition](t, h, http.MethodGet, "/api/agents?projectId=beta", http.StatusOK)
	foundRole := false
	for _, item := range betaAgents {
		if item.ID == role.ID {
			foundRole = true
			break
		}
	}
	if !foundRole {
		t.Fatalf("beta project cannot see role shared via workflow: %+v", betaAgents)
	}
	cloned := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, "/api/workflows/"+wf.ID+"/clone", map[string]any{
		"id": "beta-cloned-flow", "name": "Beta cloned flow", "projectId": "beta",
	}, http.StatusCreated)
	cloned.Description = "Customized for beta"
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", cloned, http.StatusOK)

	// Once the shared LOOP is unshared, the role can be unshared again.
	wf.Shared = false
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", wf, http.StatusOK)
	unshared := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", unshareAttempt, http.StatusOK)
	if unshared.Shared {
		t.Fatalf("expected role to unshare after LOOP unshared: %+v", unshared)
	}
}

func TestWorkflowTracksTheActualShareAuthorAndTime(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	const workflows = "/api/workflows"
	input := domain.WorkflowDefinition{ID: "share-provenance", Name: "Release", ProjectID: "platform", AutoSelectSandbox: true}
	put := func(workflow domain.WorkflowDefinition) domain.WorkflowDefinition {
		t.Helper()
		return requestJSONAuthed[domain.WorkflowDefinition](t, f.h, f.user, http.MethodPut, workflows, workflow, http.StatusOK)
	}
	input = put(input)
	input.Shared = true
	input.Sharing = &domain.WorkflowSharing{By: "client supplied", At: time.Unix(1, 0)}
	shared := put(input)
	author := strings.TrimSpace(f.user.ChineseName)
	if author == "" {
		author = f.user.LoginName
	}
	if shared.Sharing == nil || shared.Sharing.By != author || shared.Sharing.At.Before(time.Unix(2, 0)) {
		t.Fatalf("sharing was not attributed by the server: %+v", shared.Sharing)
	}
	input = shared
	input.Sharing = nil
	input.Description = "Updated workflow"
	edited := put(input)
	if edited.Sharing == nil || *edited.Sharing != *shared.Sharing {
		t.Fatalf("ordinary edits changed sharing metadata: %+v", edited.Sharing)
	}
	edited.Shared = false
	if unshared := put(edited); unshared.Sharing != nil {
		t.Fatalf("unshared workflow retained sharing metadata: %+v", unshared.Sharing)
	}
}

func TestCatalogAgentsKeepsProjectScope(t *testing.T) {
	source := []domain.AgentDefinition{{
		ID: "gslb-fix", Name: "Fix", Version: 2, ProjectID: "gslb", Shared: true, PlatformMCP: true,
		Description:     strings.Repeat("x", 300),
		Prompt:          "fix",
		ArtifactOutputs: []domain.ArtifactContract{{Name: "plan", Path: "fix-plan.md"}},
		Verification: []domain.VerificationGate{{
			ID: "plan", Name: "Plan", Mode: "command",
			Commands: []string{"test -s fix-plan.md"}, ExecutionScope: domain.ExecutionScopeRun,
		}},
	}}
	got := catalogAgents(source)
	if len(got) != 1 || got[0].ProjectID != "gslb" || !got[0].Shared || got[0].Name != "Fix" {
		t.Fatalf("project scope stripped: %+v", got)
	}
	if !got[0].PlatformMCP {
		t.Fatalf("platform MCP binding lost in catalog agent: %+v", got[0])
	}
	if got[0].Prompt != "" {
		t.Fatalf("catalog agent should stay slim: %+v", got[0])
	}
	if len(got[0].ArtifactOutputs) != 1 || len(got[0].Verification) != 1 {
		t.Fatalf("catalog agent should keep validation summary: %+v", got[0])
	}
	if !strings.HasSuffix(got[0].Description, "…") || len(got[0].Description) >= len(source[0].Description) {
		t.Fatalf("description not clipped: %q", got[0].Description)
	}
	if source[0].Prompt == "" {
		t.Fatal("catalogAgents mutated source")
	}
}

func TestAgentCloneStampsProjectAndKeepsBody(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, project := range []domain.Project{{ID: "other", Key: "OTHER", Name: "Other"}, {ID: "gslb", Key: "GSLB", Name: "GSLB"}} {
		if err := s.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutAgent(domain.AgentDefinition{
		ID: "src-role", Name: "Source", Version: 3, ProjectID: "other", Shared: true,
		Prompt: "do it",
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	copied := requestJSON[domain.AgentDefinition](t, h, http.MethodPost, "/api/agents/src-role/clone", map[string]any{
		"id": "dst-role", "name": "Copy", "projectId": "gslb",
	}, http.StatusCreated)
	if copied.ID != "dst-role" || copied.Name != "Copy" || copied.ProjectID != "gslb" || copied.Shared || copied.Version != 1 {
		t.Fatalf("clone = %+v", copied)
	}
	if copied.Prompt != "do it" {
		t.Fatalf("clone dropped role prompt: %q", copied.Prompt)
	}
	src, ok := s.Agent("src-role")
	if !ok || !src.Shared || src.ProjectID != "other" || src.Version != 3 {
		t.Fatalf("source mutated: %+v", src)
	}
}

func TestAgentDeleteRequiresUnusedAndUnshared(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []domain.AgentDefinition{
		{ID: "free-role", Name: "Free role", ProjectID: "alpha", Version: 1},
		{ID: "referenced-role", Name: "Referenced role", ProjectID: "alpha", Version: 1},
		{ID: "shared-role", Name: "Shared role", ProjectID: "alpha", Shared: true, Version: 1},
	} {
		if err := s.PutAgent(agent); err != nil {
			t.Fatal(err)
		}
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	saved := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", domain.WorkflowDefinition{
		ID: "alpha-flow", Name: "Alpha flow", ProjectID: "alpha", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work", Type: "agent", AgentID: "referenced-role"}},
	}, http.StatusOK)
	if saved.Nodes[0].AgentID != "referenced-role" {
		t.Fatalf("workflow was not saved: %+v", saved)
	}

	// referenced agent must be rejected with 409
	requestEmptyJSON[map[string]any](t, h, http.MethodDelete, "/api/agents/referenced-role", http.StatusConflict)
	if _, ok := s.Agent("referenced-role"); !ok {
		t.Fatal("referenced agent was deleted despite workflow usage")
	}
	// shared agent must be rejected with 409
	requestEmptyJSON[map[string]any](t, h, http.MethodDelete, "/api/agents/shared-role", http.StatusConflict)
	if _, ok := s.Agent("shared-role"); !ok {
		t.Fatal("shared agent was deleted despite shared flag")
	}
	// unused, unshared agent is deleted with 204
	doDelete := func(path string) int {
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := doDelete("/api/agents/free-role"); code != http.StatusNoContent {
		t.Fatalf("free agent delete status = %d", code)
	}
	if _, ok := s.Agent("free-role"); ok {
		t.Fatal("free agent was not deleted")
	}
	// deleting again returns 404
	if code := doDelete("/api/agents/free-role"); code != http.StatusNotFound {
		t.Fatalf("repeat delete status = %d", code)
	}
}

func TestCatalogAssetDeleteRequiresUnusedAndUnshared(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.PutRule(domain.RuleDefinition{ID: "free-rule", Name: "Free rule", ProjectID: "alpha"}))
	must(s.PutRule(domain.RuleDefinition{ID: "used-rule", Name: "Used rule", ProjectID: "alpha"}))
	must(s.PutRule(domain.RuleDefinition{ID: "shared-rule", Name: "Shared rule", ProjectID: "alpha", Shared: true}))
	must(s.PutSkill(domain.SkillDefinition{ID: "free-skill", Name: "Free skill", ProjectID: "alpha"}))
	must(s.PutSkill(domain.SkillDefinition{ID: "used-skill", Name: "Used skill", ProjectID: "alpha"}))
	must(s.PutSkill(domain.SkillDefinition{ID: "shared-skill", Name: "Shared skill", ProjectID: "alpha", Shared: true}))
	must(s.PutSkillFiles("free-skill", []repo.SkillFileInput{{Path: "SKILL.md", Content: []byte("# free\n")}}))
	must(s.PutSandbox(domain.SandboxProfile{ID: "free-box", Name: "Free box", ProjectID: "alpha", Driver: "docker", Dockerfile: &domain.SandboxDockerfile{Content: "FROM scratch"}}))
	must(s.PutSandbox(domain.SandboxProfile{ID: "used-box", Name: "Used box", ProjectID: "alpha", Driver: "native"}))
	must(s.PutSandbox(domain.SandboxProfile{ID: "shared-box", Name: "Shared box", ProjectID: "alpha", Shared: true, Driver: "native"}))
	must(s.PutAgent(domain.AgentDefinition{
		ID: "asset-user", Name: "Asset user", ProjectID: "alpha", Version: 1,
		Rules: []string{"used-rule"}, Skills: []string{"used-skill"},
	}))
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", domain.WorkflowDefinition{
		ID: "alpha-flow", Name: "Alpha flow", ProjectID: "alpha", SandboxProfileID: "used-box",
		Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work", Type: "agent", AgentID: "asset-user"}},
	}, http.StatusOK)

	doDelete := func(path string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	assertConflict := func(path string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s status = %d, want 409; body %s", path, rec.Code, rec.Body.String())
		}
	}
	assertGone := func(path string, stillThere func() bool, label string) {
		t.Helper()
		if code := doDelete(path); code != http.StatusNoContent {
			t.Fatalf("%s status = %d, want 204", path, code)
		}
		if stillThere() {
			t.Fatalf("%s was not deleted", label)
		}
		if code := doDelete(path); code != http.StatusNotFound {
			t.Fatalf("repeat %s status = %d, want 404", path, code)
		}
	}

	if code := doDelete("/api/rules"); code != http.StatusBadRequest {
		t.Fatalf("missing id status = %d", code)
	}
	assertConflict("/api/rules?id=used-rule")
	assertConflict("/api/rules?id=shared-rule")
	assertGone("/api/rules?id=free-rule", func() bool { _, ok := s.Rule("free-rule"); return ok }, "free rule")

	assertConflict("/api/skills?id=used-skill")
	assertConflict("/api/skills?id=shared-skill")
	assertGone("/api/skills?id=free-skill", func() bool { _, ok := s.Skill("free-skill"); return ok }, "free skill")
	if _, ok := s.SkillFileContent("free-skill", "SKILL.md"); ok {
		t.Fatal("skill_files rows were not cascaded")
	}

	assertConflict("/api/sandboxes?id=used-box")
	assertConflict("/api/sandboxes?id=shared-box")
	assertConflict("/api/sandboxes?id=" + repo.GenericDockerSandboxID)
	assertGone("/api/sandboxes?id=free-box", func() bool { _, ok := s.Sandbox("free-box"); return ok }, "free sandbox")
}

func TestSharingAgentCascadesToOwnedRulesAndSkills(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "gslb", Key: "GSLB", Name: "GSLB"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRule(domain.RuleDefinition{ID: "owned-rule", Name: "Owned rule", ProjectID: "gslb"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSkill(domain.SkillDefinition{ID: "owned-skill", Name: "Owned skill", ProjectID: "gslb"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", domain.AgentDefinition{
		ID: "shared-role", Name: "Shared", Version: 1, ProjectID: "gslb", Shared: true,
		Rules: []string{"owned-rule"}, Skills: []string{"owned-skill"}, ExecutorID: "codebuddy",
	}, http.StatusOK)
	rule, _ := s.Rule("owned-rule")
	skill, _ := s.Skill("owned-skill")
	if !rule.Shared || !skill.Shared {
		t.Fatalf("dependencies were not shared: rule=%+v skill=%+v", rule, skill)
	}
}

func TestPutAgentRejectsCommandGateWithoutExecutionScope(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "gslb", Key: "GSLB", Name: "GSLB"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	errBody := requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", domain.AgentDefinition{
		ID: "scoped-role", Name: "Scoped", Version: 1, ProjectID: "gslb", ExecutorID: "codebuddy",
		Verification: []domain.VerificationGate{{ID: "plan", Name: "plan", Mode: "command", Commands: []string{`test -f fix-plan.md`}}},
	}, http.StatusBadRequest)
	if !strings.Contains(errBody["error"], "executionScope") {
		t.Fatalf("error = %#v", errBody)
	}
	saved := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", domain.AgentDefinition{
		ID: "scoped-role", Name: "Scoped", Version: 1, ProjectID: "gslb", ExecutorID: "codebuddy",
		Verification: []domain.VerificationGate{{ID: "plan", Name: "plan", Mode: "command", ExecutionScope: domain.ExecutionScopeRun, Commands: []string{`test -f fix-plan.md`}}},
	}, http.StatusOK)
	if len(saved.Verification) != 1 || saved.Verification[0].ExecutionScope != domain.ExecutionScopeRun {
		t.Fatalf("saved gates = %#v", saved.Verification)
	}
}

func TestCloneAgentMCPServersCopiesByTargetScope(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, server := range []domain.MCPServerDefinition{
		{ID: "project-source", Name: "Project", Scope: "project", ProjectID: "source", Transport: "http", URL: "https://example.com/project"},
		{ID: "personal-source", Name: "Personal", Scope: "personal", OwnerUserID: 2, Transport: "http", URL: "https://example.com/personal"},
	} {
		if err := s.PutMCPServer(server); err != nil {
			t.Fatal(err)
		}
	}
	server := &Server{deps: &deps{repo: s}}
	server.catalog = &catalogHandlers{deps: server.deps}
	ids, err := server.catalog.cloneAgentMCPServers([]string{"project-source", "personal-source"}, "target", 2, func(projectID string) bool {
		return projectID == "source"
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 {
		t.Fatalf("cloned ids = %#v", ids)
	}
	project, ok := s.MCPServer(ids[0])
	if !ok || project.Scope != "project" || project.ProjectID != "target" || project.OwnerUserID != 0 {
		t.Fatalf("project MCP copy = %+v", project)
	}
	personal, ok := s.MCPServer(ids[1])
	if !ok || personal.ID != "personal-source" || personal.Scope != "personal" || personal.OwnerUserID != 2 || personal.ProjectID != "" {
		t.Fatalf("personal MCP reference = %+v", personal)
	}
}

func TestRunListFallsBackToIssueProject(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	now := time.Now().UTC()
	if err := s.PutIssue(domain.Issue{ID: "iss-legacy", ProjectID: "gslb", Title: "legacy"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(domain.Run{
		ID: "legacy-run", WorkflowID: "issue-fix-production", Status: "succeeded",
		ExecutionContext: domain.TelemetryContext{IssueID: "iss-legacy"},
		CreatedAt:        now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	listed := requestJSON[[]domain.Run](t, h, http.MethodGet, "/api/runs?projectId=gslb", nil, http.StatusOK)
	if len(listed) != 1 || listed[0].ID != "legacy-run" {
		t.Fatalf("gslb run list = %+v", listed)
	}
	other := requestJSON[[]domain.Run](t, h, http.MethodGet, "/api/runs?projectId=platform", nil, http.StatusOK)
	for _, item := range other {
		if item.ID == "legacy-run" {
			t.Fatal("legacy run leaked into another project list")
		}
	}
}

func TestBootstrapAgentsKeepProjectScope(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutAgent(domain.AgentDefinition{
		ID: "owned-role", Name: "Owned", ProjectID: "gslb", Shared: true, Prompt: "do not leak",
		ArtifactOutputs: []domain.ArtifactContract{{Name: "report", Path: "report.md", Required: true}},
		Verification:    []domain.VerificationGate{{ID: "report", Name: "report", Mode: "command", Commands: []string{"test -s report.md"}, ExecutionScope: domain.ExecutionScopeRun}},
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	boot := requestEmptyJSON[map[string]any](t, h, http.MethodGet, "/api/bootstrap", http.StatusOK)
	raw, _ := boot["agents"].([]any)
	var found map[string]any
	for _, item := range raw {
		agent, _ := item.(map[string]any)
		if agent["id"] == "owned-role" {
			found = agent
			break
		}
	}
	if found == nil {
		t.Fatal("bootstrap missing owned-role")
	}
	if found["projectId"] != "gslb" || found["shared"] != true {
		t.Fatalf("bootstrap dropped project scope: %+v", found)
	}
	if _, leaked := found["prompt"]; leaked {
		t.Fatalf("bootstrap leaked the role prompt: %+v", found)
	}
	if artifacts, ok := found["artifactOutputs"].([]any); !ok || len(artifacts) != 1 {
		t.Fatalf("bootstrap dropped role artifact contracts: %+v", found)
	}
	if gates, ok := found["verification"].([]any); !ok || len(gates) != 1 {
		t.Fatalf("bootstrap dropped role verification gates: %+v", found)
	}
}

func TestProjectDefaultRepositoryMustAlreadyExist(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "other", Key: "OTHER", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRepository(domain.Repository{ID: "other-repo", ProjectID: "other", Name: "other", GongfengProjectID: "other/repo"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	missing := requestJSON[map[string]string](t, h, http.MethodPost, "/api/projects", domain.Project{
		ID: "onboard", Key: "ONB", Name: "Onboard", DefaultRepositoryID: "onboard-repo",
	}, http.StatusBadRequest)
	if missing["error"] != "default repository must belong to project" {
		t.Fatalf("missing default repo: %+v", missing)
	}

	denied := requestJSON[map[string]string](t, h, http.MethodPost, "/api/projects", domain.Project{
		ID: "stolen", Key: "STL", Name: "Stolen", DefaultRepositoryID: "other-repo",
	}, http.StatusBadRequest)
	if denied["error"] != "default repository must belong to project" {
		t.Fatalf("wrong-project default repo: %+v", denied)
	}

	created := requestJSON[domain.Project](t, h, http.MethodPost, "/api/projects", domain.Project{
		ID: "onboard", Key: "ONB", Name: "Onboard",
	}, http.StatusOK)
	if created.DefaultRepositoryID != "" {
		t.Fatalf("new project must not carry a default repo, got %q", created.DefaultRepositoryID)
	}
	repo := requestJSON[domain.Repository](t, h, http.MethodPost, "/api/repositories", map[string]any{
		"id": "onboard-repo", "projectId": "onboard", "repoUrl": "https://git.example.com/onboard/app",
	}, http.StatusOK)
	bound := requestJSON[domain.Project](t, h, http.MethodPut, "/api/projects", domain.Project{
		ID: "onboard", Name: "Onboard", DefaultRepositoryID: repo.ID,
	}, http.StatusOK)
	if bound.DefaultRepositoryID != "onboard-repo" {
		t.Fatalf("default repo after create: %q", bound.DefaultRepositoryID)
	}
}

func TestNewProjectDefaultsToGenericBackendDeliverySOP(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	created := requestJSON[domain.Project](t, h, http.MethodPost, "/api/projects", domain.Project{ID: "fresh", Key: "FRESH", Name: "Fresh"}, http.StatusOK)
	if created.WorkflowID != repo.GenericBackendDeliveryWorkflowID {
		t.Fatalf("new project should default to the LoopForge LOOP, got %q", created.WorkflowID)
	}
	assertProjectHasDefaultTrackerMCPs(t, s, "fresh")
	// 显式指定或修改 LOOP 不被覆盖。
	updated := requestJSON[domain.Project](t, h, http.MethodPut, "/api/projects", domain.Project{ID: "fresh", Name: "Fresh 2", WorkflowID: "custom-sop"}, http.StatusOK)
	if updated.WorkflowID != "custom-sop" {
		t.Fatalf("explicit LOOP must be kept, got %q", updated.WorkflowID)
	}
}

func TestRepositoryOneLinkSetup(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	requestJSON[domain.Project](t, h, http.MethodPost, "/api/projects", domain.Project{ID: "linkproj", Key: "LINK", Name: "Link"}, http.StatusOK)

	// 只粘贴一个工蜂链接：自动补项目路径、仓库名、URL，主分支默认 master。
	created := requestJSON[domain.Repository](t, h, http.MethodPost, "/api/repositories", map[string]any{
		"projectId": "linkproj",
		"repoUrl":   "https://git.example.com/infra/gateway/-/tree/master",
	}, http.StatusOK)
	if created.GongfengProjectID != "infra/gateway" || created.Name != "gateway" {
		t.Fatalf("unexpected parse: %+v", created)
	}
	if created.DefaultBranch != "master" {
		t.Fatalf("default branch = %q, want master", created.DefaultBranch)
	}
	if created.IntegrateBranch != "" {
		t.Fatalf("new repo must not invent an integrate branch, got %q", created.IntegrateBranch)
	}
	if created.WebURL != "https://git.example.com/infra/gateway" || created.CloneURL != "https://git.example.com/infra/gateway.git" {
		t.Fatalf("unexpected urls: %+v", created)
	}

	// scp 形式同样可解析，显式字段优先于解析结果。
	updated := requestJSON[domain.Repository](t, h, http.MethodPost, "/api/repositories", map[string]any{
		"projectId":     "linkproj",
		"repoUrl":       "git@git.example.com:infra/storage.git",
		"name":          "存储",
		"defaultBranch": "release",
	}, http.StatusOK)
	if updated.Provider != domain.RepositoryProviderSSH || updated.GongfengProjectID != "" || updated.Name != "存储" || updated.DefaultBranch != "release" {
		t.Fatalf("unexpected scp parse / field priority: %+v", updated)
	}
	if updated.CloneURL != "git@git.example.com:infra/storage.git" {
		t.Fatalf("ssh paste should keep ssh clone url, got %q", updated.CloneURL)
	}

	cloned := requestJSON[domain.Repository](t, h, http.MethodPost, "/api/repositories", map[string]any{
		"projectId": "linkproj",
		"repoUrl":   "git clone git@git.example.com:infra/dns.git",
	}, http.StatusOK)
	if cloned.Provider != domain.RepositoryProviderSSH || cloned.GongfengProjectID != "" || cloned.CloneURL != "git@git.example.com:infra/dns.git" {
		t.Fatalf("git clone prefix was not parsed: %+v", cloned)
	}

	// 项目 ID 字段本身粘贴完整链接（内联行/弹窗都可能发生）：必须规范化为
	// group/repo 而不是把 URL 当作项目路径入库，否则同步、建分支和 MR 全挂。
	pasted := requestJSON[domain.Repository](t, h, http.MethodPost, "/api/repositories", map[string]any{
		"projectId":         "linkproj",
		"gongfengProjectId": "https://git.example.com/infra/cache",
	}, http.StatusOK)
	if pasted.GongfengProjectID != "infra/cache" {
		t.Fatalf("full link in project id must normalize, got %q", pasted.GongfengProjectID)
	}
	if pasted.WebURL != "https://git.example.com/infra/cache" || pasted.CloneURL != "https://git.example.com/infra/cache.git" {
		t.Fatalf("urls derived from normalized id are wrong: %+v", pasted)
	}

	// 链接形态但解析失败（非工蜂域名、缺项目路径等）必须 400，绝不能把 URL 当项目路径落库。
	for _, bad := range []string{
		"https://gitlab.invalid/infra/cache",
		"git@gitlab.invalid:infra/cache.git",
		"https://git.example.com",
		"https://",
		"infra/../etc",
		"infra/repo name",
		`infra\repo`,
	} {
		resp := requestJSON[map[string]string](t, h, http.MethodPost, "/api/repositories", map[string]any{
			"projectId":         "linkproj",
			"gongfengProjectId": bad,
		}, http.StatusBadRequest)
		if resp["error"] == "" {
			t.Fatalf("expected error message for %q", bad)
		}
	}

	// 普通项目路径与数字 ID 保持兼容。
	for _, good := range []string{"tencent/infra/gateway", "12345", "legacy-project_id"} {
		stored := requestJSON[domain.Repository](t, h, http.MethodPost, "/api/repositories", map[string]any{
			"projectId":         "linkproj",
			"gongfengProjectId": good,
		}, http.StatusOK)
		if stored.GongfengProjectID != good {
			t.Fatalf("plain path %q must be stored as-is, got %q", good, stored.GongfengProjectID)
		}
	}
}

func TestGlobalRuleWorkflowBinding(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutProject(domain.Project{ID: "beta", Key: "BETA", Name: "Beta"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutWorkflow(domain.WorkflowDefinition{
		ID: "alpha-sop", Name: "Alpha LOOP", ProjectID: "alpha", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "dev", Name: "实现", Type: "agent", AgentID: "developer"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutWorkflow(domain.WorkflowDefinition{
		ID: "beta-private", Name: "Beta private", ProjectID: "beta", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "dev", Name: "实现", Type: "agent", AgentID: "developer"}},
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/rules", domain.RuleDefinition{
		ID: "alpha-global", Name: "全局约束", ProjectID: "alpha", Content: "所有节点都要遵守", Priority: 50,
		Global: true, WorkflowIDs: []string{" alpha-sop ", "alpha-sop", ""},
	}, http.StatusOK)
	saved, ok := s.Rule("alpha-global")
	if !ok || !saved.Global || len(saved.WorkflowIDs) != 1 || saved.WorkflowIDs[0] != "alpha-sop" {
		t.Fatalf("saved rule = %#v", saved)
	}
	missing := requestJSON[map[string]string](t, h, http.MethodPut, "/api/rules", domain.RuleDefinition{
		ID: "alpha-global", Name: "全局约束", ProjectID: "alpha", Content: "所有节点都要遵守",
		Global: true, WorkflowIDs: []string{"missing-sop"},
	}, http.StatusBadRequest)
	if missing["error"] == "" {
		t.Fatal("expected missing LOOP error")
	}
	foreign := requestJSON[map[string]string](t, h, http.MethodPut, "/api/rules", domain.RuleDefinition{
		ID: "alpha-global", Name: "全局约束", ProjectID: "alpha", Content: "所有节点都要遵守",
		Global: true, WorkflowIDs: []string{"beta-private"},
	}, http.StatusBadRequest)
	if foreign["error"] == "" {
		t.Fatal("expected foreign LOOP error")
	}
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/rules", domain.RuleDefinition{
		ID: "alpha-global", Name: "全局约束", ProjectID: "alpha", Content: "所有节点都要遵守",
		Global: false, WorkflowIDs: []string{"alpha-sop"},
	}, http.StatusOK)
	cleared, _ := s.Rule("alpha-global")
	if cleared.Global || len(cleared.WorkflowIDs) != 0 {
		t.Fatalf("turning the switch off must drop LOOP bindings: %#v", cleared)
	}
}

func TestExecutorModelsCatalogUsesOnlyTheEditorsSavedModels(t *testing.T) {
	assistant, user := workbenchFixture(t)
	user = domain.User{
		LoginName:        "personal-catalog",
		CodexAPIKey:      "fixture-secret",
		CodexModels:      []domain.CLIModel{{ID: "gateway/second", Name: "Second"}, {ID: "gateway/first"}},
		ClaudeCodeModels: []domain.CLIModel{{ID: "custom-sonnet", Name: "Personal Sonnet"}},
		AgentCLICredentials: map[string]domain.AgentCLICredential{
			"opencode": {Models: []domain.CLIModel{{ID: "alibaba/qwen3.7-plus", Name: "Qwen3.7 Plus"}}},
			"dsh":      {APIKey: "fixture-dsh-secret"},
		},
	}
	if err := assistant.repo.PutUser(user); err != nil {
		t.Fatal(err)
	}
	user, _ = assistant.repo.UserByLoginName(user.LoginName)
	handler := &catalogHandlers{deps: assistant.deps}
	c, rec := workbenchContext(user, "GET", "/api/executor-models", bytes.NewBuffer(nil))
	handler.executorModels(c)
	var catalogs map[string]executorModelCatalog
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalogs) != nil {
		t.Fatalf("catalog request: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(rec.Body.String(), "fixture-secret") {
		t.Fatal("personal model catalog or credentials were cacheable or leaked")
	}
	if models := catalogs["codex"].Models; len(models) != 2 || models[0].Name != "Second" || models[1].ID != "gateway/first" || models[1].Name != "gateway/first" {
		t.Fatalf("Codex models = %+v", models)
	}
	if models := catalogs["claude"].Models; len(models) != 1 || models[0].Name != "Personal Sonnet" {
		t.Fatalf("Claude models = %+v", models)
	}
	if models := catalogs["opencode"].Models; len(models) != 1 || models[0].Name != "Qwen3.7 Plus" || models[0].Family != "qwen" {
		t.Fatalf("OpenCode models = %+v", models)
	}
	if !catalogs["codex"].CustomModel || len(catalogs["codex"].Efforts) == 0 {
		t.Fatalf("built-in Codex options disappeared: %+v", catalogs["codex"])
	}
	for id, want := range map[string]bool{"codex": true, "dsh": true, "claude": false, "opencode": false, "codebuddy": false} {
		if got := catalogs[id].Configured; got != want {
			t.Errorf("%s configured = %t, want %t", id, got, want)
		}
	}
	other, _ := assistant.repo.UserByLoginName("workbench-owner")
	c, rec = workbenchContext(other, "GET", "/api/executor-models", bytes.NewBuffer(nil))
	handler.executorModels(c)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "gateway/second") || !strings.Contains(rec.Body.String(), "gpt-6.1-sol") {
		t.Fatalf("other user did not receive built-in models: %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &catalogs); err != nil || catalogs["codex"].Configured || catalogs["dsh"].Configured {
		t.Fatal("other user received executor availability from the editor's account")
	}
}

// Role and SOP pickers offer the executors a SOP run can use: a personal key,
// the platform's shared CodeBuddy Key, or account login on the default runner.
func TestExecutorModelsConfiguredMatchesRunTimeCredentials(t *testing.T) {
	assistant, _ := workbenchFixture(t)
	stubCLIModelDiscovery(t)
	st := assistant.repo
	for _, user := range []domain.User{
		{LoginName: "picker-personal", CodexAPIKey: "fixture-codex"},
		{LoginName: "picker-shared"},
		{LoginName: "picker-login"},
	} {
		if err := st.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	personal, _ := st.UserByLoginName("picker-personal")
	shared, _ := st.UserByLoginName("picker-shared")
	login, _ := st.UserByLoginName("picker-login")
	machine := domain.Runner{ID: "picker-login-machine", OwnerUserID: login.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{
			{Provider: assistantEngineCodex, Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthLocal},
			{Provider: assistantEngineClaude, Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthPersonal},
		},
	}
	if err := st.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultRunner(login.ID, machine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	handler := &catalogHandlers{deps: assistant.deps}
	executorModels := func(user domain.User) map[string]map[string]any {
		t.Helper()
		c, rec := workbenchContext(user, http.MethodGet, "/api/executor-models", &bytes.Buffer{})
		handler.executorModels(c)
		var catalogs map[string]map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalogs) != nil {
			t.Fatalf("executor models: %d %s", rec.Code, rec.Body)
		}
		return catalogs
	}
	assistantEngines := func(user domain.User, query string) map[string]assistantEngineOption {
		t.Helper()
		c, rec := workbenchContext(user, http.MethodGet, "/api/assistant/models"+query, &bytes.Buffer{})
		assistant.models(c)
		var catalog assistantModelCatalog
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil {
			t.Fatalf("assistant models: %d %s", rec.Code, rec.Body)
		}
		out := map[string]assistantEngineOption{}
		for _, option := range catalog.Engines {
			out[option.ID] = option
		}
		return out
	}
	type availability struct{ configured, personal bool }
	check := func(name string, user domain.User, want map[string]availability) {
		t.Helper()
		catalogs := executorModels(user)
		for id, entry := range catalogs {
			expected := want[id]
			if entry["configured"] != expected.configured || entry["personal"] != expected.personal {
				t.Errorf("%s: %s configured=%v personal=%v, want %+v", name, id, entry["configured"], entry["personal"], expected)
			}
		}
	}

	check("no credentials", shared, nil)
	check("personal key", personal, map[string]availability{"codex": {true, true}})
	if err := st.SetPlatformCodeBuddyKey(repo.PlatformCodeBuddyKeyUpdate{APIKey: "shared-fixture", Models: []string{"glm-5.1"}}, 0); err != nil {
		t.Fatal(err)
	}
	check("shared CodeBuddy key", shared, map[string]availability{"codebuddy": {true, false}})
	if engine := assistantEngines(shared, "")[assistantEngineCodeBuddy]; !engine.Configured || engine.Personal {
		t.Fatalf("assistant models disagree for the shared key: %+v", engine)
	}
	check("runner login", login, map[string]availability{"codebuddy": {true, false}, "codex": {true, false}})
	engines := assistantEngines(login, "?schedule=1")
	if !engines[assistantEngineCodex].Configured || engines[assistantEngineClaude].Configured {
		t.Fatalf("assistant models disagree for runner login: %+v", engines)
	}
	check("personal key with a shared key", personal, map[string]availability{"codebuddy": {true, false}, "codex": {true, true}})

	// A project SOP runs on the user's project default machine, even when the
	// user has no personal default.
	if err := st.PutUser(domain.User{LoginName: "picker-project"}); err != nil {
		t.Fatal(err)
	}
	member, _ := st.UserByLoginName("picker-project")
	if err := st.PutProject(domain.Project{ID: "picker-project", Name: "Picker project", OwnerID: member.ID}); err != nil {
		t.Fatal(err)
	}
	projectMachine := machine
	projectMachine.ID, projectMachine.OwnerUserID = "picker-project-machine", member.ID
	if err := st.PutRunner(projectMachine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunnerSharedProjects(projectMachine.ID, member.ID, []string{"picker-project"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectDefaultRunner(member.ID, "picker-project", projectMachine.ID); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]bool{"": false, "?projectId=picker-project": true, "?projectId=other-project": false} {
		c, rec := workbenchContext(member, http.MethodGet, "/api/executor-models"+query, &bytes.Buffer{})
		handler.executorModels(c)
		var catalogs map[string]map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalogs) != nil {
			t.Fatalf("executor models%s: %d %s", query, rec.Code, rec.Body)
		}
		if catalogs["codex"]["configured"] != want || catalogs["claude"]["configured"] != false {
			t.Errorf("project default%s: codex=%v claude=%v, want codex=%t", query, catalogs["codex"]["configured"], catalogs["claude"]["configured"], want)
		}
	}
}

// Without a default machine a project SOP runs on a cloud pool runner with
// that runner's account login, so the picker offers those CLIs too.
func TestExecutorModelsConfiguredFollowsTheCloudPool(t *testing.T) {
	assistant, _ := workbenchFixture(t)
	stubCLIModelDiscovery(t)
	st := assistant.repo
	if err := st.PutUser(domain.User{LoginName: "picker-pool"}); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByLoginName("picker-pool")
	for _, id := range []string{"pool-project", "plain-project"} {
		if err := st.PutProject(domain.Project{ID: id, Name: id, OwnerID: user.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutRunner(domain.Runner{ID: "pool-machine", Status: domain.RunnerStatusOnline, RunnerVersion: "99.0.0",
		Labels: []string{"pool"}, Runtimes: []domain.RunnerRuntime{
			{Provider: assistantEngineCodex, Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthLocal},
		}}); err != nil {
		t.Fatal(err)
	}
	runs := engine.New(st, runtime.NewManager(t.TempDir()))
	runs.ConfigureCloudRunnerPool(engine.CloudRunnerPool{Label: "pool", Projects: []string{"pool-project"}})
	assistant.deps.engine = runs
	handler := &catalogHandlers{deps: assistant.deps}
	for query, want := range map[string]bool{"": false, "?projectId=pool-project": true, "?projectId=plain-project": false} {
		c, rec := workbenchContext(user, http.MethodGet, "/api/executor-models"+query, &bytes.Buffer{})
		handler.executorModels(c)
		var catalogs map[string]map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalogs) != nil {
			t.Fatalf("executor models%s: %d %s", query, rec.Code, rec.Body)
		}
		if catalogs["codex"]["configured"] != want || catalogs["codex"]["personal"] != false || catalogs["claude"]["configured"] != false {
			t.Errorf("cloud pool%s: codex=%v/%v claude=%v, want codex configured=%t", query,
				catalogs["codex"]["configured"], catalogs["codex"]["personal"], catalogs["claude"]["configured"], want)
		}
	}
}

// A CLI with several connections reports each connection's catalog, so the
// picker can group models by the connection that offers them.
func TestExecutorModelsCatalogListsEachConnectionsModels(t *testing.T) {
	assistant, _ := workbenchFixture(t)
	stubCLIModelDiscovery(t)
	user := domain.User{
		LoginName: "two-connections",
		// The legacy map only exists so PutUser writes the config row; the
		// connection list is what the catalog reads.
		AgentCLICredentials: map[string]domain.AgentCLICredential{
			"dsh": {APIKey: "fixture-first", BaseURL: "https://api.deepseek.com"},
		},
		AgentCLIConnections: map[string][]domain.AgentCLIConnection{
			"dsh": {
				{ID: "dsh-1", Name: "api.deepseek.com", Default: true, APIKey: "fixture-first",
					BaseURL: "https://api.deepseek.com", Models: []domain.CLIModel{{ID: "deepseek-v4-pro", Name: "V4 Pro"}}},
				{ID: "dsh-2", Name: "备份 Key", APIKey: "fixture-second",
					BaseURL: "https://relay.example.com", Models: []domain.CLIModel{{ID: "relay/model-x", Name: "Relay X"}}},
			},
		},
	}
	if err := assistant.repo.PutUser(user); err != nil {
		t.Fatal(err)
	}
	stored, _ := assistant.repo.UserByLoginName(user.LoginName)
	handler := &catalogHandlers{deps: assistant.deps}
	c, rec := workbenchContext(stored, http.MethodGet, "/api/executor-models", &bytes.Buffer{})
	handler.executorModels(c)
	var catalogs map[string]executorModelCatalog
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalogs) != nil {
		t.Fatalf("catalog request: %d %s", rec.Code, rec.Body)
	}
	connections := catalogs["dsh"].Connections
	if len(connections) != 2 {
		t.Fatalf("dsh connections = %+v", connections)
	}
	if connections[0].ID != "dsh-1" || !connections[0].Default || !connections[0].Personal ||
		len(connections[0].Models) != 1 || connections[0].Models[0].ID != "deepseek-v4-pro" {
		t.Fatalf("default connection = %+v", connections[0])
	}
	if connections[1].ID != "dsh-2" || connections[1].Default || connections[1].BaseURL != "https://relay.example.com" ||
		len(connections[1].Models) != 1 || connections[1].Models[0].Name != "Relay X" {
		t.Fatalf("second connection = %+v", connections[1])
	}
	if models := catalogs["dsh"].Models; len(models) != 1 || models[0].ID != "deepseek-v4-pro" {
		t.Fatalf("flat catalog no longer follows the default connection: %+v", models)
	}
	if catalogs["opencode"].Connections != nil {
		t.Fatal("a CLI without several connections must not report connection catalogs")
	}
	if strings.Contains(rec.Body.String(), "fixture-first") || strings.Contains(rec.Body.String(), "fixture-second") {
		t.Fatal("connection keys leaked into the catalog")
	}
}

// The composer groups its picker by connection, so the chat catalog has to
// carry each connection's models while Models stays the default's list.
func TestAssistantModelsListsEachConnectionsModels(t *testing.T) {
	assistant, _ := workbenchFixture(t)
	stubCLIModelDiscovery(t)
	user := domain.User{
		LoginName: "composer-connections",
		// The legacy map only exists so PutUser writes the config row.
		AgentCLICredentials: map[string]domain.AgentCLICredential{
			"dsh": {APIKey: "fixture-first", BaseURL: "https://api.deepseek.com"},
		},
		AgentCLIConnections: map[string][]domain.AgentCLIConnection{
			"dsh": {
				{ID: "官方", Name: "官方", Default: true, APIKey: "fixture-first",
					BaseURL: "https://api.deepseek.com", Models: []domain.CLIModel{{ID: "deepseek-v4-pro", Name: "V4 Pro"}}},
				{ID: "公司网关", Name: "公司网关", APIKey: "fixture-second",
					BaseURL: "https://relay.example.com", Models: []domain.CLIModel{{ID: "relay/model-x", Name: "Relay X"}}},
			},
		},
	}
	if err := assistant.repo.PutUser(user); err != nil {
		t.Fatal(err)
	}
	stored, _ := assistant.repo.UserByLoginName(user.LoginName)
	c, rec := workbenchContext(stored, http.MethodGet, "/api/assistant/models?executor=dsh", &bytes.Buffer{})
	assistant.models(c)
	var catalog assistantModelCatalog
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil {
		t.Fatalf("assistant models: %d %s", rec.Code, rec.Body)
	}
	if len(catalog.Connections) != 2 {
		t.Fatalf("connections = %+v", catalog.Connections)
	}
	if catalog.Connections[0].ID != "官方" || !catalog.Connections[0].Default ||
		len(catalog.Connections[0].Models) != 1 || catalog.Connections[0].Models[0].ID != "deepseek-v4-pro" {
		t.Fatalf("default connection = %+v", catalog.Connections[0])
	}
	if catalog.Connections[1].Name != "公司网关" || catalog.Connections[1].BaseURL != "https://relay.example.com" ||
		len(catalog.Connections[1].Models) != 1 || catalog.Connections[1].Models[0].Name != "Relay X" {
		t.Fatalf("second connection = %+v", catalog.Connections[1])
	}
}
