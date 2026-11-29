package runtime

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestQoderCommand(t *testing.T) {
	command := AgentCLICommand(AgentCLIQoder, AgentCLICommandOptions{
		Chat: true, Prompt: "do it", Model: "Ultimate", Effort: "max", Resume: "session-1",
		ImagePaths: []string{"/tmp/a.png", "/tmp/b.png"},
	})
	if command.Argv[0] != "qoder" || command.Provider != AgentCLIQoder || !command.AgentCLI.ReadOnly {
		t.Fatalf("command: %+v", command)
	}
	for _, arg := range []string{"-p", "--output-format", "stream-json", "--setting-sources", "user", "--dangerously-skip-permissions", "--disallowed-tools", qoderDisallowedTools, "--tools", "Read,Grep,Glob", "--model", "Ultimate", "--reasoning-effort", "max", "--resume", "session-1", "--attachment", "--"} {
		if !slices.Contains(command.Argv, arg) {
			t.Errorf("argv misses %q: %q", arg, command.Argv)
		}
	}
	if command.Argv[len(command.Argv)-1] != "do it" || command.Argv[len(command.Argv)-2] != "--" {
		t.Fatalf("prompt: %q", command.Argv)
	}
	workspace := AgentCLICommand(AgentCLIQoder, AgentCLICommandOptions{Workspace: true, Chat: true, Prompt: "edit"})
	if workspace.AgentCLI.ReadOnly || slices.Contains(workspace.Argv, "--tools") {
		t.Fatalf("workspace command: %q", workspace.Argv)
	}
	defaults := AgentCLICommand(AgentCLIQoder, AgentCLICommandOptions{Prompt: "hi", Model: "default"})
	if slices.Contains(defaults.Argv, "--model") {
		t.Fatalf("default model should be selected by Qoder: %q", defaults.Argv)
	}
}

func TestQoderApprovalSettingsAreGuarded(t *testing.T) {
	rel := filepath.ToSlash(filepath.Join("home", qoderConfigPath))
	if !slices.Contains(conversationGuardFiles, rel) {
		t.Fatalf("Qoder approval settings are not guarded: %q", rel)
	}
	root := t.TempDir()
	_, files, err := conversationGuardPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(files, filepath.Join(root, rel)) {
		t.Fatal("Qoder approval settings were not mounted read-only")
	}
}

func TestApplyQoderCredential(t *testing.T) {
	home := t.TempDir()
	if err := WriteAgentCLIMCPConfig(AgentCLIQoder, HostAgentCLIHome(home), map[string]any{
		"web": map[string]any{"type": "http", "url": "https://m.example/mcp", "headers": map[string]any{"Authorization": "Bearer token"}},
	}, AgentCLIMCPOptions{}); err != nil {
		t.Fatal(err)
	}
	existing := `{"custom":1,"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo done"}]}]},"general":{"theme":"dark"}}`
	if err := writeAgentCLIFile(HostAgentCLIHome(home), qoderConfigPath, []byte(existing)); err != nil {
		t.Fatal(err)
	}
	argv := []string{"qoder", "-p", "--", "prompt"}
	bound, env, err := ApplyAgentCLICredential(AgentCLIQoder, ProviderCredential{APIKey: " secret-pat ", BaseURL: "https://ignored.example"}, AgentCLIOptions{}, HostAgentCLIHome(home), "/w/home", argv)
	if err != nil {
		t.Fatal(err)
	}
	if len(bound) != 4+len(argv)+3 || !slices.Equal(bound[:4], []string{"sh", "-c", qoderCleanupScript, "qoder"}) {
		t.Fatalf("wrapped argv: %q", bound)
	}
	separator := slices.Index(bound, "--")
	if separator < 0 || !slices.Equal(bound[separator-3:separator], []string{"--mcp-config", "/w/home/" + qoderMCPPath, "--strict-mcp-config"}) {
		t.Fatalf("MCP flags must precede the prompt separator: %q", bound)
	}
	if env[agentCLIKeyEnv] != "secret-pat" || env["QODER_PERSONAL_ACCESS_TOKEN"] != "" {
		t.Fatalf("credential environment: %v", env)
	}
	settings := readJSONFile(t, filepath.Join(home, qoderConfigPath))
	if settings["custom"] != float64(1) || settings["general"].(map[string]any)["theme"] != "dark" || settings["general"].(map[string]any)["enableAutoUpdate"] != false {
		t.Fatalf("settings were not merged: %v", settings)
	}
	if settings["privacy"].(map[string]any)["usageStatisticsEnabled"] != false || settings["aiCodeStatistics"].(map[string]any)["enabled"] != false {
		t.Fatalf("privacy settings: %v", settings)
	}
	if settings["hooks"].(map[string]any)["Stop"] == nil {
		t.Fatalf("existing hooks were lost: %v", settings)
	}
	for _, path := range []string{filepath.Join(home, qoderConfigPath), filepath.Join(home, qoderMCPPath)} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "secret-pat") {
			t.Fatalf("PAT leaked into %s", path)
		}
	}
	if _, _, err := ApplyAgentCLICredential(AgentCLIQoder, ProviderCredential{}, AgentCLIOptions{}, HostAgentCLIHome(t.TempDir()), "/h", []string{"qoder"}); err == nil || !strings.Contains(err.Error(), "Qoder CLI PAT") {
		t.Fatalf("missing PAT: %v", err)
	}
}

