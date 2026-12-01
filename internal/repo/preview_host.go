package repo

import (
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/previewenv"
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
	host := domain.ComposePreviewHost{
		RunnerID: row.RunnerID, BaseURL: row.BaseURL, Secret: row.Secret, Version: row.Version,
		UpdatedBy: row.UpdatedBy, UpdatedAt: timeOrZero(row.Updated),
	}
	if row.PreviousUntil != nil && time.Now().Before(*row.PreviousUntil) {
		host.PreviousSecret = row.PreviousSecret
	}
	return host, true
}

// ExpireComposePreviewPreviousSecret drops a rotated-out secret whose grace
// window has passed, so it does not stay in the database.
func (r *PreviewsRepo) ExpireComposePreviewPreviousSecret(now time.Time) error {
	return r.DB.Model(&composePreviewHostRow{}).Where("previous_secret <> '' AND (previous_until IS NULL OR previous_until <= ?)", now.UTC()).
		Updates(map[string]any{"previous_secret": "", "previous_until": nil}).Error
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
			// The new runner never had the old secret: no grace.
			updates["secret"], updates["previous_secret"], updates["previous_until"] = newSecret, "", nil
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
		Updates(map[string]any{"runner_id": "", "secret": "", "previous_secret": "", "previous_until": nil, "version": gorm.Expr("version + 1"), "updated_by": by, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrPreviewHostChanged
	}
	return nil
}

// RotateComposePreviewSecret replaces the secret of the preview host
// runnerID and bumps the version so the runner fetches it again. The old
// secret is kept for previewenv.RotationGrace for signing tickets until the
// host has synced.
//
// immediate (a suspected leak) keeps nothing: tickets and cookies signed with
// the old secret stop working as soon as the host has synced.
func (r *PreviewsRepo) RotateComposePreviewSecret(runnerID, newSecret string, by int64, immediate bool) (domain.ComposePreviewHost, error) {
	if newSecret == "" {
		return domain.ComposePreviewHost{}, errors.New("secret is required")
	}
	// Read the current secret and swap it with a version check, so the
	// value kept for the grace window is the one actually replaced.
	var row composePreviewHostRow
	if err := r.DB.Where("id = ? AND runner_id = ? AND runner_id <> ''", composePreviewHostID, strings.TrimSpace(runnerID)).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.ComposePreviewHost{}, ErrPreviewHostChanged
		}
		return domain.ComposePreviewHost{}, err
	}
	now := time.Now().UTC()
	until := now.Add(previewenv.RotationGrace)
	previous, previousUntil := row.Secret, &until
	if immediate {
		previous, previousUntil = "", nil
	}
	res := r.DB.Model(&composePreviewHostRow{}).Where("id = ? AND runner_id = ? AND version = ?", composePreviewHostID, row.RunnerID, row.Version).
		Updates(map[string]any{"previous_secret": previous, "previous_until": previousUntil,
			"secret": newSecret, "version": gorm.Expr("version + 1"), "updated_by": by, "updated_at": now})
	if res.Error != nil {
		return domain.ComposePreviewHost{}, res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ComposePreviewHost{}, ErrPreviewHostChanged
	}
	host, _ := r.ComposePreviewHost()
	return host, nil
}
