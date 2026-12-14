package repo

import "gorm.io/gorm"

type pluginMCPScope struct {
	ID        string
	Scope     string
	ProjectID string
}

func (m pluginMCPScope) allows(project string) bool {
	if m.ID == "" || (m.Scope != "" && m.Scope != "project") {
		return false
	}
	if m.ProjectID == "" {
		return m.Scope == ""
	}
	return m.ProjectID == project
}

// Return just the identity and scope. Never pass through MCP credentials,
// server URLs, files, environment variables or installation commands.
func (r *CatalogRepo) pluginMCPScopes(tx *gorm.DB, ids []string, lock bool) (map[string]pluginMCPScope, error) {
	out := make(map[string]pluginMCPScope, len(ids))
	for start := 0; start < len(ids); start += 250 {
		var rows []pluginMCPScope
		q := tx.Model(&mcpServerRow{}).Select("id, "+r.sqlPayloadJSONText("scope")+" AS scope, "+r.sqlPayloadJSONText("projectId")+" AS project_id").
			Where("id IN ?", ids[start:min(start+250, len(ids))])
		if lock {
			q = r.locking(q)
		}
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.ID] = row
		}
	}
	return out, nil
}
