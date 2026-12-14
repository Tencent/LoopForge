package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// ---------- Rules / Skills / MCP servers ----------

func (r *CatalogRepo) Rules() []domain.RuleDefinition {
	out := payloadList[domain.RuleDefinition](r.DB, "rules", "")
	sort.Slice(out, func(i, j int) bool { return out[i].Priority > out[j].Priority })
	return out
}

func (r *CatalogRepo) Rule(id string) (domain.RuleDefinition, bool) {
	return payloadOne[domain.RuleDefinition](r.DB, "rules", id)
}

func (r *CatalogRepo) PutRule(v domain.RuleDefinition) error {
	name, nameErr := domain.DisplayName(v.Name)
	if nameErr != nil {
		return nameErr
	}
	v.Name = name
	v.UpdatedAt = time.Now().UTC()
	return upsert(r.DB, "rules", map[string]any{
		"id": v.ID, "name": v.Name, "payload": mustJSON(v), "updated_at": timePtr(v.UpdatedAt),
	})
}

func (r *CatalogRepo) DeleteRule(id string) error {
	if _, ok := r.Rule(id); !ok {
		return fmt.Errorf("rule not found")
	}
	return r.DB.Table("rules").Where("id = ?", id).Delete(nil).Error
}

func (r *CatalogRepo) Skills() []domain.SkillDefinition {
	return payloadList[domain.SkillDefinition](r.DB, "skills", "")
}

func (r *CatalogRepo) Skill(id string) (domain.SkillDefinition, bool) {
	return payloadOne[domain.SkillDefinition](r.DB, "skills", id)
}

func (r *CatalogRepo) PutSkill(v domain.SkillDefinition) error {
	name, nameErr := domain.DisplayName(v.Name)
	if nameErr != nil {
		return nameErr
	}
	v.Name = name
	v.UpdatedAt = time.Now().UTC()
	return upsert(r.DB, "skills", map[string]any{
		"id": v.ID, "name": v.Name, "payload": mustJSON(v), "updated_at": timePtr(v.UpdatedAt),
	})
}

func (r *CatalogRepo) DeleteSkill(id string) error {
	if _, ok := r.Skill(id); !ok {
		return fmt.Errorf("skill not found")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("skill_id = ?", id).Delete(&skillFileRow{}).Error; err != nil {
			return err
		}
		return tx.Table("skills").Where("id = ?", id).Delete(nil).Error
	})
}

func (r *CatalogRepo) MCPServers() []domain.MCPServerDefinition {
	servers := payloadList[domain.MCPServerDefinition](r.DB, "mcp_servers", "")
	for i := range servers {
		servers[i].Scope = strings.TrimSpace(servers[i].Scope)
	}
	return servers
}

func (r *CatalogRepo) MCPServer(id string) (domain.MCPServerDefinition, bool) {
	server, found := payloadOne[domain.MCPServerDefinition](r.DB, "mcp_servers", id)
	server.Scope = strings.TrimSpace(server.Scope)
	return server, found
}

func (r *CatalogRepo) PutMCPServer(v domain.MCPServerDefinition) error {
	v.Scope = strings.TrimSpace(v.Scope)
	// Uploaded contents and their manifest are owned by the mcp_files API.
	// Definition-only updates (including JSON import) must not orphan existing
	// rows merely because fileRefs was omitted by an older client.
	if v.FileRefs == nil {
		if existing, ok := r.MCPServer(v.ID); ok {
			v.FileRefs = existing.FileRefs
		}
	}
	if err := domain.ValidateMCPServer(v); err != nil {
		return err
	}
	row := mcpDefinitionRow(&v)
	return upsert(r.DB, "mcp_servers", map[string]any{"id": row.ID, "name": row.Name, "payload": row.Payload, "updated_at": row.Updated})
}

func mcpDefinitionRow(v *domain.MCPServerDefinition) mcpServerRow {
	v.UpdatedAt = time.Now().UTC()
	return mcpServerRow{ID: v.ID, Name: v.Name, Payload: mustJSON(*v), Updated: timePtr(v.UpdatedAt)}
}

var ErrMCPServerChanged = errors.New("MCP 已被创建或更改，请刷新后重试")

