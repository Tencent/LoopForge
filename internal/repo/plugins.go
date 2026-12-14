package repo

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PluginsRepo struct {
	*deps
	projects *ProjectsRepo
	catalog  *CatalogRepo
}

// The ID + version identifies an immutable manifest. Only availability and
// assignments can change. A project has one selected version per plugin.
type pluginVersionRow struct {
	PluginID  string    `gorm:"primaryKey;size:64"`
	Version   string    `gorm:"primaryKey;size:64"`
	Manifest  []byte    `gorm:"type:json;not null"`
	Enabled   bool      `gorm:"not null"`
	UpdatedAt time.Time `gorm:"autoUpdateTime:false;not null"`
}

func (pluginVersionRow) TableName() string { return "plugin_versions" }

type projectPluginRow struct {
	ProjectID string `gorm:"primaryKey;size:64"`
	PluginID  string `gorm:"primaryKey;size:64;index:idx_project_plugins_version,priority:1"`
	Version   string `gorm:"size:64;not null;index:idx_project_plugins_version,priority:2"`
}

func (projectPluginRow) TableName() string { return "project_plugins" }

type pluginChangeRow struct {
	Sequence   uint64    `gorm:"primaryKey;autoIncrement;index:idx_plugin_changes,priority:2"`
	PluginID   string    `gorm:"size:64;not null;index:idx_plugin_changes,priority:1"`
	Version    string    `gorm:"size:64;not null"`
	Action     string    `gorm:"size:16;not null"`
	ActorID    int64     `gorm:"not null"`
	Enabled    bool      `gorm:"not null"`
	ProjectIDs []byte    `gorm:"type:json;not null"`
	ChangedAt  time.Time `gorm:"not null"`
}

func (pluginChangeRow) TableName() string { return "plugin_changes" }

var (
	ErrPluginExists  = errors.New("该插件版本已安装，修改清单请发布新版本")
	ErrPluginMissing = errors.New("未找到该插件版本")
	ErrPluginProject = errors.New("授权项目不存在、已归档或重复")
	ErrPluginMCP     = errors.New("MCP 服务不可用、属于个人或未开放给所选项目")
	ErrPluginAccess  = errors.New("没有该项目的插件访问权限")
	ErrPluginInvalid = errors.New("插件清单或授权参数无效")
)

func (row pluginVersionRow) entry() (domain.PluginEntry, error) {
	var m domain.PluginManifest
	if err := json.Unmarshal(row.Manifest, &m); err != nil {
		return domain.PluginEntry{}, err
	}
	if m.ID != row.PluginID || m.Version != row.Version || m.Validate() != nil {
		return domain.PluginEntry{}, ErrPluginInvalid
	}
	return domain.PluginEntry{PluginManifest: m, Enabled: row.Enabled, UpdatedAt: row.UpdatedAt.UTC()}, nil
}

// PluginVersions and PluginHistory are only exposed by admin routes.
func (r *PluginsRepo) PluginVersions(ctx context.Context) ([]domain.PluginVersion, error) {
	out := []domain.PluginVersion{}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var versions []pluginVersionRow
		if err := tx.Order("plugin_id, updated_at DESC, version DESC").Find(&versions).Error; err != nil {
			return err
		}
		var grants []projectPluginRow
		if err := tx.Order("project_id").Find(&grants).Error; err != nil {
			return err
		}
		ids := map[[2]string][]string{}
		for _, g := range grants {
			k := [2]string{g.PluginID, g.Version}
			ids[k] = append(ids[k], g.ProjectID)
		}
		for _, v := range versions {
			item, err := v.entry()
			if err != nil {
				return err
			}
			out = append(out, domain.PluginVersion{PluginEntry: item, ProjectIDs: append([]string{}, ids[[2]string{v.PluginID, v.Version}]...)})
		}
		return nil
	})
	return out, err
}

