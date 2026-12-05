package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// ---------- Users ----------

type userWithConfig struct {
	ID                           int64      `gorm:"column:id"`
	StaffID                      int        `gorm:"column:staff_id"`
	LoginName                    string     `gorm:"column:login_name"`
	ChineseName                  string     `gorm:"column:chinese_name"`
	DeptID                       int        `gorm:"column:dept_id"`
	DeptName                     string     `gorm:"column:dept_name"`
	PlatformRole                 string     `gorm:"column:platform_role"`
	DisabledAt                   *time.Time `gorm:"column:disabled_at"`
	DisabledBy                   string     `gorm:"column:disabled_by"`
	GitToken                     *string    `gorm:"column:git_token"`
	GitSSHKeyConfigured          bool       `gorm:"column:git_ssh_key_configured"`
	GitHTTPCredentialsConfigured bool       `gorm:"column:git_http_credentials_configured"`
	GitHubCredentialConfigured   bool       `gorm:"column:github_credential_configured"`
	GongfengRefreshToken         *string    `gorm:"column:gongfeng_refresh_token"`
	GongfengTokenExpiresAt       *time.Time `gorm:"column:gongfeng_token_expires_at"`
	CodeBuddyAPIKey              *string    `gorm:"column:codebuddy_api_key"`
	CodeBuddyBaseURL             *string    `gorm:"column:codebuddy_base_url"`
	CodeBuddyInternetEnvironment string     `gorm:"column:codebuddy_internet_environment"`
	CodeBuddyModels              *string    `gorm:"column:codebuddy_models"`
	CodexAPIKey                  *string    `gorm:"column:codex_api_key"`
	CodexBaseURL                 *string    `gorm:"column:codex_base_url"`
	CodexModels                  *string    `gorm:"column:codex_models"`
	ClaudeCodeAPIKey             *string    `gorm:"column:claude_code_api_key"`
	ClaudeCodeBaseURL            *string    `gorm:"column:claude_code_base_url"`
	ClaudeCodeModels             *string    `gorm:"column:claude_code_models"`
	AgentCLICredentials          *string    `gorm:"column:agent_cli_credentials"`
	AssistantDefaults            *string    `gorm:"column:assistant_defaults"`
	Created                      *time.Time `gorm:"column:created_at"`
	Updated                      *time.Time `gorm:"column:updated_at"`
}

const userSelectColumns = `u.id, u.staff_id, u.login_name, u.chinese_name, u.dept_id, u.dept_name,
	COALESCE(u.platform_role, '') AS platform_role, u.disabled_at, COALESCE(u.disabled_by, '') AS disabled_by,
	c.git_token, EXISTS (SELECT 1 FROM user_git_ssh_keys k WHERE k.user_id = u.id) AS git_ssh_key_configured,
	EXISTS (SELECT 1 FROM user_git_http_credentials h WHERE h.user_id = u.id) AS git_http_credentials_configured,
	EXISTS (SELECT 1 FROM user_git_http_credentials h WHERE h.user_id = u.id AND h.host = 'github.com') AS github_credential_configured,
	c.gongfeng_refresh_token, c.gongfeng_token_expires_at, c.codebuddy_api_key, c.codebuddy_base_url,
	COALESCE(c.codebuddy_internet_environment, '') AS codebuddy_internet_environment, c.codebuddy_models,
	c.codex_api_key, c.codex_base_url, c.codex_models, c.claude_code_api_key, c.claude_code_base_url, c.claude_code_models,
	c.agent_cli_credentials, c.assistant_defaults,
	u.created_at, u.updated_at`

func (r userWithConfig) toDomain() domain.User {
	u := domain.User{
		ID: r.ID, StaffID: r.StaffID, LoginName: r.LoginName, ChineseName: r.ChineseName,
		DeptID: r.DeptID, DeptName: r.DeptName, PlatformRole: r.PlatformRole,
		DisabledAt: r.DisabledAt, DisabledBy: r.DisabledBy,
		CodeBuddyInternetEnvironment: r.CodeBuddyInternetEnvironment,
		CodeBuddyModels:              decodeCLIModels(r.CodeBuddyModels),
		GitSSHKeyConfigured:          r.GitSSHKeyConfigured,
		GitHTTPCredentialsConfigured: r.GitHTTPCredentialsConfigured,
		GitHubCredentialConfigured:   r.GitHubCredentialConfigured,
	}
	if r.GitToken != nil {
		u.GitToken = *r.GitToken
	}
	if r.GongfengRefreshToken != nil {
		u.GongfengRefreshToken = *r.GongfengRefreshToken
	}
	if r.GongfengTokenExpiresAt != nil {
		u.GongfengTokenExpiresAt = *r.GongfengTokenExpiresAt
	}
	if r.CodeBuddyAPIKey != nil {
		u.CodeBuddyAPIKey = *r.CodeBuddyAPIKey
	}
	if r.CodeBuddyBaseURL != nil {
		u.CodeBuddyBaseURL = *r.CodeBuddyBaseURL
	}
	if r.CodexAPIKey != nil {
		u.CodexAPIKey = *r.CodexAPIKey
	}
	if r.CodexBaseURL != nil {
		u.CodexBaseURL = *r.CodexBaseURL
	}
	u.CodexModels = decodeCLIModels(r.CodexModels)
	if r.ClaudeCodeAPIKey != nil {
		u.ClaudeCodeAPIKey = *r.ClaudeCodeAPIKey
	}
	if r.ClaudeCodeBaseURL != nil {
		u.ClaudeCodeBaseURL = *r.ClaudeCodeBaseURL
	}
	u.ClaudeCodeModels = decodeCLIModels(r.ClaudeCodeModels)
	if r.AgentCLICredentials != nil {
		u.AgentCLIConnections = decodeAgentCLIConnections(*r.AgentCLICredentials)
		u.AgentCLICredentials = DefaultAgentCLICredentials(u.AgentCLIConnections)
	}
	if r.AssistantDefaults != nil {
		_ = json.Unmarshal([]byte(*r.AssistantDefaults), &u.AssistantDefaults)
	}
	if r.Created != nil {
		u.CreatedAt = *r.Created
	}
	if r.Updated != nil {
		u.UpdatedAt = *r.Updated
	}
	if _, managed := managedGitHTTPCredential(u); managed {
		u.GitHTTPCredentialsConfigured = true
	}
	return u
}

