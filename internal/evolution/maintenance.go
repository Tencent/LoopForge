package evolution

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
)

type AssetImpact struct {
	Kind    string    `json:"kind"`
	Name    string    `json:"name"`
	Node    string    `json:"node"`
	Edited  time.Time `json:"edited"`
	Checks  int       `json:"checks,omitempty"`
	Missing bool      `json:"missing,omitempty"`
}

type MaintenanceReview struct {
	EvidenceVersion int           `json:"evidenceVersion,omitempty"`
	WorkflowID      string        `json:"workflowId"`
	Name            string        `json:"name"`
	Saved           time.Time     `json:"saved"`
	Version         int           `json:"version"`
	Revision        int           `json:"revision"`
	Impacts         []AssetImpact `json:"impacts"`
	Digest          string        `json:"digest"`
	ExistingGates   int           `json:"existingGates"`
	OldNodes        int           `json:"oldNodes"`
	OldEdges        int           `json:"oldEdges"`
	NewEdges        int           `json:"newEdges"`
	Instructions    string        `json:"instructions"`
	UpdatedIDs      []string      `json:"-"`
	UpdatedSteps    []string      `json:"updatedSteps,omitempty"`
	OwnerGate       bool          `json:"ownerGate"`
	Blocker         string        `json:"blocker,omitempty"`
}

