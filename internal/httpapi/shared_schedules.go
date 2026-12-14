package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// scheduleProjectAllowed guards every schedule job: AI jobs run with full
// access as the project Owner (or the member who bound the job to their own
// keys), so only the project's writers may create, edit, run or delete them,
// and only its members may read their prompts.
func (h *scheduleHandlers) scheduleProjectAllowed(r *http.Request, id string, write bool) bool {
	user, authenticated := h.requestUser(r, true)
	if !authenticated || user == nil {
		return !authRequired()
	}
	project, ok := h.repo.Project(id)
	if !ok {
		// A job can outlive its project (or use the default "platform" id);
		// only platform admins manage those.
		return h.isPlatformAdmin(r)
	}
	if h.isPlatformAdmin(r) || project.OwnerID == user.ID {
		return true
	}
	for _, member := range project.Members {
		if member.UserID == user.ID && (!write || !strings.EqualFold(member.Role, "viewer")) {
			return true
		}
	}
	return false
}
func (h *scheduleHandlers) requireScheduleProject(c *gin.Context, id string, write bool) bool {
	if h.scheduleProjectAllowed(c.Request, id, write) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的定时任务访问权限"})
	return false
}

// scheduleJobAllowed also lets the stored owner keep managing a job whose
// project record is gone: such a job runs as that owner, nobody else.
func (h *scheduleHandlers) scheduleJobAllowed(r *http.Request, job domain.ScheduleJob, write bool) bool {
	if h.scheduleProjectAllowed(r, job.ProjectID, write) {
		return true
	}
	if _, exists := h.repo.Project(job.ProjectID); exists || job.OwnerUserID == 0 {
		return false
	}
	user, ok := h.requestUser(r, true)
	return ok && user != nil && user.ID == job.OwnerUserID
}
func (h *scheduleHandlers) requireScheduleJob(c *gin.Context, job domain.ScheduleJob, write bool) bool {
	if h.scheduleJobAllowed(c.Request, job, write) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的定时任务访问权限"})
	return false
}
func (h *scheduleHandlers) visibleScheduleJobs(r *http.Request, jobs []domain.ScheduleJob) []domain.ScheduleJob {
	if h == nil || h.deps == nil || h.repo == nil || len(jobs) == 0 {
		return []domain.ScheduleJob{}
	}
	out := make([]domain.ScheduleJob, 0, len(jobs))
	resolver := newScheduleReferenceResolver(h.repo)
	var sessionIDs []string
	for _, job := range jobs {
		if h.scheduleJobAllowed(r, job, false) {
			if job.SharedTaskID != "" {
				if version, ok := resolver.sharedVersion(job.SharedTaskID, job.SharedTaskVersion); ok {
					job.References = resolver.resolveSharedVersionReferences(version)
				}
			} else if len(job.References) > 0 {
				job.References = resolver.resolveJobReferences(job.ProjectID, job.References)
			}
			job.LastSessionGone = false
			job = withScheduleNextRun(job)
			if job.LastSessionID != "" && job.LastStatus != "running" {
				sessionIDs = append(sessionIDs, job.LastSessionID)
			}
			out = append(out, job)
		}
	}
	if len(sessionIDs) > 0 {
		exists := h.repo.ExistingAssistantSessionIDs(sessionIDs)
		for i := range out {
			if out[i].LastSessionID != "" && out[i].LastStatus != "running" {
				if alive, checked := exists[out[i].LastSessionID]; checked && !alive {
					out[i].LastSessionGone = true
				}
			}
		}
	}
	return out
}
func (h *scheduleHandlers) sharedScheduleTasks(c *gin.Context) {
	if authRequired() {
		if _, ok := h.requestUser(c.Request, true); !ok {
			c.JSON(401, gin.H{"error": "请先登录"})
			return
		}
	}
	items, err := h.repo.SharedScheduleTasks()
	if err != nil {
		respond(c, err)
		return
	}
	resolver := newScheduleReferenceResolver(h.repo)
	for i := range items {
		items[i].References = resolver.resolveSharedVersionReferences(items[i])
	}
	c.JSON(200, items)
}
func (h *scheduleHandlers) sharedScheduleVersions(c *gin.Context) {
	if authRequired() {
		if _, ok := h.requestUser(c.Request, true); !ok {
			c.JSON(401, gin.H{"error": "请先登录"})
			return
		}
	}
	items, err := h.repo.SharedScheduleVersions(c.Param("id"))
	if err != nil {
		respond(c, err)
		return
	}
	if len(items) == 0 {
		c.JSON(404, gin.H{"error": "共享任务不存在"})
		return
	}
	resolver := newScheduleReferenceResolver(h.repo)
	for i := range items {
		items[i].References = resolver.resolveSharedVersionReferences(items[i])
	}
	c.JSON(200, items)
}
func (h *scheduleHandlers) previewPublishSharedSchedule(c *gin.Context) {
	job, ok := h.repo.ScheduleJob(c.Param("id"))
	if !ok {
		c.JSON(404, gin.H{"error": "定时任务不存在"})
		return
	}
	if _, exists := h.repo.Project(job.ProjectID); !exists {
		c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的定时任务访问权限"})
		return
	}
	if !h.requireScheduleProject(c, job.ProjectID, true) {
		return
	}
	if !job.SkipDispatch || job.SharedTaskID != "" {
		c.JSON(400, gin.H{"error": "仅独立 AI 定时任务可以发布共享版本"})
		return
	}
	preview, err := h.repo.PreviewSharedSchedulePublish(job.ID, job.ProjectID)
	if err != nil && !errors.Is(err, repo.ErrSharedScheduleReferences) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	preview.BaseVersion = h.latestSharedScheduleVersion(job.ProjectID, job.ID)
	c.JSON(200, preview)
}

