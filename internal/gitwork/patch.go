package gitwork

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

// MaxPatchBytes bounds one repository-patch inventory; it matches the
// artifact size limit enforced by the control plane.
const MaxPatchBytes = 1 << 20

// BaselinePath is the frozen checkout SHA kept inside .git so it can never
// leak into a worker patch.
func BaselinePath(workspace string) string {
	return filepath.Join(workspace, ".git", baselineName)
}

// RecordBaseline freezes the checkout used for handoff. A known upstream
// merged later may advance the comparison point. Node commits never rewrite
// the recorded SHA.
func RecordBaseline(workspace, baseBranch string) error {
	return RecordBaselineContext(context.Background(), workspace, baseBranch)
}

func RecordBaselineContext(ctx context.Context, workspace, baseBranch string) error {
	root, checkout, err := openCheckoutWorkspace(ctx, workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	metadata, err := workspaceCheckoutMetadata(root, checkout)
	if err != nil {
		return err
	}
	path := filepath.Join(metadata.dir, baselineName)
	if info, err := root.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("repository baseline is not a regular file")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	var gitArgs []string
	if metadata.common != "" {
		gitArgs, err = linkedWorktreeGitArgs(checkout, metadata)
		if err != nil {
			return err
		}
	}
	sha, err := resolveBaselineSHA(ctx, workspace, baseBranch, gitArgs...)
	if err != nil {
		return fmt.Errorf("resolve repository baseline: %w", err)
	}
	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if os.IsExist(err) {
		if info, statErr := root.Lstat(path); statErr == nil && info.Mode().IsRegular() {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("record repository baseline: %w", err)
	}
	_, err = file.WriteString(sha)
	closeErr := file.Close()
	if err != nil {
		return fmt.Errorf("record repository baseline: %w", err)
	}
	if closeErr != nil {
		return closeErr
	}
	return nil
}

// resolveBaselineSHA picks the first resolvable baseline candidate:
// origin/<baseBranch> (when set), origin/master, origin/main, then HEAD.
// When none resolves, the error of the last candidate is returned.
func resolveBaselineSHA(ctx context.Context, workspace, baseBranch string, gitArgs ...string) (string, error) {
	var refs []string
	if ref := strings.TrimSpace(baseBranch); ref != "" {
		refs = append(refs, "origin/"+ref)
	}
	refs = append(refs, "origin/master", "origin/main", "HEAD")
	var err error
	for _, ref := range refs {
		var sha string
		if sha, err = resolveCommitSHA(ctx, workspace, ref, gitArgs...); err == nil {
			return sha, nil
		}
	}
	return "", err
}

// resolveCommitSHA resolves ref to a commit object ID. The ref travels on
// stdin so a branch name never reaches git's argument list.
func resolveCommitSHA(ctx context.Context, workspace, ref string, gitArgs ...string) (string, error) {
	if strings.ContainsAny(ref, "\r\n") {
		return "", fmt.Errorf("invalid ref %q", ref)
	}
	out, err := RunWorkspaceCommand(ctx, workspace, WorkspaceCommand{
		Args: append(append([]string{}, gitArgs...), "cat-file", "--batch-check=%(objectname)"), Stdin: strings.NewReader(ref + "^{commit}\n"),
	})
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	sha := strings.TrimSpace(out)
	if !isObjectID(sha) {
		return "", fmt.Errorf("resolve %s: %s", ref, sha)
	}
	return sha, nil
}

// PatchInventory lists workspace changes against the recorded checkout.
// Consecutive nodes share a workspace. The next node reads the files
// there and uses this inventory as a filename list in its prompt. Executor-local
// secrets and LOOP deliverable markdown are excluded. Untracked files are
// intent-added so they appear in the list. No recorded baseline yields nil.
func PatchInventory(workspace string) ([]byte, error) {
	return PatchInventoryContext(context.Background(), workspace)
}

func PatchInventoryContext(ctx context.Context, workspace string) ([]byte, error) {
	return PatchInventoryForRepository(ctx, workspace, domain.RepositoryContext{})
}

// PatchInventoryForRepository excludes updates from a known, merged upstream
// without searching other work branches for a possible comparison point.
func PatchInventoryForRepository(ctx context.Context, workspace string, repo domain.RepositoryContext) ([]byte, error) {
	// Parallel branches finishing together inventory the same checkout;
	// StageUntracked's git add -N would race on .git/index.lock.
	unlock, err := lockPatchWorkspace(ctx, workspace)
	if err != nil {
		return nil, err
	}
	defer unlock()
	inspection, err := openWorkspaceInspection(ctx, workspace)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer inspection.root.Close()
	sha, err := inspection.baseline()
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if sha == "" {
		return nil, nil
	}
	if !isObjectID(sha) {
		return nil, fmt.Errorf("invalid repository baseline")
	}
	sha = inspection.patchBaseline(sha, repo)
	if err := inspection.stageUntracked(); err != nil {
		return nil, err
	}
	nameStatus, err := inspection.diffAgainstBaseline(sha, "--name-status")
	if err != nil {
		return nil, err
	}
	numstat, err := inspection.diffAgainstBaseline(sha, "--numstat")
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(nameStatus)) == 0 && len(bytes.TrimSpace(numstat)) == 0 {
		return nil, nil
	}
	summary := []byte(RenderPatchInventory(ParseNameStatusNumstat(nameStatus, numstat)))
	if len(bytes.TrimSpace(summary)) == 0 {
		return nil, nil
	}
	if len(summary) > MaxPatchBytes {
		return nil, fmt.Errorf("repository-patch exceeds %d bytes", MaxPatchBytes)
	}
	return summary, nil
}

func (w *workspaceInspection) diffAgainstBaseline(sha string, extra ...string) ([]byte, error) {
	args := append([]string{"diff"}, extra...)
	args = append(args, sha, "--", ".")
	args = append(args, ExcludePathspecs...)
	out, err := w.git(nil, args...)
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return nil, fmt.Errorf("git diff baseline: %w", err)
		}
	}
	return out, nil
}