func (r *UsersRepo) userQuery(where string, args ...any) (domain.User, bool) {
	var row userWithConfig
	q := r.DB.Raw(`SELECT `+userSelectColumns+` FROM users u LEFT JOIN user_configs c ON c.user_id=u.id WHERE `+where, args...)
	if err := q.Scan(&row).Error; err != nil || row.ID == 0 {
		return domain.User{}, false
	}
	return row.toDomain(), true
}

func (r *UsersRepo) Users() []domain.User {
	var rows []userWithConfig
	if err := r.DB.Raw(`SELECT ` + userSelectColumns + ` FROM users u LEFT JOIN user_configs c ON c.user_id=u.id ORDER BY u.login_name ASC`).Scan(&rows).Error; err != nil {
		return []domain.User{}
	}
	out := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LoginName < out[j].LoginName })
	return out
}

func (r *UsersRepo) User(id int64) (domain.User, bool) {
	if id <= 0 {
		return domain.User{}, false
	}
	return r.userQuery("u.id=?", id)
}

func (r *UsersRepo) UserByLoginName(loginName string) (domain.User, bool) {
	if r.isMySQL() {
		// MySQL collation is already case-insensitive and keeps index usage.
		return r.userQuery("u.login_name=?", loginName)
	}
	return r.userQuery("LOWER(u.login_name) = LOWER(?)", loginName)
}

func (r *UsersRepo) UserByStaffID(staffID int) (domain.User, bool) {
	return r.userQuery("u.staff_id=?", staffID)
}

func (r *UsersRepo) PutUser(v domain.User) error {
	if v.LoginName == "" && v.StaffID == 0 && v.ID == 0 {
		return errors.New("user loginName, staffId, or ID is required")
	}
	now := time.Now().UTC()
	var old domain.User
	var ok bool
	if v.ID > 0 {
		old, ok = r.User(v.ID)
	} else if v.LoginName != "" {
		old, ok = r.UserByLoginName(v.LoginName)
	}
	if ok {
		if v.ID == 0 {
			v.ID = old.ID
		}
		v.CreatedAt = old.CreatedAt
		// Authentication refreshes identity fields only. Credentials are managed
		// through UpdateUserCredentials and must survive every login refresh.
		v.GitToken = old.GitToken
		v.GongfengRefreshToken = old.GongfengRefreshToken
		v.GongfengTokenExpiresAt = old.GongfengTokenExpiresAt
		v.CodexAPIKey, v.CodexBaseURL, v.CodexModels = old.CodexAPIKey, old.CodexBaseURL, old.CodexModels
		v.ClaudeCodeAPIKey, v.ClaudeCodeBaseURL, v.ClaudeCodeModels = old.ClaudeCodeAPIKey, old.ClaudeCodeBaseURL, old.ClaudeCodeModels
		v.CodeBuddyAPIKey = old.CodeBuddyAPIKey
		v.CodeBuddyBaseURL = old.CodeBuddyBaseURL
		v.CodeBuddyInternetEnvironment = old.CodeBuddyInternetEnvironment
		v.CodeBuddyModels = old.CodeBuddyModels
		v.AgentCLICredentials = old.AgentCLICredentials
		v.AgentCLIConnections = old.AgentCLIConnections
		if strings.TrimSpace(v.PlatformRole) == "" {
			v.PlatformRole = old.PlatformRole
		}
	} else {
		v.CreatedAt = now
	}
	if IsAllowlistedPlatformAdmin(v.LoginName) {
		v.PlatformRole = domain.PlatformRoleAdmin
	}
	v.UpdatedAt = now
	saved, err := r.writeUser(v)
	if err != nil {
		return err
	}
	if !ok && userHasConfig(saved) {
		if err := r.writeUserConfig(saved); err != nil {
			return err
		}
	}
	return nil
}

