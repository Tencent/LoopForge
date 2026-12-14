package runtime

import (
	"errors"
	"net/url"
	"strings"

	"agentflow/internal/domain"
)

// BindClaudeCodeCredential selects exactly one authentication variable for a
// personal key or gateway token. A runner's local login stays independent.
func BindClaudeCodeCredential(env map[string]string, credential, baseURL string) bool {
	return bindClaudeCodeCredential(env, credential, baseURL) == nil
}

func bindClaudeCodeCredential(env map[string]string, credential, baseURL string) error {
	secret, mode := domain.SplitClaudeCodeCredential(credential)
	if secret == "" {
		return errors.New("需求责任人未配置 Claude Code API Key，请在个人配置中配置")
	}
	baseURL, err := providerBaseURL(baseURL)
	if err != nil {
		return err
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
	return nil
}

// BindClaudeCodeEndpoint configures the Anthropic Messages endpoint and its
// provider-specific protocol options for both local and runner invocations.
func BindClaudeCodeEndpoint(env map[string]string, baseURL string) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	env["ANTHROPIC_BASE_URL"] = baseURL
	// Third-party Anthropic-compatible gateways (DeepSeek and Zhipu BigModel)
	// reject inline beta tool definitions or fail to handle deferred
	// ToolSearch loops. Disable deferred tool searches and experimental betas
	// for those official endpoints.
	if endpoint, err := url.Parse(baseURL); err == nil && claudeEndpointDisablesToolSearch(endpoint.Hostname()) {
		env["ENABLE_TOOL_SEARCH"] = "false"
		env["CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS"] = "1"
	}
}

func claudeEndpointDisablesToolSearch(host string) bool {
	return strings.EqualFold(host, "api.deepseek.com") || strings.EqualFold(host, "open.bigmodel.cn")
}