func (r *PluginsRepo) ProjectPlugins(ctx context.Context, projectID string, actorID int64, admin bool) ([]domain.PluginEntry, error) {
	out := []domain.PluginEntry{}
	if actorID <= 0 || projectID == "" {
		return nil, ErrPluginAccess
	}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project, err := r.projects.projectWithMembersInTx(tx, projectID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPluginAccess
		}
		if err != nil {
			return err
		}
		if project.ID != projectID || project.ArchivedAt != nil || (!admin && !project.HasMember(actorID)) {
			return ErrPluginAccess
		}
		var versions []pluginVersionRow
		if err := tx.Table("plugin_versions AS v").Select("v.*").
			Joins("JOIN project_plugins AS p ON p.plugin_id = v.plugin_id AND p.version = v.version").
			Where("p.project_id = ? AND v.enabled = ?", projectID, true).Order("v.plugin_id").Find(&versions).Error; err != nil {
			return err
		}
		var mcpIDs []string
		for _, v := range versions {
			item, err := v.entry()
			if err != nil {
				return err
			}
			if item.MCPServerID != "" {
				mcpIDs = append(mcpIDs, item.MCPServerID)
			}
			out = append(out, item)
		}
		// Recheck the live scope on every read. A reference stops appearing
		// immediately when the MCP is removed or made private.
		scopes, err := r.catalog.pluginMCPScopes(tx, mcpIDs, false)
		if err != nil {
			return err
		}
		out = slices.DeleteFunc(out, func(v domain.PluginEntry) bool {
			return v.MCPServerID != "" && !scopes[v.MCPServerID].allows(projectID)
		})
		return nil
	})
	return out, err
}

func (r *PluginsRepo) InstallPlugin(ctx context.Context, actorID int64, m domain.PluginManifest, enabled bool, ids []string) (domain.PluginVersion, error) {
	if m.Validate() != nil {
		return domain.PluginVersion{}, ErrPluginInvalid
	}
	return r.writePlugin(ctx, actorID, m.ID, m.Version, enabled, ids, &m)
}
func (r *PluginsRepo) SetPluginGrants(ctx context.Context, actorID int64, id, version string, enabled bool, ids []string) (domain.PluginVersion, error) {
	return r.writePlugin(ctx, actorID, id, version, enabled, ids, nil)
}

// Lock every version of this ID in one order. Assignment changes, the
// affected versions' timestamps and all audit snapshots commit together.
func (r *PluginsRepo) writePlugin(ctx context.Context, actorID int64, id, version string, enabled bool, projectIDs []string, install *domain.PluginManifest) (domain.PluginVersion, error) {
	var result domain.PluginVersion
	if actorID <= 0 || !domain.ValidPluginID(id) || !domain.ValidPluginVersion(version) || (!enabled && len(projectIDs) > 0) {
		return result, ErrPluginInvalid
	}
	ids := append([]string{}, projectIDs...)
	slices.Sort(ids)
	for i, p := range ids {
		if domain.ValidateResourceID(p) != nil || (i > 0 && ids[i-1] == p) {
			return result, ErrPluginProject
		}
	}
	err := RetryDeadlock(func() error {
		return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var versions []pluginVersionRow
			if err := r.locking(tx).Where("plugin_id = ?", id).Order("version").Find(&versions).Error; err != nil {
				return err
			}
			idx := slices.IndexFunc(versions, func(v pluginVersionRow) bool { return v.Version == version })
			if install != nil && idx >= 0 {
				return ErrPluginExists
			}
			if install == nil && idx < 0 {
				return ErrPluginMissing
			}
			now := time.Now().UTC().Truncate(time.Millisecond)
			action := "grant"
			var m domain.PluginManifest
			if install != nil {
				m = *install
				action = "install"
			} else {
				entry, err := versions[idx].entry()
				if err != nil {
					return err
				}
				m = entry.PluginManifest
				if entry.Enabled != enabled {
					if enabled {
						action = "enable"
					} else {
						action = "disable"
					}
				}
			}
			if err := r.projects.lockPluginProjects(tx, ids); err != nil {
				return err
			}
			// Always allow disabling or revoking a broken binding.
			if m.MCPServerID != "" && (install != nil || enabled && (len(ids) > 0 || action == "enable")) {
				scopes, err := r.catalog.pluginMCPScopes(tx, []string{m.MCPServerID}, true)
				if err != nil {
					return err
				}
				scope := scopes[m.MCPServerID]
				if !scope.allows(scope.ProjectID) {
					return ErrPluginMCP
				}
				for _, p := range ids {
					if !scope.allows(p) {
						return ErrPluginMCP
					}
				}
			}
			if install != nil {
				payload, err := json.Marshal(m)
				if err != nil {
					return err
				}
				if err := tx.Create(&pluginVersionRow{PluginID: id, Version: version, Manifest: payload, Enabled: enabled, UpdatedAt: now}).Error; err != nil {
					if errors.Is(err, gorm.ErrDuplicatedKey) {
						return ErrPluginExists
					}
					return err
				}
			}
			if err := r.replacePluginGrants(tx, id, version, ids, enabled, action, actorID, now); err != nil {
				return err
			}
			result = domain.PluginVersion{PluginEntry: domain.PluginEntry{PluginManifest: m, Enabled: enabled, UpdatedAt: now}, ProjectIDs: ids}
			return nil
		})
	})
	return result, err
}