// Only a configured branch that advanced from the checkout and was actually
// merged may replace the frozen SHA. A work branch pushed halfway through
// a run (or an unrelated alias for that commit) must not hide earlier edits.
// Missing refs, shallow boundaries and ambiguous histories keep the baseline.
func (w *workspaceInspection) patchBaseline(recorded string, repo domain.RepositoryContext) string {
	base := strings.TrimSpace(repo.BaseBranch)
	if base == "" {
		base = strings.TrimSpace(repo.DefaultBranch)
	}
	integration := strings.TrimSpace(repo.IntegrateBranch)
	if base == "" && integration == "" {
		return recorded
	}
	out, err := w.git(nil, "rev-parse", "--verify", "HEAD")
	head := strings.TrimSpace(string(out))
	if err != nil || !isObjectID(head) || head == recorded {
		return recorded
	}
	// Prefer the integration branch when the two upstreams diverge.
	// Move forward only, never sideways to a different line of history.
	best := recorded
	for i, name := range []string{integration, base} {
		if (i > 0 && name == integration) || !domain.ValidGitBranchName(name) || domain.NormalizeBranchName(name) == domain.NormalizeBranchName(repo.WorkBranch) {
			continue
		}
		sha := w.remoteTip("refs/remotes/origin/" + name)
		if sha == "" || sha == head || sha == best || sha == recorded {
			continue
		}
		if _, err := w.git(nil, "merge-base", "--is-ancestor", best, sha); err != nil {
			continue
		}
		if _, err := w.git(nil, "merge-base", "--is-ancestor", sha, head); err == nil {
			best = sha
		}
	}
	return best
}

// Look up a single fully qualified ref. Prefix matches, rev expressions and
// branches that just happen to have a similar name are not candidates.
func (w *workspaceInspection) remoteTip(ref string) string {
	if !strings.HasPrefix(ref, "refs/remotes/") || !domain.ValidGitBranchName(ref) {
		return ""
	}
	out, err := w.git(nil, "show-ref", "--verify", "--hash", ref)
	sha := strings.TrimSpace(string(out))
	if err != nil || !isObjectID(sha) {
		return ""
	}
	return sha
}

// PatchFileSummary is one file line of a repository-patch inventory.
type PatchFileSummary struct {
	Path       string
	Status     string
	Added      int
	Deleted    int
	Binary     bool
	RenameFrom string
}

