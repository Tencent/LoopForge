package httpapi

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// adoptGenericWorkflow clones a built-in generic template into a project: the
// workflow becomes an editable draft and every role it references is cloned
// into the same project with remapped ids, so the copy is immediately runnable
// instead of failing on "agent not found".
func (h *catalogHandlers) adoptGenericWorkflow(template domain.WorkflowDefinition, id, name, owner, projectID string, languages ...locale.Language) (domain.WorkflowDefinition, error) {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return domain.WorkflowDefinition{}, errors.New("通用模板必须复制到具体项目后才能使用")
	}
	if _, found := h.repo.Project(projectID); !found {
		return domain.WorkflowDefinition{}, errors.New("目标项目不存在，请刷新后重新选择")
	}
	if !template.AutoSelectSandbox && template.SandboxProfileID == "" {
		return domain.WorkflowDefinition{}, errors.New("当前项目没有可用沙箱，请先在「沙箱管理」创建或共享一个沙箱")
	}
	if err := ensureDefaultProjectMCPs(h.repo, projectID); err != nil {
		return domain.WorkflowDefinition{}, fmt.Errorf("安装默认 MCP: %w", err)
	}
	h.configureSync(h.repo.SyncConfig())
	agents, err := h.cloneGenericTemplateAgents(template.ID, projectID, lang)
	if err != nil {
		return domain.WorkflowDefinition{}, err
	}
	adopted := template.LocalizedTemplate(lang)
	// Copy the slices so remapping node bindings can never leak back into the
	// shared built-in catalog.
	adopted.Nodes = append([]domain.WorkflowNode(nil), adopted.Nodes...)
	// Keep single-step copies consistent with the editor's empty edge list.
	adopted.Edges = append([]domain.WorkflowEdge{}, template.Edges...)
	adopted.Tags = append(append([]string(nil), template.Tags...), "generic-source:"+template.ID)
	adopted.Requirements = append([]domain.WorkflowRequirement(nil), template.Requirements...)
	adopted.ID, adopted.Name, adopted.Owner = id, name, owner
	adopted.ProjectID = projectID
	adopted.Shared = false
	adopted.Status = "draft"
	adopted.Version = 1
	adopted.Revision = 0
	adopted.SourceTemplateVersion = template.Version
	adopted.Generic = false
	if strings.TrimSpace(adopted.SOPLane) == "" {
		adopted.SOPLane = domain.InferSOPLane(template)
	}
	adopted.CreatedAt, adopted.UpdatedAt = time.Time{}, time.Time{}
	for index := range adopted.Nodes {
		if target, ok := agents[adopted.Nodes[index].AgentID]; ok {
			adopted.Nodes[index].AgentID = target
		}
	}
	if err := h.repo.PutWorkflow(adopted); err != nil {
		// Deliberately no compensation deletes here. The cloned roles, rules
		// and skills may already be referenced by a concurrent adoption that
		// succeeded (or is still running), and deleting them would break that
		// LOOP. They are idempotently reused on the next attempt, so a failed
		// adopt just leaves pre-created assets behind — self-healing on retry
		// and manually removable in the catalog if never retried.
		return domain.WorkflowDefinition{}, err
	}
	stored, _ := h.repo.Workflow(id)
	return stored, nil
}