func (r *PluginsRepo) replacePluginGrants(tx *gorm.DB, id, version string, ids []string, enabled bool, action string, actorID int64, now time.Time) error {
	var prior []projectPluginRow
	if err := r.locking(tx).Where("plugin_id = ?", id).Order("project_id").Find(&prior).Error; err != nil {
		return err
	}
	// Switching a project also changes the old version's grants. Preserve
	// its other projects and record the resulting assignment for both.
	displaced := map[string]bool{}
	remaining := map[string][]string{}
	for _, row := range prior {
		if row.Version == version {
			continue
		}
		if _, found := slices.BinarySearch(ids, row.ProjectID); found {
			displaced[row.Version] = true
			continue
		}
		remaining[row.Version] = append(remaining[row.Version], row.ProjectID)
	}
	if err := tx.Where("plugin_id = ? AND version = ?", id, version).Delete(&projectPluginRow{}).Error; err != nil {
		return err
	}
	var grants []projectPluginRow
	for _, p := range ids {
		grants = append(grants, projectPluginRow{PluginID: id, Version: version, ProjectID: p})
	}
	if len(grants) > 0 {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "plugin_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"version"}),
		}).CreateInBatches(&grants, 200).Error; err != nil {
			return err
		}
	}
	record := func(v, action string, enabled bool, projects []string) error {
		if err := tx.Model(&pluginVersionRow{}).Where("plugin_id = ? AND version = ?", id, v).Updates(map[string]any{"updated_at": now, "enabled": enabled}).Error; err != nil {
			return err
		}
		body, err := json.Marshal(append([]string{}, projects...))
		if err != nil {
			return err
		}
		return tx.Create(&pluginChangeRow{PluginID: id, Version: v, Action: action, ActorID: actorID, ProjectIDs: body, Enabled: enabled, ChangedAt: now}).Error
	}
	for v := range displaced {
		if err := record(v, "switch", true, remaining[v]); err != nil {
			return err
		}
	}
	return record(version, action, enabled, ids)
}

func (r *PluginsRepo) PluginHistory(ctx context.Context, id string) ([]domain.PluginChange, error) {
	if !domain.ValidPluginID(id) {
		return nil, ErrPluginInvalid
	}
	var rows []struct {
		Manifest   []byte
		Enabled    bool
		ActorID    int64
		Action     string
		ChangedAt  time.Time
		ProjectIDs []byte
	}
	if err := r.DB.WithContext(ctx).Table("plugin_changes AS c").Select("c.enabled,c.actor_id,c.action,c.changed_at,c.project_ids,v.manifest").
		Joins("JOIN plugin_versions AS v ON v.plugin_id=c.plugin_id AND v.version=c.version").
		Where("c.plugin_id = ?", id).Order("c.sequence DESC").Limit(100).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.PluginChange, 0, len(rows))
	for _, row := range rows {
		var change domain.PluginChange
		if err := json.Unmarshal(row.Manifest, &change.PluginManifest); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.ProjectIDs, &change.ProjectIDs); err != nil {
			return nil, err
		}
		change.Enabled, change.ActorID, change.Action, change.UpdatedAt = row.Enabled, row.ActorID, row.Action, row.ChangedAt.UTC()
		out = append(out, change)
	}
	return out, nil
}