// Compare catalog timestamps with the persisted workflow revision, not the
// viewer's last visit. Reachable subflows are scanned once per direct step.
func ReviewMaintenance(index domain.MaintenanceCatalog, wf domain.WorkflowDefinition, ownerID int64, b domain.EvoBenchmark) (MaintenanceReview, domain.WorkflowDefinition) {
	review := MaintenanceReview{WorkflowID: wf.ID, Name: wf.Name, Version: wf.Version, Revision: wf.Revision, Saved: wf.UpdatedAt,
		OldNodes: len(wf.Nodes), OldEdges: len(wf.Edges), OwnerGate: ownerID != 0}
	affected := map[string]bool{}
	var keys []string
	seenImpact := map[string]bool{}
	add := func(kind, id string, node domain.WorkflowNode, info domain.DependencyInfo, checks int) {
		missing := info.ID == ""
		if !missing && !info.UpdatedAt.After(wf.UpdatedAt) {
			return
		}
		key := kind + "\x00" + id + "\x00" + node.ID
		if seenImpact[key] {
			return
		}
		seenImpact[key] = true
		keys = append(keys, key)
		item := AssetImpact{Kind: kind, Name: info.Name, Node: node.Name, Edited: info.UpdatedAt, Checks: checks, Missing: missing}
		if missing {
			item.Name = "不可用或不在项目范围内"
			review.Blocker = "先恢复缺少的依赖，或在原流程中选择可用资产。"
		}
		review.Impacts = append(review.Impacts, item)
		affected[node.ID] = true
	}
	for _, root := range wf.Nodes {
		if root.Type == "approval" {
			review.ExistingGates++
		}
		seen := map[string]bool{wf.ID: true}
		var visit func(domain.WorkflowNode, string)
		visit = func(n domain.WorkflowNode, flowID string) {
			if n.Type == "sop" {
				child, ok := index.Workflows[n.SOPWorkflowID]
				add("loop", n.SOPWorkflowID, root, domain.DependencyInfo{ID: child.ID, Name: child.Name, UpdatedAt: child.UpdatedAt}, 0)
				if !ok || seen[n.SOPWorkflowID] || child.Generic || child.ProjectID != wf.ProjectID {
					return
				}
				seen[child.ID] = true
				for _, next := range child.Nodes {
					visit(next, child.ID)
				}
				return
			}
			if n.Type != "agent" || domain.IsPreviewBuildAgent(n.AgentID) {
				return
			}
			role := index.Roles[n.AgentID]
			commands := 0
			for _, g := range role.Verification {
				if g.Mode == "command" {
					commands += len(g.Commands)
				}
			}
			add("agent", n.AgentID, root, domain.DependencyInfo{ID: role.ID, Name: role.Name, UpdatedAt: role.UpdatedAt}, commands)
			for _, id := range slices.Concat(role.Rules, index.Globals[flowID]) {
				add("rule", id, root, index.Rules[id], 0)
			}
			for _, id := range role.Skills {
				add("skill", id, root, index.Skills[id], 0)
			}
			for _, id := range role.MCPServers {
				add("mcp", id, root, index.Tools[id], 0)
			}
		}
		visit(root, wf.ID)
	}
	signals, extra := recurringChecks(wf, b)
	if len(signals) > 0 {
		review.EvidenceVersion = b.Version
		review.Impacts = append(signals, review.Impacts...)
		markHandoffs(wf, affected)
	}
	if len(review.Impacts) == 0 {
		return review, domain.WorkflowDefinition{}
	}
	// Global rules target a specific workflow ID. A copy would otherwise
	// silently stop applying them. Never rewrite those bindings here.
	if len(index.Globals[wf.ID]) > 0 {
		review.Blocker = "此流程绑定按 ID 生效的全局规则。请在原流程设计器中维护，避免副本遗漏约束。"
	}
	for _, n := range wf.Nodes {
		if strings.HasPrefix(n.ID, "asset-review-") {
			review.Blocker = "此候选已有复核步骤，请在设计器中合并最新变更。"
		}
	}
	review.Instructions = "执行前核对本步骤最新角色、规则、工具授权和验证命令。只在已有授权范围内执行，逐项记录验证结果及证据路径。缺少条件时停止并说明原因。" + extra
	candidate := wf
	candidate.Nodes = slices.Clone(wf.Nodes)
	candidate.Edges = slices.Clone(wf.Edges)
	hasParent := map[string]bool{}
	for _, edge := range wf.Edges {
		hasParent[edge.Target] = true
	}
	for i, n := range candidate.Nodes {
		if affected[n.ID] && n.Type == "agent" {
			candidate.Nodes[i].NodePrompt = strings.TrimSpace(n.NodePrompt + "\n" + review.Instructions)
			review.UpdatedSteps = append(review.UpdatedSteps, n.Name)
			review.UpdatedIDs = append(review.UpdatedIDs, n.ID)
		}
		if !hasParent[n.ID] {
			review.NewEdges++
		}
	}
	if review.NewEdges == 0 {
		review.Blocker = "流程没有入口，请先修复节点依赖。"
	}
	// Include the complete source graph and asset IDs in the confirmation
	// token without sending prompt text or tool configuration in the list.
	raw, _ := json.Marshal([]any{wf, ownerID, review, keys})
	review.Digest = fmt.Sprintf("%x", sha256.Sum256(raw))
	prefix := review.Digest[:20]
	gate := domain.WorkflowNode{ID: "asset-review-" + prefix, Type: "approval", Name: "核对资产变更与执行权限",
		TaskPrompt: "请先核对项目资产变更、验证命令、写入权限、现有审批人和交付证据要求。确认原有约束全部保留后再允许执行。",
		Approvers:  &domain.NodeApprovers{Roles: []string{domain.ApproverRoleOwner, domain.ApproverRoleMaintainer}}, MaxAttempts: 1, Position: domain.Position{X: 40, Y: 100}}
	if ownerID == 0 {
		gate.Approvers.Roles = []string{domain.ApproverRoleMaintainer, domain.ApproverRoleResponsible}
	}
	for i, n := range candidate.Nodes {
		candidate.Nodes[i].Position.X += 280
		if !hasParent[n.ID] {
			candidate.Edges = append(candidate.Edges, domain.WorkflowEdge{ID: fmt.Sprintf("check-%s-%d", prefix, i), Source: gate.ID, Target: n.ID, When: "success"})
		}
	}
	candidate.Nodes = append([]domain.WorkflowNode{gate}, candidate.Nodes...)
	candidate.ID = "maint-" + prefix
	candidate.Name = domain.TrimEvoText("复核 · "+wf.Name, 100)
	candidate.Description = fmt.Sprintf("基于 %s v%d r%d · %s\n%s", wf.ID, wf.Version, wf.Revision, prefix, wf.Description)
	candidate.Status = "draft"
	candidate.Revision, candidate.PublishedRevision, candidate.SourceTemplateVersion, candidate.Version = 0, 0, 0, 1
	candidate.Shared, candidate.Sharing = false, nil
	candidate.CreatedAt, candidate.UpdatedAt = time.Time{}, time.Time{}
	return review, candidate
}
