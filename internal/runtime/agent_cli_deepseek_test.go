package runtime

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDeepSeekSubagentToolPolicyUsesExecutingAgent(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	const script = `
import assert from 'node:assert/strict';
const {apply} = await import(process.argv[1]);
const reserved = [
  'mcp__agentflow_session__submit_assistant_reply',
  'mcp__agentflow_session__workbench_workspace_open',
  'mcp__agentflow_session__workbench_platform_mode',
];
let guard;
apply({tools: {guard: (check) => { guard = check; }}}, {subagentBlockedTools: reserved});
const root = {session: {header: {id: 'main'}}};
const child = {session: {header: {origin: 'subagent', id: 'child'}}};
const resumed = {session: {header: {delegationDepth: 1, id: 'resumed'}}};
for (const name of reserved) {
  assert.match(guard({name, agent: child}), /Only Main Bot/);
  assert.match(guard({name, agent: resumed}), /Only Main Bot/);
  assert.match(guard({name}), /Only Main Bot/);
  assert.equal(guard({name, agent: root}), undefined);
}
assert.equal(guard({name: 'mcp__agentflow_session__workbench_publish_artifact', agent: child}), undefined);
`
	if out, err := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", script, dshSubagentToolPolicyURL).CombinedOutput(); err != nil {
		t.Fatalf("DeepSeek subagent tool policy: %v\n%s", err, out)
	}
}

func TestDeepSeekOversizedPromptReachesCLIOnStdin(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "dsh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec cat > \"$0.stdin\"\n"), 0700); err != nil {
		t.Fatal(err)
	}

	const system = "Follow the project instructions."
	prompt := strings.Repeat("长对话", 24_000) + "\nend"
	for _, tc := range []struct {
		name   string
		resume string
		want   string
	}{
		{name: "fresh", want: "<system_instructions>\n" + system + "\n</system_instructions>\n\n" + prompt},
		{name: "resume", resume: "native-session", want: prompt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := AgentCLICommand(AgentCLIDeepSeek, AgentCLICommandOptions{
				Binary: bin, Chat: true, Resume: tc.resume, SystemPrompt: system, Prompt: prompt,
			})
			if _, err := ExecuteLocalCommand(t.Context(), dir, command, RunCredentials{}, nil); err != nil {
				t.Fatalf("DeepSeek failed to start: %v", err)
			}
			got, err := os.ReadFile(bin + ".stdin")
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("DeepSeek received %d bytes on stdin, want %d", len(got), len(tc.want))
			}
			if !ConversationCommandFor(command, RunCredentials{}).Interactive {
				t.Fatal("conversation execution must forward stdin")
			}
		})
	}
}

func TestDeepSeekShortPromptUsesPositionalArgument(t *testing.T) {
	prompt := strings.Repeat("x", maxArgvPromptBytes)
	command := AgentCLICommand(AgentCLIDeepSeek, AgentCLICommandOptions{Chat: true, Prompt: prompt})
	if command.Stdin != nil || command.Argv[len(command.Argv)-1] != prompt {
		t.Fatal("a prompt within the byte limit should remain a positional argument")
	}
}

func TestAgentCLIPiAPI(t *testing.T) {
	for protocol, want := range map[string]string{
		AgentCLIProtocolChat:      "openai-completions",
		AgentCLIProtocolResponses: "openai-responses",
		AgentCLIProtocolMessages:  "anthropic-messages",
		"unknown":                 "",
	} {
		if got := agentCLIPiAPI(protocol); got != want {
			t.Fatalf("agentCLIPiAPI(%q) = %q, want %q", protocol, got, want)
		}
	}
}

