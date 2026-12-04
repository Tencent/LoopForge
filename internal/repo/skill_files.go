package repo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

// ErrSkillFilePrecondition indicates a missing file or a mismatched content digest.
var ErrSkillFilePrecondition = errors.New("skill file changed; download and retry")

// ErrSkillFileTooLarge indicates that a replacement exceeds the skill size limits.
var ErrSkillFileTooLarge = errors.New("skill file replacement exceeds size limit")

// ErrSkillFileAccessDenied indicates that the locked definition is not readable.
var ErrSkillFileAccessDenied = errors.New("skill file access denied")

// ReadSkillFileSnapshot authorizes the locked definition before reading the file.
// canRead must be a pure predicate over the snapshot, with no database calls.
func (r *CatalogRepo) ReadSkillFileSnapshot(id, path string, canRead func(domain.SkillDefinition) bool) (domain.SkillDefinition, []byte, error) {
	var skill domain.SkillDefinition
	var content []byte
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		skill, err = r.lockedSkill(tx, id)
		if err != nil {
			return err
		}
		if canRead == nil || !canRead(skill) {
			return ErrSkillFileAccessDenied
		}
		var row skillFileRow
		if err := tx.Where("skill_id = ? AND path = ?", id, path).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSkillFilePrecondition
			}
			return err
		}
		if row.Path != path || row.SkillID != skill.ID {
			return ErrSkillFilePrecondition
		}
		content = row.Content
		return nil
	})
	return skill, content, err
}

// requireSkillWriterInTx keeps existing project-member guards for general
// Skill creation/metadata/deletion callers that do not carry actor identity.
func (r *CatalogRepo) requireSkillWriterInTx(tx *gorm.DB, expected *domain.SkillDefinition, writerID *int64) error {
	return r.requireSkillFileActorInTx(tx, expected, writerID, "")
}

// requireSkillFileActorInTx serializes conditional file writes with project ACL
// and DB-granted admin revocation. Lock order is project -> user -> Skill.
// An empty login is the legacy member-only path; nil actor denotes an existing
// trusted no-auth/service/legacy operation, never a signed-in DB admin.
func (r *CatalogRepo) requireSkillFileActorInTx(tx *gorm.DB, expected *domain.SkillDefinition, writerID *int64, writerLogin string) error {
	if writerID == nil || (writerLogin == "" && (expected == nil || expected.ProjectID == "")) {
		return nil
	}
	if expected == nil {
		return ErrSkillFileAccessDenied
	}
	if expected.ProjectID != "" {
		if r.projects == nil {
			return ErrSkillFileAccessDenied
		}
		if err := r.projects.lockProjectInTx(tx, expected.ProjectID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSkillFileAccessDenied
			}
			return err
		}
	}
	admin := false
	if writerLogin != "" {
		if r.users == nil {
			return ErrSkillFileAccessDenied
		}
		var err error
		admin, err = r.users.lockedPlatformAdminStatus(tx, *writerID, writerLogin)
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrAuthenticatedUserMismatch) {
			return ErrSkillFileAccessDenied
		}
		if err != nil {
			return err
		}
	}
	if admin {
		return nil
	}
	if expected.ProjectID == "" {
		return ErrSkillFileAccessDenied
	}
	project, err := r.projects.projectWithMembersInTx(tx, expected.ProjectID)
	if err != nil {
		return err
	}
	if (project.OwnerID != 0 || len(project.Members) > 0) && !project.HasWritableMember(*writerID) {
		return ErrSkillFileAccessDenied
	}
	return nil
}

// ReplaceSkillFileWhenCurrent changes exactly one existing binary file, using
// the client digest as a content precondition and the authorized definition as
// the concurrent metadata/source guard. Other rows and modes are preserved.
func (r *CatalogRepo) ReplaceSkillFileWhenCurrent(expected domain.SkillDefinition, path, expectedSHA string, content []byte) (domain.SkillDefinition, error) {
	return r.replaceSkillFileWhenCurrent(expected, path, expectedSHA, content, nil, "")
}

