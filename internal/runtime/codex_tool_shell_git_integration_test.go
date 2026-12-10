package runtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Opt-in: drives the installed Codex CLI, whose own shell_environment_policy
// decides what a tool shell sees. Needs Git >= 2.31, the first Git that reads
// GIT_CONFIG_COUNT, and a Codex CLI whose shell tool is exec_command or
// shell_command.
func TestCodexToolShellReachesTheGitBinding(t *testing.T) {
	if os.Getenv("AGENTFLOW_TEST_NATIVE_PROVIDERS") != "1" {
		t.Skip("set AGENTFLOW_TEST_NATIVE_PROVIDERS=1 with the Codex CLI installed")
	}
	codex, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("Codex CLI is not installed")
	}
	probe := exec.Command("git", "config", "--get", "fixture.probe")
	probe.Env = append(os.Environ(), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=fixture.probe", "GIT_CONFIG_VALUE_0=1")
	if out, err := probe.Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("git does not read GIT_CONFIG_COUNT")
	}

	const username, token = "x-access-token", "codex-tool-shell-secret"
	root := t.TempDir()
	remoteRoot := filepath.Join(root, "remote")
	bare := filepath.Join(remoteRoot, "repo.git")
	work := filepath.Join(root, "work")
	gitAt := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	gitAt(root, "init", "-q", "--bare", bare)
	gitAt(root, "init", "-q", work)
	gitAt(work, "-c", "user.name=LoopForge Fixture", "-c", "user.email=fixture@example.invalid",
		"commit", "--allow-empty", "-qm", "fixture")
	gitAt(work, "push", "-q", bare, "HEAD:refs/heads/main")
	gitAt(bare, "update-server-info")

	authorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+token))
	gitServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != authorization {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		path := filepath.Join(remoteRoot, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
		if !strings.HasPrefix(path, remoteRoot+string(filepath.Separator)) {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, path)
	}))
	defer gitServer.Close()
	port := gitServer.Listener.Addr().(*net.TCPAddr).Port
	scope := "localhost:" + strconv.Itoa(port)
	gitAt(work, "remote", "add", "origin", "https://"+scope+"/repo.git")

	out := t.TempDir()
	envDump, lsRemote := filepath.Join(out, "tool-env.txt"), filepath.Join(out, "ls-remote.txt")
	toolCommand := "env | sort > " + shellSingleQuote(envDump) +
		"; GIT_TERMINAL_PROMPT=0 git -c http.sslVerify=false ls-remote origin > " + shellSingleQuote(lsRemote) +
		" 2>&1; printf 'exit=%s\\n' \"$?\" >> " + shellSingleQuote(lsRemote) + "; true"

	const model = "codex-tool-shell-fixture"
	var turns atomic.Int32
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Tools []struct{ Name string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		turn := int(turns.Add(1))
		var item map[string]any
		name := ""
		for _, tool := range request.Tools {
			if tool.Name == "exec_command" || tool.Name == "shell_command" {
				name = tool.Name
				break
			}
		}
		switch {
		case turn == 1 && name == "shell_command":
			item = codexShellFixtureCall(name, map[string]any{"command": []string{"bash", "-lc", toolCommand}})
		case turn == 1 && name == "exec_command":
			item = codexShellFixtureCall(name, map[string]any{"cmd": toolCommand})
		case turn == 2:
			item = map[string]any{"type": "message", "role": "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": "FIXTURE_DONE", "annotations": []any{}}}}
		default:
			http.Error(w, "unexpected tool request", http.StatusBadRequest)
			return
		}
		writeCodexShellFixtureResponse(w, model, turn, item)
	}))
	defer modelServer.Close()

	command := WithCommandEnvironment(CommandSpec{
		Provider: "codex",
		Argv: []string{
			codex, "exec", "--json", "--skip-git-repo-check", "--dangerously-bypass-approvals-and-sandbox",
			"-c", `model_provider="fixture"`,
			"-c", "model=" + strconv.Quote(model),
			"-c", "model_providers.fixture={name=\"fixture\",base_url=" + strconv.Quote(modelServer.URL+"/v1") +
				",env_key=\"FIXTURE_KEY\",wire_api=\"responses\"}",
			// The shape provider_codex.go produces for every SOP node.
			"-c", `shell_environment_policy.inherit="core"`,
			"Run the fixture command.",
		},
		CredentialBindings: []CredentialBinding{BindGit},
		PrivateHome:        true,
	}, map[string]string{"FIXTURE_KEY": "fixture-model-key-must-not-leak"})

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	credentials := RunCredentials{GitHTTPCredentials: map[string]domain.GitHTTPExecutionCredential{
		scope: {GitHTTPCredential: domain.GitHTTPCredential{Host: scope, Username: username, Platform: domain.GitPlatformGitHub}, Token: token},
	}}
	if output, err := ExecuteLocalCommand(ctx, work, command, credentials, nil); err != nil {
		t.Fatalf("codex: %v (%s)", err, output)
	}

	remote, err := os.ReadFile(lsRemote)
	if err != nil {
		t.Fatalf("tool shell never ran: %v", err)
	}
	if text := string(remote); !strings.Contains(text, "refs/heads/main") || !strings.Contains(text, "exit=0") {
		t.Fatalf("the tool shell could not read the remote:\n%s", text)
	}
	dump, err := os.ReadFile(envDump)
	if err != nil {
		t.Fatalf("tool shell wrote no environment: %v", err)
	}
	environment := string(dump)
	for _, want := range []string{
		"GIT_CONFIG_COUNT=2\n",
		"GIT_CONFIG_KEY_1=credential.helper\n",
		"GIT_CONFIG_VALUE_1=!",
		SessionGatewayEnv + "=",
		GitHostsEnv + "=",
		"GIT_TERMINAL_PROMPT=0\n",
	} {
		if !strings.Contains(environment, want) {
			t.Fatalf("the tool shell lost %q:\n%s", want, environment)
		}
	}
	for _, secret := range []string{token, "fixture-model-key-must-not-leak"} {
		if strings.Contains(environment, secret) {
			t.Fatalf("a secret reached the tool shell:\n%s", environment)
		}
	}
}

func codexShellFixtureCall(name string, arguments map[string]any) map[string]any {
	encoded, _ := json.Marshal(arguments)
	return map[string]any{
		"type": "function_call", "name": name, "call_id": "call_1", "arguments": string(encoded),
	}
}

func writeCodexShellFixtureResponse(w http.ResponseWriter, model string, turn int, item map[string]any) {
	id := "response_" + strconv.Itoa(turn)
	item["id"], item["status"] = "item_"+strconv.Itoa(turn), "completed"
	w.Header().Set("Content-Type", "text/event-stream")
	emit := func(event string, data map[string]any) {
		data["type"] = event
		raw, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
	}
	emit("response.created", map[string]any{"response": map[string]any{"id": id, "status": "in_progress", "output": []any{}}})
	emit("response.output_item.added", map[string]any{"output_index": 0, "item": item})
	emit("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	emit("response.completed", map[string]any{"response": map[string]any{
		"id": id, "object": "response", "status": "completed", "model": model,
		"output": []any{item}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 3, "total_tokens": 13},
	}})
}