func (r *UsersRepo) writeUser(v domain.User) (domain.User, error) {
	if v.ID > 0 {
		err := upsert(r.DB, "users", map[string]any{
			"id": v.ID, "staff_id": v.StaffID, "login_name": v.LoginName, "chinese_name": v.ChineseName,
			"dept_id": v.DeptID, "dept_name": v.DeptName, "platform_role": v.PlatformRole,
			"created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
		})
		return v, err
	}
	inserted, err := insertIgnore(r.DB, "users", map[string]any{
		"staff_id": v.StaffID, "login_name": v.LoginName, "chinese_name": v.ChineseName,
		"dept_id": v.DeptID, "dept_name": v.DeptName, "platform_role": v.PlatformRole,
		"created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	})
	if err != nil {
		return domain.User{}, err
	}
	if !inserted {
		// The unique login already exists: adopt that row and refresh it.
		var existing userRow
		if err := r.DB.Where("login_name = ?", v.LoginName).Take(&existing).Error; err != nil {
			return domain.User{}, err
		}
		if err := r.DB.Model(&userRow{}).Where("id = ?", existing.ID).Updates(map[string]any{
			"staff_id": v.StaffID, "chinese_name": v.ChineseName, "dept_id": v.DeptID,
			"dept_name": v.DeptName, "platform_role": v.PlatformRole, "updated_at": timePtr(v.UpdatedAt),
		}).Error; err != nil {
			return domain.User{}, err
		}
		v.ID = existing.ID
		return v, nil
	}
	var row userRow
	if err := r.DB.Where("login_name = ?", v.LoginName).Take(&row).Error; err != nil {
		return domain.User{}, err
	}
	v.ID = row.ID
	return v, nil
}

func userHasConfig(user domain.User) bool {
	return user.GitToken != "" ||
		user.GongfengRefreshToken != "" ||
		user.CodeBuddyAPIKey != "" ||
		user.CodeBuddyBaseURL != "" ||
		user.CodeBuddyInternetEnvironment != "" ||
		len(user.CodeBuddyModels) > 0 ||
		user.CodexAPIKey != "" ||
		user.CodexBaseURL != "" ||
		len(user.CodexModels) > 0 ||
		user.ClaudeCodeAPIKey != "" ||
		user.ClaudeCodeBaseURL != "" ||
		len(user.ClaudeCodeModels) > 0 ||
		len(user.AgentCLICredentials) > 0
}

type UserCredentialUpdate struct {
	AssistantDefaults            *domain.AssistantDefaults `json:"assistantDefaults"`
	CodeBuddyAPIKey              string                    `json:"codeBuddyApiKey"`
	CodeBuddyAPIKeyClear         bool                      `json:"codeBuddyApiKeyClear"`
	CodeBuddyBaseURL             *string                   `json:"codeBuddyBaseUrl"`
	CodeBuddyInternetEnvironment *string                   `json:"codeBuddyInternetEnvironment"`
	CodeBuddyModels              *[]domain.CLIModel        `json:"codeBuddyModels"`
	CodexAPIKey                  string                    `json:"codexApiKey"`
	CodexAPIKeyClear             bool                      `json:"codexApiKeyClear"`
	CodexBaseURL                 *string                   `json:"codexBaseUrl"`
	CodexModels                  *[]domain.CLIModel        `json:"codexModels"`
	ClaudeCodeAPIKey             string                    `json:"claudeCodeApiKey"`
	ClaudeCodeAPIKeyClear        bool                      `json:"claudeCodeApiKeyClear"`
	ClaudeCodeAuthMode           string                    `json:"claudeCodeAuthMode"`
	ClaudeCodeBaseURL            *string                   `json:"claudeCodeBaseUrl"`
	ClaudeCodeModels             *[]domain.CLIModel        `json:"claudeCodeModels"`
	// AgentCLICredentials updates the agent CLIs by kind; absent fields keep
	// the stored value. CodeBuddy, Codex and Claude Code stay on their own columns.
	AgentCLICredentials map[string]AgentCLICredentialUpdate `json:"agentCliCredentials"`
	// AgentCLIConnections replaces one CLI's connection list; absent kinds keep
	// the stored list. An entry without an id adds a connection, an entry left
	// out of a kind's list deletes that connection.
	AgentCLIConnections map[string][]AgentCLIConnectionUpdate `json:"agentCliConnections"`
}

// AgentCLIConnectionUpdate is one connection as the editor submits it. An empty
// apiKey keeps the stored key of the same id, so the browser never has to hold
// a key it only wants to rename.
type AgentCLIConnectionUpdate struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Default     bool               `json:"default"`
	APIKey      string             `json:"apiKey"`
	APIKeyClear bool               `json:"apiKeyClear"`
	BaseURL     *string            `json:"baseUrl"`
	Protocol    *string            `json:"protocol"`
	Models      *[]domain.CLIModel `json:"models"`
}

type AgentCLICredentialUpdate struct {
	APIKey      string             `json:"apiKey"`
	APIKeyClear bool               `json:"apiKeyClear"`
	BaseURL     *string            `json:"baseUrl"`
	Protocol    *string            `json:"protocol"`
	Models      *[]domain.CLIModel `json:"models"`
	// DiscoveredForKey prevents a refresh for an old key from replacing the
	// new key's models.
	DiscoveredForKey string `json:"-"`
}

func (r *UsersRepo) UpdateUserCredentials(id int64, update UserCredentialUpdate) (domain.User, error) {
	var user domain.User
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		// Serialize edits and CLI discovery for this user even when they
		// arrive at different server instances or before a config row exists.
		var owner userRow
		if err := r.locking(tx.Select("id")).Where("id = ?", id).Take(&owner).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("user not found")
			}
			return err
		}
		credentials := &UsersRepo{deps: &deps{DB: tx}}
		var err error
		user, err = credentials.updateUserCredentials(id, update)
		return err
	})
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

