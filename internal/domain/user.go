package domain

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// User 表示系统注册或登录的员工实体，用于后续资源归属与权限隔离。
type User struct {
	AssistantDefaults          AssistantDefaults `json:"-"`
	CodexAPIKey                string            `json:"codexApiKey,omitempty"`
	CodexAPIKeyConfigured      bool              `json:"codexApiKeyConfigured,omitempty"`
	CodexBaseURL               string            `json:"codexBaseUrl,omitempty"`
	ClaudeCodeAPIKey           string            `json:"claudeCodeApiKey,omitempty"`
	ClaudeCodeAPIKeyConfigured bool              `json:"claudeCodeApiKeyConfigured,omitempty"`
	ClaudeCodeAuthMode         string            `json:"claudeCodeAuthMode,omitempty"`
	ClaudeCodeBaseURL          string            `json:"claudeCodeBaseUrl,omitempty"`
	// CodexModels and ClaudeCodeModels are the model catalogs AI 对话 offers
	// for that CLI, in display order. Empty follows the CLI's built-in models
	// on the official endpoint, or the models the Base URL publishes.
	CodexModels      []CLIModel `json:"codexModels,omitempty"`
	ClaudeCodeModels []CLIModel `json:"claudeCodeModels,omitempty"`
	// AgentCLICredentials holds the credentials of the agent CLIs
	// (AgentCLIExecutorKinds) by kind.
	AgentCLICredentials map[string]AgentCLICredential `json:"agentCliCredentials,omitempty"`
	// ModelProviders are user-owned model backends shared by any executor. An
	// executor references a provider and a model; the runtime adapts the wire
	// protocol between the harness and the provider.
	ModelProviders []ModelProvider `json:"modelProviders,omitempty"`
	// ClaudeCodeProviderID binds the Claude Code executor to a ModelProvider
	// instead of the legacy ClaudeCodeAPIKey/BaseURL fields. When set, the
	// provider's Base URL, protocol and key are used (and adapted if needed).
	ClaudeCodeProviderID string `json:"claudeCodeProviderId,omitempty"`
	ID                   int64  `json:"id"`
	StaffID              int    `json:"staffId"`
	LoginName            string `json:"loginName"`
	ChineseName          string `json:"chineseName"`
	DeptID               int    `json:"deptId"`
	DeptName             string `json:"deptName"`
	// PlatformRole is a platform-wide role, independent of project membership.
	// "admin" may edit generic LOOP templates; empty is a regular user.
	PlatformRole                 string     `json:"platformRole,omitempty"`
	GitToken                     string     `json:"gitToken,omitempty"`
	GitHubCredentialConfigured   bool       `json:"gitHubCredentialConfigured,omitempty"`
	GitTokenOAuth                bool       `json:"gitTokenOAuth,omitempty"`
	GitSSHKeyConfigured          bool       `json:"gitSshKeyConfigured,omitempty"`
	GitHTTPCredentialsConfigured bool       `json:"gitHttpCredentialsConfigured,omitempty"`
	GongfengRefreshToken         string     `json:"-"`
	GongfengTokenExpiresAt       time.Time  `json:"-"`
	CodeBuddyAPIKey              string     `json:"codeBuddyApiKey,omitempty"`
	CodeBuddyAPIKeyConfigured    bool       `json:"codeBuddyApiKeyConfigured,omitempty"`
	CodeBuddyBaseURL             string     `json:"codeBuddyBaseUrl,omitempty"`
	CodeBuddyInternetEnvironment string     `json:"codeBuddyInternetEnvironment,omitempty"`
	CodeBuddyModels              []CLIModel `json:"codeBuddyModels,omitempty"`
	// DisabledAt is set while a platform administrator has 停用 the account:
	// it cannot sign in and its sessions and API tokens stop working. Its
	// data is kept, and 启用 restores access.
	DisabledAt *time.Time `json:"disabledAt,omitempty"`
	DisabledBy string     `json:"disabledBy,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Disabled reports whether the account has been 停用.
func (u User) Disabled() bool { return u.DisabledAt != nil && !u.DisabledAt.IsZero() }

const (
	ClaudeCodeAuthAPIKey = "api-key"
	ClaudeCodeAuthBearer = "bearer"
)

var (
	ErrInvalidClaudeCodeAuthMode         = errors.New("请选择有效的 Claude Code 认证方式")
	ErrInvalidClaudeCodeBearerCredential = errors.New("请填写有效的 Claude Code Bearer Token")
	ErrClaudeCodeCredentialRequired      = errors.New("请先填写 Claude Code API Key 或 Bearer Token")
)

// SplitClaudeCodeCredential interprets an explicit Bearer prefix on a saved
// Claude Code credential. A malformed Bearer value has no usable secret.
func SplitClaudeCodeCredential(value string) (secret, mode string) {
	value = strings.TrimSpace(value)
	scheme, token, _ := strings.Cut(value, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return value, ClaudeCodeAuthAPIKey
	}
	token = strings.TrimSpace(token)
	if strings.ContainsAny(token, " \t\r\n\x00") {
		return "", ClaudeCodeAuthBearer
	}
	return token, ClaudeCodeAuthBearer
}

// NormalizeClaudeCodeCredential applies the selected scheme using the existing
// storage format. An empty mode keeps the legacy prefix-based behavior.
func NormalizeClaudeCodeCredential(value, mode string) (string, error) {
	secret, currentMode := SplitClaudeCodeCredential(value)
	if currentMode == ClaudeCodeAuthBearer && secret == "" {
		return "", ErrInvalidClaudeCodeBearerCredential
	}
	switch mode {
	case "":
		return strings.TrimSpace(value), nil
	case ClaudeCodeAuthAPIKey, ClaudeCodeAuthBearer:
	default:
		return "", ErrInvalidClaudeCodeAuthMode
	}
	if secret == "" {
		return "", ErrClaudeCodeCredentialRequired
	}
	if mode == ClaudeCodeAuthBearer {
		if strings.ContainsAny(secret, " \t\r\n\x00") {
			return "", ErrInvalidClaudeCodeBearerCredential
		}
		return "Bearer " + secret, nil
	}
	if strings.EqualFold(secret, "Bearer") {
		return "", ErrInvalidClaudeCodeBearerCredential
	}
	return secret, nil
}

// HasExecutorCredential reports whether the user has their own key for a CLI.
func (u User) HasExecutorCredential(kind string) bool {
	var key string
	switch kind {
	case "codebuddy":
		key = u.CodeBuddyAPIKey
	case "codex":
		key = u.CodexAPIKey
	case "claude-code":
		key = u.ClaudeCodeAPIKey
	default:
		if IsAgentCLIKind(kind) {
			key = u.AgentCLICredentials[kind].APIKey
		}
	}
	return strings.TrimSpace(key) != ""
}

const PlatformRoleAdmin = "admin"

// GitSSHKey is the public description of a personal SSH credential.
type GitSSHKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
}

// Platforms of a personal HTTPS Git credential. Git authentication does not
// depend on the platform; it only selects the CLI conveniences, PR discovery
// and delivery polling. "other" makes no API calls.
const (
	GitPlatformGitHub = "github"
	GitPlatformGitLab = "gitlab"
	GitPlatformOther  = "other"
)

// GitTokenHTTPUser is the Basic-auth user when a credential names none; the
// GitHub and Gitea families accept any user with a token password.
const GitTokenHTTPUser = "x-access-token"

// ManagedGitHTTPCredentialID identifies the read-only credential the internal
// adapter keeps (and refreshes) in user_configs.
const ManagedGitHTTPCredentialID = "managed-internal"

// GitHTTPCredential is the public description of a personal Git credential.
// Host is a legacy HTTPS authority or an explicit HTTP endpoint.
type GitHTTPCredential struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Host     string `json:"host"`
	Username string `json:"username,omitempty"`
	Managed  bool   `json:"managed,omitempty"`
}

// GitUsername is the Basic-auth user Git sends with the token.
func (c GitHTTPCredential) GitUsername() string {
	if user := strings.TrimSpace(c.Username); user != "" {
		return user
	}
	return GitTokenHTTPUser
}

// APIBase is the REST API root the control plane uses for the credential's
// host, or "" for platforms it does not call.
func (c GitHTTPCredential) APIBase() string {
	if strings.HasPrefix(c.Host, "http://") {
		return ""
	}
	switch c.Platform {
	case GitPlatformGitHub:
		if c.Host == "github.com" {
			return "https://api.github.com"
		}
		return "https://" + c.Host + "/api/v3"
	case GitPlatformGitLab:
		return "https://" + c.Host + "/api/v4"
	default:
		return ""
	}
}

// APIAuthHeader is the header that authenticates the token against APIBase:
// a bearer token for GitHub and GitLab OAuth tokens, PRIVATE-TOKEN for other
// GitLab tokens.
func (c GitHTTPCredentialSecret) APIAuthHeader() (string, string) {
	if c.Platform == GitPlatformGitLab && c.Username != "oauth2" {
		return "PRIVATE-TOKEN", c.Token
	}
	return "Authorization", "Bearer " + c.Token
}

// GitHTTPCredentialSecret is a credential with its token; it exists in memory
// only and never serializes the token.
type GitHTTPCredentialSecret struct {
	GitHTTPCredential
	Token string `json:"-"`
	// ExpiresAt is set for managed OAuth tokens; zero means no known expiry.
	ExpiresAt time.Time `json:"-"`
}

// GitHTTPExecutionCredential is only for authenticated, transient execution
// dispatch. Unlike the settings secret, it must carry the token over the wire.
// Queued tasks and public management responses always remove these values.
type GitHTTPExecutionCredential struct {
	GitHTTPCredential
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
}

// NormalizeGitPlatform reports ok=false for a platform outside the three kinds.
func NormalizeGitPlatform(raw string) (string, bool) {
	switch p := strings.ToLower(strings.TrimSpace(raw)); p {
	case GitPlatformGitHub, GitPlatformGitLab, GitPlatformOther:
		return p, true
	default:
		return "", false
	}
}

const (
	CodeBuddyCloudHosted = "cloudhosted"
	CodeBuddySelfHosted  = "selfhosted"
)

var ErrCodeBuddyEnterpriseEndpointRequired = errors.New("请填写 CodeBuddy 企业服务地址")

// CodeBuddyUsesEnterpriseEndpoint reports whether this edition needs its own
// service address in the CLI's settings.
func CodeBuddyUsesEnterpriseEndpoint(environment string) bool {
	switch strings.ToLower(strings.TrimSpace(environment)) {
	case CodeBuddyCloudHosted, CodeBuddySelfHosted:
		return true
	default:
		return false
	}
}

// NormalizeCodeBuddyInternetEnvironment maps the issuing site to the CLI's
// CODEBUDDY_INTERNET_ENVIRONMENT value. Unknown values are rejected because
// the CLI can fall back to the international site.
func NormalizeCodeBuddyInternetEnvironment(raw string) (value string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "public", "intl", "international", "国际站":
		return "", true
	case "internal", "china", "cn", "国内站":
		return "internal", true
	case "ioa":
		return "ioa", true
	case CodeBuddyCloudHosted:
		return CodeBuddyCloudHosted, true
	case CodeBuddySelfHosted:
		return CodeBuddySelfHosted, true
	}
	return "", false
}

// ValidCLIBaseURL accepts a plain HTTP(S) service address or an empty value.
func ValidCLIBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	_, valid := parseCLIBaseURL(raw)
	return valid
}

func parseCLIBaseURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	return u, err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && len(raw) <= 2048
}

const (
	geminiAPIHost    = "generativelanguage.googleapis.com"
	GeminiAPIBaseURL = "https://" + geminiAPIHost
)

var ErrInvalidAntigravityGeminiBaseURL = errors.New("请在个人配置中为 Antigravity 填写 Gemini 服务的 Base URL，去掉 /v1beta/interactions 等接口路径。直连官方服务可留空")

// NormalizeAntigravityGeminiBaseURL accepts service addresses, including reverse
// proxy prefixes. agy appends /v1beta itself, so accept that suffix on old
// configurations and remove it before passing the address to the CLI.
func NormalizeAntigravityGeminiBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, valid := parseCLIBaseURL(raw)
	if !valid || strings.ContainsAny(raw, "?#") {
		return "", ErrInvalidAntigravityGeminiBaseURL
	}
	escapedPath := strings.TrimRight(u.EscapedPath(), "/")
	escapedPath = strings.TrimRight(strings.TrimSuffix(escapedPath, "/v1beta"), "/")
	// EscapedPath guarantees valid escaping, including after removing a suffix.
	path, _ := url.PathUnescape(escapedPath)
	official := strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), geminiAPIHost)
	if strings.Contains(path+"/", "/v1beta/") || (official && path != "") {
		return "", ErrInvalidAntigravityGeminiBaseURL
	}
	u.Path, u.RawPath = path, escapedPath
	return u.String(), nil
}

var ErrInvalidClaudeCodeBaseURL = errors.New("Claude Code Base URL 必须为 HTTP(S) 服务地址，不能包含账号密码、查询参数或片段")

// deepseekAPIHost serves both DeepSeek's OpenAI-compatible API and its
// Anthropic Messages endpoint.
const deepseekAPIHost = "api.deepseek.com"

// deepseekAnthropicPath is the base path of DeepSeek's Anthropic Messages
// endpoint; Claude Code appends /v1/messages to it.
const deepseekAnthropicPath = "/anthropic"

// NormalizeClaudeCodeBaseURL validates and normalizes the Claude Code Base URL.
// Claude Code only speaks the Anthropic Messages protocol, so it cannot talk to
// OpenAI-compatible endpoints. DeepSeek publishes both an OpenAI-compatible API
// (https://api.deepseek.com/v1) and an Anthropic Messages endpoint
// (https://api.deepseek.com/anthropic). Pointing the Claude Code executor at
// DeepSeek's OpenAI path fails at runtime with an opaque unrecognized_model
// error, so that path is rewritten to the Anthropic endpoint here. Other hosts
// are kept as-is: they are assumed to be Anthropic-compatible passthroughs
// (LiteLLM, claude-code-router, self-hosted gateways, …).
func NormalizeClaudeCodeBaseURL(raw string) (string, error) {
	normalized, err := NormalizeModelProviderBaseURL(raw, AgentCLIProtocolMessages)
	if err != nil {
		return "", ErrInvalidClaudeCodeBaseURL
	}
	return normalized, nil
}

var (
	ErrInvalidModelProviderBaseURL  = errors.New("模型后端 Base URL 必须为 HTTP(S) 服务地址，不能包含账号密码、查询参数或片段")
	ErrInvalidModelProviderProtocol = errors.New("请选择模型后端的接口协议（Chat Completions 或 Messages）")
	ErrModelProviderNameRequired    = errors.New("请填写模型后端名称")
)

// ModelProvider is a user-owned model backend shared by any executor. It
// decouples the wire protocol and credential from the harness that consumes
// them: an executor references a provider and a model, and the runtime adapts
// the protocol — directly, by reconfiguring a flexible harness, or through the
// Messages↔Chat Completions translator for a fixed-protocol harness.
type ModelProvider struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	BaseURL          string     `json:"baseUrl,omitempty"`
	Protocol         string     `json:"protocol,omitempty"` // chat | messages (responses reserved)
	APIKey           string     `json:"apiKey,omitempty"`
	APIKeyConfigured bool       `json:"apiKeyConfigured,omitempty"`
	Models           []CLIModel `json:"models,omitempty"`
}

// ValidModelProviderProtocol reports whether protocol is a wire protocol a
// provider can declare. The Responses protocol is reserved but not yet
// translated, so it is not accepted here.
func ValidModelProviderProtocol(protocol string) bool {
	switch strings.TrimSpace(protocol) {
	case "", AgentCLIProtocolChat, AgentCLIProtocolMessages:
		return true
	}
	return false
}

// InferModelProviderProtocol guesses the wire protocol a Base URL speaks, for
// the common vendors and self-describing paths. It returns "" when the URL is
// empty or ambiguous.
func InferModelProviderProtocol(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	path := strings.ToLower(strings.TrimRight(u.EscapedPath(), "/"))
	if host == deepseekAPIHost {
		if path == deepseekAnthropicPath || strings.HasPrefix(path, deepseekAnthropicPath+"/") {
			return AgentCLIProtocolMessages
		}
		return AgentCLIProtocolChat
	}
	if strings.Contains(path, "/anthropic") || strings.HasSuffix(path, "/messages") {
		return AgentCLIProtocolMessages
	}
	if strings.HasSuffix(path, "/v1") || strings.HasSuffix(path, "/chat/completions") {
		return AgentCLIProtocolChat
	}
	return ""
}

// NormalizeModelProviderBaseURL validates a provider Base URL and rewrites
// DeepSeek's endpoints when the selected protocol points at the other one:
// OpenAI paths (/, /v1, /v1/…) move to /anthropic for Messages, and the
// /anthropic path is stripped for Chat Completions. Other hosts are kept as-is.
func NormalizeModelProviderBaseURL(baseURL, protocol string) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return "", nil
	}
	u, valid := parseCLIBaseURL(baseURL)
	if !valid {
		return "", ErrInvalidModelProviderBaseURL
	}
	if !strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), deepseekAPIHost) {
		return baseURL, nil
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	switch strings.TrimSpace(protocol) {
	case AgentCLIProtocolMessages:
		if path == "" || path == "/v1" || strings.HasPrefix(path, "/v1/") {
			u.Path, u.RawPath = deepseekAnthropicPath, ""
		}
	case AgentCLIProtocolChat:
		if path == deepseekAnthropicPath || strings.HasPrefix(path, deepseekAnthropicPath+"/") {
			u.Path, u.RawPath = "", ""
		}
	}
	return u.String(), nil
}

// NormalizeModelProvider validates a provider (ID, name, protocol, Base URL and
// key), inferring the protocol from the Base URL when it is omitted. The model
// catalog is normalized by the repository layer, which owns CLI-model rules.
func NormalizeModelProvider(provider ModelProvider) (ModelProvider, error) {
	provider.ID = strings.TrimSpace(provider.ID)
	provider.Name = strings.TrimSpace(provider.Name)
	if provider.Name == "" {
		return ModelProvider{}, ErrModelProviderNameRequired
	}
	if !ValidModelProviderProtocol(provider.Protocol) {
		return ModelProvider{}, ErrInvalidModelProviderProtocol
	}
	protocol := strings.TrimSpace(provider.Protocol)
	if protocol == "" {
		protocol = InferModelProviderProtocol(provider.BaseURL)
	}
	baseURL, err := NormalizeModelProviderBaseURL(provider.BaseURL, protocol)
	if err != nil {
		return ModelProvider{}, err
	}
	provider.BaseURL = baseURL
	provider.Protocol = protocol
	provider.APIKey = strings.TrimSpace(provider.APIKey)
	return provider, nil
}

// ProviderByID returns the user's provider with the given ID.
func (u User) ProviderByID(id string) (ModelProvider, bool) {
	id = strings.TrimSpace(id)
	for _, provider := range u.ModelProviders {
		if provider.ID == id {
			return provider, true
		}
	}
	return ModelProvider{}, false
}

// IsPlatformAdmin reports whether the user holds the platform-admin role.
func IsPlatformAdmin(u User) bool {
	return strings.EqualFold(strings.TrimSpace(u.PlatformRole), PlatformRoleAdmin)
}

// PublicUser returns user directory information without exposing credentials.
func PublicUser(u User) User {
	u.CodexAPIKeyConfigured = strings.TrimSpace(u.CodexAPIKey) != ""
	u.CodexAPIKey = ""
	u.ClaudeCodeAPIKeyConfigured = strings.TrimSpace(u.ClaudeCodeAPIKey) != ""
	u.ClaudeCodeAuthMode = ""
	if u.ClaudeCodeAPIKeyConfigured {
		_, u.ClaudeCodeAuthMode = SplitClaudeCodeCredential(u.ClaudeCodeAPIKey)
	}
	u.ClaudeCodeAPIKey = ""
	u.GitTokenOAuth = strings.TrimSpace(u.GongfengRefreshToken) != ""
	u.GitToken = ""
	u.GongfengRefreshToken = ""
	u.GongfengTokenExpiresAt = time.Time{}
	u.CodeBuddyAPIKeyConfigured = strings.TrimSpace(u.CodeBuddyAPIKey) != ""
	u.CodeBuddyAPIKey = ""
	if len(u.AgentCLICredentials) > 0 {
		public := make(map[string]AgentCLICredential, len(u.AgentCLICredentials))
		for kind, cred := range u.AgentCLICredentials {
			cred.APIKeyConfigured = strings.TrimSpace(cred.APIKey) != ""
			cred.APIKey = ""
			public[kind] = cred
		}
		u.AgentCLICredentials = public
	}
	if len(u.ModelProviders) > 0 {
		public := make([]ModelProvider, len(u.ModelProviders))
		for i, provider := range u.ModelProviders {
			provider.APIKeyConfigured = strings.TrimSpace(provider.APIKey) != ""
			provider.APIKey = ""
			public[i] = provider
		}
		u.ModelProviders = public
	}
	return u
}

// CLIModel is one entry of a CLI model catalog. ID is passed to the CLI
// as-is; an empty Name shows the ID.
//
// Efforts is set on a model family folded out of the CLI's own model
// list: it maps each reasoning effort onto the model ID the CLI printed
// for it, and DefaultEffort is the effort an empty choice runs. They are
// saved with the catalog so the family resolves for its owner on any
// instance and after a restart.
type CLIModel struct {
	ID            string            `json:"id"`
	Name          string            `json:"name,omitempty"`
	ContextWindow int64             `json:"contextWindow,omitempty"`
	Efforts       map[string]string `json:"efforts,omitempty"`
	DefaultEffort string            `json:"defaultEffort,omitempty"`
	// ReasoningEfforts is the user's override. An empty list permits only the native default.
	ReasoningEfforts *[]string `json:"reasoningEfforts,omitempty"`
	// DiscoveredReasoningEfforts is supplied by model discovery and used in automatic mode.
	DiscoveredReasoningEfforts *[]string `json:"discoveredReasoningEfforts,omitempty"`
}

const MaxConfiguredContextWindow = 100_000_000

// AgentCLICredential is the personal configuration of one agent CLI. An
// empty BaseURL means the CLI's official endpoint; Protocol is the wire
// protocol BaseURL speaks (AgentCLIProtocolOptions).
type AgentCLICredential struct {
	APIKey           string     `json:"apiKey,omitempty"`
	APIKeyConfigured bool       `json:"apiKeyConfigured,omitempty"`
	BaseURL          string     `json:"baseUrl,omitempty"`
	Protocol         string     `json:"protocol,omitempty"`
	Models           []CLIModel `json:"models,omitempty"`
	ModelsCustomized bool       `json:"modelsCustomized,omitempty"` // Cursor: preserve explicit edits across discovery.
}

// Wire protocols an agent CLI can speak to a user Base URL.
const (
	AgentCLIProtocolChat      = "chat"      // OpenAI Chat Completions
	AgentCLIProtocolResponses = "responses" // OpenAI Responses
	AgentCLIProtocolMessages  = "messages"  // Anthropic Messages
	AgentCLIProtocolGemini    = "gemini"    // Google Gemini API
)

// AgentCLIProtocolOptions lists the protocols each agent CLI speaks against a
// user Base URL; the first one is the default. Cursor only talks to Cursor.
var AgentCLIProtocolOptions = map[string][]string{
	"opencode": {AgentCLIProtocolChat, AgentCLIProtocolResponses, AgentCLIProtocolMessages},
	"kimi":     {AgentCLIProtocolChat, AgentCLIProtocolResponses, AgentCLIProtocolMessages},
	"pi":       {AgentCLIProtocolChat, AgentCLIProtocolResponses, AgentCLIProtocolMessages},
	"dsh":      {AgentCLIProtocolChat, AgentCLIProtocolResponses, AgentCLIProtocolMessages},
	"zcode":    {AgentCLIProtocolMessages, AgentCLIProtocolChat, AgentCLIProtocolResponses},
	"agy":      {AgentCLIProtocolGemini, AgentCLIProtocolChat},
}

// NormalizeAgentCLIProtocol returns a supported protocol choice; unknown
// values fall back to the CLI's default.
func NormalizeAgentCLIProtocol(kind, protocol string) string {
	options := AgentCLIProtocolOptions[strings.TrimSpace(kind)]
	for _, option := range options {
		if option == strings.TrimSpace(protocol) {
			return option
		}
	}
	if len(options) == 0 {
		return ""
	}
	return options[0]
}

func PublicUsers(items []User) []User {
	out := make([]User, len(items))
	for i, u := range items {
		out[i] = PublicUser(u)
	}
	return out
}

// APIToken is a user-owned credential for REST API and MCP access.
// TokenHash and SealedToken are persisted for verification and owner-only
// retrieval, and are never serialized in JSON responses.
type APIToken struct {
	ID          string     `json:"id"`
	UserID      int64      `json:"userId"`
	Name        string     `json:"name"`
	Prefix      string     `json:"prefix"`
	TokenHash   string     `json:"-"`
	SealedToken string     `json:"-"`
	Retrievable bool       `json:"retrievable,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty"`
}
