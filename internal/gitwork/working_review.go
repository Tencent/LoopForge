package gitwork

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
)

// WorkingReview is separate from the committed target comparison: staged is
// HEAD to index; unstaged is index to working tree, including new files.
// State pins the exact visible comparison for paging and approval rechecks.
type WorkingReview struct {
	ReviewDiff
	Scope      string       `json:"scope"`
	HeadSHA    string       `json:"headSha,omitempty"`
	State      string       `json:"state,omitempty"`
	Files      []ReviewFile `json:"files"`
	Filtered   int          `json:"filtered,omitempty"`
	Untracked  int          `json:"untracked,omitempty"`
	NextOffset int          `json:"nextOffset,omitempty"`
}

const (
	workingPatchLimit = 16 << 20
	workingHashLimit  = 64 << 20
)

// WorkspaceWorkingReview only writes its private Git snapshot, never the
// checkout, its real index, or a repository's Git config.
func WorkspaceWorkingReview(ctx context.Context, root string, rc domain.RepositoryContext, req domain.WorkingReviewRequest) WorkingReview {
	result := WorkingReview{ReviewDiff: ReviewDiff{Repository: rc.Name, Problem: "checkout_unavailable"}, Scope: req.Scope}
	if (req.Scope != "staged" && req.Scope != "unstaged") || req.MaxBytes < 0 || req.MaxBytes > MaxPatchBytes || req.Offset < 0 || req.Offset > workingPatchLimit || !domain.ValidNewWorkBranchName(rc.WorkBranch) {
		result.Problem = "invalid_request"
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	dir := filepath.Clean(filepath.FromSlash(rc.WorkspaceDir))
	if !filepath.IsLocal(dir) {
		return result
	}
	workspace, err := os.OpenRoot(root)
	if err != nil {
		return result
	}
	defer workspace.Close()
	metadata, err := workspaceCheckoutMetadata(workspace, dir)
	if err != nil || realWorkspaceDirectory(workspace, dir) != nil {
		return result
	}
	checkBranch := func() bool {
		head, e := readMetadataFile(workspace, filepath.Join(metadata.dir, "HEAD"), 8192)
		return e == nil && strings.TrimSpace(head) == "ref: refs/heads/"+rc.WorkBranch
	}
	if !checkBranch() {
		result.Problem = "branch_changed"
		return result
	}
	common := metadata.common
	if common == "" {
		common = metadata.dir
	}
	head, err := reviewHEAD(workspace, metadata.dir, common)
	if err != nil {
		result.Problem = "checkout_unavailable"
		return result
	}
	snapshot, snapHead, err := reviewSnapshot(ctx, workspace, metadata, head)
	if err != nil {
		result.Problem = "checkout_unavailable"
		return result
	}
	defer os.RemoveAll(snapshot)
	if snapHead != head {
		result.Problem = "working_changed"
		return result
	}
	index, err := readMetadataFile(workspace, filepath.Join(metadata.dir, "index"), 32<<20)
	if err != nil || os.WriteFile(filepath.Join(snapshot, "index"), []byte(index), 0600) != nil {
		result.Problem = "index_unavailable"
		return result
	}
	worktree := filepath.Join(workspace.Name(), dir)
	var untracked string
	if req.Scope == "unstaged" {
		// Keep repository-local ignore rules without loading its Git config or
		// attributes. A malformed ignore file must not make private files
		// unexpectedly appear as new source.
		infoDir := filepath.Join(common, "info")
		if _, e := workspace.Lstat(infoDir); e == nil {
			if realWorkspaceDirectory(workspace, infoDir) != nil {
				result.Problem = "inventory_unavailable"
				return result
			}
			exclude, e := readMetadataFile(workspace, filepath.Join(infoDir, "exclude"), reviewInventoryLimit)
			if e == nil {
				if os.Mkdir(filepath.Join(snapshot, "info"), 0700) != nil || os.WriteFile(filepath.Join(snapshot, "info", "exclude"), []byte(exclude), 0600) != nil {
					result.Problem = "inventory_unavailable"
					return result
				}
			} else if !os.IsNotExist(e) {
				result.Problem = "inventory_unavailable"
				return result
			}
		} else if !os.IsNotExist(e) {
			result.Problem = "inventory_unavailable"
			return result
		}
		// The original index is used again to detect files appearing while we
		// inspect. Intent-to-add runs only against the temporary index.
		original := filepath.Join(snapshot, "original-index")
		if err := os.WriteFile(original, []byte(index), 0600); err != nil {
			result.Problem = "index_unavailable"
			return result
		}
		untracked, err = reviewUntracked(ctx, snapshot, worktree, original, true)
		if err != nil {
			result.Problem = "inventory_unavailable"
			return result
		}
		all, err := reviewUntracked(ctx, snapshot, worktree, original, false)
		if err != nil {
			result.Problem = "inventory_unavailable"
			return result
		}
		result.Untracked = strings.Count(all, "\x00")
		result.Filtered = result.Untracked - strings.Count(untracked, "\x00")
		if untracked != "" {
			cmd := reviewCommand(ctx, snapshot, "--literal-pathspecs", "--work-tree="+worktree, "add", "-N", "--pathspec-from-file=-", "--pathspec-file-nul")
			cmd.Stdin = strings.NewReader(untracked)
			if err := cmd.Run(); err != nil {
				result.Problem = "diff_unavailable"
				return result
			}
		}
	}
	args := func(filtered bool, flags ...string) []string {
		options := []string{"--work-tree=" + worktree, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=none"}
		if filtered {
			options = append(options, "--find-renames")
		} else {
			options = append(options, "--no-renames")
		}
		options = append(options, flags...)
		if req.Scope == "staged" {
			options = append(options, "--cached", head)
		}
		options = append(options, "--", ".")
		if filtered {
			options = append(options, workingReviewExclusions()...)
		}
		return options
	}
	first, err := workingDigest(reviewCommand(ctx, snapshot, args(true, "--binary")...))
	if err != nil {
		result.Problem = "diff_unavailable"
		return result
	}
	files, hidden, err := reviewFilesWithArgs(ctx, snapshot, args)
	if err != nil {
		result.Problem = "inventory_unavailable"
		return result
	}
	patch, more, err := readReviewPage(reviewCommand(ctx, snapshot, args(true, "--patch")...), 0, workingPatchLimit)
	if err != nil || more {
		result.Problem = "diff_unavailable"
		return result
	}
	filesAgain, hiddenAgain, err := reviewFilesWithArgs(ctx, snapshot, args)
	if err != nil || hiddenAgain != hidden || !reflect.DeepEqual(filesAgain, files) {
		result.Problem = "working_changed"
		return result
	}
	patchAgain, moreAgain, err := readReviewPage(reviewCommand(ctx, snapshot, args(true, "--patch")...), 0, workingPatchLimit)
	if err != nil || moreAgain || patchAgain != patch {
		result.Problem = "working_changed"
		return result
	}
	second, err := workingDigest(reviewCommand(ctx, snapshot, args(true, "--binary")...))
	currentIndex, indexErr := readMetadataFile(workspace, filepath.Join(metadata.dir, "index"), 32<<20)
	currentHead, headErr := reviewHEAD(workspace, metadata.dir, common)
	if err != nil || first != second || indexErr != nil || currentIndex != index || headErr != nil || currentHead != head || !checkBranch() {
		result.Problem = "working_changed"
		return result
	}
	if req.Scope == "unstaged" {
		again, e := reviewUntracked(ctx, snapshot, worktree, filepath.Join(snapshot, "original-index"), true)
		if e != nil || again != untracked {
			result.Problem = "working_changed"
			return result
		}
	}
	state := sha256.Sum256([]byte(req.Scope + "\x00" + head + "\x00" + index + "\x00" + first + "\x00" + untracked))
	result.State, result.HeadSHA = hex.EncodeToString(state[:]), head
	result.Files, result.Filtered, result.Problem = files, result.Filtered+hidden, ""
	if req.Offset > len(patch) || (req.Offset < len(patch) && !utf8.RuneStart(patch[req.Offset])) {
		result.Problem = "working_changed"
		result.Files, result.State = nil, ""
		return result
	}
	end := min(len(patch), req.Offset+req.MaxBytes)
	for end > req.Offset && end < len(patch) && !utf8.RuneStart(patch[end]) {
		end--
	}
	result.Diff = patch[req.Offset:end]
	result.Truncated = end < len(patch) || req.Offset > 0
	if end < len(patch) && end > req.Offset {
		result.NextOffset = end
	}
	return result
}

func reviewUntracked(ctx context.Context, snapshot, worktree, index string, filtered bool) (string, error) {
	args := []string{"--work-tree=" + worktree, "-c", "core.excludesFile=" + os.DevNull, "ls-files", "--others", "--exclude-standard", "-z", "--", "."}
	if filtered {
		args = append(args, workingReviewExclusions()...)
	}
	cmd := reviewCommand(ctx, snapshot, args...)
	cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	out, more, err := readReviewPage(cmd, 0, reviewInventoryLimit)
	if err != nil || more {
		return "", fmt.Errorf("untracked inventory unavailable")
	}
	return out, nil
}

func workingReviewExclusions() []string {
	return append(reviewExclusions(),
		":(exclude,glob,icase).test-home/**",
		":(exclude,glob,icase)**/.test-home/**")
}

// Binary patch data is hashed only, never returned. This makes changes to a
// binary file detectable even though the visible patch only says "files differ".
func workingDigest(cmd *exec.Cmd) (string, error) {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", err
	}
	hash := sha256.New()
	n, readErr := io.Copy(hash, io.LimitReader(out, workingHashLimit+1))
	if readErr != nil || n > workingHashLimit {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "", fmt.Errorf("working diff exceeds verification limit")
	}
	if err := cmd.Wait(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
