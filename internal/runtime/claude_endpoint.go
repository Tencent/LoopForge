package runtime

import (
	"net/url"
	"strings"

	"agentflow/internal/domain"
)

// ResolveClaudeCodeCredential returns the Claude Code executor's credential:
// from the bound model provider when one is selected, otherwise from the
// legacy per-executor fields. The provider's wire protocol is carried through
// so the binding can adapt it (Messages↔Chat Completions) when needed.
func ResolveClaudeCodeCredential(user domain.User) ProviderCredential {
	cred := ProviderCredential{APIKey: user.ClaudeCodeAPIKey, BaseURL: user.ClaudeCodeBaseURL}
	if provider, ok := user.ProviderByID(user.ClaudeCodeProviderID); ok {
		cred = ProviderCredential{APIKey: provider.APIKey, BaseURL: provider.BaseURL, Protocol: provider.Protocol, Models: provider.Models}
	}
	return cred
}

// BindClaudeCodeCredential selects exactly one authentication variable for a
// personal key or gateway token. A runner's local login stays independent.
func BindClaudeCodeCredential(env map[string]string, credential, baseURL string) bool {
	secret, mode := domain.SplitClaudeCodeCredential(credential)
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
	BindClaudeCodeEndpoint(env, baseURL)
	return true
}

// BindClaudeCodeEndpoint configures the Anthropic Messages endpoint and its
// provider-specific protocol options for both local and runner invocations.
// DeepSeek's OpenAI-compatible paths are normalized to its Anthropic Messages
// endpoint so an already-saved Base URL keeps working after this correction.
func BindClaudeCodeEndpoint(env map[string]string, baseURL string) {
	if normalized, err := domain.NormalizeClaudeCodeBaseURL(baseURL); err == nil {
		baseURL = normalized
	}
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
