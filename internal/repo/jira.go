package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

var (
	ErrJiraConflict   = errors.New("Jira import conflicts with local data")
	ErrJiraPermission = errors.New("Jira requires a current project writer")
	ErrJiraArchived   = errors.New("Jira target unavailable")
	ErrJiraStale      = errors.New("Jira revision predates local import")
)

// CheckJiraAccess uses the same explicit membership rule in preview and
// production. A public project does not grant access to its service account.
func (r *IssuesRepo) CheckJiraAccess(ctx context.Context, projectID string, actor domain.User) error {
	return r.CheckTrackerAccess(ctx, projectID, actor)
}

func (r *IssuesRepo) CheckTrackerAccess(ctx context.Context, projectID string, actor domain.User) error {
	return r.trackerAccess(r.DB.WithContext(ctx), projectID, actor, false)
}

func (r *IssuesRepo) trackerAccess(tx *gorm.DB, projectID string, actor domain.User, lock bool) error {
	if actor.ID <= 0 || actor.LoginName == "" {
		return ErrJiraPermission
	}
	if lock {
		if err := r.projects.lockProjectInTx(tx, projectID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrJiraArchived
			}
			return err
		}
	}
	users := tx
	if lock {
		users = r.locking(tx)
	}
	var user userRow
	err := users.Select("id", "login_name", "platform_role", "disabled_at").Where("id = ?", actor.ID).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrJiraPermission
	}
	if err != nil {
		return err
	}
	if user.DisabledAt != nil || !strings.EqualFold(user.LoginName, actor.LoginName) {
		return ErrJiraPermission
	}
	project, err := r.projects.projectWithMembersInTx(tx, projectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrJiraArchived
	}
	if err != nil {
		return err
	}
	if project.ID != projectID || project.ArchivedAt != nil {
		return ErrJiraArchived
	}
	if !project.HasWritableMember(user.ID) && !IsAllowlistedPlatformAdmin(user.LoginName) && !domain.IsPlatformAdmin(domain.User{PlatformRole: user.PlatformRole}) {
		return ErrJiraPermission
	}
	return nil
}

func appendTrackerOperation(v *domain.Issue, actor domain.User, action, detail string) {
	v.AppendOperation(domain.IssueOperation{ActorUserID: actor.ID, Actor: actor.LoginName, Action: action, Detail: detail + " " + v.ExternalRef.ExternalID})
}

type JiraImportResult = TrackerImportResult

type TrackerImportResult struct {
	Created   int      `json:"created"`
	Updated   int      `json:"updated"`
	Unchanged int      `json:"unchanged"`
	Conflicts []string `json:"conflicts"`
}

// ImportJira serializes number allocation with ordinary issue creation.
// Never replace a local assignment, work scope, workflow, or delivery state.
func (r *IssuesRepo) ImportJira(ctx context.Context, projectID string, actor domain.User, issues []domain.Issue) (JiraImportResult, error) {
	return r.ImportTrackerIssues(ctx, projectID, actor, "jira", issues)
}

func (r *IssuesRepo) ImportTrackerIssues(ctx context.Context, projectID string, actor domain.User, provider string, issues []domain.Issue) (TrackerImportResult, error) {
	var result TrackerImportResult
	display := map[string]string{"jira": "Jira", "gitlab": "GitLab"}[provider]
	if display == "" {
		return result, ErrJiraConflict
	}
	if len(issues) == 0 || len(issues) > 25 {
		return result, ErrJiraConflict
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Prepare new rows before entering the transaction. Project lookups can
	// otherwise block indefinitely on single-connection database pools.
	fresh := make([]domain.Issue, len(issues))
	for k, v := range issues {
		if projectID == "" || v.ProjectID != projectID || v.ID == "" || v.Source != provider || v.ExternalRef == nil || v.ExternalRef.Source != provider || v.ExternalRef.ExternalID == "" || v.ExternalRef.SourceContentHash != domain.TrackerBodyHash(v.Title, v.Description) {
			return result, ErrJiraConflict
		}
		v.Operations = nil
		v.SOPMode = domain.IssueSOPNone
		v.SkipDefaultRepository = true
		fresh[k] = r.prepareIssueFields(v, domain.Issue{}, false, false)
	}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A remote search can outlive a membership, account or project. Lock
		// before the first consistent read so MySQL sees the current roster.
		if err := r.trackerAccess(tx, projectID, actor, true); err != nil {
			return err
		}
		next, err := nextIssueNumber(tx, projectID)
		if err != nil {
			return err
		}
		for _, v := range fresh {
			var row issueRow
			err := r.locking(tx).Where("id = ?", v.ID).Take(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				appendTrackerOperation(&v, actor, "create", "从 "+display+" 导入")
				v.Number = next
				next++
				if err := createIssueWithAssets(tx, v, nil, nil); err != nil {
					return err
				}
				result.Created++
				continue
			}
			if err != nil {
				return err
			}
			var old domain.Issue
			if row.ProjectID != projectID || jsonUnmarshal(row.Payload, &old) != nil || old.ProjectID != projectID || old.ID != v.ID || old.Source != provider || old.ExternalRef == nil || old.ExternalRef.Source != provider {
				return ErrJiraConflict
			}
			previous, remote := old.ExternalRef, v.ExternalRef
			// A preceding PUT may have succeeded even if its response was lost.
			// Identical server and local values permit safe read-only reconciliation.
			localHash := domain.TrackerBodyHash(old.Title, old.Description)
			if previous.SourceContentHash != localHash && remote.SourceContentHash != localHash {
				result.Conflicts = append(result.Conflicts, remote.ExternalID)
				continue
			}
			if remote.ExternalRevisionTime().Before(previous.ExternalRevisionTime()) {
				return ErrJiraStale
			}
			if previous.SourceContentHash == remote.SourceContentHash && previous.ExternalID == remote.ExternalID && previous.ExternalURL == remote.ExternalURL && previous.ExternalType == remote.ExternalType && previous.ExternalState == remote.ExternalState {
				// Even a remote-only edit (e.g. a comment) advances the
				// watermark. Keep local timestamps and activity unchanged.
				if remote.ExternalRevisionTime().After(previous.ExternalRevisionTime()) {
					previous.JiraUpdatedAt, previous.ProviderUpdatedAt = remote.JiraUpdatedAt, remote.ProviderUpdatedAt
					if err := tx.Model(&issueRow{}).Where("id = ? AND project_id = ?", v.ID, projectID).UpdateColumn("payload", mustJSON(old)).Error; err != nil {
						return err
					}
				}
				result.Unchanged++
				continue
			}
			old.Title, old.Description, old.ExternalRef, old.UpdatedAt = v.Title, v.Description, remote, time.Now().UTC()
			appendTrackerOperation(&old, actor, "update", "从 "+display+" 更新")
			old.AssigneeUserID = 0
			if row.AssigneeUserID != nil {
				old.AssigneeUserID = *row.AssigneeUserID
			}
			if err := tx.Model(&issueRow{}).Where("id = ? AND project_id = ?", v.ID, projectID).Updates(issueValues(old)).Error; err != nil {
				return err
			}
			result.Updated++
		}
		return nil
	})
	if err != nil {
		return TrackerImportResult{}, err
	}
	return result, nil
}
