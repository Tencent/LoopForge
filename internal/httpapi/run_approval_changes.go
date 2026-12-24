package httpapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

const discussionDiffBudget = 12000 // Unicode code points, including repository and file headers
const discussionRepoLimit = 12

// The checkout order is frozen on the run. Include the position because older
// runs can have missing IDs and more than one checkout can have the same name.
type discussionRepoOption struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func discussionRepoOptions(repos []domain.RepositoryContext) []discussionRepoOption {
	options := make([]discussionRepoOption, len(repos))
	for i, repo := range repos {
		options[i] = discussionRepoOption{
			Key:  strconv.Itoa(i+1) + ":" + repo.RepositoryID,
			Name: truncateRunes(repo.Name, 100),
		}
	}
	return options
}

// Resolve only against this approval's checkouts, before any Git or Runner
// reads. An explicit empty selection must never fall back to the legacy flag.
func (req approvalDiscussionRequest) selectedRepos(repos []domain.RepositoryContext) ([]domain.RepositoryContext, bool) {
	if req.DiffRepositoryKeys == nil && req.IncludeDiff {
		return repos, true
	}
	if len(req.DiffRepositoryKeys) == 0 {
		return nil, true
	}
	wanted := make(map[string]bool, len(req.DiffRepositoryKeys))
	for _, key := range req.DiffRepositoryKeys {
		wanted[key] = true
	}
	var selected []domain.RepositoryContext
	for i, option := range discussionRepoOptions(repos) {
		if wanted[option.Key] {
			selected = append(selected, repos[i])
		}
	}
	return selected, len(selected) == len(req.DiffRepositoryKeys)
}

// Coverage contains only names and counts, never the patch text.
type discussionDiffCoverage struct {
	Repository           string   `json:"repository"`
	Included             int      `json:"included"`
	Truncated            []string `json:"truncated,omitempty"`
	Omitted              []string `json:"omitted,omitempty"`
	Other                int      `json:"other,omitempty"`
	Filtered             int      `json:"filtered,omitempty"`
	WorkingUnavailable   bool     `json:"workingUnavailable,omitempty"`
	CommittedUnavailable bool     `json:"committedUnavailable,omitempty"`
	TargetBranch         string   `json:"targetBranch,omitempty"`
	TargetSHA            string   `json:"targetSha,omitempty"`
	HeadSHA              string   `json:"headSha,omitempty"`
	RemoteMismatch       bool     `json:"remoteMismatch,omitempty"`
	Untracked            int      `json:"untracked,omitempty"`
	UntrackedIncluded    int      `json:"untrackedIncluded,omitempty"`
	UntrackedUnavailable bool     `json:"untrackedUnavailable,omitempty"`
	GitTruncated         bool     `json:"gitTruncated,omitempty"`
}

type discussionDiff struct {
	Text                string
	Coverage            []discussionDiffCoverage
	SkippedRepositories int
}

type discussionRepoDiff struct {
	coverage discussionDiffCoverage
	files    []discussionPatch
}

type discussionPatch struct {
	name, text   string
	gitTruncated bool
	untracked    bool
}

