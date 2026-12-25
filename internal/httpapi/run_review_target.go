package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"github.com/gin-gonic/gin"
)

// Resolve the target on the platform, with the viewer's own host-scoped
// credential. Do not pass a token, URL or a caller-selected ref to Git.
type targetSection struct {
	gitwork.TargetReview
	RepositoryID string `json:"repositoryId"`
	WorkBranch   string `json:"workBranch"`
	TargetBranch string `json:"targetBranch,omitempty"`
	RemoteHead   string `json:"remoteHead,omitempty"`
	Pull         int    `json:"pull,omitempty"`
	CheckedAt    string `json:"checkedAt,omitempty"`
}

type reviewHost struct {
	client  *http.Client
	cred    domain.GitHTTPCredentialSecret
	project string
}

func (h *runsHandlers) reviewHost(ctx context.Context, actor int64, project string, rc domain.RepositoryContext) (reviewHost, bool) {
	host, path, ok := remoteRepository(rc.CloneURL)
	if !ok || actor <= 0 || !domain.ValidNewWorkBranchName(rc.WorkBranch) || rc.ReadOnly || rc.AlignOnly {
		return reviewHost{}, false
	}
	// The live catalog must still bind the same remote to this project.
	repo, ok := h.repo.Repository(rc.RepositoryID)
	if !ok || repo.ProjectID != project || !gitwork.SameCheckoutOrigin(repo.CloneURL, rc.CloneURL) {
		return reviewHost{}, false
	}
	cred, ok := h.repo.GitHTTPCredentialForHost(ctx, actor, host)
	if !ok || cred.Token == "" || (!cred.ExpiresAt.IsZero() && !time.Now().Before(cred.ExpiresAt)) || gitHostAPIBase(cred.GitHTTPCredential) == "" {
		return reviewHost{}, false
	}
	if cred.Platform != domain.GitPlatformGitLab && strings.Count(path, "/") != 1 {
		return reviewHost{}, false
	}
	return reviewHost{gitHostClient(h.repo.PlatformGitHTTPSAddresses), cred, path}, true
}

func (s reviewHost) projectPath() string {
	if s.cred.Platform == domain.GitPlatformGitLab {
		return "/projects/" + url.PathEscape(s.project)
	}
	return "/repos/" + escapeReviewPath(s.project)
}

