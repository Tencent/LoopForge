package repo

import (
	"encoding/json"
	"errors"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// EditAgentContent commits the next role version and its history together.
func (r *CatalogRepo) EditAgentContent(expected domain.AgentDefinition, changes domain.AgentContentChanges) (domain.AgentDefinition, error) {
	var updated domain.AgentDefinition
	if err := changes.Validate(); err != nil {
		return updated, err
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row payloadRow
		if err := r.locking(tx.Table("agents").Where("id = ?", expected.ID)).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.New(apperr.NotFound, "role no longer exists")
			}
			return err
		}
		var current domain.AgentDefinition
		if err := json.Unmarshal(row.Payload, &current); err != nil {
			return err
		}
		if current.ProjectID != expected.ProjectID || !current.UpdatedAt.Equal(expected.UpdatedAt) {
			return apperr.New(apperr.Conflict, "role changed; review the draft again")
		}
		updated = current
		changes.Apply(&updated)
		if updated.Name == current.Name && updated.Description == current.Description && updated.Prompt == current.Prompt {
			return nil
		}
		updated.Version++
		updated.UpdatedAt = time.Now().UTC()
		catalog := CatalogRepo{deps: &deps{DB: tx}}
		if err := catalog.snapshotRevision("agent", current.ID, current.Name, current.Version, 0, current); err != nil {
			return err
		}
		return tx.Table("agents").Where("id = ?", current.ID).UpdateColumns(map[string]any{
			"name": updated.Name, "payload": mustJSON(updated), "updated_at": timePtr(updated.UpdatedAt),
		}).Error
	})
	return updated, err
}
