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
	ID                  int64                         `json:"id"`
	StaffID             int                           `json:"staffId"`
	LoginName           string                        `json:"loginName"`
	ChineseName         string                        `json:"chineseName"`
	DeptID              int                           `json:"deptId"`
	DeptName            string                        `json:"deptName"`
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
	// A bare literal "ApiKey" can be legacy credential data. Trailing
	// whitespace distinguishes an incomplete internal marker from that token.
	if strings.TrimRight(value, " \t\r\n") != value && strings.EqualFold(strings.TrimSpace(value), "ApiKey") {
		return "", ClaudeCodeAuthAPIKey
	}
	value = strings.TrimSpace(value)
	scheme, token, hasSeparator := strings.Cut(value, " ")
	// Explicit ApiKey is an internal persisted marker for newly
	// selected API-key auth on a custom gateway. Existing unprefixed custom
	// gateway credentials predate this setting and must keep Bearer behavior.
	if hasSeparator && strings.EqualFold(scheme, "ApiKey") {
		if token == "" || strings.ContainsAny(token, " \t\r\n\x00") {
			return "", ClaudeCodeAuthAPIKey
		}
		return token, ClaudeCodeAuthAPIKey
	}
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

// ClaudeCodeOfficialEndpoint recognizes canonical Anthropic roots, optional
// /v1, and HTTPS default port 443. Host lookalikes, userinfo, queries, and
// custom paths are never classified as official.
func ClaudeCodeOfficialEndpoint(baseURL string) bool {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return true
	}
	endpoint, err := url.Parse(baseURL)
	if err != nil || endpoint.User != nil || endpoint.Opaque != "" ||
		endpoint.ForceQuery || endpoint.RawQuery != "" ||
		endpoint.Fragment != "" || endpoint.RawFragment != "" {
		return false
	}
	if !strings.EqualFold(endpoint.Scheme, "https") ||
		!strings.EqualFold(endpoint.Hostname(), "api.anthropic.com") {
		return false
	}
	if port := endpoint.Port(); port != "" && port != "443" {
		return false
	}
	path := strings.TrimRight(endpoint.EscapedPath(), "/")
	return path == "" || path == "/v1"
}

// SplitClaudeCodeCredentialForEndpoint keeps pre-upgrade unprefixed custom
// gateway tokens as bearer while honoring explicit scheme markers. This is
// an interpretation only: it never rewrites or exposes a persisted credential.
func SplitClaudeCodeCredentialForEndpoint(value, baseURL string) (secret, mode string) {
	secret, mode = SplitClaudeCodeCredential(value)
	if secret == "" || mode == ClaudeCodeAuthBearer || ClaudeCodeOfficialEndpoint(baseURL) {
		return secret, mode
	}
	scheme, _, hasSpace := strings.Cut(strings.TrimSpace(value), " ")
	if hasSpace && strings.EqualFold(scheme, "ApiKey") {
		return secret, ClaudeCodeAuthAPIKey
	}
	return secret, ClaudeCodeAuthBearer
}

// NormalizeClaudeCodeCredentialForEndpoint persists an explicit custom
// API-key selection with a reversible marker. Bare custom tokens from older
// versions remain distinguishable as legacy bearer, without a DB migration.
func NormalizeClaudeCodeCredentialForEndpoint(value, mode, baseURL string) (string, error) {
	scheme, _, _ := strings.Cut(strings.TrimSpace(value), " ")
	if strings.EqualFold(scheme, "ApiKey") {
		secret, _ := SplitClaudeCodeCredential(value)
		if secret == "" {
			return "", ErrClaudeCodeCredentialRequired
		}
	}
	normalized, err := NormalizeClaudeCodeCredential(value, mode)
	if err != nil || mode != ClaudeCodeAuthAPIKey || ClaudeCodeOfficialEndpoint(baseURL) {
		return normalized, err
	}
	secret, _ := SplitClaudeCodeCredential(normalized)
	if secret == "" || strings.ContainsAny(secret, " \t\r\n\x00") {
		return "", ErrClaudeCodeCredentialRequired
	}
	return "ApiKey " + secret, nil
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
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && len(raw) <= 2048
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
		_, u.ClaudeCodeAuthMode = SplitClaudeCodeCredentialForEndpoint(u.ClaudeCodeAPIKey, u.ClaudeCodeBaseURL)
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
