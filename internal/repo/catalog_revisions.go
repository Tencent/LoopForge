package repo

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"
)

// ---------- Definition revisions ----------

const maxRevisionsPerEntity = 20

// snapshotRevision archives the previous version of a definition before it is
// overwritten.
func (r *CatalogRepo) snapshotRevision(kind, entityID, name string, version, revision int, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	item := domain.DefinitionRevision{
		ID:        fmt.Sprintf("%s-%s-%d-%d-%d", kind, entityID, version, revision, time.Now().UTC().UnixNano()),
		Kind:      kind,
		EntityID:  entityID,
		Version:   version,
		Revision:  revision,
		Name:      name,
		Summary:   fmt.Sprintf("%s v%d #%d", name, version, revision),
		Payload:   raw,
		CreatedAt: time.Now().UTC(),
	}
	if err := upsert(r.DB, "definition_revisions", map[string]any{
		"id": item.ID, "kind": item.Kind, "entity_id": item.EntityID, "version": item.Version,
		"revision": item.Revision, "name": item.Name, "payload": mustJSON(item), "created_at": timePtr(item.CreatedAt),
	}); err != nil {
		return err
	}
	var dropped []string
	// MySQL 要求 OFFSET 必须搭配 LIMIT（master 原实现为
	// LIMIT 18446744073709551615 OFFSET ?）；gorm 在仅有 Offset 时会生成
	// 非法 SQL。sqlite 不接受超出 int64 的 LIMIT 字面量，故按方言分别处理。
	if r.isMySQL() {
		if err := r.DB.Raw(
			"SELECT id FROM definition_revisions WHERE kind = ? AND entity_id = ? "+
				"ORDER BY created_at DESC LIMIT 18446744073709551615 OFFSET ?",
			kind, entityID, maxRevisionsPerEntity).Scan(&dropped).Error; err != nil {
			return err
		}
	} else {
		if err := r.DB.Table("definition_revisions").Select("id").
			Where("kind = ? AND entity_id = ?", kind, entityID).
			Order("created_at DESC").
			Limit(math.MaxInt64).Offset(maxRevisionsPerEntity).
			Scan(&dropped).Error; err != nil {
			return err
		}
	}
	for _, id := range dropped {
		if err := r.DB.Table("definition_revisions").Where("id = ?", id).Delete(nil).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *CatalogRepo) Revisions(kind, entityID string) []domain.DefinitionRevision {
	out := payloadList[domain.DefinitionRevision](r.DB, "definition_revisions", "kind = ? AND entity_id = ?", kind, entityID)
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		// Saves within the same instant keep the newer snapshot first. Compare
		// the parsed counters, not the ID string: IDs are not zero-padded, so
		// "...-1-9-<nanos>" sorts above "...-1-10-<nanos>" and would invert them.
		if out[i].Version != out[j].Version {
			return out[i].Version > out[j].Version
		}
		if out[i].Revision != out[j].Revision {
			return out[i].Revision > out[j].Revision
		}
		return out[i].ID > out[j].ID
	})
	return out
}

func (r *CatalogRepo) Revision(id string) (domain.DefinitionRevision, bool) {
	return payloadOne[domain.DefinitionRevision](r.DB, "definition_revisions", id)
}

func (r *CatalogRepo) RestoreWorkflowRevision(id string) (domain.WorkflowDefinition, error) {
	rev, ok := r.Revision(id)
	if !ok || rev.Kind != "workflow" {
		return domain.WorkflowDefinition{}, fmt.Errorf("revision not found")
	}
	var wf domain.WorkflowDefinition
	if err := json.Unmarshal(rev.Payload, &wf); err != nil {
		return domain.WorkflowDefinition{}, err
	}
	// A generic template lives in generic_templates, and UpdateGenericWorkflow
	// snapshots it under the same id. Restoring it must rewrite the template,
	// not add a workflows row that the template id would shadow.
	if template, generic := r.GenericTemplateByWorkflow(wf.ID); generic {
		wf.Sharing = nil
		wf.Revision = template.Workflow.Revision
		wf.Version = max(wf.Version, template.Workflow.Version)
		return r.UpdateGenericWorkflow(wf)
	}
	current, found := r.storedWorkflow(wf.ID)
	if !found {
		return domain.WorkflowDefinition{}, fmt.Errorf("workflow %s not found", wf.ID)
	}
	wf.Revision = current.Revision
	wf.Sharing = nil
	// Version numbers the published releases. The restored content is a new
	// draft on top of the latest release, so publishing it must not reuse a
	// version number that already names different content.
	wf.Version = max(wf.Version, current.Version)
	if err := r.PutWorkflow(wf); err != nil {
		return domain.WorkflowDefinition{}, err
	}
	// Return the stored row like publish does: saving advances the revision
	// and recomputes status/publishedRevision, and editors send that revision
	// back on their next save.
	stored, ok := r.storedWorkflow(wf.ID)
	if !ok {
		return domain.WorkflowDefinition{}, fmt.Errorf("workflow %s not found", wf.ID)
	}
	return stored, nil
}