// cloneGenericTemplateAgents copies the template roles into the project and
// returns the source-id -> project-id mapping used to rewrite node bindings.
// A role that already exists in the project is reused, so adopting the
// template twice never overwrites local edits.
func (h *catalogHandlers) cloneGenericTemplateAgents(workflowID, projectID string, languages ...locale.Language) (map[string]string, error) {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	template, ok := h.repo.GenericTemplateByWorkflow(workflowID)
	if !ok {
		return nil, fmt.Errorf("generic template %q not found", workflowID)
	}
	now := time.Now().UTC()
	// LoopForge rules and skills ship with the template: clone them into the
	// project first so the role bindings can be remapped onto real assets.
	ruleRemap, err := h.cloneGenericTemplateRules(template.Rules, projectID, now, lang)
	if err != nil {
		return nil, err
	}
	skillRemap, err := h.cloneGenericTemplateSkills(template.Skills, projectID, now)
	if err != nil {
		return nil, err
	}
	remap := make(map[string]string, len(template.Agents))
	cloneAgent := func(source domain.AgentDefinition) error {
		// Projects that did not get the plain template id (a sibling project
		// owns it) hold a deterministic <id>-<project> clone instead; reuse it
		// so re-adopting the template never duplicates the roles.
		if existing, found := findGenericProjectClone(source.ID, projectID, h.repo.Agent, func(a domain.AgentDefinition) string { return a.ProjectID }); found {
			h.upgradeGenericTemplateAgent(&existing, source, projectID, now)
			remap[source.ID] = existing.ID
			return nil
		}
		agent := source.LocalizedTemplateRole(lang)
		agent.ID = h.availableGenericAgentID(source.ID, projectID)
		agent.ProjectID = projectID
		agent.Shared = false
		agent.Version = 1
		agent.UpdatedAt = now
		agent.MCPServers = h.resolveGenericTemplateMCP(agent.MCPServers, projectID)
		agent.Rules = remapAssetIDs(agent.Rules, ruleRemap)
		agent.Skills = remapAssetIDs(agent.Skills, skillRemap)
		if err := h.repo.PutAgent(agent); err != nil {
			return err
		}
		remap[source.ID] = agent.ID
		return nil
	}
	for _, source := range template.Agents {
		if err := cloneAgent(source); err != nil {
			return nil, err
		}
	}
	// A stored template can drift out of sync with its own workflow: a node may
	// reference an agent that the bundled Agents list no longer carries (a
	// migration that rewrites the list by index, then appends an MR node only to
	// the workflow, produces exactly this). Without a remap entry the node keeps
	// its source id and ends up bound to whichever foreign project owns that
	// role. Resolve every agent node from the workflow and derive a project role
	// for any id the Agents list did not cover.
	for _, node := range template.Workflow.Nodes {
		if node.Type != "agent" || node.AgentID == "" {
			continue
		}
		if _, covered := remap[node.AgentID]; covered {
			continue
		}
		source, found := h.repo.Agent(node.AgentID)
		if !found {
			// No stored definition to clone from; leave the node untouched
			// rather than inventing a role with no prompt or bindings.
			continue
		}
		if err := cloneAgent(source); err != nil {
			return nil, err
		}
	}
	return remap, nil
}

// upgradeGenericTemplateAgent refreshes an existing clone on re-adoption. The
// only thing it ever touches is the MCP binding, and only when the role has
// none: a clone adopted before the project installed the template MCP stays
// unbound, and re-adopting is the documented way to pick the install up. A
// role with any binding may hold deliberate local edits and is left alone.
func (h *catalogHandlers) upgradeGenericTemplateAgent(existing *domain.AgentDefinition, source domain.AgentDefinition, projectID string, now time.Time) {
	if len(existing.MCPServers) > 0 || len(source.MCPServers) == 0 {
		return
	}
	resolved := h.resolveGenericTemplateMCP(source.MCPServers, projectID)
	if len(resolved) == 0 {
		return
	}
	existing.MCPServers = resolved
	existing.UpdatedAt = now
	_ = h.repo.PutAgent(*existing)
}

func (h *catalogHandlers) cloneGenericTemplateRules(sources []domain.RuleDefinition, projectID string, now time.Time, lang locale.Language) (map[string]string, error) {
	remap := make(map[string]string, len(sources))
	for _, source := range sources {
		if existing, found := findGenericProjectClone(source.ID, projectID, h.repo.Rule, func(v domain.RuleDefinition) string { return v.ProjectID }); found {
			remap[source.ID] = existing.ID
			continue
		}
		rule := source
		rule.Name = lang.Message(rule.Name)
		rule.Description = lang.Message(rule.Description)
		rule.Content = lang.Message(rule.Content)
		rule.ID = h.availableGenericRuleID(source.ID, projectID)
		rule.ProjectID = projectID
		rule.Shared = false
		rule.UpdatedAt = now
		if err := h.repo.PutRule(rule); err != nil {
			return nil, err
		}
		remap[source.ID] = rule.ID
	}
	return remap, nil
}

func (h *catalogHandlers) cloneGenericTemplateSkills(sources []domain.SkillDefinition, projectID string, now time.Time) (map[string]string, error) {
	remap := make(map[string]string, len(sources))
	for _, source := range sources {
		if existing, found := findGenericProjectClone(source.ID, projectID, h.repo.Skill, func(v domain.SkillDefinition) string { return v.ProjectID }); found {
			remap[source.ID] = existing.ID
			continue
		}
		skill := source
		skill.ID = h.availableGenericSkillID(source.ID, projectID)
		skill.ProjectID = projectID
		skill.Shared = false
		skill.UpdatedAt = now
		if err := h.repo.CreateSkill(skill); err != nil {
			return nil, err
		}
		remap[source.ID] = skill.ID
	}
	return remap, nil
}