// Read each checkout separately: a combined Runner diff has no repository
// boundaries. Each committed diff must use the same target as the preview.
func (h *runsHandlers) discussionChanges(ctx context.Context, userID int64, run domain.Run, repos []domain.RepositoryContext) discussionDiff {
	owner, ok := h.workspaceOwner(run)
	if !ok || !owner.WorkspaceCleanedAt.IsZero() || len(repos) == 0 {
		return discussionDiff{}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	release, err := h.workspaceFiles.Acquire(ctx, owner.ID)
	if err != nil {
		return discussionDiff{}
	}
	defer release()
	runnerID := h.engine.RunExecutionRunner(owner)
	root := ""
	if runnerID == "" {
		var reason string
		root, reason = h.engine.LocalRunWorkspace(owner)
		if reason != "" {
			return discussionDiff{}
		}
	}
	collected := make([]discussionRepoDiff, min(len(repos), discussionRepoLimit))
	// A slow runner should not spend the entire deadline on the first repo.
	// Keep fan-out bounded and preserve the original order in the answer.
	var wg sync.WaitGroup
	workers := min(3, len(collected))
	for start := range workers {
		wg.Go(func() {
			for i := start; i < len(collected); i += workers {
				collected[i] = h.discussionRepository(ctx, userID, run, repos[i], root, runnerID)
			}
		})
	}
	wg.Wait()
	result := distributeDiscussionDiff(collected, discussionDiffBudget)
	result.SkippedRepositories = len(repos) - len(collected)
	return result
}

func (h *runsHandlers) discussionRepository(ctx context.Context, userID int64, run domain.Run, repo domain.RepositoryContext, root, runnerID string) discussionRepoDiff {
	result := discussionRepoDiff{coverage: discussionDiffCoverage{Repository: truncateRunes(repo.Name, 100)}}
	run.Repositories = []domain.RepositoryContext{repo}
	var live gitwork.ReviewDiff
	var readRunner func(string, string, any) bool
	if runnerID != "" {
		readRunner = func(op, file string, dest any) bool {
			resp, status, _ := h.requestRunnerWorkspace(ctx, runnerID, domain.RunnerWorkspaceRequest{
				RunID: runnerWorkspaceRunID(run), RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout,
				Repositories: run.Repositories, Operation: op, Path: file,
			})
			return status == 0 && resp.Error == "" && resp.Status < 400 && json.Unmarshal(resp.Payload, dest) == nil
		}
		result.coverage.WorkingUnavailable = !readRunner(domain.RunnerWorkspaceOperationDiff, "", &live)
	} else {
		var err error
		live.Diff, live.Truncated, err = readWorkspaceDiff(ctx, root, run, "")
		result.coverage.WorkingUnavailable = err != nil
	}
	section := h.targetReview(ctx, userID, run, repo, root, runnerID, 0, gitwork.MaxPatchBytes)
	if section.Problem == "branch_changed" {
		result.coverage.WorkingUnavailable = true
	}
	result.coverage.Untracked = section.Untracked
	if !result.coverage.WorkingUnavailable {
		result.addSource("working tree", live)
		if !repo.ReadOnly && !repo.AlignOnly && (section.Uncommitted == nil || section.Untracked > 0) {
			result.addUntracked(ctx, root, run, readRunner)
		}
	}
	if section.Problem != "" {
		result.coverage.CommittedUnavailable = true
	} else {
		result.coverage.TargetBranch = section.TargetBranch
		result.coverage.TargetSHA = section.TargetSHA
		result.coverage.HeadSHA = section.HeadSHA
		result.coverage.RemoteMismatch = section.HeadSHA != section.RemoteHead
		result.coverage.Filtered += section.Filtered
		result.addSource("committed", section.ReviewDiff)
	}
	return result
}

func discussionSourcePath(file string) bool {
	name := strings.ToLower(file)
	if workspacePathSensitive(file) || strings.Contains(name, "config.") || strings.Contains(name, "secret") || strings.Contains(name, "credential") {
		return false
	}
	switch path.Ext(name) {
	case ".go", ".php", ".java", ".kt", ".py", ".rb", ".rs", ".c", ".cpp", ".cs", ".js", ".ts", ".jsx", ".tsx", ".vue", ".css", ".html", ".swift":
		return true
	}
	return false
}

// git diff HEAD excludes new, unstaged files. Use the same read-only status
// and file operations as the IDE, never stage files or follow user-supplied paths.
func (r *discussionRepoDiff) addUntracked(ctx context.Context, root string, run domain.Run, readRunner func(string, string, any) bool) {
	const maxReads = 12 // per checkout, including failed reads
	var info struct {
		Changes []workspaceChange
		Warning string
	}
	if readRunner != nil {
		if !readRunner(domain.RunnerWorkspaceOperationInfo, "", &info) || info.Changes == nil {
			r.coverage.UntrackedUnavailable = true
			return
		}
	} else {
		info.Changes, info.Warning = collectWorkspaceChanges(ctx, root, run)
	}
	if info.Warning != "" {
		r.coverage.UntrackedUnavailable = true
		return
	}
	prefix := path.Clean(run.Repositories[0].WorkspaceDir)
	if prefix == "." {
		prefix = ""
	} else {
		prefix += "/"
	}
	count, reads := 0, 0
	for _, change := range info.Changes {
		if change.Index != "?" || change.Worktree != "?" {
			continue
		}
		count++
		file, inside := strings.CutPrefix(change.Path, prefix)
		if !inside || !fs.ValidPath(change.Path) || strings.ContainsAny(change.Path, "\\\r\n\x00") ||
			strings.TrimSpace(change.Path) != change.Path || workspacePathSensitive(change.Path) ||
			!discussionSourcePath(file) || gitwork.Excluded(file) || strings.Contains("/"+file, "/.") || strings.Contains("/"+strings.ToLower(file), "/config/") {
			continue
		}
		if reads >= maxReads || ctx.Err() != nil {
			continue
		}
		reads++
		var content string
		if readRunner != nil {
			var data struct{ Path, Content string }
			if !readRunner(domain.RunnerWorkspaceOperationFile, change.Path, &data) || data.Path != change.Path {
				continue
			}
			content = data.Content
		} else {
			var err error
			content, _, err = readWorkspaceFile(root, change.Path)
			if err != nil {
				continue
			}
		}
		if content == "" || len(content) > workspaceFileLimit || strings.ContainsRune(content, 0) || !utf8.ValidString(content) {
			continue
		}
		label := truncateRunes(file, 180) + " (untracked)"
		snippet := limitRunes(content, discussionDiffBudget)
		r.files = append(r.files, discussionPatch{name: label, text: label + "\n" + snippet + "\n", untracked: true, gitTruncated: snippet != content})
	}
	// The workspace listing may have already hidden restricted entries.
	r.coverage.Untracked = max(r.coverage.Untracked, count)
}

// Preserve the source-only filter. A filtered path is never echoed in coverage.
func (r *discussionRepoDiff) addSource(kind string, patch gitwork.ReviewDiff) {
	r.coverage.GitTruncated = r.coverage.GitTruncated || patch.Truncated
	if patch.Diff == "" {
		return
	}
	chunks := strings.Split(patch.Diff, "\ndiff --git ")
	for i, chunk := range chunks {
		header, body, ok := strings.Cut(strings.TrimPrefix(chunk, "diff --git "), "\n")
		from, to, paired := strings.Cut(header, " b/")
		if !ok || !paired || from != "a/"+to || !discussionSourcePath(to) ||
			strings.Contains(body, "120000\n") || strings.Contains(body, "Binary files ") {
			r.coverage.Filtered++
			continue
		}
		label := truncateRunes(to, 180) + " (" + kind + ")"
		r.files = append(r.files, discussionPatch{name: label, text: label + "\n" + strings.ToValidUTF8(body, "") + "\n", gitTruncated: patch.Truncated && i == len(chunks)-1})
	}
}

// Give smaller diffs their entire demand first. Every remaining repository
// gets an equal share of the unused budget, regardless of checkout order.
func discussionShares(sizes []int, budget int) []int {
	order := make([]int, len(sizes))
	shares := make([]int, len(sizes))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return sizes[order[i]] < sizes[order[j]] })
	for i, k := range order {
		shares[k] = min(sizes[k], budget/(len(order)-i))
		budget -= shares[k]
	}
	return shares
}

