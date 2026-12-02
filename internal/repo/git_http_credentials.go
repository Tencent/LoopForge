package repo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/config"
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/gongfeng"

	"gorm.io/gorm"
)

var (
	ErrGitHTTPTokenRequired     = errors.New("添加凭据时请填写访问令牌")
	ErrGitHTTPCredentialManaged = errors.New("内部托管凭据由平台维护，不能在这里修改或删除")
	ErrGitHTTPHostUnauthorized  = errors.New("请联系平台管理员先授权该 HTTP Git 主机")
)

func gitHTTPCredentialID(host string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(host)))
}

func (row gitHTTPCredentialRow) secret() domain.GitHTTPCredentialSecret {
	host := row.Host
	if row.HTTPHost != "" {
		host = row.HTTPHost
	}
	authKind := domain.GitAuthKindToken
	switch {
	case row.ID == domain.ManagedGitHTTPCredentialID:
		authKind = domain.GitAuthKindManaged
	case strings.TrimSpace(row.OAuthAccount) != "":
		authKind = domain.GitAuthKindOAuth
	}
	return domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{
			ID: row.ID, Name: row.Name, Platform: row.Platform, Host: host,
			Username: row.Username, Active: row.Active, AuthKind: authKind},
		Token: row.Token,
	}
}

// managedGitHost is the HTTPS host of the internal adapter's Git server.
func managedGitHost() string {
	if host := config.GongfengHost(); host != "" {
		normalized, _ := gitwork.HTTPSHostScope(host)
		return normalized
	}
	host, _ := gitwork.HTTPSRemoteHost(gongfeng.ConfigFromEnv().APIBase)
	return host
}

// managedGitHTTPCredential presents the internal adapter's OAuth or
// "private:" token kept in user_configs as a read-only credential, without
// refreshing it. A plain pasted token is a personal credential instead.
func managedGitHTTPCredential(user domain.User) (domain.GitHTTPCredentialSecret, bool) {
	raw := formatManagedGitCredential(user)
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, gitwork.OAuthHTTPUser+":") && !strings.HasPrefix(lower, gitwork.HTTPUser+":") {
		return domain.GitHTTPCredentialSecret{}, false
	}
	host := managedGitHost()
	username, token := gitwork.SplitToken(raw)
	if host == "" || token == "" {
		return domain.GitHTTPCredentialSecret{}, false
	}
	secret := domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{
			ID: domain.ManagedGitHTTPCredentialID, Name: "内部托管凭据", Platform: domain.GitPlatformGitLab,
			Host: host, Username: username, Managed: true, Active: true,
		},
		Token: token,
	}
	if strings.TrimSpace(user.GongfengRefreshToken) != "" {
		secret.ExpiresAt = user.GongfengTokenExpiresAt
	}
	return secret, true
}

// GitHTTPCredentials describes the user's HTTP(S) Git credentials, followed by
// the managed internal credential unless a personal one covers its host.
// Tokens are never read into the description.
func (r *UsersRepo) GitHTTPCredentials(userID int64) ([]domain.GitHTTPCredential, error) {
	var rows []gitHTTPCredentialRow
	err := r.DB.Select("id", "name", "platform", "host", "http_host", "username", "active_for_host", "github_oauth_account").
		Where("user_id = ?", userID).Order(gitHTTPAccountOrder).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.GitHTTPCredential, 0, len(rows)+1)
	hosts := make(map[string]bool, len(rows))
	for _, row := range rows {
		credential := row.secret().GitHTTPCredential
		credential.Active = !hosts[credential.Host]
		out = append(out, credential)
		hosts[credential.Host] = true
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	if user, ok := r.User(userID); ok {
		if managed, ok := managedGitHTTPCredential(user); ok && !hosts[managed.Host] {
			out = append(out, managed.GitHTTPCredential)
		}
	}
	return out, nil
}

// A legacy single account without an explicit selection still resolves.
const gitHTTPAccountOrder = "active_for_host DESC, created_at ASC, id ASC"

