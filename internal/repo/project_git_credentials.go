package repo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"gorm.io/gorm/clause"
)

var ErrProjectGitHostNotBound = errors.New("请选择该项目已绑定并获准访问的 Git 主机")

// projectGitSharedAllowed reports whether a project-shared token may stand in
// for a member's personal one on this endpoint. GitHub operations always use
// the member's own account (requirement #12, P1), so a project-shared GitHub
// token is never used. Existing rows are kept for rollback; switching the
// policy back only changes this function.
//
// The scope is a bare host or an explicit "http://host"; both name the same
// endpoint, so the policy compares hostnames rather than the raw scope.
func projectGitSharedAllowed(scope string) bool {
	return gitScopeHostname(scope) != domain.GitRepositoryHostGitHub
}

// gitScopeHostname reduces a credential scope to its lowercase hostname.
func gitScopeHostname(scope string) string {
	host := strings.ToLower(strings.TrimSpace(scope))
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

type projectGitCredentialRow struct {
	ProjectID  string    `gorm:"column:project_id;primaryKey;size:64"`
	ID         string    `gorm:"column:id;primaryKey;size:64"`
	Host       string    `gorm:"column:host;size:255;not null"`
	Username   string    `gorm:"column:username;size:255;not null"`
	Ciphertext []byte    `gorm:"column:ciphertext;type:mediumblob;not null"`
	UpdatedAt  time.Time `gorm:"column:updated_at;not null"`
}

func (projectGitCredentialRow) TableName() string { return "project_git_credentials" }

func (row projectGitCredentialRow) metadata() domain.ProjectGitCredential {
	return domain.ProjectGitCredential{ID: row.ID, Host: row.Host, Username: row.Username, UpdatedAt: row.UpdatedAt}
}

func (row projectGitCredentialRow) associatedData() []byte {
	return []byte("loopforge/project-git-credential/v1\x00" + row.ProjectID + "\x00" + row.Host + "\x00" + row.Username)
}

func (r *ProjectCredentialsRepo) ProjectGitCredentials(ctx context.Context, projectID string) ([]domain.ProjectGitCredential, error) {
	var rows []projectGitCredentialRow
	if err := r.DB.WithContext(ctx).Omit("ciphertext").Where("project_id = ?", projectID).Order("host").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]domain.ProjectGitCredential, 0, len(rows))
	for _, row := range rows {
		if row.ProjectID == projectID {
			items = append(items, row.metadata())
		}
	}
	return items, nil
}

func (r *ProjectCredentialsRepo) ProjectGitCredentialHosts(ctx context.Context, projectID string) []string {
	hosts := make(map[string]bool)
	for _, repository := range r.catalog.RepositoriesForProject(projectID) {
		if repository.ProjectID != projectID {
			continue
		}
		endpoint, ok := gitwork.GitHTTPRemoteEndpoint(repository.CloneURL)
		if !ok {
			continue
		}
		if endpoint.Scheme == "http" {
			allowed, err := r.gitHTTPHosts.PlatformGitHTTPHostAuthorized(ctx, endpoint.Authority)
			if err != nil || !allowed {
				continue
			}
		}
		hosts[endpoint.Scope()] = true
	}
	scopes := make([]string, 0, len(hosts))
	for scope := range hosts {
		if !projectGitSharedAllowed(scope) {
			continue
		}
		scopes = append(scopes, scope)
	}
	sort.Strings(scopes)
	return scopes
}

func (r *ProjectCredentialsRepo) SaveProjectGitCredential(ctx context.Context, projectID string, input domain.ProjectGitCredentialInput) (domain.ProjectGitCredential, error) {
	endpoint, err := domain.ParseGitHTTPEndpoint(input.Host)
	if err != nil {
		return domain.ProjectGitCredential{}, err
	}
	scope := endpoint.Scope()
	hosts := r.ProjectGitCredentialHosts(ctx, projectID)
	index := sort.SearchStrings(hosts, scope)
	if index == len(hosts) || hosts[index] != scope {
		return domain.ProjectGitCredential{}, ErrProjectGitHostNotBound
	}
	username := strings.TrimSpace(input.Username)
	token := strings.TrimSpace(input.Token)
	if len(username) > 255 || strings.ContainsAny(username, "\x00\r\n") {
		return domain.ProjectGitCredential{}, errors.New("Git 用户名格式无效")
	}
	if token == "" || len(token) > 16*1024 || strings.ContainsAny(token, "\x00\r\n") {
		return domain.ProjectGitCredential{}, errors.New("请填写有效的 Git 访问令牌")
	}
	box, err := projectCredentialCipher()
	if err != nil {
		return domain.ProjectGitCredential{}, err
	}
	row := projectGitCredentialRow{ID: gitHTTPCredentialID(scope), ProjectID: projectID, Host: scope, Username: username, UpdatedAt: time.Now().UTC()}
	value := []byte(token)
	row.Ciphertext = box.Seal(nil, nil, value, row.associatedData())
	clear(value)
	err = r.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"username", "ciphertext", "updated_at"}),
	}).Create(&row).Error
	if err != nil {
		return domain.ProjectGitCredential{}, errors.New("保存共享 Git 凭据失败")
	}
	return row.metadata(), nil
}