func (r *CatalogRepo) RestoreAgentRevision(id string) (domain.AgentDefinition, error) {
	rev, ok := r.Revision(id)
	if !ok || rev.Kind != "agent" {
		return domain.AgentDefinition{}, fmt.Errorf("revision not found")
	}
	var agent domain.AgentDefinition
	if err := json.Unmarshal(rev.Payload, &agent); err != nil {
		return domain.AgentDefinition{}, err
	}
	if current, found := r.Agent(agent.ID); found {
		agent.Version = current.Version + 1
	}
	if err := r.PutAgent(agent); err != nil {
		return domain.AgentDefinition{}, err
	}
	stored, ok := r.Agent(agent.ID)
	if !ok {
		return domain.AgentDefinition{}, fmt.Errorf("agent %s not found", agent.ID)
	}
	return stored, nil
}

// ---------- Production LOOP ids ----------

const (
	issueFixWorkflowID    = "issue-fix-production"
	requirementWorkflowID = "requirement-development-production"
)

// DefaultWorkflowID returns the production LOOP to bind when an issue has none.
// Gongfeng issues use the repair loop; TAPD / local requirements use delivery.
func DefaultWorkflowID(source, kind string) string {
	if source == "gongfeng" || kind == "issue" {
		return issueFixWorkflowID
	}
	return requirementWorkflowID
}

// isRequirement reports whether an issue is a requirement (delivery) rather than
// a defect/repair item.
func isRequirement(source, kind string) bool {
	return source != "gongfeng" && kind != "issue"
}

// bindDefaultWorkflow assigns the LOOP an issue should run when it has none yet.
func bindDefaultWorkflow(v *domain.Issue, projectWorkflowID, projectIssueWorkflowID string) {
	if v.Source == "gongfeng" && v.Kind == "" {
		v.Kind = "issue"
	}
	if v.WorkflowID != "" {
		return
	}
	if isRequirement(v.Source, v.Kind) {
		if wf := strings.TrimSpace(projectWorkflowID); wf != "" {
			v.WorkflowID = wf
			return
		}
	} else if wf := strings.TrimSpace(projectIssueWorkflowID); wf != "" {
		v.WorkflowID = wf
		return
	} else if wf := strings.TrimSpace(projectWorkflowID); wf != "" && isGenericWorkflowID(wf) {
		// Projects defaulting to a built-in generic template (e.g. the
		// LoopForge backend delivery LOOP a new project starts with) run their
		// synced Gongfeng issues on it too; projects bound to a production LOOP
		// keep the production default below.
		v.WorkflowID = wf
		return
	}
	v.WorkflowID = DefaultWorkflowID(v.Source, v.Kind)
}

// isGenericWorkflowID reports whether the id is one of the platform generic
// templates stored in generic_templates.
func isGenericWorkflowID(id string) bool {
	switch strings.TrimSpace(id) {
	case GenericBackendDeliveryWorkflowID, GenericProductDeliveryWorkflowID, GenericFrontendDeliveryWorkflowID:
		return true
	default:
		return false
	}
}

// ProjectIssueWorkflowID is the conventional per-project defect LOOP id.
func ProjectIssueWorkflowID(projectID string) string {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ""
	}
	return projectID + "-issue-fix"
}

// normalizeSandboxProfile keeps only what a driver uses; the removed local
// driver becomes native.
func normalizeSandboxProfile(profile domain.SandboxProfile) domain.SandboxProfile {
	profile.Driver = strings.TrimSpace(profile.Driver)
	profile.DockerfileID = ""
	// Each driver keeps only its own recipe, so switching drivers drops the
	// other one instead of failing the save.
	if profile.Driver != domain.SandboxDriverDocker {
		profile.Dockerfile = nil
		profile.Privileged = false
		profile.DependencyCache = false
	}
	switch profile.Driver {
	case domain.SandboxDriverLocal, domain.SandboxDriverNative, domain.SandboxDriverSeatbelt, domain.SandboxDriverBwrap:
		profile.Driver = domain.SandboxDriverNative
		profile.ReadOnlyRootFS = false
	}
	return profile
}

func normalizeWorkflowDefinition(workflow domain.WorkflowDefinition) domain.WorkflowDefinition {
	if workflow.AutoSelectSandbox {
		workflow.SandboxProfileID = ""
	} else if strings.TrimSpace(workflow.SandboxProfileID) == "" {
		workflow.SandboxProfileID = DefaultSandboxProfileID
	}
	for index := range workflow.Nodes {
		node := &workflow.Nodes[index]
		node.Approvers = domain.NormalizeNodeApprovers(node.Approvers)
		if node.Type == "command" {
			node.Type = "script"
			if strings.TrimSpace(node.Script) == "" {
				node.Script = node.Command
			}
		}
		if node.Type == "script" {
			if strings.TrimSpace(node.ScriptLanguage) == "" {
				node.ScriptLanguage = "shell"
			}
			node.Command = ""
		}
	}
	return workflow
}
