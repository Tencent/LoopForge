package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type assetBundleHandlers struct{ *deps }

const maxAssetBundleRequest = 96 << 20

func (h *assetBundleHandlers) requireProjectManager(c *gin.Context) (string, bool) {
	user, authenticated := h.requestUser(c.Request, true)
	if !authenticated || user == nil || user.IsGuest {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return "", false
	}
	id := strings.TrimSpace(c.Param("id"))
	project, ok := h.repo.Project(id)
	if !ok || project.ArchivedAt != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "项目不存在"})
		return "", false
	}
	if _, manage := domain.ProjectCredentialAccess(project, user.ID, h.isPlatformAdmin(c.Request)); manage {
		return id, true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": "资产包需要项目管理员权限"})
	return "", false
}

func (h *assetBundleHandlers) export(c *gin.Context) {
	project, allowed := h.requireProjectManager(c)
	if !allowed {
		return
	}
	var input struct {
		Assets []domain.BundleAssetRef `json:"assets"`
	}
	if !readAssetBundleJSON(c, &input, 128<<10) {
		return
	}
	bundle, err := h.repo.ExportProjectAssetBundle(project, input.Assets)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		respond(c, err)
		return
	}
	if len(raw) > maxAssetBundleRequest {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "资产包超过 96 MiB"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", `attachment; filename="loopforge-assets.json"`)
	c.Data(http.StatusOK, "application/json", raw)
}

func (h *assetBundleHandlers) preview(c *gin.Context) {
	h.importBundle(c, false)
}

func (h *assetBundleHandlers) importAssets(c *gin.Context) {
	h.importBundle(c, true)
}

func (h *assetBundleHandlers) importBundle(c *gin.Context, save bool) {
	project, allowed := h.requireProjectManager(c)
	if !allowed {
		return
	}
	var bundle domain.ProjectAssetBundle
	if !readAssetBundleJSON(c, &bundle, maxAssetBundleRequest) {
		return
	}
	for i := range bundle.Agents {
		if err := validateCatalogAgentExecutor(&bundle.Agents[i]); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	for i := range bundle.Workflows {
		workflow, err := validateBundleWorkflow(bundle.Agents, bundle.Workflows[i])
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		bundle.Workflows[i] = workflow
	}
	status := http.StatusOK
	var assets []domain.BundleAssetSummary
	var err error
	if save {
		status = http.StatusCreated
		assets, err = h.repo.ImportProjectAssetBundle(project, bundle)
	} else {
		assets, err = h.repo.PreviewProjectAssetBundle(project, bundle)
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	bindings := bundle.Bindings
	if save {
		bindings = repo.ImportedBundleBindings(assets, bindings)
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(status, gin.H{"assets": assets, "bindings": bindings})
}

// validateBundleWorkflow holds an imported LOOP to the same contract as a
// LOOP saved in the designer (PUT /api/workflows): a supported preview CLI, a
// valid preview contract with its build node attached, preparation and metric
// stage rules, the runtime graph checks with artifact edge conditions
// resolved against the bundle's own roles, and the reject-target topology
// rules. Without it a hand-edited or cross-version bundle could store a LOOP
// the editor itself would reject.
func validateBundleWorkflow(agents []domain.AgentDefinition, workflow domain.WorkflowDefinition) (domain.WorkflowDefinition, error) {
	if id := workflow.Preview.SelectedExecutorID(); workflow.Preview.Static() && id != "" {
		if _, supported := repo.BuiltInExecutor(id); !supported {
			return workflow, errors.New("前端预览使用了不支持的 CLI：" + id)
		}
	}
	if err := domain.ValidateWorkflowPreparation(workflow); err != nil {
		return workflow, err
	}
	if err := domain.ValidateWorkflowMetricStages(workflow); err != nil {
		return workflow, err
	}
	workflow, err := domain.AttachPreviewBuild(workflow)
	if err != nil {
		return workflow, err
	}
	// The repository resolves an empty sandbox to the default profile on
	// import; validate the graph the way it will run.
	graph := workflow
	if strings.TrimSpace(graph.SandboxProfileID) == "" {
		graph.SandboxProfileID = repo.DefaultSandboxProfileID
	}
	if err := engine.ValidateWorkflowGraphWithAgents(agents, graph); err != nil {
		return workflow, err
	}
	// The built-in baseline-align LOOP reworks its resolver in place.
	if workflow.ID != engine.BaselineAlignWorkflowID {
		if err := domain.ValidateWorkflowRejectTargets(workflow); err != nil {
			return workflow, err
		}
	}
	return workflow, nil
}

func readAssetBundleJSON(c *gin.Context, value any, limit int64) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))
		if err == io.EOF {
			return true
		}
	}
	var limitErr *http.MaxBytesError
	if errors.As(err, &limitErr) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "资产包超过上传限制"})
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无法读取资产包 JSON，请确认格式和版本"})
	}
	return false
}
