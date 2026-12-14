package repo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// A background pull must not replace a local draft or a field update just
// acknowledged by the user. Re-read inside the same lock as the push lease.
// Project defaults use a separate connection, so resolve them before locking.
func (r *IssuesRepo) saveGitHubIssue(in domain.Issue) error {
	ref := in.ExternalRef
	if ref == nil || ref.Source != "github" || ref.ExternalID == "" || in.ProjectID == "" || ref.SourceContentHash != domain.TrackerBodyHash(in.Title, in.Description) {
		return ErrTrackerChanged
	}
	copyRef := *ref
	ref = &copyRef
	in.ExternalRef = ref
	fresh := r.prepareIssueFields(in, domain.Issue{}, false, false)
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row issueRow
		err := r.locking(tx).Where("id = ?", in.ID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return createIssueWithAssets(tx, fresh, nil, nil)
		}
		if err != nil {
			return err
		}
		var old domain.Issue
		if jsonUnmarshal(row.Payload, &old) != nil || old.ID != in.ID || old.Source != in.Source || old.ProjectID != in.ProjectID || old.ExternalRef == nil || old.ExternalRef.Source != in.Source || old.ExternalRef.ExternalID != ref.ExternalID || old.ExternalRef.ExternalIID != ref.ExternalIID {
			return ErrTrackerChanged
		}
		if err := r.checkTrackerIdle(tx, in.ID); err != nil {
			return err
		}
		prev := old.ExternalRef
		if ref.ProviderUpdatedAt.Before(prev.ProviderUpdatedAt) {
			return nil
		}

		// Legacy snapshots contain only the full SHA-256 of the body. Upgrade
		// them on the next pull without discarding an existing local title.
		local := domain.TrackerBodyHash(old.Title, old.Description)
		changed := prev.SourceContentHash != local
		if len(prev.SourceContentHash) == 64 {
			changed = fmt.Sprintf("%x", sha256.Sum256([]byte(old.Description))) != prev.SourceContentHash
			if !changed && old.Clarification.Status == "" {
				old.Description = in.Description
			}
		} else if !changed {
			old.Title = in.Title
			if old.Clarification.Status == "" {
				old.Description = in.Description
			}
		} else if local != ref.SourceContentHash {
			// Retain the common ancestor. Advancing it here would silently
			// authorize overwriting an independent edit at the provider.
			ref.SourceContentHash = prev.SourceContentHash
		}
		old.ExternalRef = ref
		if old.TrackerClosed() && old.Status != "closed" {
			old.Status, old.CloseSource, old.AutomationState = "closed", "external", "ignored"
		}
		old.UpdatedAt = time.Now().UTC()
		return tx.Model(&issueRow{}).Where("id = ? AND project_id = ?", old.ID, old.ProjectID).Updates(issueValues(old)).Error
	})
}
