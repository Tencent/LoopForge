package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"agentflow/internal/apperr"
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
	var rows []skillFileRow
	if err := r.DB.Where("skill_id = ?", skillID).Order("path").Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]domain.SkillFileRef, 0, len(rows))
	for _, row := range rows {
		ref := domain.SkillFileRef{Path: row.Path, Size: row.Size, SHA256: row.SHA256, Mode: row.UnixMode}
		if row.Updated != nil {
			ref.UpdatedAt = *row.Updated
		}
		out = append(out, ref)
	}
	return out
}

// SkillFileContent loads one binary file of a skill.
func (r *CatalogRepo) SkillFileContent(skillID, path string) ([]byte, bool) {
	var row skillFileRow
	if err := r.DB.Where("skill_id = ? AND path = ?", skillID, path).Take(&row).Error; err != nil {
		return nil, false
	}
	return row.Content, true
}

// SkillFileContents loads every binary file of a skill (path -> bytes).
func (r *CatalogRepo) SkillFileContents(skillID string) map[string][]byte {
	var rows []skillFileRow
	if err := r.DB.Where("skill_id = ?", skillID).Find(&rows).Error; err != nil {
		return nil
	}
	out := make(map[string][]byte, len(rows))
	for _, row := range rows {
		out[row.Path] = row.Content
	}
	return out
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
		if err := tx.Where("skill_id = ?", skillID).Delete(&skillFileRow{}).Error; err != nil {
			return err
		}
		for _, file := range files {
			if err := writeSkillFileRow(tx, skillID, file, now); err != nil {
				return err
			}
		}
		return refreshSkillFileRefs(tx, skillID, now)
	})
}

// ErrSkillExists is returned when creating a skill with an existing ID.
var ErrSkillExists = errors.New("skill id already exists")

// CreateSkill stores an optional initial body as SKILL.md in the file table.
func (r *CatalogRepo) CreateSkill(v domain.SkillDefinition) error {
	var files []SkillFileInput
	if v.Content != "" {
		files = []SkillFileInput{{Path: "SKILL.md", Content: []byte(v.Content)}}
		v.Content = ""
	}
	v.FileRefs = nil
	v.UpdatedAt = time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if v.ProjectID != "" {
			skills, err := r.projectSkillsForInstall(tx, v.ProjectID)
			if err != nil {
				return err
			}
			for _, skill := range skills {
				if skill.Source != nil && skill.Source.Provider == domain.SkillSourceSkillHub && skill.DirectoryName() == v.DirectoryName() {
					return skillDirectoryConflict(v.DirectoryName())
				}
			}
		}
		if err := insertSkill(tx, v); err != nil {
			return err
		}
		if len(files) > 0 {
			return replaceSkillSnapshotFiles(tx, v.ID, files, v.UpdatedAt)
		}
		return nil
	})
}

// CheckSkillHubInstall rejects existing project installs before a download.
func (r *CatalogRepo) CheckSkillHubInstall(projectID, namespace, slug, id string) error {
	skills, err := r.projectSkills(r.DB, projectID)
	if err != nil {
		return err
	}
	return skillHubInstallConflict(skills, namespace, slug, domain.RuntimeAssetName(id))
}

func skillHubInstallConflict(skills []domain.SkillDefinition, namespace, slug, directory string) error {
	for _, skill := range skills {
		src := skill.Source
		if src != nil && src.Provider == domain.SkillSourceSkillHub && src.Slug == slug &&
			(src.Namespace == namespace || src.Namespace == "" || namespace == "") {
			return apperr.New(apperr.Conflict, "本项目已安装该技能，如需新版本请使用更新")
		}
	}
	for _, skill := range skills {
		if skill.DirectoryName() == directory {
			return skillDirectoryConflict(directory)
		}
	}
	return nil
}

// InstallSkillHubSnapshot checks the project's source and directory namespace
// and persists the snapshot under the same transaction. The project lock
// coordinates installs handled by different API processes.
func (r *CatalogRepo) InstallSkillHubSnapshot(v domain.SkillDefinition, files []SkillFileInput) (domain.SkillDefinition, error) {
	if v.Source == nil || v.ProjectID == "" || v.ID == "" || v.Name == "" || len(files) == 0 {
		return domain.SkillDefinition{}, errors.New("invalid SkillHub snapshot")
	}
	directory := v.DirectoryName()
	v.RuntimeName = directory
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		skills, err := r.projectSkillsForInstall(tx, v.ProjectID)
		if err != nil {
			return err
		}
		if err := skillHubInstallConflict(skills, v.Source.Namespace, v.Source.Slug, directory); err != nil {
			return err
		}
		v.UpdatedAt = time.Now().UTC()
		err = insertSkill(tx, v)
		if errors.Is(err, ErrSkillExists) {
			// Keep the legacy raw ID when it is available. Another project's
			// skill may already use it, including a concurrent installation.
			hash := sha256.Sum256([]byte(v.ProjectID + "\x00" + directory))
			v.ID = "skillhub-" + hex.EncodeToString(hash[:16])
			err = insertSkill(tx, v)
		}
		if errors.Is(err, ErrSkillExists) {
			return apperr.New(apperr.Conflict, "无法分配技能标识，请更换运行目录名")
		}
		if err != nil {
			return err
		}
		if err := replaceSkillSnapshotFiles(tx, v.ID, files, v.UpdatedAt); err != nil {
			return err
		}
		var saved skillRow
		if err := tx.Select("payload").Where("id = ?", v.ID).Take(&saved).Error; err != nil {
			return err
		}
		return json.Unmarshal(saved.Payload, &v)
	})
	if err != nil {
		return domain.SkillDefinition{}, err
	}
	return v, nil
}

