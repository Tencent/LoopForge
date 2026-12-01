package gitwork

import (
	"context"
	"errors"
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
			checkout, err := workspace.OpenRoot(dir)
			if err != nil {
				result.Problem = "checkout_unavailable"
			} else {
				result.Diff, result.Truncated, result.Problem = readReviewDiff(ctx, checkout, filepath.Join(root, dir), remaining)
				checkout.Close()
				remaining -= len(result.Diff)
			}
		}
		results = append(results, result)
	}
	return results
}

func readReviewDiff(ctx context.Context, checkout *os.Root, path string, limit int) (diff string, truncated bool, problem string) {
	if info, err := checkout.Lstat(".git"); err != nil || !info.IsDir() {
		return "", false, "checkout_unavailable"
	}
	sha, err := reviewBaseline(checkout)
	if err != nil {
		return "", false, "baseline_unavailable"
	}
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=all", "--no-renames", sha, "HEAD", "--", "."}
	args = append(args, ExcludePathspecs...)
	for _, pattern := range []string{
		"**/.agentflow/**", "**/.ssh/**", "**/.gnupg/**",
		"**/.env", "**/.env.*", "**/.netrc", "**/.npmrc", "**/.git-credentials",
		"**/.pypirc", "**/.dockercfg", "**/id_rsa", "**/id_ed25519", "**/mcporter.json",
	} {
		args = append(args, ":(exclude,glob,icase)"+pattern)
	}
	cmd := checkoutCommand(ctx, path, args...)
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1")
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

func reviewBaseline(checkout *os.Root) (string, error) {
	const baseline = ".git/agentflow-baseline"
	info, err := checkout.Lstat(baseline)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("baseline unavailable")
	}
	file, err := checkout.Open(baseline)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 80))
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(string(raw))
	if !isObjectID(sha) {
		return "", errors.New("invalid baseline")
	}
	return sha, nil
}