func TestApplyDeepSeekCredentialCustomBaseURL(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".dsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".dsh", "agentflow-mcp.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	argv, env, err := ApplyAgentCLICredential(AgentCLIDeepSeek,
		ProviderCredential{APIKey: "k", BaseURL: "https://gw.example/", Protocol: AgentCLIProtocolMessages},
		AgentCLIOptions{Model: "m"}, HostAgentCLIHome(home), "/h",
		[]string{"dsh", "--profile", "headless", "--json", "x"})
	if err != nil {
		t.Fatal(err)
	}
	wantArgv := []string{"dsh", "--profile", "headless", "--patch", "/h/.dsh/agentflow-model.json", "--patch", "/h/.dsh/agentflow-mcp.json", "--json", "x"}
	if !slices.Equal(argv, wantArgv) {
		t.Fatalf("argv = %q, want %q", argv, wantArgv)
	}
	if marker, ok := env[dshProjectCredentialKeysEnv]; !ok || marker != "" {
		t.Fatal("DeepSeek model binding must clear inherited project credential keys")
	}
	if env[agentCLIKeyEnv] != "k" || env["DSH_HOME"] != "/h/.dsh" || env["DEEPSEEK_API_KEY"] != "" {
		t.Fatalf("env = %v", env)
	}
	data, err := os.ReadFile(filepath.Join(home, ".dsh", "agentflow-model.json"))
	if err != nil {
		t.Fatal(err)
	}
	var patch []struct {
		ID     string         `json:"id"`
		Config map[string]any `json:"config"`
		Insert []struct{ ID, Name string }
	}
	if err := json.Unmarshal(data, &patch); err != nil || len(patch) != 3 {
		t.Fatalf("patch: %s (%v)", data, err)
	}
	inserts := patch[0].Insert
	if len(inserts) != 2 || inserts[0].ID != "loopforge-reasoning-stream" || inserts[0].Name != dshReasoningModuleURL ||
		inserts[1].ID != "loopforge-project-credentials" || inserts[1].Name != dshProjectCredentialModuleURL {
		t.Fatal("missing LoopForge plugins in the headless profile")
	}
	provider := patch[1].Config["providers"].(map[string]any)["agentflow"].(map[string]any)
	if patch[1].ID != "llm-pi-ai" || provider["api"] != "anthropic-messages" || provider["baseURL"] != "https://gw.example" {
		t.Fatalf("provider patch: %s", data)
	}
	if patch[2].ID != "agent-default-model" || patch[2].Config["provider"] != "agentflow" || patch[2].Config["model"] != "m" {
		t.Fatalf("default model patch: %s", data)
	}
}

func TestApplyDeepSeekCredentialDefaultModel(t *testing.T) {
	for _, tc := range []struct {
		name, model, baseURL, effort, resume, wantEffort string
	}{
		{name: "official", model: "default"},
		{name: "official with provider prefix", model: " dsh:default "},
		{name: "official with reasoning override", model: "default", effort: "max", wantEffort: "max"},
		{name: "official resume", model: "default", resume: "native-session", wantEffort: "high"},
		{name: "custom gateway", model: "default", baseURL: "https://gw.example/v1"},
		{name: "custom gateway with provider prefix", model: "dsh:default", baseURL: "https://gw.example/v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			command := AgentCLICommand(AgentCLIDeepSeek, AgentCLICommandOptions{
				Model: tc.model, Effort: tc.effort, Resume: tc.resume, Prompt: "fixture",
			})
			_, env, err := ApplyAgentCLICredential(AgentCLIDeepSeek, ProviderCredential{APIKey: "fixture", BaseURL: tc.baseURL},
				command.AgentCLI, HostAgentCLIHome(home), home, command.Argv)
			path := filepath.Join(home, ".dsh", "agentflow-model.json")
			if tc.baseURL != "" {
				if err == nil || !strings.Contains(err.Error(), "需要指定模型") {
					t.Fatalf("custom gateway should require a model ID, got %v", err)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("failed binding should not write a model patch, stat error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if env["DEEPSEEK_API_KEY"] != "fixture" {
				t.Fatal("official route did not bind the DeepSeek credential")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var patch []struct {
				ID     string         `json:"id"`
				Config map[string]any `json:"config"`
			}
			if err := json.Unmarshal(data, &patch); err != nil || len(patch) == 0 {
				t.Fatalf("invalid model patch: %s (%v)", data, err)
			}
			var selection map[string]any
			for _, module := range patch {
				if module.ID == "agent-default-model" {
					selection = module.Config
				}
			}
			if tc.wantEffort == "" {
				if selection != nil {
					t.Fatalf("official default should leave model selection to the CLI, got %#v", selection)
				}
				return
			}
			if selection["provider"] != "deepseek-official" || selection["model"] != "deepseek-flash" || selection["reasoningEffort"] != tc.wantEffort {
				t.Fatalf("reasoning override should include the default model, got %#v", selection)
			}
		})
	}
}