func escapeReviewPath(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func (s reviewHost) get(ctx context.Context, path string, out any) error {
	return gitHostGet(ctx, s.client, s.cred, s.projectPath()+path, out)
}

// Only an open, same-repository PR for this exact source branch may
// override the run's target. An issue can also contain old or unrelated PRs.
func (s reviewHost) resolve(ctx context.Context, out *targetSection) bool {
	branch := out.WorkBranch
	if s.cred.Platform == domain.GitPlatformGitLab {
		var list []struct {
			IID      int
			Source   string `json:"source_branch"`
			Target   string `json:"target_branch"`
			SourceID int64  `json:"source_project_id"`
			TargetID int64  `json:"target_project_id"`
			SHA      string
		}
		if s.get(ctx, "/merge_requests?state=opened&per_page=50&source_branch="+url.QueryEscape(branch), &list) != nil || list == nil || len(list) >= 50 {
			return false
		}
		for _, mr := range list {
			if mr.Source != branch || mr.SourceID != mr.TargetID {
				continue
			}
			if out.Pull != 0 || mr.IID <= 0 || mr.SourceID == 0 {
				return false
			}
			out.Pull, out.TargetBranch, out.RemoteHead = mr.IID, mr.Target, mr.SHA
		}
	} else {
		// Some hosts do not filter by head. Check the returned identity
		// ourselves and fail closed if pagination cannot prove uniqueness.
		type side struct {
			Ref, SHA string
			RepoID   int64 `json:"repo_id"`
			Repo     struct{ ID int64 }
		}
		for page := 1; ; page++ {
			query := "/pulls?state=open&limit=50&per_page=50&page=" + strconv.Itoa(page)
			if s.cred.Platform == domain.GitPlatformGitHub {
				owner, _, _ := strings.Cut(s.project, "/")
				query += "&head=" + url.QueryEscape(owner+":"+branch)
			}
			var list []struct {
				Number     int
				Head, Base side
			}
			if page > 10 || s.get(ctx, query, &list) != nil || list == nil {
				return false
			}
			for _, pr := range list {
				if pr.Head.Ref != branch {
					continue
				}
				if pr.Head.Repo.ID != 0 {
					pr.Head.RepoID = pr.Head.Repo.ID
				}
				if pr.Base.Repo.ID != 0 {
					pr.Base.RepoID = pr.Base.Repo.ID
				}
				if pr.Head.RepoID == 0 || pr.Base.RepoID == 0 {
					return false
				}
				if pr.Head.RepoID != pr.Base.RepoID {
					continue
				}
				if out.Pull != 0 || pr.Number <= 0 {
					return false
				}
				out.Pull, out.TargetBranch, out.RemoteHead = pr.Number, pr.Base.Ref, pr.Head.SHA
			}
			// A compatibility API may silently lower the requested page
			// size. Its first short page is not evidence of an absent PR.
			if len(list) == 0 || (s.cred.Platform == domain.GitPlatformGitHub && len(list) < 50) {
				break
			}
		}
	}
	if !domain.ValidNewWorkBranchName(out.TargetBranch) || out.TargetBranch == branch {
		return false
	}
	out.TargetSHA = s.tip(ctx, out.TargetBranch)
	if out.TargetSHA == "" {
		return false
	}
	if out.Pull == 0 {
		out.RemoteHead = s.tip(ctx, branch)
	} else if out.RemoteHead == "" || out.RemoteHead != s.tip(ctx, branch) {
		return false
	}
	out.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	return true
}

func (s reviewHost) tip(ctx context.Context, branch string) string {
	path := "/branches/" + escapeReviewPath(branch)
	if s.cred.Platform == domain.GitPlatformGitHub {
		path = "/branches/" + url.PathEscape(branch)
	}
	if s.cred.Platform == domain.GitPlatformGitLab {
		path = "/repository/branches/" + url.PathEscape(branch)
	}
	var response struct {
		Name   string
		Commit struct{ SHA, ID string }
	}
	if s.get(ctx, path, &response) != nil || response.Name != branch {
		return ""
	}
	if response.Commit.SHA != "" {
		return strings.ToLower(response.Commit.SHA)
	}
	return strings.ToLower(response.Commit.ID)
}

// A stale tracking ref is not a reason to fetch into the user's workspace.
// Only send commit ancestry (no files or messages) to bridge a missing tip.
func (s reviewHost) parents(ctx context.Context, sha string) map[string][]string {
	graph := map[string][]string{}
	if s.cred.Platform == domain.GitPlatformGitLab {
		var commits []struct {
			ID      string
			Parents []string `json:"parent_ids"`
		}
		if s.get(ctx, "/repository/commits?per_page=50&ref_name="+url.QueryEscape(sha), &commits) != nil {
			return nil
		}
		for _, c := range commits {
			graph[c.ID] = c.Parents
		}
	} else {
		var commits []struct {
			SHA     string
			Parents []struct{ SHA string }
		}
		if s.get(ctx, "/commits?limit=50&per_page=50&sha="+url.QueryEscape(sha), &commits) != nil {
			return nil
		}
		for _, c := range commits {
			for _, parent := range c.Parents {
				graph[c.SHA] = append(graph[c.SHA], parent.SHA)
			}
		}
	}
	if len(graph) > 100 || len(graph[sha]) == 0 {
		return nil
	}
	return graph
}

func (h *runsHandlers) targetReview(ctx context.Context, actor int64, run domain.Run, rc domain.RepositoryContext, root, runner string, offset, limit int) targetSection {
	out := targetSection{RepositoryID: rc.RepositoryID, WorkBranch: rc.WorkBranch, TargetBranch: rc.BaseBranch}
	if out.TargetBranch == "" {
		out.TargetBranch = rc.DefaultBranch
	}
	out.Repository = rc.Name
	out.Problem = "target_unavailable"
	if rc.ReadOnly || rc.AlignOnly {
		out.Problem = "read_only"
		return out
	}
	host, ok := h.reviewHost(ctx, actor, run.ExecutionContext.ProjectID, rc)
	if !ok || !host.resolve(ctx, &out) {
		return out
	}
	target := domain.ReviewTarget{SHA: out.TargetSHA, Offset: offset, MaxBytes: limit}
	compare := func() gitwork.TargetReview {
		if runner == "" {
			return gitwork.WorkspaceTargetReview(ctx, root, rc, target)
		}
		request := domain.RunnerWorkspaceRequest{
			Operation: domain.RunnerWorkspaceOperationTargetReview, RunID: runnerWorkspaceRunID(run),
			RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout,
			Repositories: []domain.RepositoryContext{{RepositoryID: rc.RepositoryID, Name: rc.Name, WorkBranch: rc.WorkBranch, WorkspaceDir: rc.WorkspaceDir}},
			ReviewTarget: &target,
		}
		res, status, _ := h.requestRunnerWorkspace(ctx, runner, request)
		var section gitwork.TargetReview
		if status != 0 || res.Status >= 400 || res.Error != "" || json.Unmarshal(res.Payload, &section) != nil ||
			section.Repository != rc.Name || section.TargetSHA != target.SHA || len(section.Diff) > limit ||
			(section.Problem == "" && (section.MergeBase == "" || section.HeadSHA == "" || section.Files == nil)) {
			return gitwork.TargetReview{ReviewDiff: gitwork.ReviewDiff{Repository: rc.Name, Problem: "runner_unavailable"}, TargetSHA: target.SHA}
		}
		return section
	}
	out.TargetReview = compare()
	if out.Problem == "history_unavailable" && ctx.Err() == nil {
		if target.Parents = host.parents(ctx, target.SHA); target.Parents != nil {
			out.TargetReview = compare()
		}
	}
	return out
}

// All entry points share one comparison. Passing a repository ID only
// narrows the frozen run list; it cannot supply a checkout path or Git ref.
func (h *runsHandlers) targetDiffHTTP(c *gin.Context, run, owner domain.Run, runner string) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		c.JSON(401, gin.H{"error": "请先登录后查看运行改动"})
		return
	}
	id := strings.TrimSpace(c.Query("repositoryId"))
	limit, err := strconv.Atoi(c.DefaultQuery("maxBytes", "65536"))
	offset, e := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if run.IsWorkspace() || err != nil || limit < 1 || limit > gitwork.MaxPatchBytes || e != nil || offset < 0 || offset > 64<<20 ||
		(offset > 0 && (id == "" || c.Query("headSha") == "" || c.Query("targetSha") == "")) {
		c.JSON(400, gin.H{"error": "请选择有效运行、仓库及对比范围，续读必须指定原版本"})
		return
	}
	var repos []domain.RepositoryContext
	for _, rc := range run.RepositoryContexts() {
		if id == "" || rc.RepositoryID == id {
			repos = append(repos, rc)
		}
	}
	if len(repos) == 0 || id != "" && len(repos) != 1 {
		c.JSON(404, gin.H{"error": "当前运行没有匹配的仓库"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	root := ""
	if runner == "" {
		if owner.WorkspaceRoot == "" {
			owner.WorkspaceRoot, owner.WorkspaceHost = run.WorkspaceRoot, run.WorkspaceHost
		}
		var reason string
		root, reason = h.engine.LocalRunWorkspace(owner)
		if reason != "" {
			c.JSON(409, gin.H{"error": reason})
			return
		}
		unlock := h.acquireWorkspaceFileSlot(c, owner.ID)
		if unlock == nil {
			return
		}
		defer unlock()
	}
	sections := make([]targetSection, 0, len(repos))
	truncated := false
	for _, rc := range repos {
		section := h.targetReview(ctx, user.ID, run, rc, root, runner, offset, limit)
		if offset > 0 && (section.HeadSHA != c.Query("headSha") || section.TargetSHA != c.Query("targetSha")) {
			c.JSON(http.StatusConflict, gin.H{"error": "对比版本已变化或无法核实，请重新加载变更"})
			return
		}
		limit -= len(section.Diff)
		truncated = truncated || section.Truncated
		sections = append(sections, section)
	}
	c.JSON(200, gin.H{"base": "target", "runId": run.ID, "repositories": sections, "truncated": truncated})
}
