package repo

import (
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Platform compose preview host (compose_preview_hosts), owned by
// PreviewsRepo. One row, id "default"; version only ever grows so a runner
// comparing versions never mistakes a new configuration for an old one.

const composePreviewHostID = "default"

// ErrPreviewHostChanged means the preview host is no longer the runner the
// caller acted on.
var ErrPreviewHostChanged = errors.New("preview host changed")

func (r *PreviewsRepo) ComposePreviewHost() (domain.ComposePreviewHost, bool) {
	var row composePreviewHostRow
	if err := r.DB.Where("id = ?", composePreviewHostID).Take(&row).Error; err != nil || row.RunnerID == "" {
		return domain.ComposePreviewHost{}, false
	}
	return domain.ComposePreviewHost{
		RunnerID: row.RunnerID, BaseURL: row.BaseURL, Secret: row.Secret, Version: row.Version,
		UpdatedBy: row.UpdatedBy, UpdatedAt: timeOrZero(row.Updated),
	}, true
}

// SetComposePreviewHost makes runnerID the preview host with baseURL. A new
// runner gets newSecret (the previous host must not keep a valid secret);
// the same runner keeps its secret and only changes the URL template.
func (r *PreviewsRepo) SetComposePreviewHost(runnerID, baseURL, newSecret string, by int64) (domain.ComposePreviewHost, error) {
	runnerID, baseURL = strings.TrimSpace(runnerID), strings.TrimSpace(baseURL)
	if runnerID == "" || baseURL == "" || newSecret == "" {
		return domain.ComposePreviewHost{}, errors.New("runnerId, baseUrl and secret are required")
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var row composePreviewHostRow
		err := tx.Where("id = ?", composePreviewHostID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&composePreviewHostRow{
				ID: composePreviewHostID, RunnerID: runnerID, BaseURL: baseURL, Secret: newSecret,
				Version: 1, UpdatedBy: by, Created: &now, Updated: &now,
			}).Error
		}
		if err != nil {
			return err
		}
		updates := map[string]any{"runner_id": runnerID, "base_url": baseURL, "version": gorm.Expr("version + 1"), "updated_by": by, "updated_at": now}
		if row.RunnerID != runnerID || row.Secret == "" {
			updates["secret"] = newSecret
		}
		res := tx.Model(&composePreviewHostRow{}).Where("id = ? AND version = ?", composePreviewHostID, row.Version).Updates(updates)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrPreviewHostChanged // a concurrent change won
		}
		return res.Error
	})
	if err != nil {
		return domain.ComposePreviewHost{}, err
	}
	host, _ := r.ComposePreviewHost()
	return host, nil
}

// ClearComposePreviewHost turns the platform preview host off when it is
// still runnerID. The secret is dropped; setting a host again creates one.
func (r *PreviewsRepo) ClearComposePreviewHost(runnerID string, by int64) error {
	res := r.DB.Model(&composePreviewHostRow{}).Where("id = ? AND runner_id = ?", composePreviewHostID, strings.TrimSpace(runnerID)).
		Updates(map[string]any{"runner_id": "", "secret": "", "version": gorm.Expr("version + 1"), "updated_by": by, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrPreviewHostChanged
	}
	return nil
}

// RotateComposePreviewSecret replaces the secret of the preview host
// runnerID and bumps the version so the runner fetches it again.
func (r *PreviewsRepo) RotateComposePreviewSecret(runnerID, newSecret string, by int64) (domain.ComposePreviewHost, error) {
	if newSecret == "" {
		return domain.ComposePreviewHost{}, errors.New("secret is required")
	}
	res := r.DB.Model(&composePreviewHostRow{}).Where("id = ? AND runner_id = ? AND runner_id <> ''", composePreviewHostID, strings.TrimSpace(runnerID)).
		Updates(map[string]any{"secret": newSecret, "version": gorm.Expr("version + 1"), "updated_by": by, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return domain.ComposePreviewHost{}, res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ComposePreviewHost{}, ErrPreviewHostChanged
	}
	host, _ := r.ComposePreviewHost()
	return host, nil
}