// sharedScheduleIDFor derives the shared task id of a publishing job the same
// way PublishSharedSchedule does, so the preview can report its version.
func sharedScheduleIDFor(projectID, jobID string) string {
	sum := sha256.Sum256([]byte(projectID + "\x00" + jobID))
	return "shared-" + hex.EncodeToString(sum[:16])
}

// latestSharedScheduleVersion is the version the next publish must use as its
// base; zero before the first release.
func (h *scheduleHandlers) latestSharedScheduleVersion(projectID, jobID string) int {
	versions, err := h.repo.SharedScheduleVersions(sharedScheduleIDFor(projectID, jobID))
	if err != nil || len(versions) == 0 {
		return 0
	}
	return versions[0].Version
}

func (h *scheduleHandlers) publishSharedSchedule(c *gin.Context) {
	job, ok := h.repo.ScheduleJob(c.Param("id"))
	if !ok {
		c.JSON(404, gin.H{"error": "定时任务不存在"})
		return
	}
	if _, exists := h.repo.Project(job.ProjectID); !exists {
		c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的定时任务访问权限"})
		return
	}
	if !h.requireScheduleProject(c, job.ProjectID, true) {
		return
	}
	if !job.SkipDispatch || job.SharedTaskID != "" {
		c.JSON(400, gin.H{"error": "仅独立 AI 定时任务可以发布共享版本"})
		return
	}
	var input struct {
		Name        string                     `json:"name"`
		Description string                     `json:"description"`
		Prompt      string                     `json:"prompt"`
		Parameters  []domain.ScheduleParameter `json:"parameters"`
		ChangeNote  string                     `json:"changeNote"`
		BaseVersion *int                       `json:"baseVersion"`
		// Assets echoes the publish-preview's pinnedAssets manifest. The
		// publish still resolves what it pins from the locked job itself;
		// the echo only lets it refuse a dependency list that changed
		// since the preflight the user saw.
		Assets []domain.SharedScheduleAsset `json:"assets"`
	}
	if !decode(c, &input) {
		return
	}
	if input.BaseVersion == nil || *input.BaseVersion < 0 {
		c.JSON(400, gin.H{"error": "请填写 baseVersion：首次发布为 0，之后为最新版本号"})
		return
	}
	if input.Parameters == nil {
		input.Parameters = []domain.ScheduleParameter{}
	}
	project, _ := h.repo.Project(job.ProjectID)
	v := domain.SharedScheduleVersion{Name: strings.TrimSpace(input.Name), Description: strings.TrimSpace(input.Description), Prompt: strings.TrimSpace(input.Prompt), Parameters: input.Parameters, ChangeNote: strings.TrimSpace(input.ChangeNote), Assets: input.Assets, Model: job.AssistantModel, Cron: job.Cron, IntervalSec: job.IntervalSec, TimeoutMinutes: job.TimeoutMinutes, SourceProjectName: project.Name}
	if v.Name == "" {
		v.Name = job.Name
	}
	if v.Prompt == "" {
		v.Prompt = job.AssistantPrompt
	}
	published, err := h.repo.PublishSharedSchedule(job.ID, job.ProjectID, v, *input.BaseVersion)
	if errors.Is(err, repo.ErrSharedScheduleReferences) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, repo.ErrSharedScheduleVersionConflict) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(201, published)
}