func RenderPatchInventory(files []PatchFileSummary) string {
	var added, deleted int
	for _, f := range files {
		added += f.Added
		deleted += f.Deleted
	}
	var b strings.Builder
	b.WriteString("repository-patch summary\n")
	b.WriteString("full unified diff is not stored; read the workspace with git status / git diff\n")
	fmt.Fprintf(&b, "files %d  +%d/-%d\n", len(files), added, deleted)
	if len(files) == 0 {
		return strings.TrimSpace(b.String())
	}
	b.WriteByte('\n')
	const maxFiles = 400
	for i, f := range files {
		if i == maxFiles {
			fmt.Fprintf(&b, "… and %d more files\n", len(files)-maxFiles)
			break
		}
		path := f.Path
		if f.RenameFrom != "" {
			path = f.RenameFrom + " -> " + f.Path
		}
		if f.Binary {
			fmt.Fprintf(&b, "%s\t%s\tbinary\n", f.Status, path)
			continue
		}
		fmt.Fprintf(&b, "%s\t%s\t+%d/-%d\n", f.Status, path, f.Added, f.Deleted)
	}
	return strings.TrimSpace(b.String())
}

// ParseNameStatusNumstat merges `git diff --name-status` and
// `git diff --numstat` output into one summary per path, sorted by path.
func ParseNameStatusNumstat(nameStatus, numstat []byte) []PatchFileSummary {
	files := map[string]*PatchFileSummary{}
	for _, line := range strings.Split(string(nameStatus), "\n") {
		path, status, from, ok := parseNameStatusLine(line)
		if !ok {
			continue
		}
		if f := patchSummaryFor(files, path); f != nil {
			f.Status = status
			f.RenameFrom = from
		}
	}
	for _, line := range strings.Split(string(numstat), "\n") {
		path, added, deleted, binary, ok := parseNumstatLine(line)
		if !ok {
			continue
		}
		f := patchSummaryFor(files, path)
		if f == nil {
			continue
		}
		if binary {
			f.Binary = true
			if f.Status == "M" {
				f.Status = "B"
			}
			continue
		}
		f.Added, f.Deleted = added, deleted
	}
	out := make([]PatchFileSummary, 0, len(files))
	for _, f := range files {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// patchSummaryFor returns the summary for the normalized path, creating a
// modified ("M") entry on first sight; it returns nil for an empty path.
func patchSummaryFor(files map[string]*PatchFileSummary, rawPath string) *PatchFileSummary {
	path := filepath.ToSlash(UnquoteLsFilesPath(rawPath))
	if path == "" {
		return nil
	}
	f, ok := files[path]
	if !ok {
		f = &PatchFileSummary{Path: path, Status: "M"}
		files[path] = f
	}
	return f
}

// parseNameStatusLine parses one `--name-status` line into its raw path, the
// single-letter status and, for renames/copies, the normalized source path.
func parseNameStatusLine(line string) (path, status, from string, ok bool) {
	line = strings.TrimRight(line, "\r")
	if strings.TrimSpace(line) == "" {
		return "", "", "", false
	}
	parts := strings.Split(line, "\t")
	if len(parts) < 2 || parts[0] == "" {
		return "", "", "", false
	}
	status = string(parts[0][0])
	path = parts[len(parts)-1]
	if (status == "R" || status == "C") && len(parts) >= 3 {
		from = filepath.ToSlash(UnquoteLsFilesPath(parts[1]))
		path = parts[2]
	}
	return path, status, from, true
}

// parseNumstatLine parses one `--numstat` line; binary files report "-" for
// both counts. Unparseable counts read as zero.
func parseNumstatLine(line string) (path string, added, deleted int, binary, ok bool) {
	parts := strings.Split(strings.TrimRight(line, "\r"), "\t")
	if len(parts) < 3 {
		return "", 0, 0, false, false
	}
	path = parts[len(parts)-1]
	if parts[0] == "-" || parts[1] == "-" {
		return path, 0, 0, true, true
	}
	added, _ = strconv.Atoi(parts[0])
	deleted, _ = strconv.Atoi(parts[1])
	return path, added, deleted, false, true
}

var patchWorkspaceLocks WorkspaceLocks

// Parallel branches can reach the same index via different workspace paths.
// A canceled waiter must never stage files after its task lease has ended.
func lockPatchWorkspace(ctx context.Context, workspace string) (func(), error) {
	return patchWorkspaceLocks.Lock(ctx, workspace)
}

func isObjectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}
