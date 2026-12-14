package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A local gateway may route providers by prefix. The CLI must receive that
// complete prefix, the requested model and only its own key binding.
func TestGatewayAgentCLIConfiguration(t *testing.T) {
	const (
		gateway = "http://127.0.0.1:11223/prefix"
		key     = "fixture-gateway-key"
		model   = "deepseek-flash"
	)
	for _, test := range []struct {
		protocol, openCode, kimi, pi, zcode string
	}{
		{"chat", "@ai-sdk/openai-compatible", "openai", "openai-completions", "openai-chat-completions"},
		{"messages", "@ai-sdk/anthropic", "anthropic", "anthropic-messages", "anthropic-messages"},
		{"responses", "@ai-sdk/openai", "openai_responses", "openai-responses", "openai-responses"},
	} {
		kinds := []string{AgentCLIOpenCode, AgentCLIKimi, AgentCLIPi, AgentCLIDeepSeek, AgentCLIZCode}
		if test.protocol == "chat" {
			kinds = append(kinds, AgentCLIAntigravity)
		}
		for _, kind := range kinds {
			t.Run(kind+"/"+test.protocol, func(t *testing.T) {
				home := t.TempDir()
				wantURL := gateway + "/v1"
				if test.protocol == "messages" {
					wantURL = gateway + "/anthropic"
				}
				cred := ProviderCredential{APIKey: key, BaseURL: " " + wantURL + "/ ", Protocol: test.protocol}
				opts := AgentCLICommandOptions{Model: model, Prompt: "probe"}
				if kind == AgentCLIDeepSeek {
					opts.Effort = "high"
				}
				command := AgentCLICommand(kind, opts)
				argv, env, err := ApplyAgentCLICredential(kind, cred, command.AgentCLI, HostAgentCLIHome(home), home, command.Argv)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(strings.Join(argv, "\n"), key) || env["DEEPSEEK_API_KEY"] != "" || env["GEMINI_API_KEY"] != "" {
					t.Fatal("gateway key routed to arguments or a built-in provider")
				}
				var config, path, wire string
				switch kind {
				case AgentCLIAntigravity:
					if env["AGY_LLM_GATEWAY_WIRE_PROTOCOL"] != "openai" || env["AGY_LLM_GATEWAY_URL"] != wantURL || env["AGY_LLM_GATEWAY_API_KEY"] != key || env["AGY_LLM_GATEWAY_MODELS"] != model {
						t.Fatal("wrong Antigravity gateway configuration")
					}
					return
				case AgentCLIOpenCode:
					config, wire = env["OPENCODE_CONFIG_CONTENT"], test.openCode
					if test.protocol == "messages" {
						wantURL += "/v1"
					}
				case AgentCLIKimi:
					path, wire = filepath.Join(home, ".kimi-code/config.toml"), test.kimi
				case AgentCLIPi:
					path, wire = filepath.Join(home, ".pi/agent/models.json"), test.pi
				case AgentCLIDeepSeek:
					path, wire = filepath.Join(home, ".dsh/agentflow-model.json"), test.pi
				case AgentCLIZCode:
					path, wire = env[zcodePersonalFileEnv], test.zcode
				default:
					t.Fatal("missing protocol check for CLI")
				}
				if path != "" {
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					config = string(data)
				}
				for _, want := range []string{wire, model, wantURL} {
					if !strings.Contains(config, `"`+want+`"`) {
						t.Fatalf("missing %q in generated gateway settings", want)
					}
				}
				if kind == AgentCLIZCode {
					if !strings.Contains(config, key) || env[agentCLIKeyEnv] != "" {
						t.Fatal("ZCode must receive its key only in the private per-call file")
					}
				} else if env[agentCLIKeyEnv] != key || strings.Contains(config, key) || !strings.Contains(config, agentCLIKeyEnv) {
					t.Fatal("gateway should refer to the key by environment variable")
				}
			})
		}
	}
}

