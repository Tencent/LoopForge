package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/workspaceview"

	"github.com/gin-gonic/gin"
)

// runnerWorkspaceRunID names the runner directory holding run's checkout: a
// child LOOP on the shared layout works in the checkout of its parent chain.
func runnerWorkspaceRunID(run domain.Run) string {
	if run.ExecutionContext.RunnerWorkspaceLayout == domain.RunnerWorkspaceLayoutShared {
		return engine.WorkspaceRunID(run)
	}
	return run.ID
}

// workspaceOwner resolves the checkout lifecycle separately from the run whose
// history is being viewed. A legacy per-node Runner checkout belongs to its own run.
func (h *runsHandlers) workspaceOwner(run domain.Run) (domain.Run, bool) {
	id := engine.WorkspaceRunID(run)
	if id == run.ID || (runnerWorkspaceRunID(run) == run.ID && h.engine.RunExecutionRunner(run) != "") {
		return run, true
	}
	owner, err := h.repo.RunHeader(id)
	if err != nil || owner.ID == "" || owner.IsPersonalWorkspace() ||
		owner.ExecutionContext.ProjectID != run.ExecutionContext.ProjectID || engine.WorkspaceRunID(owner) != owner.ID {
		return domain.Run{}, false
	}
	return owner, true
}

// workspaceRepositoryDetail describes a run repository for the 「改动」view.
// The workspace itself only reports repository names, so the branch pair the
// panel compares against (and links to on 工蜂) comes from the run record.
type workspaceRepositoryDetail struct {
	Name       string `json:"name"`
	CloneURL   string `json:"cloneUrl,omitempty"`
	BaseBranch string `json:"baseBranch,omitempty"`
	WorkBranch string `json:"workBranch,omitempty"`
}

type workspaceLocation struct {
	MachineName string `json:"machineName"`
	Kind        string `json:"kind"`
	HostPath    string `json:"hostPath,omitempty"`

	showHostPath bool
}

func (h *runsHandlers) nativeWorkspaceLocation(r *http.Request, run domain.Run, runnerID string) *workspaceLocation {
	if !h.engine.RunUsesNativeSandbox(run) {
		return nil
	}
	if runnerID == "" {
		return &workspaceLocation{MachineName: domain.PlatformRunnerName, Kind: "platform", showHostPath: h.isPlatformAdmin(r)}
	}
	runner, ok := h.repo.Runner(runnerID)
	if !ok {
		return &workspaceLocation{MachineName: runnerID, Kind: "runner"}
	}
	name := runner.Name
	if strings.TrimSpace(name) == "" {
		name = runner.ID
	}
	user, signedIn := h.requestUser(r, true)
	showHostPath := signedIn && runner.OwnerUserID > 0 && user.ID == runner.OwnerUserID
	if runner.OwnerUserID == 0 {
		showHostPath = h.isPlatformAdmin(r)
	}
	return &workspaceLocation{MachineName: name, Kind: "runner", showHostPath: showHostPath}
}

func workspaceRepositoryDetails(run domain.Run) []workspaceRepositoryDetail {
	repositories := run.RepositoryContexts()
	details := make([]workspaceRepositoryDetail, 0, len(repositories))
	for _, rc := range repositories {
		details = append(details, workspaceRepositoryDetail{
			Name:       rc.Name,
			CloneURL:   cloneURLWithoutCredentials(rc.CloneURL),
			BaseBranch: repositoryBaseBranchName(rc),
			WorkBranch: rc.WorkBranch,
		})
	}
	return details
}

// workspaceUnavailablePayload builds the shared 「工作区不可用」 view: the panel
// renders a read-only notice with the reason instead of a change list, so the
// fields stay in one place instead of being copied per call site.
func workspaceUnavailablePayload(run domain.Run, reason string) gin.H {
	return gin.H{
		"available": false, "readOnly": true, "reason": reason,
		"runStatus": run.Status, "repositoryDetails": workspaceRepositoryDetails(run),
	}
}

// cloneURLWithoutCredentials keeps only what the panel needs to build a 工蜂
// link: a remote configured as https://user:token@host/... must not hand the
// token to the browser.
func cloneURLWithoutCredentials(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.User != nil {
		if u.Scheme == "ssh" {
			// ssh://git@host/... names the account, never a secret.
			u.User = url.User(u.User.Username())
		} else {
			u.User = nil
		}
	}
	return u.String()
}

func (h *runsHandlers) acquireWorkspaceFileSlot(c *gin.Context, ownerID string) func() {
	release, err := h.workspaceFiles.Acquire(c.Request.Context(), ownerID)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusRequestTimeout, gin.H{"error": err.Error()})
	case err != nil:
		respondWorkspaceError(c, err)
	}
	return release
}