func gitHTTPCredentialRows(db *gorm.DB, userID int64, endpoint domain.GitHTTPEndpoint) *gorm.DB {
	rows := db.Model(&gitHTTPCredentialRow{}).Where("user_id = ?", userID)
	if endpoint.Scheme == "http" {
		return rows.Where("http_host = ?", endpoint.Scope())
	}
	return rows.Where("host = ?", endpoint.Scope())
}

func (r *UsersRepo) withGitHTTPAccountLock(userID int64, update func(*gorm.DB) error) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var user userRow
		owner := r.locking(tx).Select("id").Where("id = ?", userID).Find(&user)
		if owner.Error != nil {
			return owner.Error
		}
		// Trusted callers can store credentials for an actor before a profile
		// exists. Lock the first existing account for that actor when available.
		if owner.RowsAffected == 0 {
			var account gitHTTPCredentialRow
			if err := r.locking(tx).Select("id").Where("user_id = ?", userID).
				Order("id").Limit(1).Find(&account).Error; err != nil {
				return err
			}
		}
		return update(tx)
	})
}

// SaveGitHTTPCredential adds or edits a personal account. A blank token on
// edit retains its secret. The account remains scoped to its original endpoint.
func (r *UsersRepo) SaveGitHTTPCredential(userID int64, existingID string, input domain.GitHTTPCredentialSecret) error {
	if existingID == domain.ManagedGitHTTPCredentialID {
		return ErrGitHTTPCredentialManaged
	}
	endpoint, err := domain.ParseGitHTTPEndpoint(input.Host)
	if err != nil {
		return err
	}
	if endpoint.Scheme == "http" {
		authorized, err := r.gitHTTPHosts.PlatformGitHTTPHostAuthorized(context.Background(), endpoint.Authority)
		if err != nil {
			return err
		}
		if !authorized {
			return ErrGitHTTPHostUnauthorized
		}
		input.Platform = domain.GitPlatformOther
	}
	return r.withGitHTTPAccountLock(userID, func(tx *gorm.DB) error {
		if existingID == "" {
			_, err := createGitHTTPAccount(tx, userID, endpoint, input, "")
			return err
		}
		updates := map[string]any{
			"name": input.Name, "platform": input.Platform, "username": input.Username,
			"updated_at": time.Now().UTC(),
		}
		if input.Token != "" {
			updates["token"] = input.Token
			updates["github_oauth_account"] = ""
		}
		rows := gitHTTPCredentialRows(tx, userID, endpoint).Where("id = ?", existingID)
		var account gitHTTPCredentialRow
		if err := rows.Session(&gorm.Session{}).Select("id").Take(&account).Error; err != nil {
			return err
		}
		if err := rows.Updates(updates).Error; err != nil {
			return err
		}
		if input.Active {
			return activateGitHTTPAccount(tx, userID, endpoint, existingID)
		}
		return nil
	})
}

func createGitHTTPAccount(tx *gorm.DB, userID int64, endpoint domain.GitHTTPEndpoint, input domain.GitHTTPCredentialSecret, oauthAccount string) (string, error) {
	if input.Token == "" {
		return "", ErrGitHTTPTokenRequired
	}
	var count int64
	if err := gitHTTPCredentialRows(tx, userID, endpoint).Count(&count).Error; err != nil {
		return "", err
	}
	host, httpHost := endpoint.Scope(), ""
	id := gitHTTPCredentialID(host)
	if count > 0 {
		id = "git-account-" + strings.ToLower(rand.Text())
	}
	if endpoint.Scheme == "http" {
		host, httpHost = "", host
	}
	now := time.Now().UTC()
	row := gitHTTPCredentialRow{
		UserID: userID, ID: id, Name: input.Name, Platform: input.Platform,
		Host: host, HTTPHost: httpHost, Username: input.Username, Token: input.Token,
		OAuthAccount: oauthAccount, Active: count == 0, Created: &now, Updated: &now,
	}
	if err := tx.Create(&row).Error; err != nil {
		return "", err
	}
	if input.Active && !row.Active {
		return id, activateGitHTTPAccount(tx, userID, endpoint, id)
	}
	return id, nil
}

