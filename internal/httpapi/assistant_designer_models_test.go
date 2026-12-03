package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestSOPDesignerUsesOwnerRunnerModelAndExecutesTurn(t *testing.T) {
	h, owner := workbenchFixture(t)
	if _, err := h.repo.UpdateUserCredentials(owner.ID, repo.UserCredentialUpdate{CodeBuddyAPIKeyClear: true}); err != nil {
		t.Fatal(err)
	}
	const id = "designer-owner-runner"
	runner := domain.Runner{ID: id, Name: "Laptop", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{
			{Provider: "claude-code", AuthMode: domain.RuntimeAuthLocal, Status: domain.RuntimeStatusOnline},
			{Provider: "pi", AuthMode: domain.RuntimeAuthPersonal, Status: domain.RuntimeStatusOnline},
		}}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	started := make(chan *runtime.ConversationProcessRequest, 1)
	fakeRunnerConnection(t, h.runnerControls, id, func(request domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
		put := func(value any) domain.RunnerWorkspaceResponse {
			raw, _ := json.Marshal(value)
			return domain.RunnerWorkspaceResponse{Status: http.StatusOK, Payload: raw}
		}
		if request.Operation == domain.RunnerWorkspaceOperationLoginModels && request.ModelProvider == "claude-code" {
			return put([]domain.CLIModel{{ID: "claude-fixture", Name: "Local model"}})
		}
		var op runtime.ConversationProcessRequest
		if request.Operation != domain.RunnerWorkspaceOperationConversationCLI || json.Unmarshal(request.Conversation, &op) != nil || request.RunID != "" {
			t.Errorf("designer sent an invalid runner request: %s", request.Operation)
			return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest}
		}
		result := runtime.ConversationProcessResult{ID: op.ID}
		switch op.Operation {
		case "start":
			started <- &op
		case "poll":
			result.Done, result.Sequence = true, 1
			result.Events = []domain.TelemetryEvent{{Name: "process.stdout", Message: `{"type":"result","result":"{\"message\":\"流程已分析\",\"drafts\":[]}"}`}}
		case "stop":
			result.Done = true
		}
		return put(result)
	})
	c, out := workbenchContext(owner, http.MethodGet, "/api/assistant/models?surface=sop-designer&projectId=workbench", bytes.NewBuffer(nil))
	h.models(c)
	var catalog assistantModelCatalog
	if out.Code != http.StatusOK || json.Unmarshal(out.Body.Bytes(), &catalog) != nil {
		t.Fatalf("designer model response: %d %s", out.Code, out.Body.String())
	}
	var target *domain.AssistantExecutionTarget
	for _, option := range catalog.Engines {
		switch option.ID {
		case "claude-code":
			if !option.Configured || option.ExecutionTarget == nil || option.ExecutionTarget.RunnerID != id {
				t.Fatalf("owner login was not selectable: %#v", option)
			}
			target = option.ExecutionTarget
		case "pi":
			if option.Configured || !strings.Contains(option.UnavailableReason, "个人 API Key") {
				t.Fatalf("installation alone was reported as usable: %#v", option)
			}
		}
	}
	const model = "claude-code:claude-fixture"
	if target == nil || !assistantCatalogLists(catalog, model) {
		t.Fatalf("runner model was absent: %+v", catalog.Models)
	}
	c, denied := workbenchContext(owner, http.MethodGet, "/api/assistant/models?surface=sop-designer&projectId=missing", bytes.NewBuffer(nil))
	h.models(c)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("model probe accepted an inaccessible project: %d", denied.Code)
	}
	const session = "designer-owner-test"
	payload, _ := json.Marshal(assistantRequest{Surface: assistantSurfaceSOPDesigner, ProjectID: "workbench", SessionID: session,
		Model: model, ExecutionTarget: target, Messages: []assistantMessage{{Role: "user", Content: "设计验收流程"}}})
	c, response := workbenchContext(owner, http.MethodPost, "/api/assistant/generations", bytes.NewBuffer(payload))
	h.startGeneration(c)
	if response.Code != http.StatusAccepted {
		t.Fatalf("generation response: %d %s", response.Code, response.Body.String())
	}
	saved := waitForCompletedGeneration(t, h, owner.ID, session)
	select {
	case request := <-started:
		if request.Command == nil || !request.Command.RunnerLogin || request.Command.Credentials.ClaudeCode.APIKey != "" ||
			!strings.Contains(strings.Join(request.Command.Argv, " "), "claude-fixture") {
			t.Fatalf("generation did not use the advertised model via the owner's login: %#v", request.Command)
		}
	default:
		t.Fatal("generation was never sent to the runner")
	}
	if saved.Source != domain.AssistantSourceSOPDesigner || saved.Execution().RunnerID != id || saved.RuntimeMode != domain.AssistantModePlatform {
		t.Fatalf("generation lost its draft-only designer context: %+v", saved)
	}
	if err := h.repo.PutUser(domain.User{LoginName: "designer-project-member"}); err != nil {
		t.Fatal(err)
	}
	member, _ := h.repo.UserByLoginName("designer-project-member")
	project, _ := h.repo.Project("workbench")
	project.Members = append(project.Members, domain.ProjectMember{UserID: member.ID, Role: "maintainer"})
	if err := h.repo.PutProject(project); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.SetRunnerSharedProjects(id, owner.ID, []string{project.ID}); err != nil {
		t.Fatal(err)
	}
	c, memberModels := workbenchContext(member, http.MethodGet, "/api/assistant/models?surface=sop-designer&projectId=workbench", bytes.NewBuffer(nil))
	h.models(c)
	if memberModels.Code != http.StatusOK || strings.Contains(memberModels.Body.String(), model) {
		t.Fatalf("project members must not inherit the machine owner's login catalog: %d %s", memberModels.Code, memberModels.Body.String())
	}
	foreignPayload := bytes.Replace(payload, []byte(session), []byte("other-designer-conversation"), 1)
	c, deniedTurn := workbenchContext(member, http.MethodPost, "/api/assistant/generations", bytes.NewBuffer(foreignPayload))
	h.startGeneration(c)
	if deniedTurn.Code != http.StatusBadRequest || !strings.Contains(deniedTurn.Body.String(), "Claude Code API Key") {
		t.Fatalf("project members must supply their own credential: %d %s", deniedTurn.Code, deniedTurn.Body.String())
	}
}
