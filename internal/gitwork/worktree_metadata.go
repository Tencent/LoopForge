package gitwork

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const baselineName = "agentflow-baseline"

type checkoutMetadata struct {
	dir    string
	common string
}

type workspaceCheckoutRootKey struct{}

// WithWorkspaceCheckoutRoot identifies the authorized run directory for
// operations on one of its per-repository checkouts.
func WithWorkspaceCheckoutRoot(ctx context.Context, workspace string) context.Context {
	return context.WithValue(ctx, workspaceCheckoutRootKey{}, workspace)
}

func openCheckoutWorkspace(ctx context.Context, checkout string) (*os.Root, string, error) {
	checkout, err := filepath.Abs(checkout)
	if err != nil {
		return nil, "", err
	}
	workspace, _ := ctx.Value(workspaceCheckoutRootKey{}).(string)
	if workspace == "" {
		workspace = checkout
	}
	workspace, err = filepath.Abs(workspace)
	if err != nil {
		return nil, "", err
	}
	relative, err := filepath.Rel(workspace, checkout)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, "", fmt.Errorf("checkout path is outside the workspace")
	}
	root, err := os.OpenRoot(workspace)
	return root, relative, err
}

func linkedWorktreeGitArgs(checkout string, metadata checkoutMetadata) ([]string, error) {
	gitDir, err := filepath.Rel(checkout, metadata.dir)
	if err != nil {
		return nil, err
	}
	return []string{"--git-dir=" + gitDir, "--work-tree=."}, nil
}

// workspaceCheckoutMetadata only accepts a normal .git directory or a linked
// worktree registered by another checkout inside the same run workspace.
func workspaceCheckoutMetadata(workspace *os.Root, checkout string) (checkoutMetadata, error) {
	gitFile := filepath.Join(checkout, ".git")
	info, err := workspace.Lstat(gitFile)
	if err != nil {
		return checkoutMetadata{}, err
	}
	if info.IsDir() {
		return checkoutMetadata{dir: gitFile}, nil
	}
	if !info.Mode().IsRegular() {
		return checkoutMetadata{}, fmt.Errorf("invalid checkout Git metadata")
	}
	dir, err := recordedWorkspacePath(workspace, gitFile, "gitdir:")
	if err != nil {
		return checkoutMetadata{}, err
	}
	worktrees := filepath.Dir(dir)
	common := filepath.Dir(worktrees)
	if dir == worktrees || filepath.Base(worktrees) != "worktrees" || filepath.Base(common) != ".git" {
		return checkoutMetadata{}, fmt.Errorf("invalid linked worktree metadata directory")
	}
	if err := realWorkspaceDirectory(workspace, dir); err != nil {
		return checkoutMetadata{}, err
	}
	if err := realWorkspaceDirectory(workspace, checkout); err != nil {
		return checkoutMetadata{}, err
	}
	registered, err := recordedWorkspacePath(workspace, filepath.Join(dir, "gitdir"), "")
	if err != nil || registered != gitFile {
		return checkoutMetadata{}, fmt.Errorf("linked worktree registration does not match checkout")
	}
	recordedCommon, err := recordedWorkspacePath(workspace, filepath.Join(dir, "commondir"), "")
	if err != nil || recordedCommon != common {
		return checkoutMetadata{}, fmt.Errorf("linked worktree common directory does not match registration")
	}
	return checkoutMetadata{dir: dir, common: common}, nil
}

func recordedWorkspacePath(workspace *os.Root, record, prefix string) (string, error) {
	raw, err := readMetadataFile(workspace, record, 8192)
	if err != nil {
		return "", err
	}
	value, ok := strings.CutPrefix(strings.TrimSpace(raw), prefix)
	value = strings.TrimSpace(value)
	if !ok || value == "" || strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("invalid Git path record")
	}
	if filepath.IsAbs(value) {
		// Linked checkouts can be registered inside the sandbox's workspace mount.
		roots := []string{workspace.Name(), "/workspace"}
		if canonical, err := filepath.EvalSymlinks(workspace.Name()); err == nil && canonical != workspace.Name() {
			roots = append(roots, canonical)
		}
		for _, root := range roots {
			if relative, err := filepath.Rel(root, value); err == nil && filepath.IsLocal(relative) {
				return relative, nil
			}
		}
		return "", fmt.Errorf("Git metadata is outside the workspace")
	}
	relative := filepath.Join(filepath.Dir(record), value)
	if !filepath.IsLocal(relative) {
		return "", fmt.Errorf("Git metadata is outside the workspace")
	}
	return relative, nil
}

func realWorkspaceDirectory(workspace *os.Root, path string) error {
	if !filepath.IsLocal(path) {
		return fmt.Errorf("Git metadata is outside the workspace")
	}
	for ; path != "."; path = filepath.Dir(path) {
		info, err := workspace.Lstat(path)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("Git metadata path is not a directory")
		}
	}
	return nil
}

func readMetadataFile(workspace *os.Root, path string, limit int64) (string, error) {
	file, err := workspace.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", fmt.Errorf("invalid Git metadata file")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return "", fmt.Errorf("invalid Git metadata file")
	}
	return string(data), nil
}