// ReplaceSkillFileWhenCurrentForUser also checks the live DB-admin role when
// loginName is supplied by an authenticated HTTP request. The optional login
// preserves member-only repository clients already passing userID alone.
func (r *CatalogRepo) ReplaceSkillFileWhenCurrentForUser(expected domain.SkillDefinition, path, expectedSHA string, content []byte, userID int64, loginName ...string) (domain.SkillDefinition, error) {
	login := ""
	if len(loginName) > 0 {
		login = loginName[0]
	}
	return r.replaceSkillFileWhenCurrent(expected, path, expectedSHA, content, &userID, login)
}

func (r *CatalogRepo) replaceSkillFileWhenCurrent(expected domain.SkillDefinition, path, expectedSHA string, content []byte, writerID *int64, writerLogin string) (domain.SkillDefinition, error) {
	var saved domain.SkillDefinition
	if err := domain.ValidateRelativeFilePath(path); err != nil {
		return saved, err
	}
	if int64(len(content)) > domain.SkillFileMaxBytes {
		return saved, ErrSkillFileTooLarge
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.requireSkillFileActorInTx(tx, &expected, writerID, writerLogin); err != nil {
			return err
		}
		skill, err := r.lockedSkill(tx, expected.ID)
		if err != nil {
			return err
		}
		if skill.Source != nil || !bytes.Equal(mustJSON(skill), mustJSON(expected)) {
			return ErrSkillChanged
		}
		var row skillFileRow
		if err := tx.Where("skill_id = ? AND path = ?", skill.ID, path).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSkillFilePrecondition
			}
			return err
		}
		original := sha256.Sum256(row.Content)
		if row.SkillID != skill.ID || row.Path != path || row.SHA256 != expectedSHA || hex.EncodeToString(original[:]) != expectedSHA {
			return ErrSkillFilePrecondition
		}
		var total int64
		if err := tx.Model(&skillFileRow{}).Where("skill_id = ?", skill.ID).Select("COALESCE(SUM(size),0)").Scan(&total).Error; err != nil {
			return err
		}
		total += int64(len(skill.Content))
		for _, text := range skill.Files {
			total += int64(len(text))
		}
		if total-row.Size+int64(len(content)) > domain.SkillTotalMaxBytes {
			return ErrSkillFileTooLarge
		}
		if bytes.Equal(row.Content, content) {
			saved = skill
			return nil
		}
		sum := sha256.Sum256(content)
		now := time.Now().UTC()
		result := tx.Model(&skillFileRow{}).Where("skill_id = ? AND path = ?", skill.ID, row.Path).Updates(map[string]any{
			"content": content, "size": int64(len(content)), "sha256": hex.EncodeToString(sum[:]), "updated_at": now,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSkillFilePrecondition
		}
		if err := refreshSkillFileRefs(tx, &skill, now); err != nil {
			return err
		}
		saved = skill
		return nil
	})
	return saved, err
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
	return r.putSkillFiles(skillID, files, nil, nil, "")
}

// PutSkillFilesWhenCurrent guards an ordinary catalog upload against a replaced
// or newly sourced skill while its multipart body was being read.
func (r *CatalogRepo) PutSkillFilesWhenCurrent(expected domain.SkillDefinition, files []SkillFileInput) error {
	return r.putSkillFiles(expected.ID, files, &expected, nil, "")
}

// PutSkillFilesWhenCurrentForUser also guards live DB-admin status when the
// authenticated login is supplied; legacy callers retain member-only checks.
func (r *CatalogRepo) PutSkillFilesWhenCurrentForUser(expected domain.SkillDefinition, files []SkillFileInput, userID int64, loginName ...string) error {
	login := ""
	if len(loginName) > 0 {
		login = loginName[0]
	}
	return r.putSkillFiles(expected.ID, files, &expected, &userID, login)
}

