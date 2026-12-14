package repo

import (
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

func (r *CatalogRepo) MCPFileRefs(mcpID string) []domain.MCPFileRef {
	refs, _ := mcpFiles.manifest(r.DB, mcpID)
	return refs
}

func (r *CatalogRepo) MCPFileContent(mcpID, filePath string) ([]byte, bool) {
	return mcpFiles.content(r.DB, mcpID, filePath)
}

func (r *CatalogRepo) MCPFileContents(mcpID string) map[string][]byte {
	return mcpFiles.contents(r.DB, mcpID)
}

// PutMCPFiles stores one complete uploaded stdio MCP source tree.
func (r *CatalogRepo) PutMCPFiles(mcpID string, files []SkillFileInput) error {
	if mcpID == "" {
		return errors.New("MCP id is required")
	}
	if len(files) == 0 {
		return errors.New("no MCP files to store")
	}
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if _, ok := payloadOne[domain.MCPServerDefinition](tx, "mcp_servers", mcpID); !ok {
			return fmt.Errorf("MCP %s not found", mcpID)
		}
		if err := mcpFiles.replace(tx, mcpID, files, now); err != nil {
			return err
		}
		return refreshMCPFileRefs(tx, mcpID, now)
	})
}

func (r *CatalogRepo) DeleteMCPFile(mcpID, filePath string) error {
	if mcpID == "" || filePath == "" {
		return errors.New("MCP id and path are required")
	}
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("mcp_id = ? AND path = ?", mcpID, filePath).Delete(&mcpFileRow{}).Error; err != nil {
			return err
		}
		return refreshMCPFileRefs(tx, mcpID, now)
	})
}

func refreshMCPFileRefs(tx *gorm.DB, mcpID string, now time.Time) error {
	server, ok := payloadOne[domain.MCPServerDefinition](tx, "mcp_servers", mcpID)
	if !ok {
		return fmt.Errorf("MCP %s not found", mcpID)
	}
	refs, err := mcpFiles.manifest(tx, mcpID)
	if err != nil {
		return err
	}
	server.FileRefs, server.UpdatedAt = refs, now
	return upsert(tx, "mcp_servers", map[string]any{"id": server.ID, "name": server.Name, "payload": mustJSON(server), "updated_at": timePtr(now)})
}
