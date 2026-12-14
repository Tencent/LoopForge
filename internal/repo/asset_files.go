package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// Asset manifests live in the parent payload. Only the file access pattern is
// shared. The two repositories keep their existing keys, byte limits and tables.
type assetFiles struct {
	table, owner, kind string
	limit              int64
}

var (
	skillFiles = assetFiles{"skill_files", "skill_id", "skill", domain.SkillFileMaxBytes}
	mcpFiles   = assetFiles{"mcp_files", "mcp_id", "MCP", domain.MCPFileMaxBytes}
)

func (a assetFiles) rows(db *gorm.DB, id string) *gorm.DB {
	return db.Table(a.table).Where(a.owner+" = ?", id)
}

// Listing and refreshing the manifest must never load the blobs.
func (a assetFiles) manifest(db *gorm.DB, id string) ([]domain.AssetFileRef, error) {
	refs := make([]domain.AssetFileRef, 0)
	err := a.rows(db, id).Select("path, size, sha256, unix_mode AS mode, updated_at").Order("path").Scan(&refs).Error
	if err != nil {
		return nil, err
	}
	return refs, nil
}

func (a assetFiles) content(db *gorm.DB, id, path string) ([]byte, bool) {
	var file struct{ Content []byte }
	err := a.rows(db, id).Select("content").Where("path = ?", path).Take(&file).Error
	return file.Content, err == nil
}

func (a assetFiles) contents(db *gorm.DB, id string) map[string][]byte {
	var files []struct {
		Path    string
		Content []byte
	}
	if err := a.rows(db, id).Select("path, content").Find(&files).Error; err != nil {
		return nil
	}
	out := make(map[string][]byte, len(files))
	for _, f := range files {
		out[f.Path] = f.Content
	}
	return out
}

// The caller owns the transaction and must update the parent payload in it.
func (a assetFiles) replace(tx *gorm.DB, id string, files []SkillFileInput, now time.Time) error {
	if err := a.rows(tx, id).Delete(nil).Error; err != nil {
		return err
	}
	for _, file := range files {
		if err := domain.ValidateRelativeFilePath(file.Path); err != nil {
			return err
		}
		size := int64(len(file.Content))
		if size > a.limit {
			return fmt.Errorf("%s 文件 %s 超过 %dMB 限制", a.kind, file.Path, a.limit>>20)
		}
		sum := sha256.Sum256(file.Content)
		if err := upsert(tx, a.table, map[string]any{
			a.owner: id, "path": file.Path, "content": file.Content, "size": size,
			"sha256": hex.EncodeToString(sum[:]), "unix_mode": domain.NormalizeSkillFileMode(file.Mode), "updated_at": &now,
		}); err != nil {
			return err
		}
	}
	return nil
}
