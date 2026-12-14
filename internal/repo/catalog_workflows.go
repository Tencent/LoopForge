package repo

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// ---------- Workflows ----------

// Workflows lists project LOOPs plus stored generic templates. A leftover
// workflows-table row occupying a generic id is filtered out so the template
// stays authoritative. Generic templates always sort after the stored LOOPs
// (master semantics: the stored list is sorted by UpdatedAt, generics are
// appended).
func (r *CatalogRepo) Workflows() []domain.WorkflowDefinition {
	generic := r.GenericWorkflows()
	reserved := make(map[string]bool, len(generic))
	for _, template := range generic {
		reserved[template.ID] = true
	}
	stored := payloadList[domain.WorkflowDefinition](r.DB, "workflows", "")
	out := make([]domain.WorkflowDefinition, 0, len(stored)+len(generic))
	for _, workflow := range stored {
		workflow = normalizeWorkflowDefinition(workflow)
		if reserved[workflow.ID] {
			continue
		}
		out = append(out, workflow)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return append(out, generic...)
}

// Workflow resolves a custom LOOP or a generic_templates row. Generic ids stay
// reserved so a leftover workflows-table collision cannot shadow the template.
func (r *CatalogRepo) Workflow(id string) (domain.WorkflowDefinition, bool) {
	if wf, ok := r.GenericWorkflowByID(id); ok {
		return wf, true
	}
	workflow, ok := payloadOne[domain.WorkflowDefinition](r.DB, "workflows", id)
	if !ok {
		return domain.WorkflowDefinition{}, false
	}
	return normalizeWorkflowDefinition(workflow), ok
}

// storedWorkflow reads only the physical workflows table, ignoring the
// generic-template fallback. Writers use it for existence checks so a legacy
// colliding row stays writable and never conflicts with template revisions.
func (r *CatalogRepo) storedWorkflow(id string) (domain.WorkflowDefinition, bool) {
	workflow, ok := payloadOne[domain.WorkflowDefinition](r.DB, "workflows", id)
	if !ok {
		return domain.WorkflowDefinition{}, false
	}
	return normalizeWorkflowDefinition(workflow), ok
}

func (r *CatalogRepo) PutWorkflow(v domain.WorkflowDefinition) error {
	if !v.Shared {
		return r.putWorkflow(v, false)
	}
	// Commit the shared LOOP, its direct roles and their assets together.
	return r.DB.Transaction(func(tx *gorm.DB) error {
		catalog := *r
		catalog.deps = &deps{DB: tx}
		return catalog.putWorkflow(v, false)
	})
}

func workflowContent(v domain.WorkflowDefinition) string {
	v.Revision, v.PublishedRevision = 0, 0
	v.CreatedAt, v.UpdatedAt = time.Time{}, time.Time{}
	return string(mustJSON(v))
}

func workflowPublishedRevision(v domain.WorkflowDefinition) int {
	if v.PublishedRevision == 0 && v.Status == "published" {
		return v.Revision // Legacy published definitions predate this marker.
	}
	return v.PublishedRevision
}

func workflowNeedsPublish(v domain.WorkflowDefinition) bool {
	return v.Status != "published" || workflowPublishedRevision(v) != v.Revision
}

func nextWorkflowVersion(v domain.WorkflowDefinition) int {
	// Older evaluation copies can carry the source version before their first publication.
	if v.Version < 1 || workflowPublishedRevision(v) == 0 {
		return 1
	}
	return v.Version + 1
}

// PublishWorkflow is idempotent until the saved definition changes.
func (r *CatalogRepo) PublishWorkflow(id string) (domain.WorkflowDefinition, error) {
	var published domain.WorkflowDefinition
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row struct{ ID string }
		if err := r.locking(tx.Table("workflows")).Select("id").Where("id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		catalog := *r
		catalog.deps = &deps{DB: tx}
		var err error
		published, err = catalog.publishStoredWorkflow(id)
		return err
	})
	return published, err
}

func (r *CatalogRepo) publishStoredWorkflow(id string) (domain.WorkflowDefinition, error) {
	v, ok := r.storedWorkflow(id)
	if !ok {
		return domain.WorkflowDefinition{}, errors.New("workflow not found")
	}
	if !workflowNeedsPublish(v) {
		if err := domain.ValidateWorkflowDAG(v); err != nil {
			return domain.WorkflowDefinition{}, err
		}
		return v, nil
	}
	v.Version = nextWorkflowVersion(v)
	v.Status = "published"
	if err := r.putWorkflow(v, true); err != nil {
		return domain.WorkflowDefinition{}, err
	}
	stored, _ := r.storedWorkflow(id)
	return stored, nil
}