// clearConnectionReferences drops the name of every connection a save deletes.
// The name is the identity, so a record that keeps it points at something that
// no longer exists and stops at the next message or run. Clearing the name puts
// that record back on the CLI's default connection, which is the state the
// editors already render when a choice is gone, and the save reports what moved.
func (r *UsersRepo) clearConnectionReferences(userID int64, before, after map[string][]domain.AgentCLIConnection, renamed []connectionRename) ([]string, error) {
	dropped := droppedConnections(before, after)
	if len(dropped) == 0 {
		return nil, nil
	}
	// A rename moved its references already, so only a real delete clears.
	renamedKeys := make(map[string]bool, len(renamed))
	for _, rename := range renamed {
		renamedKeys[rename.kind+"/"+rename.from] = true
	}
	type clearedConnection struct {
		kind, id, name                   string
		sessions, jobs, studio, machines int
	}
	var targets []clearedConnection
	index := make(map[string]int, len(dropped)*2)
	for _, conn := range dropped {
		if renamedKeys[conn.kind+"/"+conn.id] {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(conn.kind))
		targets = append(targets, clearedConnection{kind: kind, id: conn.id, name: conn.name})
		at := len(targets) - 1
		if id := strings.TrimSpace(conn.id); id != "" {
			index[kind+"/"+id] = at
		}
		if name := strings.TrimSpace(conn.name); name != "" {
			index[kind+"/"+name] = at
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	// Older records name a connection by its stored id, newer ones by its name.
	lookup := func(kind, stored string) int {
		stored = strings.TrimSpace(stored)
		if stored == "" {
			return -1
		}
		if at, ok := index[strings.ToLower(strings.TrimSpace(kind))+"/"+stored]; ok {
			return at
		}
		return -1
	}
	var sessions []connectionPayloadRow
	if err := r.DB.Table("assistant_sessions").Select("id, payload").
		Where("user_id = ?", userID).Find(&sessions).Error; err != nil {
		return nil, err
	}
	for _, row := range sessions {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		at := lookup(fields.text("executor"), fields.text("connection"))
		if at < 0 {
			continue
		}
		fields.set("connection", "")
		if err := r.writeConnectionPayload("assistant_sessions", row.ID, fields); err != nil {
			return nil, err
		}
		targets[at].sessions++
	}
	var tasks []connectionPayloadRow
	if err := r.DB.Table("assistant_tasks").Select("id, payload").
		Where("user_id = ?", userID).Find(&tasks).Error; err != nil {
		return nil, err
	}
	for _, row := range tasks {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		at := lookup(modelCLI(fields.text("model")), fields.text("connection"))
		if at < 0 {
			continue
		}
		fields.set("connection", "")
		if err := r.writeConnectionPayload("assistant_tasks", row.ID, fields); err != nil {
			return nil, err
		}
		targets[at].jobs++
	}
	// Studio jobs belong to a project, so the payload names the user they run as.
	var studio []connectionPayloadRow
	if err := r.DB.Table("schedule_jobs").Select("id, payload").Find(&studio).Error; err != nil {
		return nil, err
	}
	for _, row := range studio {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		if owner, runAs := fields.number("ownerUserId"), fields.number("runAsUserId"); owner != userID && runAs != userID {
			continue
		}
		at := lookup(modelCLI(fields.text("assistantModel")), fields.text("assistantConnection"))
		if at < 0 {
			continue
		}
		fields.set("assistantConnection", "")
		if err := r.writeConnectionPayload("schedule_jobs", row.ID, fields); err != nil {
			return nil, err
		}
		targets[at].studio++
	}
	var runners []runnerRow
	if err := r.DB.Where("owner_user_id = ?", userID).Find(&runners).Error; err != nil {
		return nil, err
	}
	for _, row := range runners {
		var runtimes []domain.RunnerRuntime
		if json.Unmarshal(row.Runtimes, &runtimes) != nil {
			continue
		}
		changed := false
		for i := range runtimes {
			// A machine on account login does not read the user's key at all.
			if runtimes[i].AuthMode == "local" {
				continue
			}
			at := lookup(runtimes[i].Provider, runtimes[i].ConnectionID)
			if at < 0 {
				continue
			}
			runtimes[i].ConnectionID = ""
			targets[at].machines++
			changed = true
		}
		if !changed {
			continue
		}
		raw, err := json.Marshal(runtimes)
		if err != nil {
			return nil, err
		}
		if err := r.DB.Model(&runnerRow{}).Where("id = ?", row.ID).Update("runtimes", string(raw)).Error; err != nil {
			return nil, err
		}
	}
	// Roles keep only the name and belong to a project, so the delete above
	// leaves them alone on purpose: the same name resolves to whoever runs the
	// step, and another member may own a connection by that name. The author
	// still needs to know which of their own roles just started pointing at
	// nothing, so the save names them.
	roleRefs, err := r.rolesNamingConnections(userID, connectionsNamedBy(dropped, renamedKeys))
	if err != nil {
		return nil, err
	}
	var warnings []string
	for _, target := range targets {
		var parts []string
		if target.machines > 0 {
			parts = append(parts, fmt.Sprintf("%d 台执行机器", target.machines))
		}
		if target.jobs > 0 {
			parts = append(parts, fmt.Sprintf("%d 个定时任务", target.jobs))
		}
		if target.studio > 0 {
			parts = append(parts, fmt.Sprintf("%d 个 Studio 定时任务", target.studio))
		}
		if target.sessions > 0 {
			parts = append(parts, fmt.Sprintf("%d 个对话", target.sessions))
		}
		if len(parts) == 0 {
			continue
		}
		name := target.name
		if name == "" {
			name = target.id
		}
		warnings = append(warnings, fmt.Sprintf("连接「%s」已删除，%s改回默认连接", name, strings.Join(parts, "、")))
	}
	// A role did not change back to the default: it still names the connection
	// that is gone, which is why the run reads differently from the records
	// above.
	for _, target := range targets {
		roles := roleRefs[connectionKey(target.kind, target.name)]
		if len(roles) == 0 {
			continue
		}
		name := target.name
		if name == "" {
			name = target.id
		}
		warnings = append(warnings, fmt.Sprintf("连接「%s」已删除，%d 个角色仍选着它（%s），跑之前要重新选模型",
			name, len(roles), strings.Join(roles, "、")))
	}
	return warnings, nil
}

// connectionsNamedBy indexes the connections a save deletes by CLI plus name,
// skipping the ones a rename already moved.
func connectionsNamedBy(dropped []droppedConnection, renamedKeys map[string]bool) map[string]string {
	out := make(map[string]string, len(dropped))
	for _, conn := range dropped {
		if renamedKeys[conn.kind+"/"+conn.id] {
			continue
		}
		name := strings.TrimSpace(conn.name)
		if name == "" {
			continue
		}
		out[connectionKey(conn.kind, name)] = name
	}
	return out
}

// rolesNamingConnections lists the roles that still name one of the deleted
// connections, limited to projects this user can write: a role in a project
// they only read is not theirs to fix, and naming it would only confuse.
func (r *UsersRepo) rolesNamingConnections(userID int64, named map[string]string) (map[string][]string, error) {
	if len(named) == 0 {
		return nil, nil
	}
	var rows []connectionPayloadRow
	if err := r.DB.Table("agents").Select("id, payload").Find(&rows).Error; err != nil {
		return nil, err
	}
	projects := &ProjectsRepo{deps: r.deps}
	writable := make(map[string]bool, 4)
	out := make(map[string][]string, len(named))
	for _, row := range rows {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		connection := fields.text("connection")
		if connection == "" {
			continue
		}
		key := connectionKey(fields.text("executorId"), connection)
		if _, ok := named[key]; !ok {
			continue
		}
		projectID := fields.text("projectId")
		allowed, seen := writable[projectID]
		if !seen {
			project, err := projects.projectWithMembersInTx(r.DB, projectID)
			allowed = err == nil && writableRunnerProject(project, projectID, userID)
			writable[projectID] = allowed
		}
		if !allowed {
			continue
		}
		name := fields.text("name")
		if name == "" {
			name = row.ID
		}
		out[key] = append(out[key], name)
	}
	return out, nil
}

// rolesNamingRenamedConnections reports the roles that still name the old name
// after a rename. A rename leaves them alone for the same reason a delete does:
// the name resolves against whoever runs the step, and another member may own a
// connection by the old name. Without the report the author only finds out when
// the run starts.
func (r *UsersRepo) rolesNamingRenamedConnections(userID int64, renames []connectionRename) ([]string, error) {
	if len(renames) == 0 {
		return nil, nil
	}
	named := make(map[string]string, len(renames))
	for _, rename := range renames {
		from := strings.TrimSpace(rename.from)
		if from == "" {
			continue
		}
		named[connectionKey(rename.kind, from)] = from
	}
	refs, err := r.rolesNamingConnections(userID, named)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, rename := range renames {
		from := strings.TrimSpace(rename.from)
		if from == "" {
			continue
		}
		roles := refs[connectionKey(rename.kind, from)]
		if len(roles) == 0 {
			continue
		}
		out = append(out, fmt.Sprintf("连接「%s」已改名为「%s」，%d 个角色仍选着旧名（%s），跑之前要重新选模型",
			from, rename.to, len(roles), strings.Join(roles, "、")))
	}
	return out, nil
}

// renameRunnerConnections moves the machines that pointed at a renamed
// connection onto its new name. Only the user's own machines are read: a stored
// name refers to that user's connection list.
func (r *UsersRepo) renameRunnerConnections(userID int64, renames []connectionRename) error {
	if len(renames) == 0 {
		return nil
	}
	moved := make(map[string]string, len(renames))
	for _, rename := range renames {
		moved[strings.ToLower(rename.kind)+"/"+rename.from] = rename.to
	}
	var rows []runnerRow
	if err := r.DB.Where("owner_user_id = ?", userID).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		var runtimes []domain.RunnerRuntime
		if json.Unmarshal(row.Runtimes, &runtimes) != nil {
			continue
		}
		changed := false
		for i := range runtimes {
			key := strings.ToLower(strings.TrimSpace(runtimes[i].Provider)) + "/" + strings.TrimSpace(runtimes[i].ConnectionID)
			if to, ok := moved[key]; ok {
				runtimes[i].ConnectionID = to
				changed = true
			}
		}
		if !changed {
			continue
		}
		raw, err := json.Marshal(runtimes)
		if err != nil {
			return err
		}
		if err := r.DB.Model(&runnerRow{}).Where("id = ?", row.ID).Update("runtimes", string(raw)).Error; err != nil {
			return err
		}
	}
	return nil
}

// renameConnectionReferences moves every stored name that a rename invalidates.
// The name is the identity, so a rename that only rewrote the credential list
// would turn each conversation, scheduled task and Studio job into one naming a
// connection that no longer exists: they would fail instead of running on the
// credentials they already had.
func (r *UsersRepo) renameConnectionReferences(userID int64, renames []connectionRename) error {
	if len(renames) == 0 {
		return nil
	}
	moved := make(map[string]connectionRename, len(renames))
	for _, rename := range renames {
		moved[connectionKey(rename.kind, rename.from)] = rename
	}
	// Conversations save the CLI next to the connection, so both are in the row.
	var sessions []connectionPayloadRow
	if err := r.DB.Table("assistant_sessions").Select("id, payload").
		Where("user_id = ?", userID).Find(&sessions).Error; err != nil {
		return err
	}
	for _, row := range sessions {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		rename, ok := moved[connectionKey(fields.text("executor"), fields.text("connection"))]
		if !ok {
			continue
		}
		fields.set("connection", rename.to)
		if err := r.writeConnectionPayload("assistant_sessions", row.ID, fields); err != nil {
			return err
		}
	}
	// A scheduled task saves the model, and its prefix names the CLI.
	var tasks []connectionPayloadRow
	if err := r.DB.Table("assistant_tasks").Select("id, payload").
		Where("user_id = ?", userID).Find(&tasks).Error; err != nil {
		return err
	}
	for _, row := range tasks {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		rename, ok := moved[connectionKey(modelCLI(fields.text("model")), fields.text("connection"))]
		if !ok {
			continue
		}
		fields.set("connection", rename.to)
		if err := r.writeConnectionPayload("assistant_tasks", row.ID, fields); err != nil {
			return err
		}
	}
	// A Studio job belongs to a project, so the user is read from its payload.
	var jobs []connectionPayloadRow
	if err := r.DB.Table("schedule_jobs").Select("id, payload").Find(&jobs).Error; err != nil {
		return err
	}
	for _, row := range jobs {
		fields, err := readConnectionPayload(row.Payload)
		if err != nil {
			continue
		}
		if owner, runAs := fields.number("ownerUserId"), fields.number("runAsUserId"); owner != userID && runAs != userID {
			continue
		}
		rename, ok := moved[connectionKey(modelCLI(fields.text("assistantModel")), fields.text("assistantConnection"))]
		if !ok {
			continue
		}
		fields.set("assistantConnection", rename.to)
		if err := r.writeConnectionPayload("schedule_jobs", row.ID, fields); err != nil {
			return err
		}
	}
	return nil
}

// connectionKey pairs a CLI with a connection name, because names are unique per
// CLI and two CLIs may both call a connection 备份 Key.
func connectionKey(kind, name string) string {
	return strings.ToLower(strings.TrimSpace(kind)) + "/" + strings.TrimSpace(name)
}

// modelCLI reads the CLI a saved model names, which is the part before the colon
// of an `opencode:mock-model` id.
func modelCLI(model string) string {
	if index := strings.Index(model, ":"); index > 0 {
		return model[:index]
	}
	return ""
}

type connectionPayloadRow struct {
	ID      string `gorm:"column:id"`
	Payload []byte `gorm:"column:payload"`
}

// connectionPayload keeps every saved field as its original bytes: a rename
// touches one name and must not reformat the rest of a conversation.
type connectionPayload map[string]json.RawMessage

func readConnectionPayload(payload []byte) (connectionPayload, error) {
	if len(payload) == 0 {
		return connectionPayload{}, nil
	}
	fields := connectionPayload{}
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil, err
	}
	return fields, nil
}