func TestApplyDeepSeekCredentialRejectsShortArgv(t *testing.T) {
	_, _, err := ApplyAgentCLICredential(AgentCLIDeepSeek, ProviderCredential{APIKey: "k"}, AgentCLIOptions{Model: "m"}, HostAgentCLIHome(t.TempDir()), "/h", []string{"dsh"})
	if err == nil || err.Error() != "invalid DeepSeek Harness invocation" {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyDeepSeekCredentialSetsTurnEffort(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		baseURL, effort string
		provider        string
		want            any
	}{
		{"", "none", "deepseek-official", "off"},
		{"", "max", "deepseek-official", "max"},
		{"", "", "deepseek-official", "high"},
		{"https://gw.example/v1", "max", "agentflow-reasoning", "max"},
		{"https://gw.example/v1", "", "agentflow", nil},
	} {
		command := AgentCLICommand(AgentCLIDeepSeek, AgentCLICommandOptions{Model: "deepseek-flash", Effort: tc.effort, Resume: "session", Prompt: "probe"})
		if _, _, err := ApplyAgentCLICredential(AgentCLIDeepSeek, ProviderCredential{APIKey: "k", BaseURL: tc.baseURL},
			command.AgentCLI, HostAgentCLIHome(home), home, command.Argv); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(home, ".dsh", "agentflow-model.json"))
		if err != nil {
			t.Fatal(err)
		}
		var patch []struct {
			ID     string         `json:"id"`
			Config map[string]any `json:"config"`
		}
		if err = json.Unmarshal(data, &patch); err != nil || len(patch) == 0 {
			t.Fatalf("invalid model patch: %s (%v)", data, err)
		}
		selection := patch[len(patch)-1]
		if selection.ID != "agent-default-model" || selection.Config["provider"] != tc.provider || selection.Config["reasoningEffort"] != tc.want {
			t.Errorf("base %q and effort %q: wrong model selection in %s", tc.baseURL, tc.effort, data)
		}
	}
}

func TestDeepSeekHarnessZhipuFlashOutputLimit(t *testing.T) {
	for _, tc := range []struct {
		name, baseURL, model, protocol string
		limit                          string
	}{
		{"Zhipu Flash", "https://open.bigmodel.cn/api/paas/v4/", "glm-4-flash-250414", AgentCLIProtocolChat, "16384"},
		{"Zhipu 4.5 Flash", "https://open.bigmodel.cn/api/paas/v4", "glm-4.5-flash", AgentCLIProtocolChat, "98304"},
		{"Zhipu 4.5 Flash typed in mixed case", "https://open.bigmodel.cn/api/paas/v4", "GLM-4.5-Flash", AgentCLIProtocolChat, "98304"},
		{"Zhipu Z1 Flash", "https://open.bigmodel.cn/api/paas/v4", "glm-z1-flash", AgentCLIProtocolChat, "32768"},
		{"4.5 via custom gateway", "https://example.com/v1", "glm-4.5-flash", AgentCLIProtocolChat, ""},
		{"4.5 via messages protocol", "https://open.bigmodel.cn/api/anthropic", "glm-4.5-flash", AgentCLIProtocolMessages, ""},
		{"another model", "https://open.bigmodel.cn/api/paas/v4", "glm-4.7-flash", AgentCLIProtocolChat, ""},
		{"custom gateway", "https://open.bigmodel.cn.example.com/v1", "glm-4-flash-250414", AgentCLIProtocolChat, ""},
		{"different protocol", "https://open.bigmodel.cn/api/anthropic", "glm-4-flash-250414", AgentCLIProtocolMessages, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			_, _, err := ApplyAgentCLICredential(AgentCLIDeepSeek, ProviderCredential{
				APIKey: "fixture", BaseURL: tc.baseURL, Protocol: tc.protocol,
			}, AgentCLIOptions{Model: tc.model}, HostAgentCLIHome(home), "/home",
				[]string{"dsh", "--profile", "headless", "--json", "fixture"})
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(home, ".dsh", "agentflow-model.json"))
			if err != nil {
				t.Fatal(err)
			}
			var patch []struct {
				Config struct {
					Providers map[string]struct{ Models []map[string]json.RawMessage }
				}
			}
			if err := json.Unmarshal(data, &patch); err != nil {
				t.Fatal(err)
			}
			var models []map[string]json.RawMessage
			for _, module := range patch {
				if provider, ok := module.Config.Providers["agentflow"]; ok {
					models = provider.Models
					break
				}
			}
			if len(models) != 1 {
				t.Fatalf("got %d configured gateway models, want 1", len(models))
			}
			if got := string(models[0]["maxTokens"]); got != tc.limit {
				t.Errorf("maxTokens = %q, want %q", got, tc.limit)
			}
		})
	}
}

