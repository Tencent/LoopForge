package httpapi

import (
	"context"
	"encoding/json"
	"path"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// Diffs are optional. Use the same Git read paths as the workspace and
// distinguish HEAD-to-index/worktree changes from already committed patches.
// Never fall back to reading untracked files or a different checkout.
func (h *runsHandlers) discussionChanges(ctx context.Context, run domain.Run) string {
	owner, ok := h.workspaceOwner(run)
	repos := run.RepositoryContexts()
	if !ok || !owner.WorkspaceCleanedAt.IsZero() || len(repos) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	release, err := h.workspaceFiles.Acquire(ctx, owner.ID)
	if err != nil {
		return ""
	}
	defer release()
	var patches []gitwork.ReviewDiff
	if runnerID := h.engine.RunExecutionRunner(owner); runnerID != "" {
		read := func(op string, dst any) bool {
			resp, status, _ := h.requestRunnerWorkspace(ctx, runnerID, domain.RunnerWorkspaceRequest{
				RunID: runnerWorkspaceRunID(run), RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout,
				Repositories: repos, Operation: op,
			})
			return status == 0 && resp.Error == "" && json.Unmarshal(resp.Payload, dst) == nil
		}
		var live gitwork.ReviewDiff
		if read(domain.RunnerWorkspaceOperationDiff, &live) {
			live.Repository = "working tree (all repositories)"
			patches = append(patches, live)
		}
		var recorded []gitwork.ReviewDiff
		if read(domain.RunnerWorkspaceOperationReviewDiff, &recorded) {
			patches = append(patches, recorded...)
		}
	} else {
		root, reason := h.engine.LocalRunWorkspace(owner)
		if reason != "" {
			return ""
		}
		for _, repo := range repos[:min(len(repos), 12)] {
			one := run
			one.Repositories = []domain.RepositoryContext{repo}
			diff, _, err := readWorkspaceDiff(ctx, root, one, "")
			if err == nil && diff != "" {
				patches = append(patches, gitwork.ReviewDiff{Repository: repo.Name + " (working tree)", Diff: diff})
			}
		}
		patches = append(patches, gitwork.WorkspaceReviewDiff(ctx, root, repos)...)
	}
	var out strings.Builder
	for _, patch := range patches {
		if out.Len() >= 12000 {
			break
		}
		source := discussionSourcePatch(patch.Diff)
		if source != "" {
			out.WriteString(truncateRunes(patch.Repository, 100) + ":\n" + source)
		}
	}
	return truncateRunes(out.String(), 12000)
}

// Restrict model input to unambiguous source patches. In particular exclude
// renamed, quoted, sensitive and configuration paths, binaries and links.
func discussionSourcePatch(raw string) string {
	var out strings.Builder
	for chunk := range strings.SplitSeq(raw, "\ndiff --git ") {
		header, body, ok := strings.Cut(strings.TrimPrefix(chunk, "diff --git "), "\n")
		from, to, paired := strings.Cut(header, " b/")
		if !ok || !paired || from != "a/"+to || workspacePathSensitive(to) ||
			strings.Contains(body, "120000\n") || strings.Contains(body, "Binary files ") {
			continue
		}
		name := strings.ToLower(to)
		if strings.Contains(name, "config.") || strings.Contains(name, "secret") || strings.Contains(name, "credential") {
			continue
		}
		switch path.Ext(name) {
		case ".go", ".php", ".java", ".kt", ".py", ".rb", ".rs", ".c", ".cpp", ".cs", ".js", ".ts", ".jsx", ".tsx", ".vue", ".css", ".html", ".swift":
			out.WriteString("diff --git " + header + "\n" + body + "\n")
		}
		if out.Len() >= 12000 {
			break
		}
	}
	return truncateRunes(out.String(), 12000)
}