func (f connectionPayload) text(key string) string {
	var value string
	if raw, ok := f[key]; ok {
		_ = json.Unmarshal(raw, &value)
	}
	return strings.TrimSpace(value)
}

func (f connectionPayload) number(key string) int64 {
	var value int64
	if raw, ok := f[key]; ok {
		_ = json.Unmarshal(raw, &value)
	}
	return value
}

func (f connectionPayload) set(key, value string) {
	f[key] = json.RawMessage(strconv.Quote(value))
}

func (r *UsersRepo) writeConnectionPayload(table, id string, fields connectionPayload) error {
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return r.DB.Table(table).Where("id = ?", id).Update("payload", string(raw)).Error
}

func (r *UsersRepo) updateUserCredentials(id int64, update UserCredentialUpdate) (domain.User, error) {
	user, ok := r.User(id)
	if !ok {
		return domain.User{}, errors.New("user not found")
	}
	previousDefaults := user.AssistantDefaults
	if user.AssistantDefaults.Executor == "" {
		user.AssistantDefaults.Executor = firstAssistantExecutor(user)
	}
	if update.CodeBuddyAPIKeyClear {
		user.CodeBuddyAPIKey = ""
		user.CodeBuddyBaseURL = ""
	} else if value := strings.TrimSpace(update.CodeBuddyAPIKey); value != "" {
		user.CodeBuddyAPIKey = value
	}
	if update.CodeBuddyBaseURL != nil && !update.CodeBuddyAPIKeyClear {
		user.CodeBuddyBaseURL = strings.TrimSpace(*update.CodeBuddyBaseURL)
	}
	if update.CodeBuddyInternetEnvironment != nil {
		environment := strings.TrimSpace(*update.CodeBuddyInternetEnvironment)
		endpointTypeChanged := domain.CodeBuddyUsesEnterpriseEndpoint(user.CodeBuddyInternetEnvironment) != domain.CodeBuddyUsesEnterpriseEndpoint(environment)
		if update.CodeBuddyBaseURL == nil && endpointTypeChanged {
			// The stored URL belongs to its original endpoint type.
			user.CodeBuddyBaseURL = ""
		}
		user.CodeBuddyInternetEnvironment = environment
	}
	if domain.CodeBuddyUsesEnterpriseEndpoint(user.CodeBuddyInternetEnvironment) {
		if update.CodeBuddyAPIKeyClear {
			user.CodeBuddyInternetEnvironment = ""
		} else if user.CodeBuddyBaseURL == "" && (update.CodeBuddyInternetEnvironment != nil || update.CodeBuddyBaseURL != nil || strings.TrimSpace(update.CodeBuddyAPIKey) != "") {
			return domain.User{}, domain.ErrCodeBuddyEnterpriseEndpointRequired
		}
	}
	if update.CodeBuddyModels != nil {
		models, err := normalizeCLIModels(*update.CodeBuddyModels)
		if err != nil {
			return domain.User{}, err
		}
		user.CodeBuddyModels = models
	}
	if update.CodexAPIKeyClear {
		user.CodexAPIKey = ""
	} else if value := strings.TrimSpace(update.CodexAPIKey); value != "" {
		user.CodexAPIKey = value
	}
	if update.ClaudeCodeAPIKeyClear {
		user.ClaudeCodeAPIKey = ""
	} else if value := strings.TrimSpace(update.ClaudeCodeAPIKey); value != "" || update.ClaudeCodeAuthMode != "" {
		if value == "" {
			value = user.ClaudeCodeAPIKey
		}
		credential, err := domain.NormalizeClaudeCodeCredential(value, update.ClaudeCodeAuthMode)
		if err != nil {
			return domain.User{}, err
		}
		user.ClaudeCodeAPIKey = credential
	}
	if update.CodexBaseURL != nil {
		user.CodexBaseURL = strings.TrimSpace(*update.CodexBaseURL)
	}
	if update.ClaudeCodeBaseURL != nil {
		user.ClaudeCodeBaseURL = strings.TrimSpace(*update.ClaudeCodeBaseURL)
	}
	if update.CodexModels != nil {
		models, err := normalizeCLIModels(*update.CodexModels)
		if err != nil {
			return domain.User{}, err
		}
		user.CodexModels = models
	}
	if update.ClaudeCodeModels != nil {
		models, err := normalizeCLIModels(*update.ClaudeCodeModels)
		if err != nil {
			return domain.User{}, err
		}
		user.ClaudeCodeModels = models
	}
	beforeConns := user.AgentCLIConnections
	renames, err := applyAgentCLIConnectionSets(&user, update.AgentCLIConnections)
	if err != nil {
		return domain.User{}, err
	}
	// A renamed connection keeps its key but changes its identity, so the
	// machines that named it follow before the delete check runs.
	if err := r.renameRunnerConnections(id, renames); err != nil {
		return domain.User{}, err
	}
	if err := r.renameConnectionReferences(id, renames); err != nil {
		return domain.User{}, err
	}
	if err := applyAgentCLICredentialUpdates(&user, update.AgentCLICredentials); err != nil {
		return domain.User{}, err
	}
	// Both the connection editor and the older whole-credential delete end here,
	// so the check runs on the lists as they were written.
	warnings, err := r.clearConnectionReferences(id, beforeConns, user.AgentCLIConnections, renames)
	if err != nil {
		return domain.User{}, err
	}
	renamedRoles, err := r.rolesNamingRenamedConnections(id, renames)
	if err != nil {
		return domain.User{}, err
	}
	warnings = append(warnings, renamedRoles...)
	if update.AssistantDefaults != nil {
		if !user.HasExecutorCredential(update.AssistantDefaults.Executor) {
			return domain.User{}, ErrAssistantDefaultExecutorUnavailable
		}
		user.AssistantDefaults = *update.AssistantDefaults
	} else if !user.HasExecutorCredential(user.AssistantDefaults.Executor) {
		user.AssistantDefaults.Executor = firstAssistantExecutor(user)
		user.AssistantDefaults.Model = ""
		user.AssistantDefaults.Effort = ""
	}
	user.UpdatedAt = time.Now().UTC()
	if err := r.writeUserConfig(user); err != nil {
		return domain.User{}, err
	}
	if user.AssistantDefaults != previousDefaults {
		value, err := json.Marshal(user.AssistantDefaults)
		if err != nil {
			return domain.User{}, err
		}
		if err := r.DB.Model(&userConfigRow{}).Where("user_id = ?", id).Update("assistant_defaults", string(value)).Error; err != nil {
			return domain.User{}, err
		}
	}
	// Response-only: what the save left the conversations pointing at. There is
	// no user_configs column for it, so writing the user drops it.
	user.ConnectionWarnings = warnings
	return user, nil
}

