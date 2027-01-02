package gitwork

import (
	"bytes"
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
	unlock, err := lockPatchWorkspace(ctx, workspace)
	if err != nil {
		return UndeliveredWork{}, err
	}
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
	if out, err := inspection.git(nil, "rev-parse", "--verify", "HEAD^{commit}"); err == nil {
		work, err = inspection.deliveryStatus(strings.TrimSpace(string(out)))
		if err != nil {
			return UndeliveredWork{}, err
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
	if work.BaseCommit != "" && work.BaseRef == "" {
		work.BaseRef = inspection.remoteRefContaining(work.BaseCommit)
	}
	args := append([]string{"diff", "--binary", work.Base, "--", "."}, ExcludePathspecs...)
	if work.Diff, err = inspection.git(nil, args...); err != nil {
		return UndeliveredWork{}, fmt.Errorf("git diff undelivered work: %w", err)
	}
	return work, nil
}

// Only remote-tracking refs count as delivery evidence. A checkout can
// track a purely local branch via remote ".".
func (w *workspaceInspection) remoteUpstream() (ref, tip string) {
	out, err := w.git(nil, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", "@{upstream}")
	full := strings.TrimSpace(string(out))
	if err != nil || strings.HasSuffix(full, "/HEAD") {
		return "", ""
	}
	if tip := w.remoteTip(full); tip != "" {
		return strings.TrimPrefix(full, "refs/remotes/"), tip
	}
	return "", ""
}

// An exact tracking tip proves HEAD is covered by --remotes. A missing or
// stale upstream proves nothing: another branch may contain the work.
// Uncommitted edits are always checked separately by the caller.
func (w *workspaceInspection) deliveryStatus(head string) (UndeliveredWork, error) {
	work := UndeliveredWork{Base: head, BaseCommit: head}
	upstream, tip := w.remoteUpstream()
	if tip != "" && tip == head {
		work.BaseRef = upstream
		return work, nil
	}
	if out, err := w.git(nil, "symbolic-ref", "--quiet", "HEAD"); err == nil {
		if branch, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "refs/heads/"); ok && branch != "HEAD" {
			ref := "origin/" + branch
			if ref != upstream && w.remoteTip("refs/remotes/"+ref) == head {
				work.BaseRef = ref
				return work, nil
			}
		}
	}

	// Get the unpublished count and the possible patch bases in one walk.
	// Git marks the excluded boundary commits with a leading minus.
	out, err := w.git(nil, "rev-list", "--boundary", head, "--not", "--remotes")
	if err != nil {
		return UndeliveredWork{}, err
	}
	var boundary []string
	for line := range bytes.Lines(out) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if line[0] == '-' {
			boundary = append(boundary, string(line[1:]))
		} else {
			work.UnpushedCommits++
		}
	}
	if work.UnpushedCommits == 0 {
		return work, nil
	}
	if len(boundary) == 0 {
		work.Base, work.BaseCommit = w.emptyTree(), ""
		return work, nil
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
	work.Base = w.preferredBoundary(boundary, tip)
	work.BaseCommit = work.Base
	if work.Base == tip {
		work.BaseRef = upstream
	}
	return work, nil
}

func (w *workspaceInspection) preferredBoundary(boundary []string, tip string) string {
	if len(boundary) == 1 {
		return boundary[0]
	}
	if tip != "" {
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
	if upstream, tip := w.remoteUpstream(); tip != "" {
		if _, err := w.git(nil, "merge-base", "--is-ancestor", commit, tip); err == nil {
			return upstream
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