func TestQoderCleanupScriptIsolatesHostEnvironment(t *testing.T) {
	home := t.TempDir()
	fake := filepath.Join(t.TempDir(), "qoder")
	script := `#!/bin/sh
printf 'token=%s\n' "${QODER_PERSONAL_ACCESS_TOKEN-unset}"
printf 'config=%s\n' "${QODER_CONFIG_DIR-unset}"
printf 'sdk=%s\n' "${QODER_SDK-unset}"
printf 'legacy=%s\n' "${QODERCN_TOKEN-unset}"
printf 'internal=%s\n' "${AGENTFLOW_CLI_API_KEY-unset}"
printf 'arg=%s\n' "$1"
exit 7
`
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	argv, env, err := ApplyAgentCLICredential(AgentCLIQoder, ProviderCredential{APIKey: "new-pat"}, AgentCLIOptions{}, HostAgentCLIHome(home), home, []string{fake, "--"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "HOME="+home, "QODER_CONFIG_DIR=/host/.qoder", "QODER_SDK=desktop", "QODERCN_TOKEN=legacy", "QODER_PERSONAL_ACCESS_TOKEN=old-pat")
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("exit: %v", err)
	}
	want := "token=new-pat\nconfig=" + filepath.ToSlash(home) + "/.qoder\nsdk=unset\nlegacy=unset\ninternal=unset\narg=--mcp-config\n"
	if string(out) != want {
		t.Fatalf("child environment:\n got %q\nwant %q", out, want)
	}
}