func (r *ProjectCredentialsRepo) DeleteProjectGitCredential(ctx context.Context, projectID, id string) error {
	result := r.DB.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Delete(&projectGitCredentialRow{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrProjectCredentialUnavailable
	}
	return nil
}

// ExecutionGitHTTPCredentials starts with the caller's own credentials. It
// fills missing hosts only for the caller's active project and the checkouts
// bound to this execution, with the current roster and host trust policy.
func (r *ProjectCredentialsRepo) ExecutionGitHTTPCredentials(ctx context.Context, projectID string, userID int64, remotes []string) map[string]domain.GitHTTPExecutionCredential {
	return r.withProjectGitCredentials(ctx, projectID, userID, remotes, r.users.GitHTTPCredentialSecrets(ctx, userID))
}

// ProjectGitCredentialWorkspaceHosts lists metadata for the turn's relay.
func (r *ProjectCredentialsRepo) ProjectGitCredentialWorkspaceHosts(ctx context.Context, projectID string, userID int64) []string {
	if !r.projectGitCredentialsUsable(projectID, userID) {
		return nil
	}
	items, err := r.ProjectGitCredentials(ctx, projectID)
	if err != nil || len(items) == 0 {
		return nil
	}
	bound := r.ProjectGitCredentialHosts(ctx, projectID)
	var out []string
	for _, item := range items {
		index := sort.SearchStrings(bound, item.Host)
		if index < len(bound) && bound[index] == item.Host && projectGitSharedAllowed(item.Host) {
			out = append(out, item.Host)
		}
	}
	return out
}

// ProjectGitCredentialForEndpoint resolves one shared token for an active Git
// credential-helper request. The caller has already looked for a personal one.
func (r *ProjectCredentialsRepo) ProjectGitCredentialForEndpoint(ctx context.Context, projectID string, userID int64, scope string) (domain.GitHTTPExecutionCredential, bool) {
	endpoint, err := domain.ParseGitHTTPEndpoint(scope)
	if err != nil {
		return domain.GitHTTPExecutionCredential{}, false
	}
	out := r.withProjectGitCredentials(ctx, projectID, userID, []string{endpoint.Scheme + "://" + endpoint.Authority}, map[string]domain.GitHTTPExecutionCredential{})
	credential, ok := out[endpoint.Scope()]
	return credential, ok
}

func (r *ProjectCredentialsRepo) projectGitCredentialsUsable(projectID string, userID int64) bool {
	if projectID == "" || userID <= 0 {
		return false
	}
	project, found := r.projects.Project(projectID)
	user, userFound := r.users.User(userID)
	if !found || project.ID != projectID || !userFound || user.Disabled() {
		return false
	}
	use, _ := domain.ProjectCredentialAccess(project, userID, r.users.IsPlatformAdmin(user.LoginName))
	return use
}

func (r *ProjectCredentialsRepo) withProjectGitCredentials(ctx context.Context, projectID string, userID int64, remotes []string, credentials map[string]domain.GitHTTPExecutionCredential) map[string]domain.GitHTTPExecutionCredential {
	if len(remotes) == 0 || !r.projectGitCredentialsUsable(projectID, userID) {
		return credentials
	}
	bound := r.ProjectGitCredentialHosts(ctx, projectID)
	hosts := make(map[string]bool)
	for _, remote := range remotes {
		endpoint, ok := gitwork.GitHTTPRemoteEndpoint(remote)
		if !ok {
			continue
		}
		scope := endpoint.Scope()
		if !projectGitSharedAllowed(scope) {
			continue
		}
		index := sort.SearchStrings(bound, scope)
		if credentials[scope].Token == "" && index < len(bound) && bound[index] == scope {
			hosts[scope] = true
		}
	}
	if len(hosts) == 0 {
		return credentials
	}
	var rows []projectGitCredentialRow
	if err := r.DB.WithContext(ctx).Where("project_id = ?", projectID).Find(&rows).Error; err != nil || len(rows) == 0 {
		return credentials
	}
	box, err := projectCredentialCipher()
	if err != nil {
		return credentials
	}
	for _, row := range rows {
		if row.ProjectID != projectID || !hosts[row.Host] {
			continue
		}
		value, err := box.Open(nil, nil, row.Ciphertext, row.associatedData())
		if err == nil && len(value) > 0 {
			credentials[row.Host] = domain.GitHTTPExecutionCredential{
				GitHTTPCredential: domain.GitHTTPCredential{ID: row.ID, Name: fmt.Sprintf("项目共享 · %s", row.Host), Host: row.Host, Platform: domain.GitPlatformOther, Username: row.Username},
				Token:             string(value),
				ProjectShared:     true,
			}
		}
		clear(value)
	}
	return credentials
}
