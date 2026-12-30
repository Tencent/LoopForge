package gitwork

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/procwatch"
)

var ErrBaseBranchMissing = errors.New("remote base branch does not exist")

// CheckRemoteBaseBranch distinguishes an absent head from an inaccessible remote.
func CheckRemoteBaseBranch(ctx context.Context, remote, branch string) error {
	if err := ValidateRemoteURL(remote, true); err != nil {
		return err
	}
	workspace, err := os.MkdirTemp("", "loopforge-base-branch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workspace)
	ref := "refs/heads/" + branch
	out, err := C(ctx, workspace, "ls-remote", "--heads", "--", remote, ref)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		if _, name, ok := strings.Cut(line, "\t"); ok && strings.TrimSpace(name) == ref {
			return nil
		}
	}
	return ErrBaseBranchMissing
}

var (
	ErrWorkBranchExists   = errors.New("远端已存在分支")
	ErrWorkBranchDiverged = errors.New("远端工作分支已偏离本轮记录的提交")
)

// CheckoutRemoteBase resumes an interrupted checkout from the exact remote head.
func CheckoutRemoteBase(ctx context.Context, workspace, branch string) error {
	if err := FetchBranch(ctx, workspace, branch, "--no-tags"); err != nil {
		return fmt.Errorf("无法获取基线分支 %q: %w", branch, err)
	}
	if _, err := C(ctx, workspace, "checkout", "--quiet", "--detach", "refs/remotes/origin/"+branch); err != nil {
		return fmt.Errorf("无法检出基线分支 %q: %w", branch, err)
	}
	return nil
}

