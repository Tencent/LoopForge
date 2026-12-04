package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestProviderCredentialBindingIsolation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "host-openai")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "host-anthropic")
	t.Setenv("CODEBUDDY_API_KEY", "host-codebuddy")
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	creds := RunCredentials{CodeBuddy: CodeBuddyCredential{APIKey: "codebuddy-user-secret", InternetEnvironment: "ioa"}, Codex: ProviderCredential{APIKey: "codex-user-secret", BaseURL: "https://codex.example/v1"}, ClaudeCode: ProviderCredential{APIKey: "claude-user-secret", BaseURL: "https://claude.example/v1"}}
	for _, kind := range []string{"codebuddy", "codex", "claude-code"} {
		t.Run(kind, func(t *testing.T) {
			workspace := t.TempDir()
			sb := &localSandbox{workspace: workspace}
			command, err := providerForKind(kind).Prepare(providerInvocation{Executor: domain.ExecutorDefinition{Binary: kind}, Prompt: "test", Driver: "local"})
			if err != nil {
				t.Fatal(err)
			}
			bound, err := bindCommand(t.Context(), sb, workspace, command, creds)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.Join(bound.Argv, " "), "user-secret") {
				t.Fatal("key leaked into command arguments")
			}
			if bound.environment["OPENAI_API_KEY"] != "" || (kind != "claude-code" && bound.environment["ANTHROPIC_AUTH_TOKEN"] != "") {
				t.Fatal("host credentials not cleared")
			}
			home := bound.environment["HOME"]
			if !strings.HasPrefix(home, workspace+string(os.PathSeparator)) {
				t.Fatal("provider home not isolated")
			}
			if skip := bound.environment["CODEBUDDY_SKIP_BUILTIN_MARKETPLACE"]; (kind == "codebuddy") != (skip == "1") {
				t.Fatalf("CODEBUDDY_SKIP_BUILTIN_MARKETPLACE = %q for %s", skip, kind)
			}
			if kind == "codebuddy" {
				if bound.environment["CODEBUDDY_API_KEY"] != "codebuddy-user-secret" || bound.environment["CODEBUDDY_INTERNET_ENVIRONMENT"] != "ioa" || bound.environment["CODEX_API_KEY"] != "" || bound.environment["ANTHROPIC_API_KEY"] != "" {
					t.Fatal("CodeBuddy credential routing failed")
				}
				bound.Argv = []string{"sh", "-c", `test "$CODEBUDDY_API_KEY" = codebuddy-user-secret && test "$CODEBUDDY_INTERNET_ENVIRONMENT" = ioa && test -z "$CODEX_API_KEY" && test -z "$ANTHROPIC_API_KEY" && printf ok`}
			} else if kind == "codex" {
				if bound.environment["CODEX_API_KEY"] != "codex-user-secret" || bound.environment["ANTHROPIC_API_KEY"] != "" || bound.environment["CODEX_HOME"] != filepath.Join(home, ".codex") {
					t.Fatal("Codex credential routing failed")
				}
				if !strings.Contains(strings.Join(bound.Argv, " "), "https://codex.example/v1") {
					t.Fatal("custom Codex endpoint missing")
				}
				bound.Argv = []string{"sh", "-c", `test "$CODEX_API_KEY" = codex-user-secret && test -z "$ANTHROPIC_API_KEY" && test -z "$OPENAI_API_KEY" && printf ok`}
			} else {
				if bound.environment["ANTHROPIC_API_KEY"] != "" || bound.environment["ANTHROPIC_BASE_URL"] != "https://claude.example" || bound.environment["ANTHROPIC_AUTH_TOKEN"] != "claude-user-secret" || bound.environment["CODEX_API_KEY"] != "" || bound.environment["CLAUDE_CONFIG_DIR"] != filepath.Join(home, ".claude") {
					t.Fatal("Claude credential routing failed")
				}
				bound.Argv = []string{"sh", "-c", `test -z "$ANTHROPIC_API_KEY" && test -z "$CODEX_API_KEY" && test "$ANTHROPIC_AUTH_TOKEN" = claude-user-secret && printf ok`}
			}
			output, err := sb.Exec(context.Background(), bound, nil)
			if err != nil || strings.TrimSpace(output) != "ok" {
				t.Fatalf("subprocess environment failed: %v", err)
			}
			// Without a responsible user's key, no host credential may be reused.
			_, err = bindCommand(t.Context(), sb, workspace, command, RunCredentials{})
			if err == nil || !strings.Contains(err.Error(), "未配置") {
				t.Fatal("missing user key must fail before any CLI can reuse host login")
			}
		})
	}
	plain, err := bindCommand(t.Context(), &localSandbox{workspace: t.TempDir()}, t.TempDir(), CommandSpec{Argv: []string{"true"}}, creds)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"CODEBUDDY_API_KEY", "CODEX_API_KEY", "ANTHROPIC_API_KEY"} {
		if plain.environment[key] != "" {
			t.Fatal("plain command received provider credentials")
		}
	}
	redacted := compactCommand([]string{"docker", "exec", "-e", "CODEX_API_KEY=codex-user-secret", "-e", "ANTHROPIC_API_KEY=claude-user-secret"})
	if strings.Contains(redacted, "user-secret") {
		t.Fatal("process telemetry leaked provider credentials")
	}
}