func (r *CatalogRepo) putSkillFiles(skillID string, files []SkillFileInput, expected *domain.SkillDefinition, writerID *int64, writerLogin string) error {
	if skillID == "" {
		return errors.New("skill id is required")
	}
	if len(files) == 0 {
		return errors.New("no skill files to store")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.requireSkillFileActorInTx(tx, expected, writerID, writerLogin); err != nil {
			return err
		}
		skill, err := r.lockedSkill(tx, skillID)
		if err != nil {
			return err
		}
		if expected != nil && (skill.Source != nil || !bytes.Equal(mustJSON(skill), mustJSON(*expected))) {
			return ErrSkillChanged
		}
		now := time.Now().UTC()
		if err := tx.Where("skill_id = ?", skillID).Delete(&skillFileRow{}).Error; err != nil {
			return err
		}
		for _, file := range files {
			if err := writeSkillFileRow(tx, skillID, file, now); err != nil {
				return err
			}
		}
		return refreshSkillFileRefs(tx, &skill, now)
	})
}

// ErrSkillExists is returned when creating a skill with an existing ID.
var ErrSkillExists = errors.New("skill id already exists")

// CreateSkill stores an optional initial body as SKILL.md in the file table.
func (r *CatalogRepo) CreateSkill(v domain.SkillDefinition) error {
	return r.createSkill(v, nil, "")
}

// CreateSkillForUser serializes creation with project membership revocation.
// No Skill row exists yet, so both empty and file-backed creation must lock
// the authorizing Project before inserting a unique Skill ID.
func (r *CatalogRepo) CreateSkillForUser(v domain.SkillDefinition, userID int64, loginName ...string) error {
	login := ""
	if len(loginName) > 0 {
		login = loginName[0]
	}
	return r.createSkill(v, &userID, login)
}

func (r *CatalogRepo) createSkill(v domain.SkillDefinition, writerID *int64, writerLogin string) error {
	v.FileRefs = nil
	if v.Content == "" {
		v.UpdatedAt = time.Now().UTC()
		if writerID == nil {
			return insertSkill(r.DB, v)
		}
		return r.DB.Transaction(func(tx *gorm.DB) error {
			if err := r.requireSkillFileActorInTx(tx, &v, writerID, writerLogin); err != nil {
				return err
			}
			return insertSkill(tx, v)
		})
	}
	body := []byte(v.Content)
	v.Content = ""
	return r.putSkillSnapshot(v, []SkillFileInput{{Path: "SKILL.md", Content: body}}, true, writerID, writerLogin)
}

func insertSkill(tx *gorm.DB, v domain.SkillDefinition) error {
	row := skillRow{ID: v.ID, Name: v.Name, Payload: mustJSON(v), Updated: timePtr(v.UpdatedAt)}
	err := tx.Create(&row).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrSkillExists
	}
	return err
}

// ErrSkillChanged is returned when an expected skill revision was replaced,
// changed or deleted before a write could acquire the database row lock.
var ErrSkillChanged = errors.New("skill changed; refresh and retry")

// lockedSkill is a locking read on MySQL; the in-process SQLite test store
// serializes transactions on its single connection.
func (r *CatalogRepo) lockedSkill(tx *gorm.DB, id string) (domain.SkillDefinition, error) {
	var v domain.SkillDefinition
	var row skillRow
	if err := r.locking(tx.Where("id = ?", id)).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return v, ErrSkillChanged
		}
		return v, err
	}
	if err := json.Unmarshal(row.Payload, &v); err != nil {
		return v, err
	}
	return v, nil
}

