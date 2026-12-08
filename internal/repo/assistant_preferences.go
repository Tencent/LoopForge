package repo

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AssistantPreferences returns the user's Main Bot settings; the zero value
// when they never saved any.
func (r *AssistantRepo) AssistantPreferences(userID int64) domain.AssistantPreferences {
	var out domain.AssistantPreferences
	if userID <= 0 {
		return out
	}
	var row assistantPreferenceRow
	if err := r.DB.Where("user_id = ?", userID).Take(&row).Error; err != nil {
		return out
	}
	out.ProactiveRoles = row.ProactiveRoles
	out.ProactiveSOPs = row.ProactiveSOPs
	out.SteerOnSend = row.SteerOnSend
	out.WorkspaceDriver = row.WorkspaceDriver
	out.Instructions = row.Instructions
	if row.Skills != nil && strings.TrimSpace(*row.Skills) != "" {
		_ = json.Unmarshal([]byte(*row.Skills), &out.Skills)
	}
	out.MemoryEnabled = row.MemoryEnabled
	out.Memory = row.Memory
	out.ApprovalReviewMode = strings.TrimSpace(row.ApprovalReviewMode)
	out.ApprovalReviewModel = strings.TrimSpace(row.ApprovalReviewModel)
	if row.ApprovalReviewAPI != nil && strings.TrimSpace(*row.ApprovalReviewAPI) != "" {
		var cfg domain.ApprovalReviewAPIConfig
		if json.Unmarshal([]byte(*row.ApprovalReviewAPI), &cfg) == nil {
			cfg.Protocol = strings.TrimSpace(cfg.Protocol)
			cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
			cfg.Model = strings.TrimSpace(cfg.Model)
			cfg.APIKey = strings.TrimSpace(cfg.APIKey)
			cfg.APIKeyConfigured = cfg.APIKey != ""
			cfg.APIKeyClear = false
			if cfg.Protocol != "" || cfg.BaseURL != "" || cfg.Model != "" || cfg.APIKey != "" {
				out.ApprovalReviewAPI = &cfg
			}
		}
	}
	out.ApprovalReviewMode = out.EffectiveApprovalReviewMode()
	if row.UpdatedAt != nil {
		out.UpdatedAt = *row.UpdatedAt
	}
	return out
}

// AssistantPreferencesKeep names stored settings a save leaves as they are,
// so a value written while the request ran (a memory Main Bot saved, say)
// is not replaced by the copy the request read earlier. MemoryUpdatedAt
// narrows the memory to a save that read that exact version: one Main Bot
// wrote after the settings page opened is kept even when the page sent its
// older copy.
type AssistantPreferencesKeep struct {
	Skills          bool
	MemoryEnabled   bool
	Memory          bool
	MemoryUpdatedAt time.Time
}

// PutAssistantPreferences replaces the user's Main Bot settings.
func (r *AssistantRepo) PutAssistantPreferences(userID int64, p domain.AssistantPreferences) (domain.AssistantPreferences, error) {
	return r.SaveAssistantPreferences(userID, p, AssistantPreferencesKeep{})
}

// SaveAssistantPreferences replaces the user's Main Bot settings except the
// ones keep names, which an existing row keeps; a new row takes p's values.
func (r *AssistantRepo) SaveAssistantPreferences(userID int64, p domain.AssistantPreferences, keep AssistantPreferencesKeep) (domain.AssistantPreferences, error) {
	if userID <= 0 {
		return p, errors.New("user id is required")
	}
	now := storedVersion(r.nextVersion(userID))
	var apiJSON *string
	if p.ApprovalReviewAPI != nil {
		clean := domain.ApprovalReviewAPIConfig{
			Protocol: strings.TrimSpace(p.ApprovalReviewAPI.Protocol),
			BaseURL:  strings.TrimSpace(p.ApprovalReviewAPI.BaseURL),
			Model:    strings.TrimSpace(p.ApprovalReviewAPI.Model),
			APIKey:   strings.TrimSpace(p.ApprovalReviewAPI.APIKey),
		}
		if clean.Protocol != "" || clean.BaseURL != "" || clean.Model != "" || clean.APIKey != "" {
			if raw, err := json.Marshal(clean); err == nil {
				s := string(raw)
				apiJSON = &s
			}
		}
	}
	var skillsJSON *string
	if len(p.Skills) > 0 {
		if raw, err := json.Marshal(p.Skills); err == nil {
			s := string(raw)
			skillsJSON = &s
		}
	}
	row := assistantPreferenceRow{
		UserID:              userID,
		ProactiveRoles:      p.ProactiveRoles,
		ProactiveSOPs:       p.ProactiveSOPs,
		SteerOnSend:         p.SteerOnSend,
		WorkspaceDriver:     strings.TrimSpace(p.WorkspaceDriver),
		Instructions:        strings.TrimSpace(p.Instructions),
		Skills:              skillsJSON,
		MemoryEnabled:       p.MemoryEnabled,
		Memory:              strings.TrimSpace(p.Memory),
		ApprovalReviewMode:  p.EffectiveApprovalReviewMode(),
		ApprovalReviewModel: strings.TrimSpace(p.ApprovalReviewModel),
		ApprovalReviewAPI:   apiJSON,
		UpdatedAt:           &now,
	}
	columns := []string{"proactive_roles", "proactive_sops", "steer_on_send", "workspace_driver", "instructions",
		"approval_review_mode", "approval_review_model", "approval_review_api_json", "updated_at"}
	if !keep.Skills {
		columns = append(columns, "skills_json")
	}
	if !keep.MemoryEnabled {
		columns = append(columns, "memory_enabled")
	}
	if !keep.Memory {
		columns = append(columns, "memory")
	}
	if !keep.Memory && !keep.MemoryUpdatedAt.IsZero() {
		return r.saveMemoryAtVersion(userID, p, row, columns, keep.MemoryUpdatedAt)
	}
	if err := r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(columns),
	}).Create(&row).Error; err != nil {
		return p, err
	}
	return r.AssistantPreferences(userID), nil
}