func TestOfficialClaudeKeyDoesNotSetGatewayBearerToken(t *testing.T) {
	workspace := t.TempDir()
	sb := &localSandbox{workspace: workspace}
	command, err := providerForKind("claude-code").Prepare(providerInvocation{
		Executor: domain.ExecutorDefinition{Binary: "claude"},
		Prompt:   "test", Driver: "local",
	})
	if err != nil {
		t.Fatal(err)
	}
	bound, err := bindCommand(t.Context(), sb, workspace, command, RunCredentials{
		ClaudeCode: ProviderCredential{APIKey: "official-fixture-key"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if bound.environment["ANTHROPIC_API_KEY"] != "official-fixture-key" ||
		bound.environment["ANTHROPIC_AUTH_TOKEN"] != "" ||
		bound.environment["ANTHROPIC_BASE_URL"] != "https://api.anthropic.com" {
		t.Fatal("official Claude credentials must use the API key, not a gateway bearer token")
	}
}

func TestClaudeCodeBearerCredentialBinding(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "host-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "host-token")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "host-login")
	workspace := t.TempDir()
	sandbox := &localSandbox{workspace: workspace}
	command := CommandSpec{
		Argv:     []string{"sh", "-c", `test "$ANTHROPIC_AUTH_TOKEN" = fixture-gateway-token && test -z "$ANTHROPIC_API_KEY" && test -z "$CLAUDE_CODE_OAUTH_TOKEN"`},
		Provider: "claude-code", CredentialBindings: []CredentialBinding{BindClaudeCode},
	}
	creds := RunCredentials{ClaudeCode: ProviderCredential{APIKey: " bEaReR  fixture-gateway-token ", BaseURL: "https://gateway.example/anthropic"}}
	bound, err := bindCommand(t.Context(), sandbox, workspace, command, creds)
	if err != nil {
		t.Fatal(err)
	}
	if bound.environment["ANTHROPIC_BASE_URL"] != creds.ClaudeCode.BaseURL {
		t.Fatal("Claude gateway endpoint was lost")
	}
	if _, err := sandbox.Exec(t.Context(), bound, nil); err != nil {
		t.Fatalf("subprocess did not receive exactly the personal Bearer token: %v", err)
	}
	if strings.Contains(compactCommand([]string{"docker", "exec", "-e", "ANTHROPIC_AUTH_TOKEN=fixture-gateway-token"}), "fixture-gateway-token") {
		t.Fatal("process telemetry exposed the Bearer token")
	}
}

func TestClaudeCodeExplicitCustomAPIKeyBinding(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "host-api-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "host-auth-token")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "host-oauth-token")
	workspace := t.TempDir()
	sandbox := &localSandbox{workspace: workspace}
	command := CommandSpec{
		Argv:     []string{"sh", "-c", `test "$ANTHROPIC_API_KEY" = fixture-custom-api-key && test -z "$ANTHROPIC_AUTH_TOKEN" && test -z "$CLAUDE_CODE_OAUTH_TOKEN"`},
		Provider: "claude-code", CredentialBindings: []CredentialBinding{BindClaudeCode},
	}
	creds := RunCredentials{ClaudeCode: ProviderCredential{
		APIKey:  "ApiKey fixture-custom-api-key",
		BaseURL: "https://gateway.example/v1",
	}}
	bound, err := bindCommand(t.Context(), sandbox, workspace, command, creds)
	if err != nil {
		t.Fatal(err)
	}
	if got := bound.environment["ANTHROPIC_BASE_URL"]; got != "https://gateway.example" {
		t.Fatalf("custom /v1 endpoint was not normalized: %q", got)
	}
	if _, err := sandbox.Exec(t.Context(), bound, nil); err != nil {
		t.Fatalf("explicit custom API-key mode not honored or leaked inherited host secrets: %v", err)
	}
}

func TestClaudeCodeEndpointOnlyDisablesToolSearchForDeepSeek(t *testing.T) {
	for _, tt := range []struct {
		baseURL, wantURL, wantToolSearch, wantDisableBetas string
	}{
		{" https://api.deepseek.com/anthropic ", "https://api.deepseek.com/anthropic", "false", "1"},
		{"", "https://api.anthropic.com", "auto", ""},
		{"https://api.deepseek.com.example.org/anthropic", "https://api.deepseek.com.example.org/anthropic", "auto", ""},
	} {
		env := map[string]string{"ENABLE_TOOL_SEARCH": "auto"}
		BindClaudeCodeEndpoint(env, tt.baseURL)
		if env["ANTHROPIC_BASE_URL"] != tt.wantURL || env["ENABLE_TOOL_SEARCH"] != tt.wantToolSearch || env["CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS"] != tt.wantDisableBetas {
			t.Errorf("base URL %q configured incorrectly: %v", tt.baseURL, env)
		}
	}
}