// SaveGongfengOAuth stores an OAuth access token in the git credential slot
// and keeps the refresh token so a later use can renew it.
func (r *UsersRepo) SaveGongfengOAuth(id int64, accessToken, refreshToken string, expiresAt time.Time) (domain.User, error) {
	user, ok := r.User(id)
	if !ok {
		return domain.User{}, errors.New("user not found")
	}
	user.GitToken = strings.TrimSpace(accessToken)
	user.GongfengRefreshToken = strings.TrimSpace(refreshToken)
	user.GongfengTokenExpiresAt = expiresAt.UTC()
	user.UpdatedAt = time.Now().UTC()
	if err := r.writeUserConfig(user); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r *UsersRepo) writeUserConfig(v domain.User) error {
	values := map[string]any{
		"user_id":                v.ID,
		"git_token":              nullableString(v.GitToken),
		"gongfeng_refresh_token": nullableString(v.GongfengRefreshToken), "gongfeng_token_expires_at": timePtr(v.GongfengTokenExpiresAt),
		"codebuddy_api_key":              nullableString(v.CodeBuddyAPIKey),
		"codebuddy_base_url":             nullableString(v.CodeBuddyBaseURL),
		"codebuddy_internet_environment": v.CodeBuddyInternetEnvironment,
		"codebuddy_models":               encodeCLIModels(v.CodeBuddyModels),
		"codex_api_key":                  nullableString(v.CodexAPIKey), "codex_base_url": nullableString(v.CodexBaseURL), "codex_models": encodeCLIModels(v.CodexModels),
		"claude_code_api_key": nullableString(v.ClaudeCodeAPIKey), "claude_code_base_url": nullableString(v.ClaudeCodeBaseURL), "claude_code_models": encodeCLIModels(v.ClaudeCodeModels),
		"agent_cli_credentials": encodeAgentCLIConnections(v.AgentCLIConnections, v.AgentCLICredentials),
		"created_at":            timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	}
	return upsert(r.DB, "user_configs", values)
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func applyAgentCLICredentialUpdates(user *domain.User, updates map[string]AgentCLICredentialUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	conns := connectionsFromCredentials(user.AgentCLICredentials)
	if len(user.AgentCLIConnections) > 0 {
		conns = make(map[string][]domain.AgentCLIConnection, len(user.AgentCLIConnections))
		for kind, list := range user.AgentCLIConnections {
			conns[kind] = append([]domain.AgentCLIConnection(nil), list...)
		}
	}
	if conns == nil {
		conns = map[string][]domain.AgentCLIConnection{}
	}
	for kind, update := range updates {
		kind = strings.TrimSpace(kind)
		if !domain.IsAgentCLIKind(kind) {
			return fmt.Errorf("不支持的 CLI：%s", kind)
		}
		// This update shape predates multiple connections and edits the
		// default one; picking a specific connection comes with the
		// connection API.
		list := conns[kind]
		index := defaultConnectionIndex(list)
		if index < 0 {
			list = append(list, domain.AgentCLIConnection{Default: true})
			index = len(list) - 1
		}
		cred := list[index].Credential()
		previousKey := cred.APIKey
		if update.APIKeyClear {
			cred.APIKey = ""
		} else if value := strings.TrimSpace(update.APIKey); value != "" {
			cred.APIKey = value
		}
		// Cursor's catalog and effort variants belong to the key's plan.
		// A replacement key starts with its own list unless the edit also
		// supplies a catalog.
		if kind == "cursor" && cred.APIKey != previousKey && update.Models == nil {
			cred.Models = nil
			cred.ModelsCustomized = false
		}
		if update.BaseURL != nil {
			cred.BaseURL = strings.TrimSpace(*update.BaseURL)
		}
		if update.Protocol != nil {
			protocol := strings.TrimSpace(*update.Protocol)
			if protocol != "" && domain.NormalizeAgentCLIProtocol(kind, protocol) != protocol {
				return fmt.Errorf("%s 不支持协议 %s", kind, protocol)
			}
			cred.Protocol = protocol
		}
		if kind == "agy" && (update.BaseURL != nil || update.Protocol != nil) &&
			domain.NormalizeAgentCLIProtocol(kind, cred.Protocol) == domain.AgentCLIProtocolGemini {
			baseURL, err := domain.NormalizeAntigravityGeminiBaseURL(cred.BaseURL)
			if err != nil {
				return err
			}
			cred.BaseURL = baseURL
		}
		discovered := update.DiscoveredForKey != ""
		if update.Models != nil && (!discovered || (!cred.ModelsCustomized && cred.APIKey == update.DiscoveredForKey)) {
			models, err := normalizeCLIModels(*update.Models)
			if err != nil {
				return err
			}
			cred.Models = models
			if kind == "cursor" {
				cred.ModelsCustomized = !discovered && len(models) != 0
			}
		}
		if cred.APIKey == "" && cred.BaseURL == "" && cred.Protocol == "" && len(cred.Models) == 0 {
			list = append(list[:index], list[index+1:]...)
		} else {
			list[index].SetCredential(cred)
		}
		if len(list) == 0 {
			delete(conns, kind)
			continue
		}
		conns[kind] = list
	}
	if len(conns) == 0 {
		conns = nil
	}
	user.AgentCLIConnections = conns
	user.AgentCLICredentials = DefaultAgentCLICredentials(conns)
	return nil
}

const (
	// MaxCLIModels limits the number of entries in a saved CLI model catalog.
	MaxCLIModels        = 100
	maxCLIModelNameRune = 64
)

func decodeCLIModels(raw *string) []domain.CLIModel {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var models []domain.CLIModel
	if json.Unmarshal([]byte(*raw), &models) != nil {
		return nil
	}
	return models
}

func encodeCLIModels(models []domain.CLIModel) any {
	if len(models) == 0 {
		return nil
	}
	raw, err := json.Marshal(models)
	if err != nil {
		return nil
	}
	return string(raw)
}

func normalizeCLIModels(models []domain.CLIModel) ([]domain.CLIModel, error) {
	if len(models) > MaxCLIModels {
		return nil, fmt.Errorf("模型目录最多 %d 个", MaxCLIModels)
	}
	out := make([]domain.CLIModel, 0, len(models))
	seen := map[string]bool{}
	for _, model := range models {
		id, name := strings.TrimSpace(model.ID), strings.TrimSpace(model.Name)
		if err := domain.ValidateCLIModelID(id); err != nil {
			return nil, err
		}
		if seen[id] {
			return nil, fmt.Errorf("模型 ID %s 重复", id)
		}
		seen[id] = true
		if utf8.RuneCountInString(name) > maxCLIModelNameRune {
			return nil, fmt.Errorf("显示名称长度不能超过 %d 个字符", maxCLIModelNameRune)
		}
		for _, r := range name {
			if r < ' ' || r == 0x7f {
				return nil, errors.New("显示名称不能包含控制字符")
			}
		}
		if name == id {
			name = ""
		}
		if model.ContextWindow < 0 || model.ContextWindow > domain.MaxConfiguredContextWindow {
			return nil, fmt.Errorf("模型 %s 的上下文大小需在 1–%d Token 之间，或留空使用默认值", id, domain.MaxConfiguredContextWindow)
		}
		efforts, defaultEffort, err := normalizeCLIModelEfforts(model.Efforts, model.DefaultEffort)
		if err != nil {
			return nil, fmt.Errorf("模型 %s：%w", id, err)
		}
		reasoningEfforts, err := normalizeCLIReasoningEfforts(model.ReasoningEfforts)
		if err != nil {
			return nil, fmt.Errorf("模型 %s：%w", id, err)
		}
		discoveredEfforts, err := normalizeCLIReasoningEfforts(model.DiscoveredReasoningEfforts)
		if err != nil {
			return nil, fmt.Errorf("模型 %s：%w", id, err)
		}
		out = append(out, domain.CLIModel{
			ID: id, Name: name, ContextWindow: model.ContextWindow, Efforts: efforts, DefaultEffort: defaultEffort,
			ReasoningEfforts: reasoningEfforts, DiscoveredReasoningEfforts: discoveredEfforts,
		})
	}
	return out, nil
}

func normalizeCLIReasoningEfforts(raw *[]string) (*[]string, error) {
	if raw == nil {
		return nil, nil
	}
	levels := make([]string, 0, len(*raw))
	for _, level := range *raw {
		level = strings.TrimSpace(level)
		supported := false
		for _, allowed := range domain.ExecutorEffortLevels {
			if slices.Contains(allowed, level) {
				supported = true
				break
			}
		}
		if !supported {
			return nil, fmt.Errorf("不支持思考强度 %q", level)
		}
		if !slices.Contains(levels, level) {
			levels = append(levels, level)
		}
	}
	return &levels, nil
}

// normalizeCLIModelEfforts checks the effort→model ID mapping of a Cursor
// model family: efforts are Cursor's levels and every target is a valid
// model ID. A default outside the mapping is dropped.
func normalizeCLIModelEfforts(efforts map[string]string, defaultEffort string) (map[string]string, string, error) {
	if len(efforts) == 0 {
		return nil, "", nil
	}
	levels := domain.ExecutorEffortLevels["cursor"]
	out := make(map[string]string, len(efforts))
	for effort, raw := range efforts {
		effort, raw = strings.TrimSpace(effort), strings.TrimSpace(raw)
		if !slices.Contains(levels, effort) {
			return nil, "", fmt.Errorf("不支持思考强度 %q", effort)
		}
		if err := domain.ValidateCLIModelID(raw); err != nil {
			return nil, "", err
		}
		out[effort] = raw
	}
	defaultEffort = strings.TrimSpace(defaultEffort)
	if _, ok := out[defaultEffort]; !ok {
		defaultEffort = ""
	}
	return out, defaultEffort, nil
}