func (r *CatalogRepo) putWorkflow(v domain.WorkflowDefinition, publishing bool) error {
	if v.Squad != nil {
		return errors.New("小队配置仅用于发起协作运行")
	}
	if strings.TrimSpace(v.ID) == "" || strings.TrimSpace(v.Name) == "" {
		return errors.New("workflow id and name are required")
	}
	if strings.EqualFold(strings.TrimSpace(v.ID), domain.AgentSquadWorkflowID) {
		return fmt.Errorf("LOOP ID %q 已保留给 Agent 协作小队，请换一个 ID", domain.AgentSquadWorkflowID)
	}
	if err := domain.ValidateWorkflowPreparation(v); err != nil {
		return err
	}
	if err := domain.ValidateWorkflowKnowledge(v); err != nil {
		return err
	}
	if err := domain.ValidateWorkflowMetricStages(v); err != nil {
		return err
	}
	if err := domain.ValidateWorkflowApprovers(v); err != nil {
		return err
	}
	v = normalizeWorkflowDefinition(v)
	if publishing || v.Status == "published" {
		if err := domain.ValidateWorkflowDAG(v); err != nil {
			return err
		}
	}
	if !v.AutoSelectSandbox {
		if _, ok := r.Sandbox(v.SandboxProfileID); !ok {
			return fmt.Errorf("sandbox profile %q not found", v.SandboxProfileID)
		}
	}
	now := time.Now().UTC()
	old, ok := r.storedWorkflow(v.ID)
	switch {
	case !v.Shared || v.Generic:
		v.Sharing = nil
	case ok && old.Shared:
		v.Sharing = old.Sharing
	default:
		by := ""
		if v.Sharing != nil {
			by = v.Sharing.By
		}
		v.Sharing = &domain.WorkflowSharing{By: by, At: now}
	}
	if ok {
		v.ProjectID = domain.KeepCatalogProjectID(v.ProjectID, old.ProjectID)
		v.SourceTemplateVersion = old.SourceTemplateVersion
		if v.Revision != old.Revision {
			return fmt.Errorf("workflow revision conflict: current revision is %d", old.Revision)
		}
	}
	if v.Shared && !v.Generic {
		roles, err := r.privateWorkflowAgents(v)
		if err != nil {
			return err
		}
		for _, id := range roles {
			if err := r.ShareAgent(id); err != nil {
				return fmt.Errorf("share LOOP role %q: %w", id, err)
			}
		}
	}
	if ok {
		if !publishing && workflowContent(v) == workflowContent(old) {
			return nil
		}
		v.PublishedRevision = workflowPublishedRevision(old)
		v.Revision = old.Revision + 1
		v.CreatedAt = old.CreatedAt
		if v.Version == 0 {
			v.Version = old.Version
		}
	} else {
		v.PublishedRevision = 0
		v.Revision = 1
		v.CreatedAt = now
		if v.Version == 0 {
			v.Version = 1
		}
	}
	if err := r.validateWorkflowNotifications(v); err != nil {
		return err
	}
	if v.Status == "" {
		v.Status = "draft"
	}
	if publishing {
		v.PublishedRevision = v.Revision
	}
	v.UpdatedAt = now
	if ok {
		if err := r.snapshotRevision("workflow", old.ID, old.Name, old.Version, old.Revision, old); err != nil {
			return err
		}
	}
	return upsert(r.DB, "workflows", map[string]any{
		"id": v.ID, "name": v.Name, "version": v.Version, "revision": v.Revision, "status": v.Status,
		"payload": mustJSON(v), "created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	})
}

// DeleteWorkflow removes a LOOP definition. Historical runs keep their own
// WorkflowSnapshot, so already-finished runs stay fully readable afterwards.
func (r *CatalogRepo) DeleteWorkflow(id string) error {
	if _, ok := r.storedWorkflow(id); !ok {
		return fmt.Errorf("workflow not found")
	}
	return r.DB.Table("workflows").Where("id = ?", id).Delete(nil).Error
}