// Validate the binding at save time; the scheduler resolves this same immutable
// version again at run time instead of trusting a client-supplied prompt copy.
func (h *scheduleHandlers) bindSharedSchedule(c *gin.Context, job *domain.ScheduleJob, prior domain.ScheduleJob) bool {
	if job.SharedTaskID == "" && prior.SharedTaskID == "" {
		return true
	}
	if job.ProjectID == "" {
		job.ProjectID = "platform"
	}
	// A subscription runs as the target project's Owner, so the project must exist.
	if _, exists := h.repo.Project(job.ProjectID); !exists {
		c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的定时任务访问权限"})
		return false
	}
	if !h.requireScheduleProject(c, job.ProjectID, true) {
		return false
	}
	if prior.ID != "" && prior.ProjectID != job.ProjectID && !h.requireScheduleProject(c, prior.ProjectID, true) {
		return false
	}
	if job.SharedTaskID == "" || !job.SkipDispatch || job.SharedTaskVersion < 1 {
		c.JSON(400, gin.H{"error": "订阅需要明确的共享任务和版本，且必须是 AI 定时任务"})
		return false
	}
	v, err := h.repo.SharedScheduleVersion(job.SharedTaskID, job.SharedTaskVersion)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "共享任务版本不存在"})
		return false
	}
	if err != nil {
		respond(c, err)
		return false
	}
	_, values, err := v.Render(job.ParameterValues)
	if err != nil {
		respond(c, err)
		return false
	}
	if err := h.repo.ValidateSharedScheduleAssets(v); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return false
	}
	if len(job.References) > 0 && !sameScheduleReferenceIDs(job.References, v.References) {
		c.JSON(400, gin.H{"error": "订阅任务的引用由共享版本维护，不能替换"})
		return false
	}
	project, _ := h.repo.Project(job.ProjectID)
	job.OwnerUserID = project.OwnerID
	job.ParameterValues = values
	job.AssistantPrompt = ""
	job.References = domain.CloneAssistantReferences(v.References)
	if job.Name == "" {
		job.Name = v.Name
	}
	if job.AssistantModel == "" {
		job.AssistantModel = v.Model
	}
	if prior.ID == "" && job.Cron == "" && job.IntervalSec == 0 {
		job.Cron = v.Cron
		job.IntervalSec = v.IntervalSec
	}
	if prior.ID == "" && job.TimeoutMinutes == 0 && v.TimeoutMinutes > 0 {
		job.TimeoutMinutes = v.TimeoutMinutes
	}
	return true
}