// RequireNewRemoteWorkBranch prevents checkout from attaching a new run to
// work already published under the requested name.
func RequireNewRemoteWorkBranch(ctx context.Context, workspace, branch string) error {
	out, err := C(ctx, workspace, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	return verifyNewRemoteWorkBranch(branch, out, err)
}

// FetchWorkBranchHistoryIfExists resumes a published generated branch. An
// unused name leaves the checkout shallow so it can branch from the base.
func FetchWorkBranchHistoryIfExists(ctx context.Context, workspace, branch string) error {
	if err := RequireNewRemoteWorkBranch(ctx, workspace, branch); !errors.Is(err, ErrWorkBranchExists) {
		return err
	}
	return FetchBranchHistory(ctx, workspace, branch)
}

// RequireNewWorkBranchOnRemote checks an explicit remote without a checkout.
func RequireNewWorkBranchOnRemote(ctx context.Context, remote, branch string) error {
	if err := ValidateRemoteURL(remote, true); err != nil {
		return err
	}
	workspace, err := os.MkdirTemp("", "loopforge-branch-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workspace)
	out, err := Watch(ctx, workspace, procwatch.Options{Label: "检查远端工作分支"}, "ls-remote", "--heads", "--", remote, "refs/heads/"+branch)
	return verifyNewRemoteWorkBranch(branch, out, err)
}

// DeleteRemoteWorkBranch removes a platform-created remote work branch if it
// exists on remote. Returns (true, nil) when the branch was deleted and
// (false, nil) when the branch did not exist on the remote.
func DeleteRemoteWorkBranch(ctx context.Context, remote, branch string) (bool, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return false, nil
	}
	if err := ValidateRemoteURL(remote, true); err != nil {
		return false, err
	}
	workspace, err := os.MkdirTemp("", "loopforge-branch-delete-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(workspace)
	out, err := Watch(ctx, workspace, procwatch.Options{Label: "检查远端幽灵分支"}, "ls-remote", "--heads", "--", remote, "refs/heads/"+branch)
	if err != nil {
		return false, err
	}
	ref := "refs/heads/" + branch
	exists := false
	for _, line := range strings.Split(out, "\n") {
		_, name, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && name == ref {
			exists = true
			break
		}
	}
	if !exists {
		return false, nil
	}
	// git push requires a git repository context even for ref deletion (:ref).
	if _, err := C(ctx, workspace, "init", "--bare"); err != nil {
		return false, err
	}
	if _, err := Watch(ctx, workspace, procwatch.Options{Label: "清理远端幽灵分支"}, "push", "--", remote, ":"+ref); err != nil {
		return false, err
	}
	return true, nil
}

// RemoteWorkBranchHead queries origin for refs/heads/<branch> and returns its
// commit SHA and whether the branch exists remotely.
func RemoteWorkBranchHead(ctx context.Context, workspace, branch string) (string, bool, error) {
	branch = strings.TrimSpace(branch)
	out, err := C(ctx, workspace, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if err != nil {
		return "", false, fmt.Errorf("无法确认远端分支 %s 是否存在：%w", branch, err)
	}
	sha, exists := parseRemoteBranchHead(branch, out)
	return sha, exists, nil
}

// EnsureNewOrEstablishedWorkBranch checks whether a CreateNewWorkBranch target
// may be created or resumed when local refs/heads/<branch> is absent.
//
// When the branch does not exist remotely, it returns (false, nil) so the
// caller proceeds to create a new branch from its base.
//
// When the branch exists remotely:
//   - If !established, it fails closed with ErrWorkBranchExists.
//   - If established but expectedHead is empty (for example from a legacy
//     runner), it fails closed with ErrWorkBranchExists.
//   - If established and the remote SHA differs from expectedHead, it fails
//     closed with ErrWorkBranchDiverged without resetting or attaching.
//   - If established and the remote SHA matches expectedHead, it fetches
//     branch history, re-verifies the remote SHA, enables branch tracking,
//     checks out -b <branch> --track refs/remotes/origin/<branch>, and returns
//     (true, nil).
func EnsureNewOrEstablishedWorkBranch(ctx context.Context, workspace, branch string, established bool, expectedHead string) (bool, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return false, fmt.Errorf("creating a work branch requires its name")
	}
	expectedHead = strings.TrimSpace(expectedHead)
	remoteSHA, exists, err := RemoteWorkBranchHead(ctx, workspace, branch)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	if !established {
		return false, fmt.Errorf("%w %s，请选择继续已有分支或调整命名设置", ErrWorkBranchExists, branch)
	}
	if expectedHead == "" {
		return false, fmt.Errorf("%w %s，缺少本轮已记录的远端提交信息，不能安全续接；请确认分支归属后调整命名或改为继续已有分支", ErrWorkBranchExists, branch)
	}
	if remoteSHA != expectedHead {
		return false, fmt.Errorf("%w %s（远端=%s，本轮记录=%s），已拒绝自动续接；请确认是否有外部推送，或调整命名/改为继续已有分支", ErrWorkBranchDiverged, branch, remoteSHA, expectedHead)
	}
	if err := FetchBranchHistory(ctx, workspace, branch, "--no-tags"); err != nil {
		return false, fmt.Errorf("无法读取本轮已推送的远端分支 %s：%w", branch, err)
	}
	trackingRef := "refs/remotes/origin/" + branch
	fetchedSHA, ok := RevParse(ctx, workspace, trackingRef)
	if !ok || fetchedSHA != expectedHead {
		return false, fmt.Errorf("%w %s（拉取后=%s，本轮记录=%s），已拒绝自动续接", ErrWorkBranchDiverged, branch, fetchedSHA, expectedHead)
	}
	if err := TrackRemoteBranches(ctx, workspace); err != nil {
		return false, err
	}
	if _, err := C(ctx, workspace, "checkout", "--quiet", "-b", branch, "--track", trackingRef); err != nil {
		return false, fmt.Errorf("无法检出本轮已推送的工作分支 %s：%w", branch, err)
	}
	return true, nil
}

func parseRemoteBranchHead(branch, out string) (string, bool) {
	ref := "refs/heads/" + branch
	for _, line := range strings.Split(out, "\n") {
		head, name, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && name == ref {
			return strings.TrimSpace(head), true
		}
	}
	return "", false
}

func verifyNewRemoteWorkBranch(branch, out string, err error) error {
	if err != nil {
		return fmt.Errorf("无法确认远端分支 %s 是否存在：%w", branch, err)
	}
	if _, exists := parseRemoteBranchHead(branch, out); exists {
		return fmt.Errorf("%w %s，请选择继续已有分支或调整命名设置", ErrWorkBranchExists, branch)
	}
	return nil
}

// PushWorkBranch makes the remote work branch the durable state of a
// checkout: whatever changed is committed and pushed, so any machine can
// continue from a fresh clone of that branch. It returns the pushed commit,
// or "" when there was nothing to push or the checkout is not on branch.
// Callers must only pass branches that may receive intermediate commits.
func PushWorkBranch(ctx context.Context, workspace, branch, message string) (string, error) {
	return pushWorkBranch(ctx, workspace, branch, message, false)
}

// PushExistingWorkBranch only advances an existing remote branch. A fresh
// remote SHA and fast-forward check are combined with an explicit lease, so
// deleting or changing the remote between fetch and push cannot recreate it
// or overwrite somebody else's history.
func PushExistingWorkBranch(ctx context.Context, workspace, branch, message string) (string, error) {
	return pushWorkBranch(ctx, workspace, branch, message, true)
}

func pushWorkBranch(ctx context.Context, workspace, branch, message string, requireExisting bool) (string, error) {
	branch = strings.TrimSpace(branch)
	if !onWorkBranch(ctx, workspace, branch) {
		// A merge/rebase in progress is left for its repair node, just as
		// for generated branches. Strict mode still validates the remote.
		return "", verifyOffWorkBranch(ctx, workspace, branch, requireExisting)
	}
	var expectedRemote string
	if requireExisting {
		var err error
		expectedRemote, err = fetchExistingWorkBranch(ctx, workspace, branch, true)
		if err != nil {
			return "", err
		}
	}
	if err := stageChanges(ctx, workspace); err != nil {
		return "", err
	}
	if _, err := RunOfflineWorkspaceGit(ctx, workspace, "diff", "--cached", "--quiet"); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return "", err
		}
		args := withFallbackIdentity(ctx, workspace, []string{"commit", "--no-verify", "-q", "-m", message})
		if _, err := C(ctx, workspace, args...); err != nil {
			return "", fmt.Errorf("commit work branch: %w", err)
		}
	}
	head, ok := RevParse(ctx, workspace, "HEAD")
	if !ok {
		return "", fmt.Errorf("resolve HEAD")
	}
	trackingRef := "refs/remotes/origin/" + branch
	if remote, ok := RevParse(ctx, workspace, trackingRef); ok && remote == head {
		return "", nil
	}
	pushArgs := []string{"push", "origin", "HEAD:refs/heads/" + branch}
	if requireExisting {
		if _, err := C(ctx, workspace, "merge-base", "--is-ancestor", expectedRemote, head); err != nil {
			return "", fmt.Errorf("远程工作分支 %s 有本机没有的提交，拒绝覆盖", branch)
		}
		// The ancestry check above makes this a fast-forward-only update.
		// The exact lease additionally rejects a deleted or moved head.
		pushArgs = []string{"push", "--force-with-lease=refs/heads/" + branch + ":" + expectedRemote, "origin", "HEAD:refs/heads/" + branch}
	}
	var pushErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		if _, pushErr = C(ctx, workspace, pushArgs...); pushErr == nil {
			break
		}
		message := strings.ToLower(pushErr.Error())
		if IsNonFastForward(pushErr) || (requireExisting && (strings.Contains(message, "stale info") || strings.Contains(message, "remote rejected"))) {
			if requireExisting {
				return "", fmt.Errorf("远程工作分支 %s 已变化或被删除，拒绝覆盖: %w", branch, pushErr)
			}
			return "", fmt.Errorf("远程工作分支 %s 有本机没有的提交，拒绝覆盖（请检查是否有人手动推送过该分支）: %w", branch, pushErr)
		}
	}
	if pushErr != nil {
		return "", fmt.Errorf("push work branch %s: %w", branch, pushErr)
	}
	_, _ = C(ctx, workspace, "update-ref", trackingRef, head)
	return head, nil
}

