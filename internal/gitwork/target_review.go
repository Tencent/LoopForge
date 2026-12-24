package gitwork

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
)

// TargetReview is deliberately distinct from the legacy frozen baseline
// result. In particular an old Runner must never satisfy this request.
type TargetReview struct {
	ReviewDiff
	HeadSHA     string       `json:"headSha,omitempty"`
	TargetSHA   string       `json:"targetSha,omitempty"`
	MergeBase   string       `json:"mergeBase,omitempty"`
	Files       []ReviewFile `json:"files"`
	Filtered    int          `json:"filtered,omitempty"`
	Uncommitted *int         `json:"uncommitted,omitempty"`
	Untracked   int          `json:"untracked,omitempty"`
	NextOffset  int          `json:"nextOffset,omitempty"`
}

type ReviewFile struct {
	Path    string `json:"path"`
	From    string `json:"from,omitempty"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary,omitempty"`
}

const reviewInventoryLimit = 2 << 20

// WorkspaceTargetReview uses only this checkout's pinned work branch and
// local objects. No fetch, checkout, staging, or change to agentflow-baseline.
func WorkspaceTargetReview(ctx context.Context, root string, rc domain.RepositoryContext, target domain.ReviewTarget) TargetReview {
	result := TargetReview{ReviewDiff: ReviewDiff{Repository: rc.Name, Problem: "checkout_unavailable"}, TargetSHA: target.SHA}
	if !isObjectID(target.SHA) || !domain.ValidNewWorkBranchName(rc.WorkBranch) || target.MaxBytes < 0 || target.MaxBytes > MaxPatchBytes || target.Offset < 0 {
		result.Problem = "target_unavailable"
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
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
	// The same directory may already serve another conversation or LOOP.
	checkBranch := func() bool {
		h, e := readMetadataFile(workspace, filepath.Join(metadata.dir, "HEAD"), 8192)
		return e == nil && strings.TrimSpace(h) == "ref: refs/heads/"+rc.WorkBranch
	}
	if !checkBranch() {
		result.Problem = "branch_changed"
		return result
	}
	snapshot, head, err := reviewSnapshot(ctx, workspace, metadata, target.SHA)
	if err != nil {
		result.Problem = "diff_unavailable"
		return result
	}
	defer os.RemoveAll(snapshot)
	result.HeadSHA = head
	base, err := reviewMergeBase(ctx, snapshot, head, target)
	if err != nil {
		result.Problem = "history_unavailable"
		return result
	}
	result.MergeBase = base
	files, hidden, err := reviewFiles(ctx, snapshot, base, head)
	if err != nil {
		result.Problem = "inventory_unavailable"
		return result
	}
	result.Files, result.Filtered = files, hidden
	result.Problem = ""
	if len(files) > 0 && target.MaxBytes > 0 {
		cmd := reviewCommand(ctx, snapshot, reviewArgs(base, head, "--patch")...)
		page, more, e := readReviewPage(cmd, target.Offset, target.MaxBytes)
		if e != nil {
			result.Problem = "patch_unavailable"
			return result
		}
		result.Diff = page
		result.Truncated = more || target.Offset > 0
		if more && page != "" {
			result.NextOffset = target.Offset + len(page)
		}
	} else if len(files) > 0 {
		result.Truncated = true
	}
	result.Uncommitted, result.Untracked = reviewPending(ctx, workspace, metadata, dir, snapshot)
	common := metadata.common
	if common == "" {
		common = metadata.dir
	}
	now, err := reviewHEAD(workspace, metadata.dir, common)
	if err != nil || now != head || !checkBranch() {
		return TargetReview{ReviewDiff: ReviewDiff{Repository: rc.Name, Problem: "branch_changed"}, TargetSHA: target.SHA}
	}
	return result
}

// Inspect a private copy of the index, not the checkout configuration or
// the live index. Only counts leave this check; unavailable is not clean.
func reviewPending(ctx context.Context, workspace *os.Root, metadata checkoutMetadata, dir, snapshot string) (*int, int) {
	index, err := readMetadataFile(workspace, filepath.Join(metadata.dir, "index"), 32<<20)
	if err != nil || os.WriteFile(filepath.Join(snapshot, "index"), []byte(index), 0600) != nil {
		return nil, 0
	}
	cmd := reviewCommand(ctx, snapshot, "--work-tree="+filepath.Join(workspace.Name(), dir), "status", "--porcelain=v1", "-z", "--no-renames", "--ignore-submodules=all", "--untracked-files=all")
	status, more, err := readReviewPage(cmd, 0, reviewInventoryLimit)
	if err != nil || more {
		return nil, 0
	}
	count, untracked := 0, 0
	for line := range strings.SplitSeq(status, "\x00") {
		if len(line) < 4 {
			continue
		}
		count++
		if line[0] == '?' {
			untracked++
		}
	}
	return &count, untracked
}

// When the target has advanced beyond the local object store, follow the
// host's bounded parent graph until *every* path meets a local commit. Git
// treats the remaining tips as a hypothetical merge. Never guess a base from
// the nearest tracking ref or choose arbitrarily between multiple bases.
func reviewMergeBase(ctx context.Context, snapshot, head string, target domain.ReviewTarget) (string, error) {
	unavailable := errors.New("unverified common base")
	if head == target.SHA {
		return head, nil
	}
	pending := []string{target.SHA}
	seen := map[string]bool{}
	var tips []string
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		if seen[id] {
			continue
		}
		if len(seen) > 128 || !isObjectID(id) || len(id) != len(head) {
			return "", unavailable
		}
		seen[id] = true
		if reviewCommand(ctx, snapshot, "cat-file", "-e", id+"^{commit}").Run() == nil {
			tips = append(tips, id)
			continue
		}
		parents := target.Parents[id]
		if len(parents) == 0 || len(parents) > 16 {
			return "", unavailable
		}
		pending = append(pending, parents...)
	}
	if len(tips) == 0 {
		return "", unavailable
	}
	args := append([]string{"merge-base", "--all", head}, tips...)
	out, err := reviewCommand(ctx, snapshot, args...).Output()
	base := strings.TrimSpace(string(out))
	if err != nil || !isObjectID(base) {
		return "", unavailable
	}
	return base, nil
}