// saveMemoryAtVersion writes the memory a request read at seen, setting by
// setting: memory only while the row still holds seen, so a memory Main Bot
// saved in between is not replaced by the older copy, then the rest of the
// settings, which moves the version. A failed write rolls both back.
func (r *AssistantRepo) saveMemoryAtVersion(userID int64, p domain.AssistantPreferences, row assistantPreferenceRow, columns []string, seen time.Time) (domain.AssistantPreferences, error) {
	keepColumns := make([]string, 0, len(columns))
	for _, c := range columns {
		if c != "memory" {
			keepColumns = append(keepColumns, c)
		}
	}

	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := doMemoryCAS(tx, userID, row, seen); err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns(keepColumns),
		}).Create(&row).Error
	})
	if err != nil {
		return p, err
	}
	return r.AssistantPreferences(userID), nil
}

// sameVersion reports whether a row holds the exact version a request read.
func sameVersion(row *time.Time, seen time.Time) bool {
	return row != nil && row.Equal(seen)
}

// nextVersion returns the row version a write stores now. updated_at doubles
// as the version a settings page shows, so a write that lands on the stored
// value (the clock is coarse, a memory write comes milliseconds after a save)
// is pushed one millisecond ahead of it: one page's version can never name a
// later write. Callers store storedVersion of it, which keeps the same step.
func (r *AssistantRepo) nextVersion(userID int64) time.Time {
	now := time.Now().UTC()
	existing := storedVersion(r.AssistantPreferences(userID).UpdatedAt)
	if !now.After(existing) {
		now = existing.Add(time.Millisecond)
	}
	return now
}

// storedVersion is what a store keeps of a version: the clock trimmed to whole
// milliseconds, the coarsest precision kept here (MySQL DATETIME(3) rounds to
// milliseconds), so the value a page shows is the value the row holds.
func storedVersion(t time.Time) time.Time {
	return t.UTC().Truncate(time.Millisecond)
}

// doMemoryCAS writes memory only while the row still holds the version the
// request read. It runs before the rest of the save, so the row's version is
// still the one the page showed; the save after it moves the version, so a
// later writer cannot mistake the row for the version it read. The comparison
// is made in Go on values read back, not in a WHERE clause: GORM binds a time
// argument with full precision whatever the column keeps, which a value read
// back never has.
func doMemoryCAS(tx *gorm.DB, userID int64, row assistantPreferenceRow, seen time.Time) error {
	var current assistantPreferenceRow
	err := tx.Where("user_id = ?", userID).Take(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// no row yet: nothing Main Bot wrote, the save below creates it
		return nil
	}
	if err != nil {
		return err
	}
	if !sameVersion(current.UpdatedAt, seen) {
		return nil
	}
	return tx.Model(&assistantPreferenceRow{}).
		Where("user_id = ?", userID).
		Update("memory", row.Memory).Error
}

// PutAssistantMemory replaces only what Main Bot remembers, so a memory
// update during a turn never overwrites settings saved meanwhile. It fails
// when the user has not turned memory on.
func (r *AssistantRepo) PutAssistantMemory(userID int64, memory string) error {
	if userID <= 0 {
		return errors.New("user id is required")
	}
	now := storedVersion(r.nextVersion(userID))
	res := r.DB.Model(&assistantPreferenceRow{}).
		Where("user_id = ? AND memory_enabled = ?", userID, true).
		Updates(map[string]any{"memory": strings.TrimSpace(memory), "updated_at": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("memory is turned off")
	}
	return nil
}