// SaveGitHubOAuthCredential reconnects the same GitHub account or adds a new
// one. Manual credentials and older unlabelled grants remain available.
func (r *UsersRepo) SaveGitHubOAuthCredential(userID, githubID int64, login, token string) error {
	login = strings.TrimSpace(login)
	if login == "" || len(login) > 64 || token == "" {
		return errors.New("无效的 GitHub 授权账号")
	}
	endpoint, err := domain.ParseGitHTTPEndpoint("github.com")
	if err != nil {
		return err
	}
	oauthAccount := "login:" + strings.ToLower(login)
	if githubID > 0 {
		oauthAccount = "id:" + strconv.FormatInt(githubID, 10)
	}
	return r.withGitHTTPAccountLock(userID, func(tx *gorm.DB) error {
		var existing gitHTTPCredentialRow
		err := gitHTTPCredentialRows(tx, userID, endpoint).Select("id").
			Where("github_oauth_account = ?", oauthAccount).Take(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			input := domain.GitHTTPCredentialSecret{
				GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · " + login, Platform: domain.GitPlatformGitHub, Username: domain.GitTokenHTTPUser, Active: true},
				Token:             token,
			}
			_, err := createGitHTTPAccount(tx, userID, endpoint, input, oauthAccount)
			return err
		}
		if err != nil {
			return err
		}
		if err := gitHTTPCredentialRows(tx, userID, endpoint).Where("id = ?", existing.ID).
			Updates(map[string]any{"token": token, "updated_at": time.Now().UTC()}).Error; err != nil {
			return err
		}
		return activateGitHTTPAccount(tx, userID, endpoint, existing.ID)
	})
}

func activateGitHTTPAccount(tx *gorm.DB, userID int64, endpoint domain.GitHTTPEndpoint, id string) error {
	if err := gitHTTPCredentialRows(tx, userID, endpoint).Where("active_for_host = ? AND id <> ?", true, id).
		Update("active_for_host", false).Error; err != nil {
		return err
	}
	return gitHTTPCredentialRows(tx, userID, endpoint).Where("id = ?", id).
		Update("active_for_host", true).Error
}

func (r *UsersRepo) ActivateGitHTTPCredential(userID int64, id string) error {
	if id == domain.ManagedGitHTTPCredentialID {
		return ErrGitHTTPCredentialManaged
	}
	return r.withGitHTTPAccountLock(userID, func(tx *gorm.DB) error {
		var row gitHTTPCredentialRow
		if err := tx.Select("host", "http_host").Where("user_id = ? AND id = ?", userID, id).Take(&row).Error; err != nil {
			return err
		}
		endpoint, err := domain.ParseGitHTTPEndpoint(row.secret().Host)
		if err != nil {
			return err
		}
		return activateGitHTTPAccount(tx, userID, endpoint, id)
	})
}

