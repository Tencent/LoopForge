package runtime

import (
	"net/url"
	"strings"

	"agentflow/internal/domain"
)

// BindClaudeCodeCredential selects exactly one authentication variable for a
// personal key or gateway token. A runner's local login stays independent.
func BindClaudeCodeCredential(env map[string]string, credential, baseURL string) bool {
	secret, mode := domain.SplitClaudeCodeCredentialForEndpoint(credential, baseURL)
	if secret == "" {
		return false
	}
	env["ANTHROPIC_API_KEY"] = ""
	env["ANTHROPIC_AUTH_TOKEN"] = ""
	env["CLAUDE_CODE_OAUTH_TOKEN"] = ""
	if mode == domain.ClaudeCodeAuthBearer {
		env["ANTHROPIC_AUTH_TOKEN"] = secret
	} else {
		env["ANTHROPIC_API_KEY"] = secret
	}
	// Claude Code appends /v1/messages itself. Accept dashboard URLs ending
	// in /v1 without producing a duplicate /v1/v1/messages path; do not
	// mutate the owner's stored Base URL.
	cliBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	cliBaseURL = strings.TrimSuffix(cliBaseURL, "/v1")
	BindClaudeCodeEndpoint(env, cliBaseURL)
	return true
}

// BindClaudeCodeEndpoint configures the Anthropic Messages endpoint and its
// provider-specific protocol options for both local and runner invocations.
func BindClaudeCodeEndpoint(env map[string]string, baseURL string) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	env["ANTHROPIC_BASE_URL"] = baseURL
	// DeepSeek's Anthropic endpoint rejects inline beta tool definitions.
	// Prevent new deferred tool searches and strip beta fields when Claude
	// Code replays tool-search results already stored in older sessions.
	if endpoint, err := url.Parse(baseURL); err == nil && strings.EqualFold(endpoint.Hostname(), "api.deepseek.com") {
		env["ENABLE_TOOL_SEARCH"] = "false"
		env["CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS"] = "1"
	}
}
