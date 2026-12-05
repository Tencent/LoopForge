package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestRunnerCLITestUsesOwnerLoginAndCleansUp(t *testing.T) {
	h, owner := workbenchFixture(t)
	runner := domain.Runner{ID: "test-laptop", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{{Provider: "claude-code", AuthMode: "local"}}}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(runner.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	runners := &runnersHandlers{deps: h.deps, assistant: h}
	body := `{"runnerId":"test-laptop","provider":"claude-code"}`

	foreign := domain.User{ID: owner.ID + 1, LoginName: "other"}
	c, rec := workbenchContext(foreign, http.MethodPost, "/api/runners/runtimes/test", bytes.NewBufferString(body))
	runners.runnerRuntimeTest(c)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("other user could test the runner: %d %s", rec.Code, rec.Body)
	}
	c, rec = workbenchContext(owner, http.MethodPost, "/api/runners/runtimes/test", bytes.NewBufferString(body))
	done := make(chan struct{})
	go func() {
		defer close(done)
		runners.runnerRuntimeTest(c)
	}()
	var started bool
	var discarded bool
	for !discarded {
		select {
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil ||
				!req.Transient || msg.WorkspaceRequest.RunID != "" {
				t.Fatalf("probe requested an ordinary workspace: %+v", msg)
			}
			result := runtime.ConversationProcessResult{ID: req.ID}
			switch req.Operation {
			case "start":
				if req.Command == nil || !req.Command.RunnerLogin || req.Command.Credentials.ClaudeCode.APIKey != "" {
					t.Fatal("probe failed to select runner login without a personal key")
				}
				if !strings.Contains(strings.Join(req.Command.Argv, " "), "Respond with OK.") {
					t.Fatal("probe did not launch a model request")
				}
				started = true
			case "poll":
				result.Events = []domain.TelemetryEvent{{Name: "process.stdout", Message: `{"type":"result","result":"OK"}`}}
				result.Sequence, result.Done = 1, true
			case "stop":
				result.Done = true
			case "discard":
				discarded = true
			case "prepare", "resetAssets", "sync":
			default:
				t.Fatalf("unexpected runner operation %q", req.Operation)
			}
			raw, _ := json.Marshal(result)
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
		case <-done:
			t.Fatalf("test ended before runner cleanup: %d %s", rec.Code, rec.Body)
		case <-time.After(5 * time.Second):
			t.Fatal("probe stopped making progress")
		}
	}
	<-done
	if !started || rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("probe failed: %d %s", rec.Code, rec.Body)
	}
}

func TestRunnerCLITestAntigravityOmitsDefaultModel(t *testing.T) {
	h, owner := workbenchFixture(t)
	runner := domain.Runner{ID: "agy-laptop", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{{Provider: "agy", AuthMode: domain.RuntimeAuthLocal}}}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(runner.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	runners := &runnersHandlers{deps: h.deps, assistant: h}
	body := `{"runnerId":"agy-laptop","provider":"agy"}`

	c, rec := workbenchContext(owner, http.MethodPost, "/api/runners/runtimes/test", bytes.NewBufferString(body))
	done := make(chan struct{})
	go func() {
		defer close(done)
		runners.runnerRuntimeTest(c)
	}()
	var started bool
	var discarded bool
	for !discarded {
		select {
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil ||
				!req.Transient || msg.WorkspaceRequest.RunID != "" {
				t.Fatalf("probe requested an ordinary workspace: %+v", msg)
			}
			result := runtime.ConversationProcessResult{ID: req.ID}
			switch req.Operation {
			case "start":
				if req.Command == nil || !req.Command.RunnerLogin {
					t.Fatal("probe failed to select runner login")
				}
				if slices.Contains(req.Command.Argv, "--model") || slices.Contains(req.Command.Argv, "default") {
					t.Fatalf("agy probe must omit --model default: %v", req.Command.Argv)
				}
				started = true
			case "poll":
				result.Events = []domain.TelemetryEvent{{Name: "process.stdout", Message: `{"event":"result","result":{"conversation_id":"conv-1","status":"SUCCESS","response":"OK"}}`}}
				result.Sequence, result.Done = 1, true
			case "stop":
				result.Done = true
			case "discard":
				discarded = true
			case "prepare", "resetAssets", "sync":
			default:
				t.Fatalf("unexpected runner operation %q", req.Operation)
			}
			raw, _ := json.Marshal(result)
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
		case <-done:
			t.Fatalf("test ended before runner cleanup: %d %s", rec.Code, rec.Body)
		case <-time.After(5 * time.Second):
			t.Fatal("probe stopped making progress")
		}
	}
	<-done
	if !started || rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("agy probe failed: %d %s", rec.Code, rec.Body)
	}
}

func TestGrokAccountProbeIsOwnerOnlyAndNeverDispatchesTask(t *testing.T) {
	h, owner := workbenchFixture(t)
	runner := domain.Runner{ID: "grok-runner", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{{Provider: "grok", Status: domain.RuntimeStatusDisabled, Capabilities: []string{"detected_only", "grok_account_probe", "grok_model_catalog"}}}}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(runner.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	handlers := &runnersHandlers{deps: h.deps, assistant: h, runnerControls: h.runnerControls}

	for action, payload := range map[string]string{
		"status": `{"authenticated":true,"modelVerified":false,"privateFixture":"not-returned"}`,
		"models": `{"authenticated":true,"modelVerified":false,"models":["grok-4.7"],"defaultModel":"grok-4.7","privateFixture":"not-returned"}`,
	} {
		body := `{"runnerId":"grok-runner","provider":"grok","action":"` + action + `"}`
		foreign := domain.User{ID: owner.ID + 1, LoginName: "other"}
		c, rec := workbenchContext(foreign, http.MethodPost, "/api/runners/runtimes/test", bytes.NewBufferString(body))
		handlers.runnerRuntimeTest(c)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("foreign account probe got %d: %s", rec.Code, rec.Body)
		}
		c, rec = workbenchContext(owner, http.MethodPost, "/api/runners/runtimes/test", bytes.NewBufferString(body))
		done := make(chan struct{})
		go func() { defer close(done); handlers.runnerRuntimeTest(c) }()
		select {
		case msg := <-conn.send:
			req := msg.WorkspaceRequest
			if req == nil || req.Operation != "grok_account_probe" || req.Query != action || req.RunID != "" || len(req.Conversation) != 0 {
				t.Fatalf("unexpected request %+v", req)
			}
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: json.RawMessage(payload)})
		case <-done:
			t.Fatalf("probe rejected before Runner control: %d", rec.Code)
		case <-time.After(5 * time.Second):
			t.Fatal("probe timed out")
		}
		<-done
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "privateFixture") || !strings.Contains(rec.Body.String(), `"authenticated":true`) {
			t.Fatalf("unexpected response %d %s", rec.Code, rec.Body)
		}
		if action == "models" && (!strings.Contains(rec.Body.String(), `"models":["grok-4.7"]`) || !strings.Contains(rec.Body.String(), `"defaultModel":"grok-4.7"`)) {
			t.Fatalf("missing model catalog: %s", rec.Body)
		}
	}
}