func TestDeepSeekHarnessZhipuFlashWireEffort(t *testing.T) {
	const endpoint = "https://open.bigmodel.cn/api/paas/v4"
	for _, tc := range []struct {
		base, effort       string
		wireEffort, reject bool
	}{
		{endpoint, "high", true, false},
		{endpoint, "none", false, false},
		{endpoint, "", false, false},
		{"https://gw.example/v1", "high", false, false},
	} {
		home := t.TempDir()
		model := AgentCLIOptions{Model: "glm-5.3-flash", Effort: tc.effort}
		_, _, err := ApplyAgentCLICredential(AgentCLIDeepSeek, ProviderCredential{
			APIKey: "fixture", BaseURL: tc.base, Protocol: AgentCLIProtocolChat,
		}, model, HostAgentCLIHome(home), home, []string{"dsh", "--profile", "headless", "--json", "test"})
		if (err != nil) != tc.reject {
			t.Fatalf("%s effort %q: %v", tc.base, tc.effort, err)
		}
		if err != nil {
			continue
		}
		patch, err := os.ReadFile(filepath.Join(home, ".dsh", "agentflow-model.json"))
		if err != nil {
			t.Fatal(err)
		}
		if tc.base == endpoint && tc.effort == "none" && strings.Contains(string(patch), `"reasoningEffort":`) {
			t.Fatal("saved none setting must retain the gateway default without a reasoning effort override")
		}
		if got := strings.Contains(string(patch), `"supportsReasoningEffort": true`); got != tc.wireEffort {
			t.Errorf("%s effort %q: wire effort enabled = %v", tc.base, tc.effort, got)
		}
	}
}