// HasWork reports whether a checkout differs from its base branch: uncommitted
// changes outside the excluded paths, or commits the base does not have. An
// unresolvable base counts as work so callers never drop changes they cannot
// compare.
func HasWork(ctx context.Context, workspace, base string) bool {
	args := append([]string{"status", "--porcelain", "--", "."}, ExcludePathspecs...)
	if out, err := C(ctx, workspace, args...); err != nil || strings.TrimSpace(out) != "" {
		return true
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return true
	}
	for _, ref := range []string{"refs/remotes/origin/" + base, base} {
		if _, ok := RevParse(ctx, workspace, ref); ok {
			out, err := C(ctx, workspace, "rev-list", "--count", ref+"..HEAD")
			return err != nil || strings.TrimSpace(out) != "0"
		}
	}
	return true
}

// PullWorkBranch brings a reused checkout up to the remote work branch.
// Another run may have pushed to the same branch since this checkout was
// made, e.g. a child LOOP. Local-only commits (a rejected push) are rebased
// onto the remote. It returns the new HEAD, or "" when nothing moved.
func PullWorkBranch(ctx context.Context, workspace, branch string) (string, error) {
	return pullWorkBranch(ctx, workspace, branch, false)
}

// PullExistingWorkBranch refreshes an explicitly chosen remote branch and
// reports missing/deleted heads instead of allowing a later push to create it.
func PullExistingWorkBranch(ctx context.Context, workspace, branch string) (string, error) {
	return pullWorkBranch(ctx, workspace, branch, true)
}

