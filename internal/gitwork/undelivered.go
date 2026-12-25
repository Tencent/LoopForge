package gitwork

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// UndeliveredWork is checkout content that exists only in the workspace:
// uncommitted edits (untracked source files included) and local commits that
// no remote-tracking ref contains. Diff is a binary-safe `git apply` patch of
// all of it against Base, a commit the remotes already have (or the empty
// tree when HEAD shares no history with any remote). BaseCommit is that
// commit for a checkout before applying, empty for the empty tree; BaseRef
// names a remote-tracking branch that contains it.
type UndeliveredWork struct {
	Files           []PatchFileSummary
	UnpushedCommits int
	Base            string
	BaseCommit      string
	BaseRef         string
	Diff            []byte
}

func (w UndeliveredWork) Empty() bool {
	return len(w.Files) == 0 && w.UnpushedCommits == 0
}

// DetectUndeliveredWork inspects one checkout. A directory that is not a git
// checkout has nothing to deliver. Excluded paths (LOOP deliverables,
// dependencies, credentials) are left out like in PatchInventory.
func DetectUndeliveredWork(workspace string) (UndeliveredWork, error) {
	return DetectUndeliveredWorkContext(context.Background(), workspace)
}

func DetectUndeliveredWorkContext(ctx context.Context, workspace string) (UndeliveredWork, error) {
	unlock := lockPatchWorkspace(workspace)
	defer unlock()
	inspection, err := openWorkspaceInspection(ctx, workspace)
	if err != nil {
		if os.IsNotExist(err) {
			return UndeliveredWork{}, nil
		}
		return UndeliveredWork{}, err
	}
	defer inspection.root.Close()
	var work UndeliveredWork
	var remoteRef, remoteTip string
	if head, err := inspection.git(nil, "rev-parse", "--verify", "HEAD^{commit}"); err == nil {
		work.Base = strings.TrimSpace(string(head))
		work.BaseCommit = work.Base
		// A matching remote upstream proves delivery without walking any
		// other refs. A local tracking branch is not evidence of a push.
		remoteRef, remoteTip = inspection.knownRemoteTip()
		if remoteTip != work.Base {
			if err := inspection.findUndeliveredCommits(&work); err != nil {
				return UndeliveredWork{}, err
			}
		}
	} else {
		work.Base = inspection.emptyTree()
	}
	if work.Base == "" {
		return UndeliveredWork{}, fmt.Errorf("resolve delivered base of %s", workspace)
	}
	if err := inspection.stageUntracked(); err != nil {
		return UndeliveredWork{}, err
	}
	nameStatus, err := inspection.diffAgainstBaseline(work.Base, "--name-status")
	if err != nil {
		return UndeliveredWork{}, err
	}
	numstat, err := inspection.diffAgainstBaseline(work.Base, "--numstat")
	if err != nil {
		return UndeliveredWork{}, err
	}
	work.Files = ParseNameStatusNumstat(nameStatus, numstat)
	if work.Empty() {
		return UndeliveredWork{}, nil
	}
	if work.BaseCommit != "" {
		if work.BaseCommit == remoteTip {
			work.BaseRef = remoteRef
		} else {
			work.BaseRef = inspection.remoteRefContaining(work.BaseCommit)
		}
	}
	args := append([]string{"diff", "--binary", work.Base, "--", "."}, ExcludePathspecs...)
	if work.Diff, err = inspection.git(nil, args...); err != nil {
		return UndeliveredWork{}, fmt.Errorf("git diff undelivered work: %w", err)
	}
	return work, nil
}