func TestPiGatewayDisablesDeveloperRole(t *testing.T) {
	const endpoint = "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1"
	for _, tc := range []struct {
		name, baseURL, protocol string
		want                    bool
	}{
		{"official chat endpoint", endpoint, AgentCLIProtocolChat, true},
		{"default HTTPS port", "https://token-plan.cn-beijing.maas.aliyuncs.com:443/compatible-mode/v1", AgentCLIProtocolChat, true},
		{"mixed case host", "https://Token-Plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1", AgentCLIProtocolChat, true},
		{"empty query", endpoint + "?", AgentCLIProtocolChat, false},
		{"empty fragment", endpoint + "#", AgentCLIProtocolChat, false},
		{"official chat endpoint with trailing slash", endpoint + "/", AgentCLIProtocolChat, true},
		{"official endpoint over responses", endpoint, AgentCLIProtocolResponses, false},
		{"official endpoint over messages", endpoint, AgentCLIProtocolMessages, false},
		{"default protocol is chat", endpoint, "", true},
		{"other host", "https://token-plan.cn-beijing.maas.aliyuncs.com.example.com/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"host suffix", "https://evil-token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"userinfo host", "https://token-plan.cn-beijing.maas.aliyuncs.com@evil.example/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"subdomain host", "https://a.token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"host with port", "https://token-plan.cn-beijing.maas.aliyuncs.com:8443/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"plain http", "http://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"lookalike path suffix", endpoint + "x", AgentCLIProtocolChat, false},
		{"extra path segment", endpoint + "/chat", AgentCLIProtocolChat, false},
		{"missing path segment", "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode", AgentCLIProtocolChat, false},
		{"path prefix", "https://token-plan.cn-beijing.maas.aliyuncs.com/proxy/compatible-mode/v1", AgentCLIProtocolChat, false},
		{"escaped path", "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode%2Fv1", AgentCLIProtocolChat, false},
		{"double slash", "https://token-plan.cn-beijing.maas.aliyuncs.com//compatible-mode/v1", AgentCLIProtocolChat, false},
		{"query string", endpoint + "?x=1", AgentCLIProtocolChat, false},
		{"fragment", endpoint + "#x", AgentCLIProtocolChat, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			opts := AgentCLIOptions{Model: "deepseek-v4.1-flash", ImageInput: true}
			_, _, err := ApplyAgentCLICredential(AgentCLIPi,
				ProviderCredential{APIKey: "fixture", BaseURL: tc.baseURL, Protocol: tc.protocol},
				opts, HostAgentCLIHome(home), home, nil)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(home, ".pi", "agent", "models.json"))
			if err != nil {
				t.Fatal(err)
			}
			var cfg struct {
				Providers map[string]struct {
					Models []map[string]any `json:"models"`
				} `json:"providers"`
			}
			if err := json.Unmarshal(data, &cfg); err != nil {
				t.Fatalf("invalid Pi model config: %v\n%s", err, data)
			}
			provider, ok := cfg.Providers["agentflow"]
			if !ok || len(provider.Models) != 1 {
				t.Fatalf("missing agentflow provider in %s", data)
			}
			model := provider.Models[0]
			if model["id"] != opts.Model || model["reasoning"] != true {
				t.Fatalf("model fields changed: %#v", model)
			}
			if input, ok := model["input"].([]any); !ok || len(input) != 2 || input[0] != "text" || input[1] != "image" {
				t.Fatalf("image input option lost: %#v", model["input"])
			}
			compat, hasCompat := model["compat"]
			if !tc.want {
				if hasCompat {
					t.Fatalf("compat must stay unset, got %#v", compat)
				}
				return
			}
			compatMap, ok := compat.(map[string]any)
			if !ok || len(compatMap) != 1 || compatMap["supportsDeveloperRole"] != false {
				t.Fatalf("compat = %#v, want only supportsDeveloperRole:false", compat)
			}
		})
	}
}

func TestPiGatewayVersionPath(t *testing.T) {
	for _, tc := range []struct{ protocol, base, want string }{
		{AgentCLIProtocolMessages, "https://gw.example/proxy/v1/", "https://gw.example/proxy"},
		{AgentCLIProtocolMessages, "https://gw.example/v1", "https://gw.example"},
		{AgentCLIProtocolMessages, "https://gw.example/v1/team", "https://gw.example/v1/team"},
		{AgentCLIProtocolMessages, "https://v1", "https://v1"},
		{AgentCLIProtocolChat, "https://gw.example/v1", "https://gw.example/v1"},
		{AgentCLIProtocolResponses, "https://gw.example/v1", "https://gw.example/v1"},
	} {
		for _, kind := range []string{AgentCLIDeepSeek, AgentCLIPi} {
			t.Run(kind+"/"+tc.protocol+"/"+tc.base, func(t *testing.T) {
				home := t.TempDir()
				_, _, err := ApplyAgentCLICredential(kind,
					ProviderCredential{APIKey: "k", BaseURL: tc.base, Protocol: tc.protocol},
					AgentCLIOptions{Model: "deepseek-flash"}, HostAgentCLIHome(home), home,
					[]string{"dsh", "--profile", "headless"})
				if err != nil {
					t.Fatal(err)
				}
				file := ".pi/agent/models.json"
				if kind == AgentCLIDeepSeek {
					file = ".dsh/agentflow-model.json"
				}
				data, err := os.ReadFile(filepath.Join(home, file))
				if err != nil {
					t.Fatal(err)
				}
				var cfg struct {
					Providers map[string]struct{ BaseURL string }
				}
				if kind == AgentCLIDeepSeek {
					var patch []struct{ Config json.RawMessage }
					if err := json.Unmarshal(data, &patch); err != nil || len(patch) < 2 {
						t.Fatalf("invalid DSH patch: %v", err)
					}
					data = patch[1].Config
				}
				if err := json.Unmarshal(data, &cfg); err != nil {
					t.Fatal(err)
				}
				if got := cfg.Providers["agentflow"].BaseURL; got != tc.want {
					t.Errorf("base URL = %q, want %q", got, tc.want)
				}
			})
		}
	}
}