func pullWorkBranch(ctx context.Context, workspace, branch string, requireExisting bool) (string, error) {
	branch = strings.TrimSpace(branch)
	if !onWorkBranch(ctx, workspace, branch) {
		return "", verifyOffWorkBranch(ctx, workspace, branch, requireExisting)
	}
	// A fetch for older history may update the remote tip, so compare again
	// before changing the local branch.
	var remote string
	for fetchHistory := false; ; fetchHistory = true {
		var err error
		remote, err = fetchExistingWorkBranch(ctx, workspace, branch, fetchHistory)
		if err != nil {
			if !requireExisting && strings.Contains(strings.ToLower(err.Error()), "couldn't find remote ref") {
				return "", nil
			}
			return "", err
		}
		head, ok := RevParse(ctx, workspace, "HEAD")
		if !ok {
			return "", fmt.Errorf("resolve HEAD")
		}
		if remote == head {
			return "", nil
		}
		if _, err := C(ctx, workspace, "merge-base", "--is-ancestor", remote, head); err == nil {
			return "", nil
		}
		if _, err := C(ctx, workspace, "merge-base", "--is-ancestor", head, remote); err == nil {
			if _, err := C(ctx, workspace, "merge", "--ff-only", "-q", remote); err != nil {
				return "", fmt.Errorf("fast-forward work branch %s: %w", branch, err)
			}
			return remote, nil
		}
		enough, err := hasRebaseHistory(ctx, workspace, head, remote)
		if err != nil {
			return "", err
		}
		if enough {
			break
		}
		if fetchHistory {
			return "", fmt.Errorf("远端工作分支 %s 的提交历史不足，无法安全变基", branch)
		}
	}
	args := withFallbackIdentity(ctx, workspace, []string{"rebase", "-q", "--autostash", remote})
	if _, err := C(ctx, workspace, args...); err != nil {
		_, _ = C(ctx, workspace, "rebase", "--abort")
		return "", fmt.Errorf("远程工作分支 %s 与本机工作区已分叉且无法自动变基，拒绝覆盖（请检查是否有人手动推送过该分支）: %w", branch, err)
	}
	head, ok := RevParse(ctx, workspace, "HEAD")
	if !ok {
		return "", fmt.Errorf("resolve HEAD")
	}
	return head, nil
}

func hasRebaseHistory(ctx context.Context, workspace, head, remote string) (bool, error) {
	shallow, err := IsShallowRepository(ctx, workspace)
	if err != nil {
		return false, err
	}
	if !shallow {
		return true, nil
	}
	// Git treats shallow boundary commits as parentless, so rev-list counts
	// them as roots. With one visible root shared by both tips, all omitted
	// history predates a known common ancestor. Multiple roots can hide other
	// merge bases.
	roots, err := C(ctx, workspace, "rev-list", "--max-parents=0", "--max-count=2", head, remote)
	if err != nil {
		return false, fmt.Errorf("check work branch history: %w", err)
	}
	return len(strings.Fields(roots)) == 1, nil
}

// verifyOffWorkBranch handles a workspace that is not on the work branch
// (or has a merge/rebase in progress). Generated branches are skipped; an
// explicitly chosen existing branch must still exist remotely and be the
// checked-out branch.
func verifyOffWorkBranch(ctx context.Context, workspace, branch string, requireExisting bool) error {
	if !requireExisting {
		return nil
	}
	if _, err := fetchExistingWorkBranch(ctx, workspace, branch, false); err != nil {
		return err
	}
	if current, _ := C(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(current) != branch {
		return fmt.Errorf("工作区未检出已有工作分支 %s", branch)
	}
	return nil
}

// withFallbackIdentity prefixes args with the LoopForge commit identity when
// the checkout has no user.email configured, so commits and rebases made on
// the work branch never fail for a missing author.
func withFallbackIdentity(ctx context.Context, workspace string, args []string) []string {
	if email, _ := C(ctx, workspace, "config", "user.email"); strings.TrimSpace(email) == "" {
		return append([]string{"-c", "user.name=LoopForge", "-c", "user.email=loopforge@local"}, args...)
	}
	return args
}

// fetchExistingWorkBranch fetches only refs/heads, never a same-named tag.
// It validates the current remote even if a stale tracking ref already exists.
func fetchExistingWorkBranch(ctx context.Context, workspace, branch string, withHistory bool) (string, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return "", fmt.Errorf("继续已有分支时必须指定工作分支")
	}
	trackingRef := "refs/remotes/origin/" + branch
	fetch := FetchBranch
	if withHistory {
		fetch = FetchBranchHistory
	}
	if err := fetch(ctx, workspace, branch, "--no-tags"); err != nil {
		return "", fmt.Errorf("无法读取已有远端分支 %s，请确认分支存在且有访问权限: %w", branch, err)
	}
	sha, ok := RevParse(ctx, workspace, trackingRef)
	if !ok {
		return "", fmt.Errorf("找不到已有远端分支 %s", branch)
	}
	return sha, nil
}