func distributeDiscussionDiff(repos []discussionRepoDiff, budget int) discussionDiff {
	needs := make([]int, len(repos))
	for i, repo := range repos {
		if len(repo.files) > 0 {
			needs[i] = utf8.RuneCountInString(repo.coverage.Repository) + 2
		}
		for _, file := range repo.files {
			needs[i] += utf8.RuneCountInString(file.text)
		}
	}
	var out strings.Builder
	var result discussionDiff
	for i, limit := range discussionShares(needs, budget) {
		repo := repos[i]
		c := repo.coverage
		title := c.Repository + ":\n"
		left := max(0, limit-utf8.RuneCountInString(title))
		// Spend the share on useful snippets, not thousands of empty headers.
		var sizes []int
		reserved := 0
		for _, file := range repo.files {
			size := utf8.RuneCountInString(file.text)
			cost := min(size, 256)
			if len(sizes) > 0 && reserved+cost > left {
				break
			}
			sizes = append(sizes, size)
			reserved += cost
		}
		shares := discussionShares(sizes, left)
		for j, file := range repo.files {
			size := 0
			if j < len(shares) {
				size = shares[j]
			}
			if size <= utf8.RuneCountInString(file.name)+2 {
				if len(c.Omitted) < 20 {
					c.Omitted = append(c.Omitted, file.name)
				} else {
					c.Other++
				}
				continue
			}
			if c.Included == 0 {
				out.WriteString(title)
			}
			c.Included++
			if file.untracked {
				c.UntrackedIncluded++
				c.Untracked--
			}
			if size < sizes[j] || file.gitTruncated {
				c.Truncated = append(c.Truncated, file.name)
			}
			if size < sizes[j] {
				out.WriteString(truncateRunes(file.text, size-2) + "\n")
			} else {
				out.WriteString(file.text)
			}
		}
		result.Coverage = append(result.Coverage, c)
	}
	result.Text = out.String()
	return result
}
