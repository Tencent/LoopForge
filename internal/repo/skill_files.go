package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// SkillFileInput is one binary file to persist for a skill.
type SkillFileInput struct {
	Path    string
	Content []byte
	Mode    uint32
}

// SkillFileRefs returns the binary manifest of a skill, sorted by path.
func (r *CatalogRepo) SkillFileRefs(skillID string) []domain.SkillFileRef {
	refs, _ := skillFiles.manifest(r.DB, skillID)
	return refs
}

// SkillFileContent loads one binary file of a skill.
func (r *CatalogRepo) SkillFileContent(skillID, path string) ([]byte, bool) {
	return skillFiles.content(r.DB, skillID, path)
}

// SkillFileContents loads every binary file of a skill (path -> bytes).
func (r *CatalogRepo) SkillFileContents(skillID string) map[string][]byte {
	return skillFiles.contents(r.DB, skillID)
}

// SkillFileTotalBytes returns the combined size of the binary files.
func (r *CatalogRepo) SkillFileTotalBytes(skillID string) int64 {
	var total int64
	if err := r.DB.Table("skill_files").Where("skill_id = ?", skillID).
		Select("COALESCE(SUM(size),0)").Scan(&total).Error; err != nil {
		return 0
	}
	return total
}

// PutSkillFiles stores the given binary files as the complete file set of
// the skill (replace semantics): existing rows for the skill are removed
// before the new ones are inserted, all inside one transaction. The skill
// payload manifest is refreshed from the resulting rows.
func (r *CatalogRepo) PutSkillFiles(skillID string, files []SkillFileInput) error {
	if skillID == "" {
		return errors.New("skill id is required")
	}
	if len(files) == 0 {
		return errors.New("no skill files to store")
	}
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := skillFiles.replace(tx, skillID, files, now); err != nil {
			return err
		}
		return refreshSkillFileRefs(tx, skillID, now)
	})
}

// ErrSkillExists is returned when creating a skill with an existing ID.
var ErrSkillExists = errors.New("skill id already exists")

// ErrSkillChanged is returned when an update no longer matches the stored skill.
var ErrSkillChanged = errors.New("skill changed")

// CreateSkill stores an optional initial body as SKILL.md in the file table.
func (r *CatalogRepo) CreateSkill(v domain.SkillDefinition) error {
	v.FileRefs = nil
	name, err := domain.DisplayName(v.Name)
	if err != nil {
		return fmt.Errorf("skill name: %w", err)
	}
	v.Name = name
	if v.Content == "" {
		v.UpdatedAt = time.Now().UTC()
		return insertSkill(r.DB, v)
	}
	body := []byte(v.Content)
	v.Content = ""
	return r.PutSkillSnapshot(v, []SkillFileInput{{Path: "SKILL.md", Content: body}}, true)
}

func insertSkill(tx *gorm.DB, v domain.SkillDefinition) error {
	row := skillRow{ID: v.ID, Name: v.Name, Payload: mustJSON(v), Updated: timePtr(v.UpdatedAt)}
	err := tx.Create(&row).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrSkillExists
	}
	return err
}

// PutSkillSnapshot writes the skill row and its complete file set in one
// transaction, so a failed install or update leaves no partial skill and no
// half-replaced files. Creation requires a new id. Updates require the
// authorized snapshot to still match the stored project and revision.
func (r *CatalogRepo) PutSkillSnapshot(v domain.SkillDefinition, files []SkillFileInput, create bool) error {
	if v.ID == "" {
		return errors.New("skill id and name are required")
	}
	name, err := domain.DisplayName(v.Name)
	if err != nil {
		return fmt.Errorf("skill name: %w", err)
	}
	v.Name = name
	if len(files) == 0 {
		return errors.New("no skill files to store")
	}
	previousUpdatedAt := v.UpdatedAt
	now := time.Now().UTC()
	v.UpdatedAt = now
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if create {
			if err := insertSkill(tx, v); err != nil {
				return err
			}
		} else {
			var row skillRow
			if err := r.locking(tx).Where("id = ?", v.ID).Take(&row).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrSkillChanged
				}
				return err
			}
			var current domain.SkillDefinition
			if err := json.Unmarshal(row.Payload, &current); err != nil {
				return err
			}
			if current.ProjectID != v.ProjectID || !current.UpdatedAt.Equal(previousUpdatedAt) {
				return ErrSkillChanged
			}
			v.ID = row.ID
			if err := tx.Model(&row).Updates(map[string]any{
				"name": v.Name, "payload": mustJSON(v), "updated_at": timePtr(now),
			}).Error; err != nil {
				return err
			}
		}
		if err := skillFiles.replace(tx, v.ID, files, now); err != nil {
			return err
		}
		return refreshSkillFileRefs(tx, v.ID, now)
	})
}

// DeleteSkillFile removes one binary file and refreshes the manifest.
func (r *CatalogRepo) DeleteSkillFile(skillID, path string) error {
	if skillID == "" || path == "" {
		return errors.New("skill id and path are required")
	}
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("skill_id = ? AND path = ?", skillID, path).Delete(&skillFileRow{}).Error; err != nil {
			return err
		}
		return refreshSkillFileRefs(tx, skillID, now)
	})
}

// DeleteSkillFiles removes every binary file of a skill without touching the
// payload manifest (used when the whole skill row goes away).
func (r *CatalogRepo) DeleteSkillFiles(skillID string) error {
	return r.DB.Where("skill_id = ?", skillID).Delete(&skillFileRow{}).Error
}

// refreshSkillFileRefs rewrites the fileRefs manifest on the skill payload
// from the skill_files table, which is the source of truth.
func refreshSkillFileRefs(tx *gorm.DB, skillID string, now time.Time) error {
	skill, ok := payloadOne[domain.SkillDefinition](tx, "skills", skillID)
	if !ok {
		return fmt.Errorf("skill %s not found", skillID)
	}
	refs, err := skillFiles.manifest(tx, skillID)
	if err != nil {
		return err
	}
	skill.FileRefs = refs
	skill.UpdatedAt = now
	return upsert(tx, "skills", map[string]any{
		"id": skill.ID, "name": skill.Name, "payload": mustJSON(skill), "updated_at": timePtr(now),
	})
}
