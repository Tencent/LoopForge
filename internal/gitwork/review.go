package gitwork

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/domain"
)

type ReviewDiff struct {
	Repository string `json:"repository"`
	Diff       string `json:"diff,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	Problem    string `json:"problem,omitempty"`
}

// WorkspaceReviewDiff compares committed code with the baseline recorded when
// the repository was prepared. It reads commit trees without inspecting the
// live index, loading credentials, or writing to the checkout.
func WorkspaceReviewDiff(ctx context.Context, root string, repositories []domain.RepositoryContext) []ReviewDiff {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	results := make([]ReviewDiff, 0, len(repositories))
	root, err := filepath.Abs(root)
	if err != nil {
		return results
	}
	workspace, err := os.OpenRoot(root)
	if err != nil {
		return results
	}
	defer workspace.Close()
	remaining := MaxPatchBytes
	for _, repository := range repositories {
		dir := filepath.FromSlash(repository.WorkspaceDir)
		if dir == "" {
			dir = "."
		}
		result := ReviewDiff{Repository: repository.Name}
		if remaining == 0 {
			result.Truncated = true
		} else {
			result.Diff, result.Truncated, result.Problem = readReviewDiff(ctx, workspace, dir, remaining)
			remaining -= len(result.Diff)
		}
		results = append(results, result)
	}
	return results
}

func readReviewDiff(ctx context.Context, workspace *os.Root, path string, limit int) (diff string, truncated bool, problem string) {
	if !filepath.IsLocal(path) {
		return "", false, "checkout_unavailable"
	}
	metadata, err := workspaceCheckoutMetadata(workspace, path)
	if err != nil {
		return "", false, "checkout_unavailable"
	}
	sha, err := reviewBaseline(workspace, metadata.dir)
	if err != nil {
		return "", false, "baseline_unavailable"
	}
	workDir, gitDir, head := filepath.Join(workspace.Name(), path), filepath.Join(workspace.Name(), metadata.dir), "HEAD"
	if metadata.common != "" {
		snapshot, linkedHead, err := linkedReviewSnapshot(ctx, workspace, metadata, sha)
		if err != nil {
			return "", false, "diff_unavailable"
		}
		defer os.RemoveAll(snapshot)
		workDir, gitDir, head = snapshot, snapshot, linkedHead
	}
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=all", "--no-renames", sha, head, "--", "."}
	args = append(args, ExcludePathspecs...)
	for _, pattern := range []string{
		"**/.agentflow/**", "**/.ssh/**", "**/.gnupg/**",
		"**/.env", "**/.env.*", "**/.netrc", "**/.npmrc", "**/.git-credentials",
		"**/.pypirc", "**/.dockercfg", "**/id_rsa", "**/id_ed25519", "**/mcporter.json",
	} {
		args = append(args, ":(exclude,glob,icase)"+pattern)
	}
	cmd := checkoutCommand(ctx, workDir, gitDir, args...)
	if metadata.common != "" {
		environment := cmd.Env[:0]
		for _, entry := range cmd.Env {
			if !strings.HasPrefix(entry, "GIT_") {
				environment = append(environment, entry)
			}
		}
		cmd.Env = append(environment, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ATTR_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0")
	}
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return "", false, "diff_unavailable"
	}
	data, readErr := io.ReadAll(io.LimitReader(out, int64(limit+1)))
	if len(data) > limit {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return strings.ToValidUTF8(string(data[:limit]), ""), true, ""
	}
	if waitErr := cmd.Wait(); waitErr != nil || readErr != nil {
		return "", false, "diff_unavailable"
	}
	return strings.ToValidUTF8(string(data), ""), false, ""
}

func reviewBaseline(workspace *os.Root, gitDir string) (string, error) {
	raw, err := readMetadataFile(workspace, filepath.Join(gitDir, baselineName), 80)
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(raw)
	if !isObjectID(sha) {
		return "", fmt.Errorf("invalid baseline")
	}
	return sha, nil
}
