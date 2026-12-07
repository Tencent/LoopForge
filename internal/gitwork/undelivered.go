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
// all of it against the newest commit the remotes already have.
type UndeliveredWork struct {
	Files           []PatchFileSummary
	UnpushedCommits int
	Base            string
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
		work.Base = "HEAD"
		if work.UnpushedCommits > 0 {
			work.Base = deliveredBase(workspace)
		}
	} else {
		work.Base = emptyTree(workspace)
	}
	if work.Base == "" {
		return UndeliveredWork{}, fmt.Errorf("resolve delivered base of %s", workspace)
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

// deliveredBase is the newest remote-known commit under HEAD: the boundary
// of the unpushed commits, or the empty tree when HEAD shares no history with
// any remote.
func deliveredBase(workspace string) string {
	out, err := gitOutput(workspace, "rev-list", "--boundary", "HEAD", "--not", "--remotes")
	if err != nil {
		return ""
	}
	var boundary []string
	for _, line := range strings.Split(string(out), "\n") {
		if sha, ok := strings.CutPrefix(strings.TrimSpace(line), "-"); ok && sha != "" {
			boundary = append(boundary, sha)
		}
	}
	switch len(boundary) {
	case 0:
		return emptyTree(workspace)
	case 1:
		return boundary[0]
	}
	// After merging a newer remote tip, the old fork point is also a boundary.
	// Basing the patch on it would carry changes the remote already has.
	if out, err := gitOutput(workspace, append([]string{"merge-base", "--independent"}, boundary...)...); err == nil {
		if independent := strings.Fields(string(out)); len(independent) > 0 {
			boundary = independent
		}
	}
	if len(boundary) == 1 {
		return boundary[0]
	}
	base, err := gitOutput(workspace, append([]string{"merge-base", "--octopus"}, boundary...)...)
	if err != nil || len(bytes.TrimSpace(base)) == 0 {
		return boundary[0]
	}
	return strings.TrimSpace(string(base))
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