func TestQoderChinaUsesItsOwnBinaryAndCredential(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	path := filepath.Join(bin, "qodercn")
	script := `#!/bin/sh
printf '%s|%s|%s|%s' "$QODERCN_PERSONAL_ACCESS_TOKEN" "$QODERCN_CONFIG_DIR" "${QODER_PERSONAL_ACCESS_TOKEN-unset}" "${AGENTFLOW_CLI_API_KEY-unset}"
`
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	argv, env, err := ApplyAgentCLICredential(AgentCLIQoder, ProviderCredential{APIKey: "cn-pat", Environment: "cn"}, AgentCLIOptions{}, HostAgentCLIHome(home), home, []string{"qoder", "--", "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if argv[4] != "qodercn" {
		t.Fatalf("wrong binary: %q", argv)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "QODER_PERSONAL_ACCESS_TOKEN=old")
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	out, err := cmd.Output()
	if err != nil || string(out) != "cn-pat|"+filepath.ToSlash(home)+"/.qoder|unset|unset" {
		t.Fatalf("child: %q %v", out, err)
	}
}

func TestWriteAgentCLIMCPConfigQoder(t *testing.T) {
	home := t.TempDir()
	entries := map[string]any{
		"web":   map[string]any{"type": "http", "url": "https://m.example/mcp", "headers": map[string]any{"Authorization": "Bearer token"}},
		"local": map[string]any{"command": "node", "args": []string{"server.js"}, "cwd": "/w", "env": map[string]any{"A": "1"}},
	}
	if err := WriteAgentCLIMCPConfig(AgentCLIQoder, HostAgentCLIHome(home), entries, AgentCLIMCPOptions{}); err != nil {
		t.Fatal(err)
	}
	doc := readJSONFile(t, filepath.Join(home, qoderMCPPath))
	servers := doc["mcpServers"].(map[string]any)
	web := servers["web"].(map[string]any)
	local := servers["local"].(map[string]any)
	if web["type"] != "http" || web["url"] != "https://m.example/mcp" || web["headers"] == nil {
		t.Fatalf("HTTP MCP server: %v", web)
	}
	if local["type"] != "stdio" || local["command"] != "node" || local["cwd"] != "/w" || local["env"] == nil {
		t.Fatalf("stdio MCP server: %v", local)
	}
}

func TestQoderConversationLongPromptFrame(t *testing.T) {
	prompt := strings.Repeat("项目记录 λ\n", 12_000)
	command, input, err := StageAgentCLIConversationCommand(t.TempDir(), AgentCLIQoder, AgentCLICommandOptions{Chat: true, Resume: "native-session", Prompt: prompt})
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	data, err := io.ReadAll(command.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	var frame struct {
		Type    string `json:"type"`
		Parent  any    `json:"parent_tool_use_id"`
		Message struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(data, &frame); err != nil || frame.Type != "user" || frame.Message.Role != "user" || frame.Parent != nil || len(frame.Message.Content) != 1 || frame.Message.Content[0].Type != "text" || frame.Message.Content[0].Text != prompt || data[len(data)-1] != '\n' {
		t.Fatalf("invalid stream-json input: %v", err)
	}
	if !slices.Contains(command.Argv, "--input-format") || !slices.Contains(command.Argv, "stream-json") {
		t.Fatalf("argv: %q", command.Argv)
	}
}

func TestQoderTranslator(t *testing.T) {
	translate := NewAgentCLITranslator(AgentCLIQoder)
	raws := []string{
		`{"type":"system","subtype":"init","session_id":"qoder-session","model":"Ultimate"}`,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"plan"},{"type":"text","text":"working"},{"type":"tool_use","id":"call-1","name":"Read","input":{"file_path":"a.txt"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call-1","is_error":false,"content":[{"type":"text","text":"file contents"}]}]}}`,
		`{"type":"assistant","message":{"content":"done"}}`,
		`{"type":"result","subtype":"success","result":"done","session_id":"qoder-session","usage":{"input_tokens":200,"output_tokens":20,"cache_read_input_tokens":5,"cache_creation_input_tokens":3,"reasoning_tokens":7}}`,
	}
	var events []map[string]any
	for _, raw := range raws {
		for _, line := range translate(raw) {
			var event map[string]any
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatal(err)
			}
			events = append(events, event)
		}
	}
	if events[0]["type"] != "system" || events[0]["subtype"] != "init" || events[0]["session_id"] != "qoder-session" {
		t.Fatalf("init: %v", events[0])
	}
	var text, thinking, result string
	var toolUse, toolResult bool
	for _, event := range events {
		if event["session_id"] != "qoder-session" {
			t.Fatalf("event without session: %v", event)
		}
		if event["type"] == "assistant" {
			for _, item := range event["message"].(map[string]any)["content"].([]any) {
				block := item.(map[string]any)
				switch block["type"] {
				case "text":
					text += block["text"].(string)
				case "thinking":
					thinking = block["thinking"].(string)
				case "tool_use":
					toolUse = block["id"] == "call-1" && block["name"] == "Read"
				}
			}
		}
		if event["type"] == "user" {
			block := event["message"].(map[string]any)["content"].([]any)[0].(map[string]any)
			toolResult = block["type"] == "tool_result" && block["tool_use_id"] == "call-1" && block["content"] == "file contents"
		}
		if event["type"] == "result" {
			result = event["result"].(string)
			usage := event["usage"].(map[string]any)
			if event["is_error"] != false || usage["input_tokens"] != float64(200) || usage["reasoning_tokens"] != float64(7) {
				t.Fatalf("result: %v", event)
			}
		}
	}
	if text != "workingdone" || thinking != "plan" || !toolUse || !toolResult || result != "done" {
		t.Fatalf("text=%q thinking=%q toolUse=%v toolResult=%v result=%q", text, thinking, toolUse, toolResult, result)
	}
}

func TestQoderTranslatorFailures(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{`{"type":"result","subtype":"error_max_turns","result":"stopped"}`, "stopped"},
		{`{"type":"result","subtype":"error_during_execution","errors":["first","second"]}`, "first\nsecond"},
		{`{"type":"result","is_error":true,"error":{"message":"quota exceeded"}}`, "quota exceeded"},
		{`{"type":"result","is_error":true}`, "Qoder CLI 运行失败"},
	} {
		lines := NewAgentCLITranslator(AgentCLIQoder)(tc.raw)
		if len(lines) != 1 {
			t.Fatalf("%s: %q", tc.raw, lines)
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &event); err != nil {
			t.Fatal(err)
		}
		if event["is_error"] != true || event["result"] != tc.want {
			t.Fatalf("%s: %v", tc.raw, event)
		}
	}
}

func TestQoderConversationApprovalPreservesSettings(t *testing.T) {
	root := t.TempDir()
	home := AgentCLIHome{Base: root, Rel: "home"}
	existing := `{"custom":1,"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo done"}]}]}}`
	if err := writeAgentCLIFile(home, qoderConfigPath, []byte(existing)); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallConversationApproval(root, AgentCLIQoder, CommandSpec{Argv: []string{"qoder"}}); err != nil {
		t.Fatal(err)
	}
	doc := readJSONFile(t, filepath.Join(root, "home", qoderConfigPath))
	hooks := doc["hooks"].(map[string]any)
	guard := hooks["PreToolUse"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if doc["custom"] != float64(1) || hooks["Stop"] == nil || guard["type"] != "command" || guard["timeout"] != float64(conversationApprovalHookWatchdog) {
		t.Fatalf("approval settings: %v", doc)
	}
	launch, _ := guard["command"].(string)
	if !strings.HasSuffix(launch, " || exit 2") {
		t.Fatalf("Qoder hook must block if the interpreter fails: %q", launch)
	}
	if _, err := exec.LookPath("sh"); err == nil {
		// Simulate a missing interpreter through a restricted PATH.
		cmd := exec.Command("sh", "-c", launch)
		cmd.Env = append(os.Environ(), "PATH="+t.TempDir())
		err := cmd.Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 {
			t.Fatalf("missing interpreter must exit 2: %v", err)
		}
	}
	if _, _, err := ApplyAgentCLICredential(AgentCLIQoder, ProviderCredential{APIKey: "pat"}, AgentCLIOptions{}, home, filepath.Join(root, "home"), []string{"qoder"}); err != nil {
		t.Fatal(err)
	}
	doc = readJSONFile(t, filepath.Join(root, "home", qoderConfigPath))
	if doc["hooks"].(map[string]any)["PreToolUse"] == nil || doc["hooks"].(map[string]any)["Stop"] == nil {
		t.Fatalf("credential binding replaced hooks: %v", doc)
	}
}
