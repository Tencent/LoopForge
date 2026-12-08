package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestDeepSeekShellToolsOnConversationResume(t *testing.T) {
	bin, err := exec.LookPath("dsh")
	if err != nil {
		t.Skip("dsh unavailable")
	}

	const rolePrompt = "LoopForge role shell tool visibility fixture"
	role := roleSubagent{Role: domain.AgentDefinition{ID: "shell-tool-probe", Name: "Shell tool probe", Prompt: rolePrompt}}
	rolePreset := roleSubagentName(role.Role.ID)
	shell, command := "bash", "printf loopforge-shell-history"
	if goruntime.GOOS == "windows" {
		shell, command = "pwsh", "Write-Output loopforge-shell-history"
	}

	type observation struct {
		platform, role, shellHistory bool
		tools                        []string
	}
	var (
		observationsMu sync.Mutex
		observations   []observation
		platform       atomic.Bool
		shellCalled    atomic.Bool
		roleDispatched atomic.Bool
		roleSeen       sync.Once
	)
	roleRequested := make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type function struct {
			Name string
		}
		var request struct {
			Model    string
			Tools    []struct{ Function function }
			Messages []struct {
				Role      string
				Content   json.RawMessage
				ToolCalls []struct{ Function function } `json:"tool_calls"`
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		requested := observation{platform: platform.Load()}
		for _, message := range request.Messages {
			if message.Role == "system" && strings.Contains(string(message.Content), rolePrompt) {
				requested.role = true
			}
			for _, call := range message.ToolCalls {
				requested.shellHistory = requested.shellHistory || call.Function.Name == shell
			}
		}
		for _, tool := range request.Tools {
			requested.tools = append(requested.tools, tool.Function.Name)
		}
		observationsMu.Lock()
		observations = append(observations, requested)
		observationsMu.Unlock()

		delta := map[string]any{"role": "assistant", "content": "Smoke test complete."}
		reason := "stop"
		var tool string
		var arguments map[string]string
		switch {
		case requested.role:
			roleSeen.Do(func() { close(roleRequested) })
		case !requested.platform && !shellCalled.Swap(true):
			tool, arguments = shell, map[string]string{"command": command}
		case requested.platform && !roleDispatched.Swap(true):
			tool, arguments = "subagent", map[string]string{
				"description":  "Probe role tool visibility",
				"prompt":       "Reply with the probe result.",
				"agent_preset": rolePreset,
			}
		case requested.platform:
			// The delegation is asynchronous. Let its model request arrive before
			// the headless parent's final answer can end the session.
			select {
			case <-roleRequested:
			case <-r.Context().Done():
				return
			}
		}
		if tool != "" {
			data, _ := json.Marshal(arguments)
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
				"index": 0, "id": "call_" + tool, "type": "function",
				"function": map[string]string{"name": tool, "arguments": string(data)},
			}}}
			reason = "tool_calls"
		}

		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []map[string]any{
			{"index": 0, "delta": delta, "finish_reason": nil},
			{"index": 0, "delta": map[string]any{}, "finish_reason": reason},
		} {
			data, _ := json.Marshal(map[string]any{
				"id": "chatcmpl-loopforge-fixture", "object": "chat.completion.chunk", "created": 1,
				"model": request.Model, "choices": []any{choice},
			})
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer model.Close()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	runTurn := func(workspace bool, resume string) string {
		t.Helper()
		platform.Store(!workspace)
		if err := writeDeepSeekConversationRolePatch(root, []roleSubagent{role}, workspace); err != nil {
			t.Fatal(err)
		}
		spec := runtime.AgentCLICommand(runtime.AgentCLIDeepSeek, runtime.AgentCLICommandOptions{
			Binary: bin, Model: "shell-tool-probe", Chat: true, Workspace: workspace,
			Resume: resume, Prompt: "Run the tool visibility probe.",
		})
		argv, env, err := runtime.ApplyAgentCLICredential(runtime.AgentCLIDeepSeek, runtime.ProviderCredential{
			APIKey: "fixture", BaseURL: model.URL + "/v1", Protocol: runtime.AgentCLIProtocolChat,
		}, spec.AgentCLI, runtime.HostAgentCLIHome(home), home, spec.Argv)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + root}
		for key, value := range env {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dsh turn (workspace=%t): %v\n%s", workspace, err, out)
		}
		for line := range strings.SplitSeq(string(out), "\n") {
			var event struct{ Type, SessionID string }
			if json.Unmarshal([]byte(line), &event) == nil && event.Type == "session" && event.SessionID != "" {
				return event.SessionID
			}
		}
		t.Fatalf("dsh turn (workspace=%t) returned no session ID:\n%s", workspace, out)
		return ""
	}

	session := runTurn(true, "")
	if resumed := runTurn(false, session); resumed != session {
		t.Fatalf("platform turn resumed %q, want %q", resumed, session)
	}

	observationsMu.Lock()
	defer observationsMu.Unlock()
	var workspaceShell, resumedWithShellHistory, roleChecked bool
	for _, request := range observations {
		if !request.platform {
			workspaceShell = workspaceShell || slices.Contains(request.tools, shell)
			continue
		}
		if slices.Contains(request.tools, "bash") || slices.Contains(request.tools, "pwsh") {
			t.Errorf("platform request (role=%t) advertises shell tools: %v", request.role, request.tools)
		}
		resumedWithShellHistory = resumedWithShellHistory || (!request.role && request.shellHistory)
		roleChecked = roleChecked || (request.role && slices.Contains(request.tools, "read"))
	}
	if !workspaceShell || !resumedWithShellHistory || !roleChecked {
		t.Fatalf("workspace shell=%t, resumed shell history=%t, role request checked=%t", workspaceShell, resumedWithShellHistory, roleChecked)
	}
}