func (h *runsHandlers) runWorkspace(c *gin.Context) {
	// Reads target the current checkout, including one just restored from a
	// checkpoint. Do not fetch old artifact bodies or the run's event log.
	run, err := h.repo.RunWithNodes(c.Param("id"))
	if err != nil {
		respond(c, err)
		return
	}
	if run.ID == "" {
		c.JSON(http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	owner, ok := h.workspaceOwner(run)
	if !ok {
		h.respondWorkspaceUnavailable(c, run, owner, http.StatusGone, "共享工作区所属运行已不可用", false)
		return
	}
	runnerID := h.engine.RunExecutionRunner(owner)
	if !owner.WorkspaceCleanedAt.IsZero() {
		if runnerID != "" && c.FullPath() == "/api/runs/:id/workspace" {
			if status, reason := h.probeRunnerWorkspace(c.Request.Context(), owner, runnerID); status != 0 {
				h.respondWorkspaceUnavailable(c, run, owner, status, reason, false)
				return
			}
		}
		h.respondWorkspaceUnavailable(c, run, owner, http.StatusGone, "工作区已回收。有保存的快照时可按需恢复，达到空闲时限后会再次回收", true)
		return
	}
	if runnerID != "" {
		h.proxyRunnerWorkspace(c, run, owner, runnerID)
		return
	}
	// In a child-first LOOP, the child may have bound the checkout before the
	// owner has run a step of its own. Use that binding until the owner has one.
	workspace := owner
	if strings.TrimSpace(workspace.WorkspaceRoot) == "" {
		workspace.WorkspaceHost, workspace.WorkspaceRoot = run.WorkspaceHost, run.WorkspaceRoot
	}
	root, reason := h.engine.LocalRunWorkspace(workspace)
	if reason == "" {
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			reason = "工作区尚未创建或已被清理"
		}
	}
	if reason != "" {
		h.respondWorkspaceUnavailable(c, run, owner, http.StatusConflict, reason, true)
		return
	}

	browseCtx := c.Request.Context()
	read := workspaceBrowseRequest(c, run)
	if read.IsFileOperation() {
		release := h.acquireWorkspaceFileSlot(c, owner.ID)
		if release == nil {
			return
		}
		defer release()
	}
	var isolatedGit, gitUnavailable bool
	if run.IsWorkspace() && len(run.RepositoryContexts()) == 0 && read.ReadsGit() {
		if discovered := gitwork.UnboundWorkspaceRepositories(browseCtx, root); len(discovered) > 0 {
			run.Repositories = discovered
			isolatedGit = true
			var err error
			browseCtx, err = h.engine.ConversationGitReadContext(browseCtx, workspace)
			if err == nil && read.Operation != domain.RunnerWorkspaceOperationInfo {
				// Docker can fail on first exec even after acquire succeeded.
				// File history helpers otherwise treat missing objects as empty.
				probe, cancel := context.WithTimeout(browseCtx, 5*time.Second)
				_, err = gitwork.ReadWorkspaceGit(probe, root, "--version")
				cancel()
			}
			gitUnavailable = err != nil
			if gitUnavailable && read.Operation != domain.RunnerWorkspaceOperationInfo {
				respondWorkspaceGitUnavailable(c, read.Operation, run)
				return
			}
		}
	}

	if c.FullPath() != "/api/runs/:id/workspace" {
		h.touchWorkspaceBrowse(c, owner)
	}
	switch read.Operation {
	case domain.RunnerWorkspaceOperationInfo:
		changes, warning := []workspaceview.Change{}, ""
		if !gitUnavailable {
			changes, warning = workspaceview.Changes(browseCtx, root, run.RepositoryContexts())
			gitUnavailable = isolatedGit && warning != ""
		}
		payload := gin.H{
			"available": true, "readOnly": !h.workspaceWritable(c, run), "runStatus": run.Status, "pauseRequested": run.PauseRequested,
			"changes": changes, "repositories": workspaceview.Repositories(root, run.RepositoryContexts()), "warning": warning,
			"repositoryDetails": workspaceRepositoryDetails(run),
		}
		if gitUnavailable {
			payload["gitUnavailable"] = true
			payload["warning"] = workspaceGitUnavailableWarning
		}
		if location := h.nativeWorkspaceLocation(c.Request, run, ""); location != nil {
			if location.showHostPath {
				location.HostPath, _ = filepath.Abs(root)
			}
			payload["location"] = location
		}
		h.workspaceLifecycleInfo(c, owner, payload, true)
		c.JSON(http.StatusOK, payload)
	default:
		if read.Operation == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		read.Repositories = run.RepositoryContexts()
		result, err := workspaceview.Read(browseCtx, root, &read)
		if err != nil {
			respondWorkspaceError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

const workspaceGitUnavailableWarning = "当前无法读取 Git 变更和历史，工作区文件仍可浏览。"

func respondWorkspaceGitUnavailable(c *gin.Context, operation string, run domain.Run) {
	payload := gin.H{"gitUnavailable": true, "warning": workspaceGitUnavailableWarning}
	switch operation {
	case domain.RunnerWorkspaceOperationLog:
		payload["repository"], payload["branch"], payload["head"], payload["commits"] = c.Query("repository"), "", "", []workspaceview.Commit{}
	case domain.RunnerWorkspaceOperationCommit:
		payload["id"], payload["files"] = c.Query("id"), []workspaceview.CommitFile{}
	case domain.RunnerWorkspaceOperationDiff:
		payload["diff"], payload["truncated"] = "", false
	case domain.RunnerWorkspaceOperationReviewDiff:
		sections := make([]gitwork.ReviewDiff, 0, len(run.Repositories))
		for _, repo := range run.Repositories {
			sections = append(sections, gitwork.ReviewDiff{Repository: repo.WorkspaceDir, Problem: "diff_unavailable"})
		}
		c.JSON(http.StatusOK, sections)
		return
	default: // A Git blob has no valid substitute in the working tree.
		payload["error"] = workspaceGitUnavailableWarning
		c.JSON(http.StatusServiceUnavailable, payload)
		return
	}
	c.JSON(http.StatusOK, payload)
}

func (h *runsHandlers) respondWorkspaceUnavailable(c *gin.Context, run, owner domain.Run, status int, reason string, allowRestore bool) {
	if c.FullPath() != "/api/runs/:id/workspace" {
		c.JSON(status, gin.H{"error": reason})
		return
	}
	payload := workspaceUnavailablePayload(run, reason)
	payload["unavailableStatus"] = status
	if owner.ID != "" {
		if runnerID := h.engine.RunExecutionRunner(owner); runnerID != "" || owner.WorkspaceHost != "" {
			if location := h.nativeWorkspaceLocation(c.Request, run, runnerID); location != nil {
				payload["location"] = location
			}
		}
		h.workspaceLifecycleInfo(c, owner, payload, allowRestore)
	}
	c.JSON(http.StatusOK, payload)
}

func (h *runsHandlers) requestRunnerWorkspace(ctx context.Context, runnerID string, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, int, string) {
	if _, exists := h.repo.Runner(runnerID); !exists {
		return domain.RunnerWorkspaceResponse{}, http.StatusGone, "执行机器 Daemon 已卸载，工作区已随之删除；重新连接执行机器也无法恢复此工作区"
	}
	if h.runnerControls == nil {
		return domain.RunnerWorkspaceResponse{}, http.StatusServiceUnavailable, "远程工作区通道未配置"
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	response, err := h.runnerControls.requestWorkspace(ctx, runnerID, request)
	if err != nil {
		reason := "远程执行机器当前离线或工作区通道不可用"
		if errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, errRunnerWorkspaceUnavailable) {
			reason = "远程工作区读取超时"
		}
		return response, http.StatusConflict, reason
	}
	return response, 0, ""
}

func runnerWorkspaceErrorStatus(status int) int {
	if status < 400 || status > 599 {
		return http.StatusBadRequest
	}
	return status
}

func (h *runsHandlers) probeRunnerWorkspace(ctx context.Context, owner domain.Run, runnerID string) (int, string) {
	response, status, reason := h.requestRunnerWorkspace(ctx, runnerID, domain.RunnerWorkspaceRequest{
		RunID: owner.ID, RunStatus: owner.Status, WorkspaceLayout: owner.ExecutionContext.RunnerWorkspaceLayout,
		Operation: domain.RunnerWorkspaceOperationInfo,
	})
	if status != 0 {
		return status, reason
	}
	// A missing checkout is expected after reclamation and confirms the Runner
	// can receive a restore request.
	if response.Status == http.StatusNotFound && !owner.WorkspaceCleanedAt.IsZero() {
		return 0, ""
	}
	if response.Error != "" {
		return runnerWorkspaceErrorStatus(response.Status), response.Error
	}
	if len(response.Payload) == 0 {
		return http.StatusBadGateway, "远程执行机器返回了空响应"
	}
	return 0, ""
}

func workspaceBrowseOperation(route, base string) string {
	switch route {
	case "/api/runs/:id/workspace":
		return domain.RunnerWorkspaceOperationInfo
	case "/api/runs/:id/workspace/tree":
		return domain.RunnerWorkspaceOperationTree
	case "/api/runs/:id/workspace/file":
		return domain.RunnerWorkspaceOperationFile
	case "/api/runs/:id/workspace/log":
		return domain.RunnerWorkspaceOperationLog
	case "/api/runs/:id/workspace/commit":
		return domain.RunnerWorkspaceOperationCommit
	case "/api/runs/:id/workspace/diff":
		if base == "recorded" {
			return domain.RunnerWorkspaceOperationReviewDiff
		}
		return domain.RunnerWorkspaceOperationDiff
	case "/api/runs/:id/workspace/search":
		return domain.RunnerWorkspaceOperationSearch
	}
	return ""
}

func workspaceBrowseRequest(c *gin.Context, run domain.Run) domain.RunnerWorkspaceRequest {
	operation := workspaceBrowseOperation(c.FullPath(), c.Query("base"))
	path, ref := c.Query("path"), strings.TrimSpace(c.Query("ref"))
	if operation == domain.RunnerWorkspaceOperationLog || operation == domain.RunnerWorkspaceOperationCommit {
		if repo := strings.TrimSpace(c.Query("repository")); repo != "" {
			path = repo
		}
		if operation == domain.RunnerWorkspaceOperationCommit {
			if id := strings.TrimSpace(c.Query("id")); id != "" {
				ref = id
			}
		}
	}
	return domain.RunnerWorkspaceRequest{
		RunID: runnerWorkspaceRunID(run), RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout, Operation: operation,
		Path: path, Query: c.Query("q"), Ref: ref, Repositories: run.RepositoryContexts(),
	}
}

func (h *runsHandlers) proxyRunnerWorkspace(c *gin.Context, run, owner domain.Run, runnerID string) {
	request := workspaceBrowseRequest(c, run)
	operation := request.Operation
	if operation == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if run.IsWorkspace() && len(request.Repositories) == 0 && request.WorkspaceLayout == domain.RunnerWorkspaceLayoutShared && request.ReadsGit() {
		if err := h.engine.BindConversationGitRead(run, &request); err != nil {
			respondWorkspaceError(c, err)
			return
		}
	}
	var location *workspaceLocation
	if operation == domain.RunnerWorkspaceOperationInfo {
		location = h.nativeWorkspaceLocation(c.Request, run, runnerID)
		request.IncludeHostPath = location != nil && location.showHostPath
	}
	response, status, reason := h.requestRunnerWorkspace(c.Request.Context(), runnerID, request)
	if status == http.StatusServiceUnavailable {
		c.JSON(status, gin.H{"error": reason})
		return
	}
	if status != 0 {
		h.respondWorkspaceUnavailable(c, run, owner, status, reason, false)
		return
	}
	if response.Error != "" {
		status := runnerWorkspaceErrorStatus(response.Status)
		if operation == domain.RunnerWorkspaceOperationInfo && status == http.StatusNotFound {
			h.respondWorkspaceUnavailable(c, run, owner, status, response.Error, false)
			return
		}
		c.JSON(status, map[string]string{"error": response.Error})
		return
	}
	if len(response.Payload) == 0 {
		c.JSON(http.StatusBadGateway, map[string]string{"error": "远程执行机器返回了空响应"})
		return
	}
	if operation != domain.RunnerWorkspaceOperationInfo {
		h.touchWorkspaceBrowse(c, owner)
	}
	if operation == domain.RunnerWorkspaceOperationInfo {
		var payload map[string]any
		if json.Unmarshal(response.Payload, &payload) == nil && payload != nil {
			payload["readOnly"] = !h.workspaceWritable(c, run)
			payload["pauseRequested"] = run.PauseRequested
			payload["repositoryDetails"] = workspaceRepositoryDetails(run)
			delete(payload, "location")
			if location != nil {
				if payload["available"] == true && location.showHostPath && filepath.IsAbs(response.HostPath) {
					location.HostPath = response.HostPath
				}
				payload["location"] = location
			}
			h.workspaceLifecycleInfo(c, owner, payload, true)
			c.JSON(http.StatusOK, payload)
			return
		}
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", response.Payload)
}

func respondWorkspaceError(c *gin.Context, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, os.ErrNotExist) {
		status = http.StatusNotFound
	}
	c.JSON(status, map[string]string{"error": err.Error()})
}