func TestGatewayRejectsInvalidRoutesBeforeBinding(t *testing.T) {
	const secret = "fixture-private-value"
	const endpoint = "http://127.0.0.1:11223/prefix"
	for _, kind := range AgentCLIKinds {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			command := AgentCLICommand(kind, AgentCLICommandOptions{Model: "deepseek-flash", Prompt: "probe"})
			for _, cred := range []ProviderCredential{
				{BaseURL: endpoint, Protocol: "unsupported"},
				{BaseURL: "/"},
				{BaseURL: endpoint + "?key=" + secret},
				{BaseURL: "https://user:" + secret + "@example.invalid"},
			} {
				cred.APIKey = secret
				argv, env, err := ApplyAgentCLICredential(kind, cred, command.AgentCLI, HostAgentCLIHome(home), home, command.Argv)
				if err == nil || strings.Contains(err.Error(), secret) || env != nil || argv != nil {
					t.Fatal("invalid gateway accepted or leaked a credential")
				}
			}
			if files, err := os.ReadDir(home); err != nil || len(files) != 0 {
				t.Fatal("invalid gateway caused filesystem writes")
			}
		})
	}
	dir := t.TempDir()
	sb := &localSandbox{workspace: dir}
	for _, test := range []struct {
		kind     string
		binding  CredentialBinding
		protocol string
	}{
		{"codex", BindCodex, "chat"},
		{"claude-code", BindClaudeCode, "responses"},
		{"codebuddy", BindCodeBuddy, ""},
		{"cursor", BindAgentCLI, ""},
	} {
		t.Run(test.kind+"/incompatible", func(t *testing.T) {
			command := CommandSpec{Argv: []string{"fake", "prompt"}, Provider: test.kind, PrivateHome: true, CredentialBindings: []CredentialBinding{test.binding}}
			for _, addr := range []string{endpoint, endpoint + "#" + secret} {
				if test.kind == "codebuddy" && addr == endpoint {
					continue
				}
				cred := ProviderCredential{APIKey: secret, BaseURL: addr}
				if addr == endpoint {
					cred.Protocol = test.protocol
				}
				creds := RunCredentials{
					CodeBuddy: CodeBuddyCredential{APIKey: secret, BaseURL: addr}, Codex: cred, ClaudeCode: cred,
					AgentCLI: map[string]ProviderCredential{test.kind: cred},
				}
				bound, err := bindCommand(t.Context(), sb, dir, command, creds)
				if err == nil || strings.Contains(err.Error(), secret) || bound.environment != nil || len(bound.Argv) != 0 {
					t.Fatal("incompatible route accepted or leaked credentials")
				}
			}
		})
	}
}

func TestGatewayHostEnvironmentIsolation(t *testing.T) {
	base := []string{"PATH=/bin", "CODEBUDDY_AUTH_TOKEN=host", "CODEBUDDY_CONFIG_DIR=/host"}
	for _, key := range agentCLIHostEnv {
		base = append(base, key+"=host")
	}
	if got := controlledBaseEnvironment(base); !slices.Equal(got, []string{"PATH=/bin"}) {
		t.Fatal("a subprocess inherited the host's model credentials or configuration")
	}
}

func TestGatewayDockerForwardsCredentialsByName(t *testing.T) {
	useFakeCommands(t, map[string]string{"docker": `#!/bin/sh
test "$AGENTFLOW_CLI_API_KEY" = "fixture-private-key" || exit 1
test "$ANTHROPIC_AUTH_TOKEN" = "fixture-private-bearer" || exit 2
printf '%s\n' "$@"
`})
	sandbox := dockerSandbox{name: "fixture", workspace: t.TempDir()}
	command := CommandSpec{Argv: []string{"true"}, environment: map[string]string{
		agentCLIKeyEnv: "fixture-private-key", "ANTHROPIC_AUTH_TOKEN": "fixture-private-bearer", "CODEX_API_KEY": "",
	}}
	out, err := sandbox.execOnce(t.Context(), command, nil)
	if err != nil || strings.Contains(out, "fixture-private") || !strings.Contains(out, "-e\n"+agentCLIKeyEnv+"\n") || !strings.Contains(out, "-e\nANTHROPIC_AUTH_TOKEN\n") || !strings.Contains(out, "-e\nCODEX_API_KEY=\n") {
		t.Fatalf("Docker credential forwarding failed: %v", err)
	}
	command.NetworkIsolated = true
	args := dockerNetworkIsolatedRunArgs("gate", "/tmp/ws", "test", domain.SandboxProfile{}, dockerSandboxLimits{}, false, "", command)
	if strings.Contains(strings.Join(args, " "), "fixture-private") || !slices.Contains(args, agentCLIKeyEnv) || !slices.Contains(args, "ANTHROPIC_AUTH_TOKEN") {
		t.Fatal("network-isolated invocation put credentials on the command line")
	}
}