// writeExistingSkill never inserts: a deleted snapshot must not resurrect.
func writeExistingSkill(tx *gorm.DB, v domain.SkillDefinition) error {
	result := tx.Model(&skillRow{}).Where("id = ?", v.ID).Updates(map[string]any{
		"name": v.Name, "payload": mustJSON(v), "updated_at": timePtr(v.UpdatedAt),
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrSkillChanged
	}
	return nil
}

// UpdateSkillMetadata checks the exact revision seen by the caller while
// validating ownership/sharing. Only the locked current row supplies protected
// source and file fields; stale metadata edits cannot roll back a snapshot.
func (r *CatalogRepo) UpdateSkillMetadata(expected, next domain.SkillDefinition) error {
	return r.updateSkillMetadata(expected, next, nil, "")
}

// UpdateSkillMetadataForUser revalidates the authorizing project membership
// under the project row lock before changing a Skill's metadata.
func (r *CatalogRepo) UpdateSkillMetadataForUser(expected, next domain.SkillDefinition, userID int64, loginName ...string) error {
	login := ""
	if len(loginName) > 0 {
		login = loginName[0]
	}
	return r.updateSkillMetadata(expected, next, &userID, login)
}

func (r *CatalogRepo) updateSkillMetadata(expected, next domain.SkillDefinition, writerID *int64, writerLogin string) error {
	if expected.ID == "" || next.ID != expected.ID {
		return ErrSkillChanged
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.requireSkillFileActorInTx(tx, &expected, writerID, writerLogin); err != nil {
			return err
		}
		current, err := r.lockedSkill(tx, expected.ID)
		if err != nil {
			return err
		}
		if !bytes.Equal(mustJSON(current), mustJSON(expected)) {
			return ErrSkillChanged
		}
		next.Source, next.FileRefs = current.Source, current.FileRefs
		next.Files, next.Content, next.Attribution = current.Files, current.Content, current.Attribution
		next.UpdatedAt = time.Now().UTC()
		return writeExistingSkill(tx, next)
	})
}

// UpdateSkillSnapshot replaces only the source version/digest and files of
// the exact installation/revision that was downloaded. A locked current read
// also retains metadata edits committed while the download was in progress.
func (r *CatalogRepo) UpdateSkillSnapshot(expected domain.SkillDefinition, version, digest, homepage string, files []SkillFileInput) (domain.SkillDefinition, error) {
	var saved domain.SkillDefinition
	if expected.ID == "" || expected.Source == nil || len(files) == 0 {
		return saved, errors.New("skill id, source and files are required")
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		current, err := r.lockedSkill(tx, expected.ID)
		if err != nil {
			return err
		}
		if current.ProjectID != expected.ProjectID || current.Source == nil ||
			!bytes.Equal(mustJSON(current.Source), mustJSON(expected.Source)) ||
			!bytes.Equal(mustJSON(current.FileRefs), mustJSON(expected.FileRefs)) {
			return ErrSkillChanged
		}
		now := time.Now().UTC()
		next := *current.Source
		next.Version, next.ArchiveSHA256, next.UpdatedAt = version, digest, now
		if next.Homepage == "" {
			next.Homepage = homepage
		}
		current.Source = &next
		current.UpdatedAt = now
		if err := replaceSkillSnapshotFiles(tx, &current, files, now); err != nil {
			return err
		}
		saved = current
		return nil
	})
	return saved, err
}

// PutSkillSnapshot writes the skill row and its complete file set in one
// transaction, so a failed install or update leaves no partial skill and no
// half-replaced files. With create=true the id must not exist yet. Otherwise
// the caller must hold the current revision.
func (r *CatalogRepo) PutSkillSnapshot(v domain.SkillDefinition, files []SkillFileInput, create bool) error {
	return r.putSkillSnapshot(v, files, create, nil, "")
}

func (r *CatalogRepo) putSkillSnapshot(v domain.SkillDefinition, files []SkillFileInput, create bool, writerID *int64, writerLogin string) error {
	if v.ID == "" || v.Name == "" {
		return errors.New("skill id and name are required")
	}
	if len(files) == 0 {
		return errors.New("no skill files to store")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		if create {
			if err := r.requireSkillFileActorInTx(tx, &v, writerID, writerLogin); err != nil {
				return err
			}
			v.UpdatedAt = now
			if err := insertSkill(tx, v); err != nil {
				return err
			}
		} else {
			current, err := r.lockedSkill(tx, v.ID)
			if err != nil {
				return err
			}
			if !current.UpdatedAt.Equal(v.UpdatedAt) || current.ProjectID != v.ProjectID {
				return ErrSkillChanged
			}
			v.UpdatedAt = now
		}
		return replaceSkillSnapshotFiles(tx, &v, files, now)
	})
}

