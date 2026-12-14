package repo

import "time"

type userRow struct {
	ID             int64      `gorm:"column:id;primaryKey;autoIncrement"`
	StaffID        int        `gorm:"column:staff_id"`
	LoginName      string     `gorm:"column:login_name;uniqueIndex:uq_users_login;size:64"`
	ChineseName    string     `gorm:"column:chinese_name;size:128"`
	DeptID         int        `gorm:"column:dept_id"`
	DeptName       string     `gorm:"column:dept_name;size:128"`
	PlatformRole   string     `gorm:"column:platform_role;size:32"`
	SessionVersion int64      `gorm:"column:session_version;not null;default:0"`
	DisabledAt     *time.Time `gorm:"column:disabled_at"`
	DisabledBy     string     `gorm:"column:disabled_by;size:64;not null;default:''"`
	Created        *time.Time `gorm:"column:created_at"`
	Updated        *time.Time `gorm:"column:updated_at"`
}

func (userRow) TableName() string { return "users" }

type userConfigRow struct {
	UserID                       int64      `gorm:"column:user_id;primaryKey"`
	GitToken                     *string    `gorm:"column:git_token;type:text"`
	GongfengRefreshToken         *string    `gorm:"column:gongfeng_refresh_token;type:text"`
	GongfengTokenExpiresAt       *time.Time `gorm:"column:gongfeng_token_expires_at"`
	CodeBuddyAPIKey              *string    `gorm:"column:codebuddy_api_key;type:text"`
	CodeBuddyBaseURL             *string    `gorm:"column:codebuddy_base_url;type:text"`
	CodeBuddyInternetEnvironment string     `gorm:"column:codebuddy_internet_environment;size:64"`
	CodeBuddyModels              *string    `gorm:"column:codebuddy_models;type:text"`
	CodexAPIKey                  *string    `gorm:"column:codex_api_key;type:text"`
	CodexBaseURL                 *string    `gorm:"column:codex_base_url;type:text"`
	CodexModels                  *string    `gorm:"column:codex_models;type:text"`
	ClaudeCodeAPIKey             *string    `gorm:"column:claude_code_api_key;type:text"`
	ClaudeCodeBaseURL            *string    `gorm:"column:claude_code_base_url;type:text"`
	ClaudeCodeModels             *string    `gorm:"column:claude_code_models;type:text"`
	AgentCLICredentials          *string    `gorm:"column:agent_cli_credentials;type:text"`
	AssistantDefaults            *string    `gorm:"column:assistant_defaults;type:text"`
	Created                      *time.Time `gorm:"column:created_at"`
	Updated                      *time.Time `gorm:"column:updated_at"`
}

func (userConfigRow) TableName() string { return "user_configs" }

type gitSSHKeyRow struct {
	UserID     int64  `gorm:"primaryKey;autoIncrement:false"`
	ID         string `gorm:"primaryKey;size:64"`
	Name       string `gorm:"size:80;not null"`
	Host       string `gorm:"type:text;not null"`
	PrivateKey string `gorm:"type:text;not null"`
}

func (gitSSHKeyRow) TableName() string { return "user_git_ssh_keys" }

type gitHTTPCredentialRow struct {
	UserID   int64      `gorm:"primaryKey;autoIncrement:false"`
	ID       string     `gorm:"primaryKey;size:64"`
	Name     string     `gorm:"size:80;not null"`
	Platform string     `gorm:"size:16;not null"`
	Host     string     `gorm:"size:255;not null"`
	HTTPHost string     `gorm:"size:267;not null;default:''"`
	Username string     `gorm:"size:128;not null"`
	Token    string     `gorm:"type:text;not null"`
	Created  *time.Time `gorm:"column:created_at"`
	Updated  *time.Time `gorm:"column:updated_at"`
}

func (gitHTTPCredentialRow) TableName() string { return "user_git_http_credentials" }

type apiTokenRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	UserID      int64      `gorm:"column:user_id;index:idx_api_tokens_user"`
	Name        string     `gorm:"column:name;size:128"`
	Prefix      string     `gorm:"column:prefix;size:24"`
	TokenHash   string     `gorm:"column:token_hash;uniqueIndex:uq_api_tokens_hash;size:64"`
	SealedToken string     `gorm:"column:sealed_token;type:text"`
	LastUsedAt  *time.Time `gorm:"column:last_used_at"`
	ExpiresAt   *time.Time `gorm:"column:expires_at"`
	Created     time.Time  `gorm:"column:created_at"`
	RevokedAt   *time.Time `gorm:"column:revoked_at"`
}

func (apiTokenRow) TableName() string { return "api_tokens" }