// onWorkBranch reports whether workspace is a clean-state checkout of branch
// with an origin remote. A merge/rebase in progress is left for a later node
// to finish; committing it would record conflict markers.
func onWorkBranch(ctx context.Context, workspace, branch string) bool {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(workspace, ".git")); err != nil {
		return false
	}
	for _, marker := range []string{"MERGE_HEAD", "REBASE_HEAD", "CHERRY_PICK_HEAD"} {
		if _, err := os.Stat(filepath.Join(workspace, ".git", marker)); err == nil {
			return false
		}
	}
	if current, _ := C(ctx, workspace, "branch", "--show-current"); strings.TrimSpace(current) != branch {
		return false
	}
	_, err := C(ctx, workspace, "remote", "get-url", "origin")
	return err == nil
}

// RequireOnWorkBranch refuses to deliver a checkout that is not plainly on
// branch. PushWorkBranch treats another checked-out branch as nothing to push,
// so a delivery that must not silently skip work checks this first: a manual
// `git checkout` would otherwise report the recorded branch as pushed.
func RequireOnWorkBranch(ctx context.Context, workspace, branch string) error {
	branch = strings.TrimSpace(branch)
	for marker, operation := range map[string]string{"MERGE_HEAD": "merge", "REBASE_HEAD": "rebase", "CHERRY_PICK_HEAD": "cherry-pick"} {
		if _, err := os.Stat(filepath.Join(workspace, ".git", marker)); err == nil {
			return fmt.Errorf("有未完成的 %s，先解决冲突并完成（或 abort）后再提交", operation)
		}
	}
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(workspace, ".git", dir)); err == nil {
			return fmt.Errorf("有未完成的 rebase，先完成或 git rebase --abort 后再提交")
		}
	}
	current, err := C(ctx, workspace, "branch", "--show-current")
	if err != nil {
		return fmt.Errorf("无法确认当前分支：%w", err)
	}
	if current = strings.TrimSpace(current); current != branch {
		if current == "" {
			current = "detached HEAD"
		}
		return fmt.Errorf("当前检出的是 %s，不是工作区记录的工作分支 %s，改动没有提交也没有推送；切回 %s（git checkout %s）后再提交，或新开一个工作区使用别的分支", current, branch, branch, branch)
	}
	return nil
}

// StageChanges stages tracked changes and untracked sources, minus Excluded
// paths: secrets, AgentFlow control files, LOOP deliverables and
// dependency/cache trees.
func StageChanges(workspace string) error {
	return stageChanges(context.Background(), workspace)
}

func stageChanges(ctx context.Context, workspace string) error {
	inspection, err := openWorkspaceInspection(ctx, workspace)
	if err != nil {
		return err
	}
	defer inspection.root.Close()
	if err := inspection.stageUntracked(); err != nil {
		return err
	}
	// Git 2.55 rejects add -u with pathspecs that match no index entries.
	// An empty checkout (or one containing only excluded files) has nothing
	// eligible to update. Keep exclusions intact instead of ignoring add errors.
	trackedArgs := append([]string{"ls-files", "--cached", "-z", "--", "."}, ExcludePathspecs...)
	tracked, err := inspection.git(nil, trackedArgs...)
	if err != nil {
		return fmt.Errorf("list work branch tracked files: %w", err)
	}
	if len(tracked) == 0 {
		return nil
	}
	args := append([]string{"add", "-u", "--", "."}, ExcludePathspecs...)
	if _, err := inspection.git(nil, args...); err != nil {
		return fmt.Errorf("stage work branch changes: %w", err)
	}
	return nil
}

// IsNonFastForward reports a push rejected because the remote moved on.
func IsNonFastForward(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "non-fast-forward") || strings.Contains(msg, "fetch first") || strings.Contains(msg, "[rejected]")
}