func (r *CatalogRepo) projectSkillsForInstall(tx *gorm.DB, projectID string) ([]domain.SkillDefinition, error) {
	var project projectRow
	if err := r.locking(tx).Select("id").Where("id = ?", projectID).Take(&project).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(apperr.NotFound, "项目不存在")
		}
		return nil, err
	}
	return r.projectSkills(tx, project.ID)
}

func (r *CatalogRepo) projectSkills(db *gorm.DB, projectID string) ([]domain.SkillDefinition, error) {
	var rows []skillRow
	if err := db.Select("payload").Where(r.sqlPayloadJSONText("projectId")+" = ?", projectID).Find(&rows).Error; err != nil {
		return nil, err
	}
	skills := make([]domain.SkillDefinition, 0, len(rows))
	for _, row := range rows {
		var skill domain.SkillDefinition
		if err := json.Unmarshal(row.Payload, &skill); err != nil {
			return nil, err
		}
		skills = append(skills, skill)
	}
	return skills, nil
}

func skillDirectoryConflict(directory string) error {
	return apperr.New(apperr.Conflict, fmt.Sprintf("运行目录名「%s」已被本项目的技能使用，请换一个", directory))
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
// half-replaced files. With create=true the id must not exist yet.
func (r *CatalogRepo) PutSkillSnapshot(v domain.SkillDefinition, files []SkillFileInput, create bool) error {
	if v.ID == "" || v.Name == "" {
		return errors.New("skill id and name are required")
	}
	if len(files) == 0 {
		return errors.New("no skill files to store")
	}
	now := time.Now().UTC()
	v.UpdatedAt = now
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if create {
			if err := insertSkill(tx, v); err != nil {
				return err
			}
		} else if err := upsert(tx, "skills", map[string]any{
			"id": v.ID, "name": v.Name, "payload": mustJSON(v), "updated_at": timePtr(now),
		}); err != nil {
			return err
		}
		return replaceSkillSnapshotFiles(tx, v.ID, files, now)
	})
}

func replaceSkillSnapshotFiles(tx *gorm.DB, id string, files []SkillFileInput, now time.Time) error {
	if err := tx.Where("skill_id = ?", id).Delete(&skillFileRow{}).Error; err != nil {
		return err
	}
	for _, file := range files {
		if err := writeSkillFileRow(tx, id, file, now); err != nil {
			return err
		}
	}
	return refreshSkillFileRefs(tx, id, now)
}

func writeSkillFileRow(tx *gorm.DB, skillID string, file SkillFileInput, now time.Time) error {
	if err := domain.ValidateRelativeFilePath(file.Path); err != nil {
		return err
	}
	if int64(len(file.Content)) > domain.SkillFileMaxBytes {
		return fmt.Errorf("skill 文件 %s 超过 %dMB 限制", file.Path, domain.SkillFileMaxBytes>>20)
	}
	sum := sha256.Sum256(file.Content)
	return upsert(tx, "skill_files", map[string]any{
		"skill_id":   skillID,
		"path":       file.Path,
		"content":    file.Content,
		"size":       int64(len(file.Content)),
		"sha256":     hex.EncodeToString(sum[:]),
		"unix_mode":  domain.NormalizeSkillFileMode(file.Mode),
		"updated_at": &now,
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
	var rows []skillFileRow
	if err := tx.Where("skill_id = ?", skillID).Order("path").Find(&rows).Error; err != nil {
		return err
	}
	refs := make([]domain.SkillFileRef, 0, len(rows))
	for _, row := range rows {
		ref := domain.SkillFileRef{Path: row.Path, Size: row.Size, SHA256: row.SHA256, Mode: row.UnixMode}
		if row.Updated != nil {
			ref.UpdatedAt = *row.Updated
		}
		refs = append(refs, ref)
	}
	skill.FileRefs = refs
	skill.UpdatedAt = now
	return upsert(tx, "skills", map[string]any{
		"id": skill.ID, "name": skill.Name, "payload": mustJSON(skill), "updated_at": timePtr(now),
	})
}
