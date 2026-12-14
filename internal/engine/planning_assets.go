package engine

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"agentflow/internal/domain"
)

type SOPPlanAssets = domain.SOPPlanAssets

// DescribeSOPAssets follows actual role bindings, including embedded template
// roles and nested LOOPs. Hidden or unresolved references never become hints
// about the names or identifiers of other projects' assets.
func (e *Engine) DescribeSOPAssets(wf domain.WorkflowDefinition, projectID string, userID int64) (SOPPlanAssets, error) {
	var out SOPPlanAssets
	hash := sha256.New()
	sign := json.NewEncoder(hash)
	seen := map[string]bool{}
	var walk func(domain.WorkflowDefinition) error
	walk = func(flow domain.WorkflowDefinition) error {
		if seen[flow.ID] {
			return nil
		}
		if len(seen) >= 64 {
			return fmt.Errorf("子 LOOP 过多，请先拆分后再规划")
		}
		seen[flow.ID] = true
		if err := sign.Encode(flow); err != nil {
			return err
		}
		out.ProjectCredentials += len(flow.ProjectCredentialIDs)
		out.Notifications = out.Notifications || len(flow.Notifications) > 0
		roles := map[string]bool{}
		for _, n := range flow.Nodes {
			out.Notifications = out.Notifications || len(n.Notifications) > 0
			if len(n.KnowledgeRefs) > 0 {
				out.Knowledge = true
			}
			switch n.Type {
			case "approval":
				label := n.Name
				if n.Approvers.Empty() {
					label += " · 项目可写成员"
				} else {
					for _, r := range n.Approvers.Roles {
						label += " · " + map[string]string{"owner": "项目负责人", "maintainer": "维护者", "member": "项目成员", "responsible": "执行责任人"}[r]
					}
					if len(n.Approvers.UserIDs) > 0 {
						label += fmt.Sprintf(" · 指定 %d 人", len(n.Approvers.UserIDs))
					}
				}
				out.Gates = append(out.Gates, label)
			case "script", "command":
				out.Scripts = append(out.Scripts, n.Name)
			case "sop":
				child, ok := e.repo.Workflow(n.SOPWorkflowID)
				if !ok || child.Status == "archived" || !(child.ProjectID == projectID || child.Generic || child.Shared) {
					return fmt.Errorf("子 LOOP 不可用，请检查共享范围和状态")
				}
				if err := walk(child); err != nil {
					return err
				}
			case "agent":
				if roles[n.AgentID] {
					continue
				}
				roles[n.AgentID] = true
				role, ok := workflowAgent(e.repo, flow, n.AgentID)
				if !ok || (!flow.Generic && !domain.IsPreviewBuildAgent(n.AgentID) && !role.Shared && role.ProjectID != projectID) {
					return fmt.Errorf("角色无法在该项目使用，请检查共享范围")
				}
				if err := sign.Encode(role); err != nil {
					return err
				}
				out.Roles = append(out.Roles, role.Name)
				assets := e.catalogRoleAssets(role, projectID, userID, false)
				if len(assets.Rules) < len(role.Rules) || len(assets.Skills) < len(role.Skills) || len(assets.MCPServers) < len(role.MCPServers) {
					out.Missing = append(out.Missing, role.Name+" · 有未配置或不可访问的规则、技能或 MCP")
				}
				e.appendWorkflowGlobalRules(&assets, projectID, flow.ID)
				sort.Slice(assets.Rules, func(i, j int) bool { return assets.Rules[i].ID < assets.Rules[j].ID })
				for _, v := range assets.Rules {
					out.Rules = append(out.Rules, cmp.Or(v.Name, v.ID))
					_ = sign.Encode(v)
				}
				for _, v := range assets.Skills {
					out.Skills = append(out.Skills, cmp.Or(v.Name, v.ID))
					_ = sign.Encode(v)
				}
				for _, v := range assets.MCPServers {
					label := cmp.Or(v.Name, v.ID)
					if v.Scope == "personal" {
						label = "执行人的个人 MCP"
					}
					out.Tools = append(out.Tools, label)
					_ = sign.Encode([]any{v.ID, v.UpdatedAt})
				}
				if role.PlatformMCP {
					out.Tools = append(out.Tools, "LoopForge 平台")
				}
				out.Knowledge = out.Knowledge || role.KnowledgeBase
				for _, g := range role.Verification {
					label := cmp.Or(g.Name, g.ID)
					if g.Required {
						label += " · 必须通过"
					}
					out.Gates = append(out.Gates, label)
					if g.Mode == "command" {
						out.Scripts = append(out.Scripts, cmp.Or(g.Name, g.ID))
					}
				}
				for _, g := range role.Interventions {
					out.Gates = append(out.Gates, cmp.Or(g.Name, g.ID))
				}
				for _, g := range role.Hooks {
					out.Scripts = append(out.Scripts, cmp.Or(g.Name, g.ID))
				}
			}
		}
		return nil
	}
	if err := walk(wf); err != nil {
		return SOPPlanAssets{}, err
	}
	if out.Knowledge {
		connected := false
		for _, conn := range e.repo.ListKnowledgeConnectors(userID) {
			if conn.Enabled {
				connected = true
				break
			}
		}
		if !connected {
			out.Missing = append(out.Missing, "执行人尚未启用知识库连接")
		}
	}
	for _, field := range []*[]string{&out.Roles, &out.Rules, &out.Skills, &out.Tools, &out.Gates, &out.Scripts, &out.Missing} {
		slices.Sort(*field)
		*field = slices.Compact(*field)
	}
	out.Fingerprint = fmt.Sprintf("%x", hash.Sum(nil))
	return out, nil
}