// A new work branch often has no upstream. origin/HEAD can still prove
// that an untouched base was delivered, or name the base of a local patch.
func (w *workspaceInspection) knownRemoteTip() (string, string) {
	for _, candidate := range []string{"@{upstream}", "refs/remotes/origin/HEAD"} {
		out, err := w.git(nil, "rev-parse", "--symbolic-full-name", candidate)
		ref := strings.TrimSpace(string(out))
		if err != nil || !strings.HasPrefix(ref, "refs/remotes/") || strings.HasSuffix(ref, "/HEAD") {
			continue
		}
		tip, err := w.git(nil, "rev-parse", "--verify", ref)
		if sha := strings.TrimSpace(string(tip)); err == nil && isObjectID(sha) {
			return strings.TrimPrefix(ref, "refs/remotes/"), sha
		}
	}
	return "", ""
}

// A push to any remote branch counts as delivery. When the upstream alone
// cannot prove it, count local commits and locate their remote boundaries
// in a single walk at run completion.
func (w *workspaceInspection) findUndeliveredCommits(work *UndeliveredWork) error {
	out, err := w.git(nil, "rev-list", "--boundary", "HEAD", "--not", "--remotes")
	if err != nil {
		return err
	}
	var boundary []string
	for line := range strings.Lines(string(out)) {
		if sha, ok := strings.CutPrefix(strings.TrimSpace(line), "-"); ok {
			boundary = append(boundary, sha)
		} else if strings.TrimSpace(line) != "" {
			work.UnpushedCommits++
		}
	}
	if work.UnpushedCommits == 0 {
		return nil
	}
	if len(boundary) == 0 {
		work.Base, work.BaseCommit = w.emptyTree(), ""
		return nil
	}
	// After merging a newer remote tip, the old fork point is also a boundary.
	// Basing the patch on it would carry changes the remote already has.
	if len(boundary) > 1 {
		if out, err := w.git(nil, append([]string{"merge-base", "--independent"}, boundary...)...); err == nil {
			if independent := strings.Fields(string(out)); len(independent) > 0 {
				boundary = independent
			}
		}
	}
	// Boundaries that remain reach no common commit newer than their fork
	// point, and a patch against that fork point fails on every remote branch
	// that moved on. Cut it against one boundary a checkout can reproduce
	// instead, preferring the branch's own upstream.
	work.Base = w.preferredBoundary(boundary)
	work.BaseCommit = work.Base
	return nil
}

func (w *workspaceInspection) preferredBoundary(boundary []string) string {
	if len(boundary) == 1 {
		return boundary[0]
	}
	if upstream, err := w.git(nil, "rev-parse", "--verify", "--quiet", "@{upstream}"); err == nil {
		tip := strings.TrimSpace(string(upstream))
		for _, b := range boundary {
			if _, err := w.git(nil, "merge-base", "--is-ancestor", b, tip); err == nil {
				return b
			}
		}
	}
	// --no-walk lists the commits newest first.
	if out, err := w.git(nil, append([]string{"rev-list", "--no-walk"}, boundary...)...); err == nil {
		if newest := strings.Fields(string(out)); len(newest) > 0 {
			return newest[0]
		}
	}
	return boundary[0]
}

// remoteRefContaining names a remote-tracking branch that contains commit,
// preferring the checkout's upstream.
func (w *workspaceInspection) remoteRefContaining(commit string) string {
	if out, err := w.git(nil, "rev-parse", "--symbolic-full-name", "@{upstream}"); err == nil && strings.HasPrefix(string(out), "refs/remotes/") {
		upstream := strings.TrimSpace(string(out))
		if _, err := w.git(nil, "merge-base", "--is-ancestor", commit, upstream); err == nil {
			return strings.TrimPrefix(upstream, "refs/remotes/")
		}
	}
	out, err := w.git(nil, "for-each-ref", "--contains", commit, "--format=%(refname:short)", "refs/remotes")
	if err != nil {
		return ""
	}
	for _, ref := range strings.Fields(string(out)) {
		if !strings.HasSuffix(ref, "/HEAD") {
			return ref
		}
	}
	return ""
}

func (w *workspaceInspection) emptyTree() string {
	out, err := w.git(nil, "hash-object", "-t", "tree", os.DevNull)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
