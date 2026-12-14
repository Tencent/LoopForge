package workspaceview

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

// Read returns the same JSON-compatible projection to either transport. The
// checkout metadata is kept separate because host paths and restore permissions
// must be decided by the owner, not inferred from the files on disk.
func Read(ctx context.Context, root string, request *domain.RunnerWorkspaceRequest) (any, error) {
	path, ref := strings.TrimSpace(request.Path), strings.TrimSpace(request.Ref)
	repos := request.Repositories
	switch request.Operation {
	case domain.RunnerWorkspaceOperationTree:
		entries, truncated, err := Tree(ctx, root, path)
		return map[string]any{"entries": entries, "truncated": truncated}, err
	case domain.RunnerWorkspaceOperationFile:
		if path == "" {
			return nil, fmt.Errorf("path is required")
		}
		if ref != "" {
			content, size, err := GitBlob(ctx, root, repos, path, ref)
			return map[string]any{"path": filepath.ToSlash(path), "content": content, "size": size, "ref": ref}, err
		}
		content, size, err := File(root, path)
		return map[string]any{"path": filepath.ToSlash(path), "content": content, "size": size, "sha256": runtime.WorkspaceContentSHA(content)}, err
	case domain.RunnerWorkspaceOperationLog:
		return Log(ctx, root, repos, path)
	case domain.RunnerWorkspaceOperationCommit:
		files, err := CommitFiles(ctx, root, repos, path, ref)
		return map[string]any{"id": ref, "files": files}, err
	case domain.RunnerWorkspaceOperationDiff:
		diff, truncated, err := Diff(ctx, root, repos, path)
		if err != nil {
			return nil, err
		}
		if path == "" {
			return map[string]any{"diff": diff, "truncated": truncated}, nil
		}
		original, clipped, err := BaseFile(ctx, root, repos, path)
		if err != nil {
			return nil, err
		}
		modified, _, err := File(root, path)
		return map[string]any{"diff": diff, "original": original, "modified": modified, "truncated": truncated || clipped}, err
	case domain.RunnerWorkspaceOperationReviewDiff:
		return gitwork.WorkspaceReviewDiff(ctx, root, repos), nil
	case domain.RunnerWorkspaceOperationSearch:
		if len([]rune(strings.TrimSpace(request.Query))) < 2 {
			return nil, fmt.Errorf("q must contain at least 2 characters")
		}
		results, truncated, err := Search(ctx, root, request.Query)
		return map[string]any{"results": results, "truncated": truncated}, err
	default:
		return nil, fmt.Errorf("unsupported workspace operation")
	}
}