func reviewArgs(base, head string, flags ...string) []string {
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--ignore-submodules=none", "--find-renames"}
	args = append(args, flags...)
	args = append(args, base, head, "--", ".")
	return append(args, reviewExclusions()...)
}

func reviewFiles(ctx context.Context, snapshot, base, head string) ([]ReviewFile, int, error) {
	return reviewFilesWithArgs(ctx, snapshot, func(filtered bool, flags ...string) []string {
		if filtered {
			return reviewArgs(base, head, flags...)
		}
		args := []string{"diff", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", "--no-renames"}
		args = append(args, flags...)
		return append(args, base, head, "--", ".")
	})
}

// reviewFilesWithArgs uses the exact same path and rename policy for the
// inventory and patch. An incomplete inventory must never look like a clean
// checkout, even when the patch itself fits into the requested page.
func reviewFilesWithArgs(ctx context.Context, snapshot string, args func(bool, ...string) []string) ([]ReviewFile, int, error) {
	// -z keeps tabs, newlines and rename endpoints unambiguous. Use the
	// same filters and rename settings as the patch, independent of its cap.
	cmd := reviewCommand(ctx, snapshot, args(true, "--name-status", "-z")...)
	names, more, err := readReviewPage(cmd, 0, reviewInventoryLimit)
	if err != nil || more {
		return nil, 0, errors.New("incomplete file list")
	}
	num, more, err := readReviewPage(reviewCommand(ctx, snapshot, args(true, "--numstat", "-z")...), 0, reviewInventoryLimit)
	if err != nil || more {
		return nil, 0, errors.New("incomplete numstat")
	}
	all, more, err := readReviewPage(reviewCommand(ctx, snapshot, args(false, "--name-only", "-z")...), 0, reviewInventoryLimit)
	if err != nil || more {
		return nil, 0, errors.New("incomplete coverage")
	}
	filtered := strings.Count(all, "\x00")
	files := []ReviewFile{}
	bad := errors.New("mismatched Git inventory")
	for names != "" {
		status, rest, ok := strings.Cut(names, "\x00")
		if !ok || status == "" {
			return nil, 0, bad
		}
		f := ReviewFile{Status: status[:1]}
		var added, deleted, path string
		added, num, _ = strings.Cut(num, "\t")
		deleted, num, _ = strings.Cut(num, "\t")
		path, num, ok = strings.Cut(num, "\x00")
		if !ok {
			return nil, 0, bad
		}
		if f.Status == "R" {
			f.From, rest, _ = strings.Cut(rest, "\x00")
			from, tail, found := strings.Cut(num, "\x00")
			if !found || path != "" || f.From != from || from == "" {
				return nil, 0, bad
			}
			path, num, _ = strings.Cut(tail, "\x00")
			filtered--
		}
		f.Path, names, ok = strings.Cut(rest, "\x00")
		if !ok || f.Path != path || path == "" {
			return nil, 0, bad
		}
		filtered--
		if added == "-" && deleted == "-" {
			f.Binary = true
		} else {
			f.Added, err = strconv.Atoi(added)
			if err != nil {
				return nil, 0, bad
			}
			f.Deleted, err = strconv.Atoi(deleted)
			if err != nil {
				return nil, 0, bad
			}
		}
		files = append(files, f)
	}
	if num != "" || filtered < 0 {
		return nil, 0, bad
	}
	return files, filtered, nil
}

func readReviewPage(cmd *exec.Cmd, offset, limit int) (string, bool, error) {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", false, err
	}
	if err = cmd.Start(); err != nil {
		return "", false, err
	}
	if offset > 0 {
		if _, err = io.CopyN(io.Discard, out, int64(offset)); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return "", false, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(out, int64(limit)+1))
	more := len(data) > limit
	if more {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		end := limit
		for end > 0 && !utf8.RuneStart(data[end]) {
			end--
		}
		data = data[:end]
	} else if waitErr := cmd.Wait(); waitErr != nil {
		return "", false, waitErr
	}
	if err != nil || !utf8.Valid(data) {
		return "", false, fmt.Errorf("invalid diff bytes")
	}
	return string(data), more, nil
}
