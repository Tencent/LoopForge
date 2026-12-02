package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrGitRepositoryAccountUnknownCredential rejects a choice that names an
	// account the member does not own, or one for another host.
	ErrGitRepositoryAccountUnknownCredential = errors.New("所选账号不存在，请刷新后重新选择")
	// ErrGitRepositoryAccountPathRequired rejects an empty repository path.
	ErrGitRepositoryAccountPathRequired = errors.New("仓库路径无效")
)

// GitRepositoryAccounts lists one member's per-repository account choices,
// sorted by host and repository path. A repository without a row follows the
// current account for its host.
func (r *UsersRepo) GitRepositoryAccounts(userID int64) ([]domain.GitRepositoryAccount, error) {
	var rows []gitRepositoryAccountRow
	err := r.DB.Where("user_id = ?", userID).Order("host, repo_path").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.GitRepositoryAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.GitRepositoryAccount{
			Host:         row.Host,
			RepoPath:     row.RepoPath,
			CredentialID: row.CredentialID,
			UpdatedAt:    row.UpdatedAt,
		})
	}
	return out, nil
}

// SaveGitRepositoryAccount stores, replaces or (for an empty credentialID)
// removes the member's choice for one GitHub repository. The account must be
// the member's own account on the same host.
func (r *UsersRepo) SaveGitRepositoryAccount(userID int64, host, repoPath, credentialID string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		host = domain.GitRepositoryHostGitHub
	}
	repoPath = domain.NormalizeGitHubRepoPath(repoPath)
	if repoPath == "" {
		return ErrGitRepositoryAccountPathRequired
	}
	credentialID = strings.TrimSpace(credentialID)
	return r.withGitHTTPAccountLock(userID, func(tx *gorm.DB) error {
		if credentialID == "" {
			return tx.Where("user_id = ? AND host = ? AND repo_path = ?", userID, host, repoPath).
				Delete(&gitRepositoryAccountRow{}).Error
		}
		var account gitHTTPCredentialRow
		if err := tx.Select("id", "host", "http_host").
			Where("user_id = ? AND id = ?", userID, credentialID).Limit(1).Find(&account).Error; err != nil {
			return err
		}
		if account.ID == "" || account.secret().Host != host {
			return ErrGitRepositoryAccountUnknownCredential
		}
		row := gitRepositoryAccountRow{
			UserID: userID, Host: host, RepoPath: repoPath,
			CredentialID: credentialID, UpdatedAt: time.Now().UTC(),
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "host"}, {Name: "repo_path"}},
			DoUpdates: clause.AssignmentColumns([]string{"credential_id", "updated_at"}),
		}).Create(&row).Error
	})
}

// GitHTTPCredentialForRepository is the one resolution point for one actor and
// one repository: a GitHub repository uses the actor's choice for it, then the
// actor's current github.com account. It never falls back to another account,
// to a project-shared token or to the project owner.
//
// A failed choice read returns ok=false so the caller stops instead of quietly
// using the current account. A choice pointing at a deleted account is treated
// as no choice.
func (r *UsersRepo) GitHTTPCredentialForRepository(ctx context.Context, userID int64, remote string) (domain.GitHTTPCredentialSecret, domain.GitAccountSource, bool) {
	host, repoPath, github := domain.GitHubRepositoryKey(remote)
	if !github {
		endpoint, ok := gitwork.GitHTTPRemoteEndpoint(remote)
		if !ok {
			return domain.GitHTTPCredentialSecret{}, "", false
		}
		secret, found := r.GitHTTPCredentialForHost(ctx, userID, endpoint.Scope())
		return secret, domain.GitAccountSourceCurrent, found
	}
	var row gitRepositoryAccountRow
	if err := r.DB.WithContext(ctx).
		Where("user_id = ? AND host = ? AND repo_path = ?", userID, host, repoPath).
		Limit(1).Find(&row).Error; err != nil {
		return domain.GitHTTPCredentialSecret{}, "", false
	}
	if row.CredentialID != "" {
		if secret, ok := r.GitHTTPCredentialByID(ctx, userID, row.CredentialID); ok && secret.Host == host && secret.Token != "" {
			secret.Active = true
			return secret, domain.GitAccountSourceSelected, true
		}
	}
	secret, found := r.GitHTTPCredentialForHost(ctx, userID, host)
	return secret, domain.GitAccountSourceCurrent, found
}

// GitRepositoryAccountCredentialIDs lists the repository paths that chose one
// account. The public contract counts the affected repositories from the GET
// list (the delete confirmation calls that route), so this helper backs
// repository-level diagnostics and tests only; it never returns a token.
func (r *UsersRepo) GitRepositoryAccountCredentialIDs(userID int64, credentialID string) ([]string, error) {
	var paths []string
	err := r.DB.Model(&gitRepositoryAccountRow{}).
		Where("user_id = ? AND credential_id = ?", userID, credentialID).
		Order("host, repo_path").Pluck("repo_path", &paths).Error
	return paths, err
}
