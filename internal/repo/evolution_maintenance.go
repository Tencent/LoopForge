package repo

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"agentflow/internal/domain"
)

func (r *CatalogRepo) MaintenanceCatalog(ctx context.Context, project string) (domain.MaintenanceCatalog, error) {
	return r.maintenanceCatalog(ctx, project, "")
}

// Only published agent / approval workflows are eligible for a rollout.
// The execution path must not deserialize unrelated workflows and agents
// in large projects. Full nested traversal is still required for the editor.
func (r *CatalogRepo) FlowRolloutCatalog(ctx context.Context, project, workflow string) (domain.MaintenanceCatalog, error) {
	if workflow == "" {
		return domain.MaintenanceCatalog{}, ErrEvoStale
	}
	return r.maintenanceCatalog(ctx, project, workflow)
}

func (r *CatalogRepo) maintenanceCatalog(ctx context.Context, project, workflow string) (domain.MaintenanceCatalog, error) {
	index := domain.MaintenanceCatalog{Workflows: map[string]domain.WorkflowDefinition{}, Roles: map[string]domain.AgentDefinition{}, Rules: map[string]domain.DependencyInfo{}, Skills: map[string]domain.DependencyInfo{}, Tools: map[string]domain.DependencyInfo{}, Globals: map[string][]string{}}
	db := r.DB.WithContext(ctx)
	text := r.sqlPayloadJSONText
	scope := text("projectId") + " = ? OR CAST(" + text("shared") + " AS CHAR) IN ('true','1')"
	var flows []workflowRow
	flowQuery := db.Table("workflows").Where(scope, project)
	if workflow != "" {
		flowQuery = flowQuery.Where("id = ?", workflow)
	}
	if err := flowQuery.Select("payload").Find(&flows).Error; err != nil {
		return index, err
	}
	ids := map[string]bool{}
	for _, row := range flows {
		var wf domain.WorkflowDefinition
		if err := json.Unmarshal(row.Payload, &wf); err != nil {
			return index, err
		}
		if wf.Status == "archived" || wf.Generic || wf.ProjectID != project && !wf.Shared {
			continue
		}
		index.Workflows[wf.ID] = wf
		for _, node := range wf.Nodes {
			if node.Type == "agent" && node.AgentID != "" {
				ids[node.AgentID] = true
			}
		}
	}
	var roleIDs []string
	for id := range ids {
		roleIDs = append(roleIDs, id)
	}
	if len(roleIDs) > 0 {
		var roles []agentRow
		if err := db.Table("agents").Where(scope, project).Where("id IN ?", roleIDs).Select("payload").Find(&roles).Error; err != nil {
			return index, err
		}
		for _, row := range roles {
			var a domain.AgentDefinition
			if err := json.Unmarshal(row.Payload, &a); err != nil {
				return index, err
			}
			if a.ProjectID == project || a.Shared {
				index.Roles[a.ID] = a
			}
		}
	}
	var skills, tools, rules []string
	if workflow != "" {
		for _, a := range index.Roles {
			skills = append(skills, a.Skills...)
			tools = append(tools, a.MCPServers...)
			rules = append(rules, a.Rules...)
		}
	}
	for _, table := range []string{"rules", "skills", "mcp_servers"} {
		query := db.Table(table)
		fields := "id,name," + text("updatedAt") + " AS edited"
		dst := index.Rules
		switch table {
		case "rules":
			query = query.Where(scope, project)
			if workflow != "" {
				query = query.Where("id IN ? OR CAST("+text("global")+" AS CHAR) IN ('true','1')", rules)
			}
			fields += ",CASE WHEN CAST(" + text("global") + " AS CHAR) IN ('true','1') THEN " + text("workflowIds") + " END AS targets"
		case "skills":
			query = query.Where(scope, project)
			if workflow != "" {
				if len(skills) == 0 {
					continue
				}
				query = query.Where("id IN ?", skills)
			}
			dst = index.Skills
		case "mcp_servers":
			if workflow != "" {
				if len(tools) == 0 {
					continue
				}
				query = query.Where("id IN ? OR "+text("marketId")+" IN ?", tools, tools)
			}
			query = query.Where("COALESCE("+text("scope")+",'') = 'project' AND "+text("projectId")+" = ?", project)
			fields += "," + text("marketId") + " AS market"
			dst = index.Tools
		}
		var rows []struct{ ID, Name, Edited, Targets, Market string }
		if err := query.Select(fields).Order("id").Scan(&rows).Error; err != nil {
			return index, err
		}
		for _, row := range rows {
			info := domain.DependencyInfo{ID: row.ID, Name: row.Name}
			if row.Edited != "" {
				at, err := time.Parse(time.RFC3339Nano, row.Edited)
				if err != nil {
					return index, fmt.Errorf("invalid asset timestamp in %s", table)
				}
				info.UpdatedAt = at
			}
			dst[row.ID] = info
			if row.Market != "" {
				if _, exists := dst[row.Market]; !exists {
					dst[row.Market] = info
				}
			}
			if row.Targets != "" {
				var targets []string
				if err := json.Unmarshal([]byte(row.Targets), &targets); err != nil {
					return index, err
				}
				for _, id := range targets {
					index.Globals[id] = append(index.Globals[id], row.ID)
				}
			}
		}
	}
	if workflow != "" && len(rules) == 0 && len(skills) == 0 {
		return index, nil
	}
	for _, t := range r.GenericTemplates() {
		index.Workflows[t.Workflow.ID] = t.Workflow
		for _, rule := range t.Rules {
			if _, ok := index.Rules[rule.ID]; !ok {
				index.Rules[rule.ID] = domain.DependencyInfo{ID: rule.ID, Name: rule.Name, UpdatedAt: rule.UpdatedAt}
			}
		}
		for _, skill := range t.Skills {
			if _, ok := index.Skills[skill.ID]; !ok {
				index.Skills[skill.ID] = domain.DependencyInfo{ID: skill.ID, Name: skill.Name, UpdatedAt: skill.UpdatedAt}
			}
		}
	}
	return index, nil
}
