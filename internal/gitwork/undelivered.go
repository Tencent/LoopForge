package gitwork

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	if _, err := os.Lstat(filepath.Join(workspace, ".git")); err != nil {
		if os.IsNotExist(err) {
			return UndeliveredWork{}, nil
		}
		return UndeliveredWork{}, err
	}
	unlock := lockPatchWorkspace(workspace)
	defer unlock()
	var work UndeliveredWork
	if _, err := gitOutput(workspace, "rev-parse", "--verify", "HEAD^{commit}"); err == nil {
		unpushed, err := gitOutput(workspace, "rev-list", "--count", "HEAD", "--not", "--remotes")
		if err != nil {
			return UndeliveredWork{}, err
		}
		work.UnpushedCommits, _ = strconv.Atoi(string(bytes.TrimSpace(unpushed)))
		if work.UnpushedCommits > 0 {
			work.Base, work.BaseCommit = deliveredBase(workspace)
		} else if head, err := gitOutput(workspace, "rev-parse", "HEAD"); err == nil {
			work.Base = strings.TrimSpace(string(head))
			work.BaseCommit = work.Base
		}
	} else {
		work.Base = emptyTree(workspace)
	}
	if work.Base == "" {
		return UndeliveredWork{}, fmt.Errorf("resolve delivered base of %s", workspace)
	}
	if work.BaseCommit != "" {
		work.BaseRef = remoteRefContaining(workspace, work.BaseCommit)
	}
	if err := StageUntracked(workspace); err != nil {
		return UndeliveredWork{}, err
	}
	nameStatus, err := diffAgainstBaseline(workspace, work.Base, "--name-status")
	if err != nil {
		return UndeliveredWork{}, err
	}
	numstat, err := diffAgainstBaseline(workspace, work.Base, "--numstat")
	if err != nil {
		return UndeliveredWork{}, err
	}
	work.Files = ParseNameStatusNumstat(nameStatus, numstat)
	if work.Empty() {
		return UndeliveredWork{}, nil
	}
	args := append([]string{"diff", "--binary", work.Base, "--", "."}, ExcludePathspecs...)
	if work.Diff, err = gitOutput(workspace, args...); err != nil {
		return UndeliveredWork{}, fmt.Errorf("git diff undelivered work: %w", err)
	}
	return work, nil
}

// deliveredBase is a remote-known commit under HEAD that the patch is cut
// against: a boundary of the unpushed commits, returned as both the diff base
// and the commit to check out. HEAD sharing no history with any remote gives
// the empty tree and no commit.
func deliveredBase(workspace string) (base, commit string) {
	out, err := gitOutput(workspace, "rev-list", "--boundary", "HEAD", "--not", "--remotes")
	if err != nil {
		return "", ""
	}
	var boundary []string
	for _, line := range strings.Split(string(out), "\n") {
		if sha, ok := strings.CutPrefix(strings.TrimSpace(line), "-"); ok && sha != "" {
			boundary = append(boundary, sha)
		}
	}
	if len(boundary) == 0 {
		return emptyTree(workspace), ""
	}
	// After merging a newer remote tip, the old fork point is also a boundary.
	// Basing the patch on it would carry changes the remote already has.
	if len(boundary) > 1 {
		if out, err := gitOutput(workspace, append([]string{"merge-base", "--independent"}, boundary...)...); err == nil {
			if independent := strings.Fields(string(out)); len(independent) > 0 {
				boundary = independent
			}
		}
	}
	// Boundaries that remain reach no common commit newer than their fork
	// point, and a patch against that fork point fails on every remote branch
	// that moved on. Cut it against one boundary a checkout can reproduce
	// instead, preferring the branch's own upstream.
	b := preferredBoundary(workspace, boundary)
	return b, b
}

func preferredBoundary(workspace string, boundary []string) string {
	if len(boundary) == 1 {
		return boundary[0]
	}
	if upstream, err := gitOutput(workspace, "rev-parse", "--verify", "--quiet", "@{upstream}"); err == nil {
		tip := strings.TrimSpace(string(upstream))
		for _, b := range boundary {
			if _, err := gitOutput(workspace, "merge-base", "--is-ancestor", b, tip); err == nil {
				return b
			}
		}
	}
	// --no-walk lists the commits newest first.
	if out, err := gitOutput(workspace, append([]string{"rev-list", "--no-walk"}, boundary...)...); err == nil {
		if newest := strings.Fields(string(out)); len(newest) > 0 {
			return newest[0]
		}
	}
	return boundary[0]
}

// remoteRefContaining names a remote-tracking branch that contains commit,
// preferring the checkout's upstream.
func remoteRefContaining(workspace, commit string) string {
	if out, err := gitOutput(workspace, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		upstream := strings.TrimSpace(string(out))
		if _, err := gitOutput(workspace, "merge-base", "--is-ancestor", commit, upstream); err == nil {
			return upstream
		}
	}
	out, err := gitOutput(workspace, "for-each-ref", "--contains", commit, "--format=%(refname:short)", "refs/remotes")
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

func emptyTree(workspace string) string {
	out, err := gitOutput(workspace, "hash-object", "-t", "tree", os.DevNull)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitOutput(workspace string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", workspace}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
