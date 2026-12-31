package repo

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"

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
// is not replaced by the copy the request read earlier.
type AssistantPreferencesKeep struct {
	Skills        bool
	MemoryEnabled bool
	Memory        bool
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
	now := time.Now().UTC()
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
	if err := r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(columns),
	}).Create(&row).Error; err != nil {
		return p, err
	}
	return r.AssistantPreferences(userID), nil
}

// PutAssistantMemory replaces only what Main Bot remembers, so a memory
// update during a turn never overwrites settings saved meanwhile. It fails
// when the user has not turned memory on.
func (r *AssistantRepo) PutAssistantMemory(userID int64, memory string) error {
	if userID <= 0 {
		return errors.New("user id is required")
	}
	now := time.Now().UTC()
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
