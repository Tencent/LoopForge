package httpapi

import (
	"net/http"
	"sort"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/evolution"
	"github.com/gin-gonic/gin"
)

type maintenanceSummary struct {
	evolution.MaintenanceReview
	ExistingID string `json:"existingId,omitempty"`
	Eligible   bool   `json:"eligible,omitempty"`
}

func (h *evolutionHandlers) maintenanceScope(c *gin.Context) (domain.Project, bool, bool) {
	p := strings.TrimSpace(c.Query("projectId"))
	if !h.requireProjectReader(c, p) {
		return domain.Project{}, false, false
	}
	project, ok := h.repo.Project(p)
	if !ok || project.ArchivedAt != nil {
		c.JSON(404, gin.H{"error": "项目不可用"})
		return domain.Project{}, false, false
	}
	if !h.projectReadAllowed(c.Request, project) {
		c.JSON(403, gin.H{"error": "只有项目成员可以查看流程维护记录"})
		return domain.Project{}, false, false
	}
	uid := h.currentUserID(c)
	canSave := !authRequired() || h.isPlatformAdmin(c.Request) || uid > 0 && (domain.CanReviewProjectJoin(project, uid) || project.OwnerID == 0 && len(project.Members) == 0)
	c.Header("Cache-Control", "private, no-store")
	return project, canSave, true
}

func reviewMaintenance(index domain.MaintenanceCatalog, project domain.Project, wf domain.WorkflowDefinition, b domain.EvoBenchmark) (maintenanceSummary, domain.WorkflowDefinition) {
	review, draft := evolution.ReviewMaintenance(index, wf, project.OwnerID, b)
	out := maintenanceSummary{MaintenanceReview: review}
	out.Eligible = !wf.Shared && !wf.Generic && wf.Status == "published" && wf.Revision == wf.PublishedRevision && len(review.UpdatedIDs) > 0 && !wf.Preview.Static()
	for _, node := range wf.Nodes {
		if node.Type != "approval" && node.Type != "agent" {
			out.Eligible = false
		}
	}
	if len(review.Impacts) == 0 || review.Blocker != "" {
		return out, draft
	}
	if existing, ok := index.Workflows[draft.ID]; ok && existing.ProjectID == project.ID && strings.HasPrefix(existing.Description, strings.SplitN(draft.Description, "\n", 2)[0]) {
		out.ExistingID = existing.ID
	}
	for _, check := range []func(domain.WorkflowDefinition) error{
		domain.ValidateWorkflowDAG, domain.ValidateWorkflowRejectTargets, domain.ValidateWorkflowApprovers,
		domain.ValidateWorkflowPreparation, domain.ValidateWorkflowKnowledge, domain.ValidateWorkflowMetricStages,
		domain.ValidateWorkflowRunnerBindings,
	} {
		if err := check(draft); err != nil {
			out.Blocker = err.Error()
			break
		}
	}
	return out, draft
}

func (h *evolutionHandlers) maintenance(c *gin.Context) {
	project, canSave, ok := h.maintenanceScope(c)
	if !ok {
		return
	}
	index, err := h.repo.MaintenanceCatalog(c.Request.Context(), project.ID)
	if err != nil {
		respond(c, err)
		return
	}
	evidence, err := h.repo.LatestFlowBenchmarks(c.Request.Context(), project.ID, "")
	if err != nil {
		respond(c, err)
		return
	}
	rows := []maintenanceSummary{}
	count := 0
	for _, wf := range index.Workflows {
		if wf.ProjectID != project.ID || wf.Generic || wf.Status == "archived" {
			continue
		}
		count++
		item, _ := reviewMaintenance(index, project, wf, evidence[wf.ID])
		if len(item.Impacts) > 0 {
			rows = append(rows, item)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].WorkflowID < rows[j].WorkflowID })
	releases, err := h.repo.FlowRollouts(c.Request.Context(), project.ID)
	if err != nil {
		respond(c, err)
		return
	}
	uid := h.currentUserID(c)
	c.JSON(200, gin.H{"checked": count, "items": rows, "canSave": canSave, "releases": releases, "canRelease": uid > 0 && (domain.CanReviewProjectJoin(project, uid) || h.isPlatformAdmin(c.Request)), "autoEnabled": evolutionAutoEnabled()})
}

// Return the exact isolated draft approved by the reviewer. Persistence goes
// through the regular /api/workflows endpoint, including its credential,
// notification and catalog permission checks. This endpoint never executes.
func (h *evolutionHandlers) maintenanceDraft(c *gin.Context) {
	project, canSave, ok := h.maintenanceScope(c)
	if !ok {
		return
	}
	if !canSave {
		c.JSON(403, gin.H{"error": "请由项目负责人或维护者确认候选变更"})
		return
	}
	if !h.requireProjectWriter(c, project.ID) {
		return
	}
	var req struct {
		WorkflowID string `json:"workflowId"`
		Digest     string `json:"digest"`
		Confirmed  bool   `json:"confirmed"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if !decode(c, &req) {
		return
	}
	if !req.Confirmed || req.Digest == "" || req.WorkflowID == "" {
		c.JSON(400, gin.H{"error": "请先核对差异并确认生成副本"})
		return
	}
	index, err := h.repo.MaintenanceCatalog(c.Request.Context(), project.ID)
	if err != nil {
		respond(c, err)
		return
	}
	wf, found := index.Workflows[req.WorkflowID]
	if !found || wf.ProjectID != project.ID || wf.Generic {
		c.JSON(404, gin.H{"error": "流程不可用"})
		return
	}
	evidence, err := h.repo.LatestFlowBenchmarks(c.Request.Context(), project.ID, wf.ID)
	if err != nil {
		respond(c, err)
		return
	}
	item, draft := reviewMaintenance(index, project, wf, evidence[wf.ID])
	if len(item.Impacts) == 0 || req.Digest != item.Digest {
		c.JSON(409, gin.H{"error": "流程或资产已变化，请刷新后重新核对差异"})
		return
	}
	if item.Blocker != "" {
		c.JSON(409, gin.H{"error": item.Blocker})
		return
	}
	if _, exists := h.repo.Workflow(draft.ID); exists {
		c.JSON(409, gin.H{"error": "已存在候选副本，请刷新列表"})
		return
	}
	if err := h.repo.ValidateWorkflowAgentScopes(draft); err != nil {
		c.JSON(409, gin.H{"error": "请复核角色所属项目及共享范围"})
		return
	}
	if err := h.repo.ValidateWorkflowSharing(draft); err != nil {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if err := engine.ValidateWorkflowRoutingWithStore(h.repo, draft); err != nil {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if err := h.engine.ValidateWorkflowRunnerBinding(draft); err != nil {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	cat := catalogHandlers{deps: h.deps}
	if !cat.validateWorkflowApprovers(c, draft) || !cat.validateWorkflowProjectCredentials(c, draft) {
		return
	}
	c.JSON(200, gin.H{"draft": draft})
}