func (r *UsersRepo) DeleteGitHTTPCredential(userID int64, id string) error {
	if id == domain.ManagedGitHTTPCredentialID {
		return ErrGitHTTPCredentialManaged
	}
	return r.withGitHTTPAccountLock(userID, func(tx *gorm.DB) error {
		// Repositories that chose this account follow the current account
		// again. The choice rows and the account leave in one transaction, so
		// no row can point at a deleted account.
		if err := tx.Where("user_id = ? AND credential_id = ?", userID, id).
			Delete(&gitRepositoryAccountRow{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND id = ?", userID, id).Delete(&gitHTTPCredentialRow{}).Error
	})
}

// GitHTTPCredentialForHost returns the user's credential for one HTTP(S)
// endpoint, refreshing a managed OAuth token when applicable.
func (r *UsersRepo) GitHTTPCredentialForHost(ctx context.Context, userID int64, host string) (domain.GitHTTPCredentialSecret, bool) {
	endpoint, err := domain.ParseGitHTTPEndpoint(host)
	if err != nil || userID <= 0 {
		return domain.GitHTTPCredentialSecret{}, false
	}
	host = endpoint.Scope()
	var row gitHTTPCredentialRow
	if err := gitHTTPCredentialRows(r.DB.WithContext(ctx), userID, endpoint).Order(gitHTTPAccountOrder).Limit(1).Find(&row).Error; err != nil {
		return domain.GitHTTPCredentialSecret{}, false
	}
	secret := row.secret()
	if row.ID != "" && secret.Host == host && secret.Token != "" {
		if endpoint.Scheme == "http" {
			authorized, err := r.gitHTTPHosts.PlatformGitHTTPHostAuthorized(ctx, endpoint.Authority)
			if err != nil || !authorized {
				return domain.GitHTTPCredentialSecret{}, false
			}
		}
		secret.Active = true
		return secret, true
	}
	if host != managedGitHost() {
		return domain.GitHTTPCredentialSecret{}, false
	}
	return r.refreshedManagedGitHTTPCredential(ctx, userID)
}

// GitHTTPCredentialSecrets is used only by authenticated execution dispatch.
// Public settings and run snapshots continue to use credential descriptions.
func (r *UsersRepo) GitHTTPCredentialSecrets(ctx context.Context, userID int64) map[string]domain.GitHTTPExecutionCredential {
	out := map[string]domain.GitHTTPExecutionCredential{}
	credentials, err := r.GitHTTPCredentials(userID)
	if err != nil {
		return out
	}
	for _, credential := range credentials {
		if !credential.Active {
			continue
		}
		if secret, ok := r.GitHTTPCredentialForHost(ctx, userID, credential.Host); ok {
			out[credential.Host] = domain.GitHTTPExecutionCredential{
				GitHTTPCredential: secret.GitHTTPCredential, Token: secret.Token, ExpiresAt: secret.ExpiresAt,
			}
		}
	}
	return out
}

// GitHTTPCredentialByID resolves one listed credential for verification.
func (r *UsersRepo) GitHTTPCredentialByID(ctx context.Context, userID int64, id string) (domain.GitHTTPCredentialSecret, bool) {
	if id == domain.ManagedGitHTTPCredentialID {
		return r.refreshedManagedGitHTTPCredential(ctx, userID)
	}
	var row gitHTTPCredentialRow
	if err := r.DB.Where("user_id = ? AND id = ?", userID, id).Limit(1).Find(&row).Error; err != nil || row.ID == "" {
		return domain.GitHTTPCredentialSecret{}, false
	}
	return row.secret(), true
}

func (r *UsersRepo) refreshedManagedGitHTTPCredential(ctx context.Context, userID int64) (domain.GitHTTPCredentialSecret, bool) {
	if r.managedGitCredential(ctx, userID) == "" {
		return domain.GitHTTPCredentialSecret{}, false
	}
	user, ok := r.User(userID)
	if !ok {
		return domain.GitHTTPCredentialSecret{}, false
	}
	return managedGitHTTPCredential(user)
}

// GitHTTPWorkspaceHosts maps each host whose credential the user hands to
// workspace turns onto its platform. It carries no tokens: a turn requests
// the token for one host when it needs it.
func (r *UsersRepo) GitHTTPWorkspaceHosts(userID int64) map[string]string {
	if userID <= 0 {
		return nil
	}
	creds, err := r.GitHTTPCredentials(userID)
	if err != nil {
		return nil
	}
	hosts := make(map[string]string, len(creds))
	for _, cred := range creds {
		if !cred.Active {
			continue
		}
		if authority, plain := strings.CutPrefix(cred.Host, "http://"); plain {
			authorized, err := r.gitHTTPHosts.PlatformGitHTTPHostAuthorized(context.Background(), authority)
			if err != nil || !authorized {
				continue
			}
		}
		hosts[cred.Host] = cred.Platform
	}
	return hosts
}