// remapAssetIDs rewrites template asset references onto the cloned project ids,
// keeping order and platform-wide ids (which resolve globally) untouched.
func remapAssetIDs(ids []string, remap map[string]string) []string {
	if len(ids) == 0 || len(remap) == 0 {
		return ids
	}
	out := make([]string, len(ids))
	for index, id := range ids {
		if mapped, ok := remap[id]; ok {
			out[index] = mapped
			continue
		}
		out[index] = id
	}
	return out
}

// genericAssetIDCandidates lists the deterministic ids tried for a cloned
// template asset, in order: the template id itself, then the id suffixed with
// the owning project. The suffix keeps the clone predictable and reusable, so
// re-adopting the template in the same project never piles up duplicates.
func genericAssetIDCandidates(sourceID, projectID string) []string {
	return []string{sourceID, sourceID + "-" + projectID}
}

// findGenericProjectClone returns the first genericAssetIDCandidates entry that
// already exists and belongs to projectID, so re-adopting a template reuses the
// project's clone instead of creating a duplicate.
func findGenericProjectClone[T any](sourceID, projectID string, lookup func(string) (T, bool), ownerOf func(T) string) (T, bool) {
	for _, id := range genericAssetIDCandidates(sourceID, projectID) {
		if existing, found := lookup(id); found && ownerOf(existing) == projectID {
			return existing, true
		}
	}
	var zero T
	return zero, false
}

func (h *catalogHandlers) availableGenericRuleID(sourceID, projectID string) string {
	return h.pickAvailableID(genericAssetIDCandidates(sourceID, projectID), func(id string) bool {
		_, taken := h.repo.Rule(id)
		return taken
	})
}

func (h *catalogHandlers) availableGenericSkillID(sourceID, projectID string) string {
	return h.pickAvailableID(genericAssetIDCandidates(sourceID, projectID), func(id string) bool {
		_, taken := h.repo.Skill(id)
		return taken
	})
}

func (h *catalogHandlers) availableGenericAgentID(sourceID, projectID string) string {
	return h.pickAvailableID(genericAssetIDCandidates(sourceID, projectID), func(id string) bool {
		_, taken := h.repo.Agent(id)
		return taken
	})
}

// pickAvailableID returns the first candidate that is not taken, falling back
// to random suffixes when every deterministic candidate is owned by something
// else.
func (h *catalogHandlers) pickAvailableID(candidates []string, taken func(string) bool) string {
	for _, candidate := range candidates {
		if !taken(candidate) {
			return candidate
		}
	}
	sourceID := candidates[0]
	for attempt := 0; attempt < 20; attempt++ {
		candidate := fmt.Sprintf("%s-%s", sourceID, randomID()[:6])
		if !taken(candidate) {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%d", sourceID, time.Now().UnixNano())
}

// resolveGenericTemplateMCP maps a template MCP reference onto an asset that is
// actually usable by the project. The template declares market aliases (for
// example "gongfeng"), while a run can only bind a project-scoped install of
// that market item. Adopt installs the platform defaults first, so the common
// Gongfeng/TAPD aliases resolve without a market click. Other missing installs
// are still dropped so the node can degrade.
func (h *catalogHandlers) resolveGenericTemplateMCP(ids []string, projectID string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, found := h.repo.MCPServer(id); found {
			out = append(out, id)
			continue
		}
		item, found := marketItem(id)
		if !found {
			for _, server := range h.repo.MCPServers() {
				if server.ProjectID == projectID && server.Scope == "project" && (strings.EqualFold(server.Name, id) || strings.HasPrefix(strings.ToLower(server.Name), strings.ToLower(id)+" ")) {
					out = append(out, server.ID)
					break
				}
			}
			continue
		}
		for _, server := range h.repo.MCPServers() {
			if server.Scope != "project" || server.ProjectID != projectID || server.MarketID == "" {
				continue
			}
			if sameMarketItem(server.MarketID, item.ID) {
				out = append(out, server.ID)
				break
			}
		}
	}
	return out
}

// genericTemplateSandbox prefers the template sandbox and falls back to a
// sandbox the project can actually run, so a deployment without the built-in
// "local" profile still adopts the template.
func (h *catalogHandlers) genericTemplateSandbox(preferred, projectID string) string {
	if profile, found := h.repo.Sandbox(preferred); found && (profile.ProjectID == projectID || profile.ProjectID == "" || profile.Shared) {
		return profile.ID
	}
	for _, profile := range h.repo.Sandboxes() {
		if profile.ProjectID == projectID {
			return profile.ID
		}
	}
	for _, profile := range h.repo.Sandboxes() {
		if profile.Shared || profile.ProjectID == "" {
			return profile.ID
		}
	}
	return ""
}
