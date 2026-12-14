package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// EditAgentContent commits the next role version and its history together.
func (r *CatalogRepo) EditAgentContent(expected domain.AgentDefinition, changes domain.AgentContentChanges, editorID int64) (domain.AgentDefinition, error) {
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
		catalog := CatalogRepo{deps: &deps{DB: tx}}
		bindings, err := catalog.AgentBindingChanges(current, changes, editorID)
		if err != nil {
			return err
		}
		if updated.Name == current.Name && updated.Description == current.Description && updated.Prompt == current.Prompt && len(bindings) == 0 {
			updated = current
			return nil
		}
		if current.Shared {
			if err := catalog.ShareAgentAssets(domain.AgentDefinition{
				ProjectID: current.ProjectID,
				Rules:     addedAgentBindings(current.Rules, updated.Rules),
				Skills:    addedAgentBindings(current.Skills, updated.Skills),
			}); err != nil {
				return err
			}
		}
		updated.Version++
		updated.UpdatedAt = time.Now().UTC()
		if err := catalog.snapshotRevision("agent", current.ID, current.Name, current.Version, 0, current); err != nil {
			return err
		}
		return tx.Table("agents").Where("id = ?", current.ID).UpdateColumns(map[string]any{
			"name": updated.Name, "payload": mustJSON(updated), "updated_at": timePtr(updated.UpdatedAt),
		}).Error
	})
	return updated, err
}

type AgentBindingRef struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type AgentBindingChange struct {
	Field  string            `json:"field"`
	Before []AgentBindingRef `json:"before"`
	After  []AgentBindingRef `json:"after"`
}

// AgentBindingChanges checks new attachments and describes the bindings for
// review. Existing references can be kept or removed even if an asset is gone.
func (r *CatalogRepo) AgentBindingChanges(role domain.AgentDefinition, changes domain.AgentContentChanges, editorID int64) ([]AgentBindingChange, error) {
	fields := []struct {
		name     string
		current  []string
		proposed *[]string
	}{
		{"rules", role.Rules, changes.Rules},
		{"skills", role.Skills, changes.Skills},
		{"mcpServers", role.MCPServers, changes.MCPServers},
	}
	var out []AgentBindingChange
	for _, field := range fields {
		if field.proposed == nil || slices.Equal(field.current, *field.proposed) {
			continue
		}
		change := AgentBindingChange{
			Field:  field.name,
			Before: make([]AgentBindingRef, 0, len(field.current)),
			After:  make([]AgentBindingRef, 0, len(*field.proposed)),
		}
		known := make(map[string]AgentBindingRef, len(field.current))
		for _, id := range field.current {
			name, _ := r.agentBindingName(role.ProjectID, editorID, field.name, id)
			ref := AgentBindingRef{ID: id, Name: name}
			known[id] = ref
			change.Before = append(change.Before, ref)
		}
		for _, id := range *field.proposed {
			ref, exists := known[id]
			if !exists {
				name, visible := r.agentBindingName(role.ProjectID, editorID, field.name, id)
				if !visible {
					return nil, fmt.Errorf("%s %q is unavailable for this role in the current project", field.name, id)
				}
				ref = AgentBindingRef{ID: id, Name: name}
			}
			change.After = append(change.After, ref)
		}
		out = append(out, change)
	}
	return out, nil
}

func (r *CatalogRepo) agentBindingName(projectID string, editorID int64, field, id string) (string, bool) {
	switch field {
	case "rules":
		item, ok := r.Rule(id)
		if ok && item.ID == id && (item.ProjectID == projectID || item.Shared) {
			return item.Name, true
		}
	case "skills":
		item, ok := r.Skill(id)
		if ok && item.ID == id && (item.ProjectID == projectID || item.Shared) {
			return item.Name, true
		}
	case "mcpServers":
		item, ok := r.MCPServer(id)
		if ok && item.ID == id && item.VisibleToRole(projectID, editorID) {
			return item.Name, true
		}
	}
	return "", false
}

func addedAgentBindings(before, after []string) []string {
	return slices.DeleteFunc(slices.Clone(after), func(id string) bool { return slices.Contains(before, id) })
}