// ErrMCPImportDuplicateID is returned when a batch import contains two entries
// that resolve to the same stored row (identical or collation-equivalent IDs).
var ErrMCPImportDuplicateID = errors.New("导入批次中存在重复的 MCP id，请检查 id 大小写后重试")

// MCPServerChange carries the stored definition used to authorize the write.
// An empty Previous means the ID must be unused.
type MCPServerChange struct {
	Definition domain.MCPServerDefinition
	Previous   domain.MCPServerDefinition
}

// SaveMCPServers checks the authorized scope and owner under the write lock.
// An import either saves every definition or leaves the catalog untouched.
func (r *CatalogRepo) SaveMCPServers(changes ...MCPServerChange) ([]domain.MCPServerDefinition, error) {
	saved := make([]domain.MCPServerDefinition, 0, len(changes))
	// writtenIDs tracks the canonical row IDs written so far in this transaction.
	// A later entry whose DB lookup resolves to an already-written row is a
	// duplicate regardless of how the application-level IDs compare textually
	// (e.g. collation-equivalent non-ASCII strings like "Straße" / "STRASSE").
	writtenIDs := make(map[string]struct{}, len(changes))
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		for _, change := range changes {
			v, err := r.saveMCPServer(tx, change, writtenIDs)
			if err != nil {
				return err
			}
			writtenIDs[v.ID] = struct{}{}
			saved = append(saved, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (r *CatalogRepo) saveMCPServer(tx *gorm.DB, change MCPServerChange, writtenIDs map[string]struct{}) (domain.MCPServerDefinition, error) {
	v := change.Definition
	v.Scope = strings.TrimSpace(v.Scope)
	var row mcpServerRow
	err := r.locking(tx).Where("id = ?", v.ID).Take(&row).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		if change.Previous.ID != "" {
			return v, ErrMCPServerChanged
		}
	case err != nil:
		return v, err
	default:
		// The DB found a row for this ID (possibly via a collation-equivalent
		// match). If this transaction already wrote that row, the batch contains
		// duplicate IDs that the application-level ToLower check could not catch.
		if _, dup := writtenIDs[row.ID]; dup {
			return v, ErrMCPImportDuplicateID
		}
		var current domain.MCPServerDefinition
		if err := json.Unmarshal(row.Payload, &current); err != nil {
			return v, err
		}
		current.Scope = strings.TrimSpace(current.Scope)
		previous := change.Previous
		if previous.ID == "" || current.Scope != previous.Scope || current.ProjectID != previous.ProjectID ||
			current.OwnerUserID != previous.OwnerUserID || current.MarketID != previous.MarketID {
			return v, ErrMCPServerChanged
		}
		v.ID = row.ID
		if v.Scope == current.Scope && v.ProjectID == current.ProjectID && v.OwnerUserID == current.OwnerUserID {
			domain.RestoreMaskedMCPSecrets(&v, current)
		}
		if v.FileRefs == nil {
			v.FileRefs = current.FileRefs
		}
	}
	if err := domain.ValidateMCPServer(v); err != nil {
		return v, err
	}
	newRow := mcpDefinitionRow(&v)
	if row.ID != "" {
		err = tx.Model(&mcpServerRow{}).Where("id = ?", row.ID).Updates(map[string]any{
			"name": newRow.Name, "payload": newRow.Payload, "updated_at": newRow.Updated,
		}).Error
	} else {
		err = tx.Create(&newRow).Error
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		err = ErrMCPServerChanged
	}
	return v, err
}

func (r *CatalogRepo) DeleteMCPServer(id string) error {
	if _, ok := r.MCPServer(id); !ok {
		return fmt.Errorf("MCP not found")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("mcp_id = ?", id).Delete(&mcpFileRow{}).Error; err != nil {
			return err
		}
		return tx.Table("mcp_servers").Where("id = ?", id).Delete(nil).Error
	})
}

func (r *CatalogRepo) DeleteAgent(id string) error {
	if _, ok := payloadOne[domain.AgentDefinition](r.DB, "agents", id); !ok {
		return fmt.Errorf("agent not found")
	}
	return r.DB.Table("agents").Where("id = ?", id).Delete(nil).Error
}
