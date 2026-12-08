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
		return r.saveMemoryAtVersion(userID, p, keep, row, columns, now)
	}
	if err := r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(columns),
	}).Create(&row).Error; err != nil {
		return p, err
	}
	return r.AssistantPreferences(userID), nil
}

// saveMemoryAtVersion writes the settings and the memory a request read at
// seen: settings first, leaving memory alone, then the memory only while the
// row still holds seen, so a memory Main Bot saved in between is not
// replaced by the older copy; only then does the version move to now.
func (r *AssistantRepo) saveMemoryAtVersion(userID int64, p domain.AssistantPreferences, keep AssistantPreferencesKeep, row assistantPreferenceRow, columns []string, now time.Time) (domain.AssistantPreferences, error) {
	keepColumns := make([]string, 0, len(columns))
	for _, c := range columns {
		if c != "memory" {
			keepColumns = append(keepColumns, c)
		}
	}
	if err := r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(keepColumns),
	}).Create(&row).Error; err != nil {
		return p, err
	}
	if err := doMemoryCAS(r.DB, userID, row, keep.MemoryUpdatedAt); err != nil {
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
// is pushed one microsecond ahead of it: one page's version can never name a
// later write.
func (r *AssistantRepo) nextVersion(userID int64) time.Time {
	now := time.Now().UTC()
	existing := r.AssistantPreferences(userID).UpdatedAt
	if !now.After(existing) {
		now = existing.Add(time.Microsecond)
	}
	return now
}

// storedVersion is what a store keeps of a version: the clock trimmed to whole
// microseconds, the precision every database here keeps.
func storedVersion(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

// doMemoryCAS writes memory only while the row still holds the version the
// request read, and leaves the version alone: the settings save beside it
// already moved updated_at, so a later writer cannot mistake the row for the
// version it read. The comparison is made on the value read here rather than
// in a WHERE clause, since a store may keep a coarser copy of the timestamp;
// every writer moves the version, so a write by Main Bot in between shows up
// as a different version and this one leaves its memory alone.
func doMemoryCAS(db *gorm.DB, userID int64, row assistantPreferenceRow, seen time.Time) error {
	memory := row.Memory
	// The settings save wrote exactly this version above.
	version := row.UpdatedAt
	return db.Transaction(func(tx *gorm.DB) error {
		var row assistantPreferenceRow
		err := tx.Where("user_id = ?", userID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !sameVersion(row.UpdatedAt, seen) {
			return nil
		}
		res := tx.Model(&assistantPreferenceRow{}).
			Where("user_id = ?", userID).
			Updates(map[string]any{"memory": memory, "updated_at": version})
		return res.Error
	})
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
		Updates(map[string]any{"memory": strings.TrimSpace(memory), "updated_at": &now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("memory is turned off")
	}
	return nil
}
