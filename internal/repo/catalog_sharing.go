package repo

import (
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

// PutAgentWithSharing preserves the catalog save path: a shared agent shares
// its owned rules and skills before its definition is saved.
func (r *CatalogRepo) PutAgentWithSharing(v domain.AgentDefinition) error {
	if v.Shared {
		if err := r.ShareAgentAssets(v); err != nil {
			return err
		}
	}
	return r.PutAgent(v)
}

// ShareAgent shares a stored agent through the same boundary as catalog saves.
// Already-shared agents are reused without replaying their dependency writes.
func (r *CatalogRepo) ShareAgent(id string) error {
	v, ok := r.Agent(id)
	if !ok {
		return fmt.Errorf("agent %q not found", id)
	}
	if v.Shared {
		return nil
	}
	v.Shared = true
	return r.PutAgentWithSharing(v)
}

// ShareAgentAssets is the existing catalog policy for direct agent bindings.
func (r *CatalogRepo) ShareAgentAssets(agent domain.AgentDefinition) error {
	for _, id := range agent.Rules {
		item, ok := r.Rule(id)
		if !ok || item.Shared || (item.ProjectID != "" && item.ProjectID != agent.ProjectID) {
			continue
		}
		item.Shared = true
		if err := r.PutRule(item); err != nil {
			return fmt.Errorf("share rule %q: %w", id, err)
		}
	}
	for _, id := range agent.Skills {
		item, ok := r.Skill(id)
		if !ok || item.Shared || (item.ProjectID != "" && item.ProjectID != agent.ProjectID) {
			continue
		}
		next := item
		next.Shared = true
		if err := r.UpdateSkillMetadata(item, next); err != nil {
			return fmt.Errorf("share skill %q: %w", id, err)
		}
	}
	return nil
}

// ShareSkill keeps the stored definition and file manifest intact when only
// its sharing state changes. Skill file contents remain in their own table.
func (r *CatalogRepo) ShareSkill(id string) error {
	v, ok := r.Skill(id)
	if !ok {
		return fmt.Errorf("skill %q not found", id)
	}
	if v.Shared {
		return nil
	}
	next := v
	next.Shared = true
	return r.UpdateSkillMetadata(v, next)
}

// ValidateWorkflowAgentScopes is shared by LOOP saves and sharing transitions.
func (r *CatalogRepo) ValidateWorkflowAgentScopes(workflow domain.WorkflowDefinition) error {
	_, err := r.privateWorkflowAgents(workflow)
	return err
}

// privateWorkflowAgents validates direct role bindings and returns the roles
// owned by the LOOP project that still need to be shared.
func (r *CatalogRepo) privateWorkflowAgents(workflow domain.WorkflowDefinition) ([]string, error) {
	projectID := strings.TrimSpace(workflow.ProjectID)
	if projectID == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var private []string
	for _, node := range workflow.Nodes {
		if node.Type != "agent" {
			continue
		}
		agentID := strings.TrimSpace(node.AgentID)
		if agentID == "" || domain.IsPreviewBuildAgent(agentID) {
			continue
		}
		agent, ok := r.Agent(agentID)
		if !ok {
			return nil, fmt.Errorf("角色 %q 不存在", agentID)
		}
		owner := strings.TrimSpace(agent.ProjectID)
		if owner == "" || (owner != projectID && !agent.Shared) {
			return nil, fmt.Errorf("角色 %q 不属于当前项目且尚未共享", agent.Name)
		}
		if !agent.Shared && !seen[agentID] {
			seen[agentID] = true
			private = append(private, agentID)
		}
	}
	return private, nil
}

// ValidateWorkflowSharing checks the sandbox bound to a fixed LOOP. Automatic
// LOOPs resolve and validate a sandbox in the target project at run admission.
func (r *CatalogRepo) ValidateWorkflowSharing(v domain.WorkflowDefinition) error {
	if v.AutoSelectSandbox {
		return nil
	}
	if strings.TrimSpace(v.SandboxProfileID) == "" {
		return fmt.Errorf("workflow sandboxProfileId is required")
	}
	profile, ok := r.Sandbox(v.SandboxProfileID)
	if !ok {
		return fmt.Errorf("sandbox profile not found")
	}
	if v.ProjectID != "" && profile.ProjectID != "" && profile.ProjectID != v.ProjectID && !profile.Shared {
		return fmt.Errorf("沙箱不属于当前项目且尚未共享")
	}
	if v.Shared && !profile.Shared {
		return fmt.Errorf("共享 LOOP 只能使用已共享的沙箱")
	}
	return nil
}

// ShareWorkflow shares a stored LOOP through the catalog save path. Repeating
// the operation also shares any still-private direct roles from an older save.
func (r *CatalogRepo) ShareWorkflow(id string) error {
	v, ok := r.Workflow(id)
	if !ok {
		return fmt.Errorf("workflow %q not found", id)
	}
	if v.Generic {
		return nil
	}
	if !v.Shared {
		v.Shared = true
		if err := r.ValidateWorkflowSharing(v); err != nil {
			return err
		}
	}
	return r.PutWorkflow(v)
}