func replaceSkillSnapshotFiles(tx *gorm.DB, v *domain.SkillDefinition, files []SkillFileInput, now time.Time) error {
	if err := tx.Where("skill_id = ?", v.ID).Delete(&skillFileRow{}).Error; err != nil {
		return err
	}
	for _, file := range files {
		if err := writeSkillFileRow(tx, v.ID, file, now); err != nil {
			return err
		}
	}
	return refreshSkillFileRefs(tx, v, now)
}

// ErrSkillFileConflict indicates duplicate paths under the storage collation.
var ErrSkillFileConflict = errors.New("duplicate skill file path")

func writeSkillFileRow(tx *gorm.DB, skillID string, file SkillFileInput, now time.Time) error {
	if err := domain.ValidateRelativeFilePath(file.Path); err != nil {
		return err
	}
	if int64(len(file.Content)) > domain.SkillFileMaxBytes {
		return fmt.Errorf("skill 文件 %s 超过 %dMB 限制", file.Path, domain.SkillFileMaxBytes>>20)
	}
	sum := sha256.Sum256(file.Content)
	// All callers replace the entire file set. INSERT rejects duplicate
	// paths, including names that compare equal under the DB collation;
	// upsert would silently lose one entry from the verified archive.
	err := tx.Create(&skillFileRow{
		SkillID: skillID, Path: file.Path, Content: file.Content,
		Size: int64(len(file.Content)), SHA256: hex.EncodeToString(sum[:]),
		UnixMode: domain.NormalizeSkillFileMode(file.Mode), Updated: &now,
	}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return fmt.Errorf("%w: %s", ErrSkillFileConflict, file.Path)
	}
	return err
}

// DeleteSkillFile removes one binary file and refreshes the manifest.
func (r *CatalogRepo) DeleteSkillFile(skillID, path string) error {
	return r.deleteSkillFile(skillID, path, nil, nil, "")
}

// DeleteSkillFileWhenCurrent enforces the same revision and source guard for
// a regular catalog file deletion.
func (r *CatalogRepo) DeleteSkillFileWhenCurrent(expected domain.SkillDefinition, path string) error {
	return r.deleteSkillFile(expected.ID, path, &expected, nil, "")
}

// DeleteSkillFileWhenCurrentForUser serializes deletion with project member
// revocation and revalidates live write access inside the same transaction.
func (r *CatalogRepo) DeleteSkillFileWhenCurrentForUser(expected domain.SkillDefinition, path string, userID int64, loginName ...string) error {
	login := ""
	if len(loginName) > 0 {
		login = loginName[0]
	}
	return r.deleteSkillFile(expected.ID, path, &expected, &userID, login)
}

func (r *CatalogRepo) deleteSkillFile(skillID, path string, expected *domain.SkillDefinition, writerID *int64, writerLogin string) error {
	if skillID == "" || path == "" {
		return errors.New("skill id and path are required")
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.requireSkillFileActorInTx(tx, expected, writerID, writerLogin); err != nil {
			return err
		}
		skill, err := r.lockedSkill(tx, skillID)
		if err != nil {
			return err
		}
		if expected != nil && (skill.Source != nil || !bytes.Equal(mustJSON(skill), mustJSON(*expected))) {
			return ErrSkillChanged
		}
		now := time.Now().UTC()
		if err := tx.Where("skill_id = ? AND path = ?", skillID, path).Delete(&skillFileRow{}).Error; err != nil {
			return err
		}
		return refreshSkillFileRefs(tx, &skill, now)
	})
}

// DeleteSkillFiles removes every binary file of a skill without touching the
// payload manifest (used when the whole skill row goes away).
func (r *CatalogRepo) DeleteSkillFiles(skillID string) error {
	return r.DB.Where("skill_id = ?", skillID).Delete(&skillFileRow{}).Error
}

// refreshSkillFileRefs rewrites the fileRefs manifest on the skill payload
// from the skill_files table, which is the source of truth.
func refreshSkillFileRefs(tx *gorm.DB, skill *domain.SkillDefinition, now time.Time) error {
	var rows []skillFileRow
	if err := tx.Where("skill_id = ?", skill.ID).Order("path").Find(&rows).Error; err != nil {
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
	return writeExistingSkill(tx, *skill)
}
