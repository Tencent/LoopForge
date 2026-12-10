package gitwork

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"agentflow/internal/domain"
)

// Checkout is a git checkout found in a workspace: its remote URLs and the
// commits its local branches point at.
type Checkout struct {
	Dir     string   `json:"dir"`
	Origin  string   `json:"origin,omitempty"`
	Remotes []string `json:"remotes"`
	Heads   []string `json:"heads"`
}

const (
	checkoutScanDepth          = 2
	workspaceBrowseScanDepth   = 8
	checkoutScanLimit          = 50
	checkoutScanDirectoryLimit = 5000
)

// Checkouts lists the git checkouts at most two directory levels below root
// (root itself included). Agents clone wherever they like, so the bound
// repository list says nothing about them. The files may belong to a sandbox
// user, hence safe.directory; see checkoutGit for why that stays safe on the
// host that scans them.
func Checkouts(ctx context.Context, root string) []Checkout {
	return checkouts(ctx, root, false)
}

// CheckoutsIncludingNested also scans below each checkout. A conversation can
// clone an independent repository inside an existing checkout for a LOOP.
func CheckoutsIncludingNested(ctx context.Context, root string) []Checkout {
	return checkouts(ctx, root, true)
}

func checkouts(ctx context.Context, root string, includeNested bool) []Checkout {
	dirs := checkoutDirectories(ctx, root, checkoutScanDepth, includeNested)
	out := []Checkout{}
	for _, dir := range dirs {
		remotes, _ := checkoutGit(ctx, dir, "config", "--local", "--no-includes", "--get-regexp", `^remote\..*\.url$`)
		heads, err := checkoutGit(ctx, dir, "for-each-ref", "--format=%(objectname)", "refs/heads")
		if err != nil {
			continue
		}
		rel, _ := filepath.Rel(root, dir)
		checkout := Checkout{Dir: filepath.ToSlash(rel), Heads: uniqueLines(heads)}
		for _, line := range strings.Split(remotes, "\n") {
			if key, url, ok := strings.Cut(strings.TrimSpace(line), " "); ok && strings.TrimSpace(url) != "" {
				url = strings.TrimSpace(url)
				checkout.Remotes = append(checkout.Remotes, url)
				if key == "remote.origin.url" {
					checkout.Origin = url
				}
			}
		}
		out = append(out, checkout)
	}
	return out
}

// UnboundWorkspaceRepositories returns relative paths for clones created by a chat
// inside an initially empty workspace. A checkout at the root already has
// the standard workspace label.
func UnboundWorkspaceRepositories(ctx context.Context, root string) []domain.RepositoryContext {
	if _, err := os.Lstat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		return nil
	}
	dirs := checkoutDirectories(ctx, root, workspaceBrowseScanDepth, false)
	repositories := make([]domain.RepositoryContext, 0, len(dirs))
	for _, dir := range dirs {
		rel, _ := filepath.Rel(root, dir)
		repositories = append(repositories, domain.RepositoryContext{WorkspaceDir: filepath.ToSlash(rel)})
	}
	return repositories
}

func checkoutDirectories(ctx context.Context, root string, maxDepth int, includeNested bool) []string {
	dirs := []string{}
	visited := 0
	// Breadth first: a clone at a shallow depth must be found before a deep
	// non-repository tree (venv/site-packages, build output) can spend the
	// directory budget, or a sibling clone would silently disappear.
	type pending struct {
		dir   string
		depth int
	}
	queue := []pending{{root, 0}}
	for len(queue) > 0 {
		if len(dirs) >= checkoutScanLimit || ctx.Err() != nil {
			break
		}
		// The directory budget bounds deep walks only. A checkout scan stops
		// at checkoutScanDepth and every directory up to that depth is visited
		// regardless: skipping a clone there would leave its credentials in
		// .git/config and hide it from the changes panel.
		if visited >= checkoutScanDirectoryLimit && queue[0].depth > checkoutScanDepth {
			break
		}
		dir, depth := queue[0].dir, queue[0].depth
		queue = queue[1:]
		visited++
		// Only a real .git directory: a .git file or symlink could point
		// the scan at a repository outside the workspace.
		if info, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
			if !includeNested {
				continue
			}
		}
		if depth == maxDepth {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
				continue
			}
			child := pending{filepath.Join(dir, name), depth + 1}
			// Shallow directories are always queued (see the budget note
			// above); deeper ones stop growing the queue once the budget is
			// spent so a million-directory tree cannot balloon it.
			if child.depth > checkoutScanDepth && len(queue)+visited >= checkoutScanDirectoryLimit {
				continue
			}
			queue = append(queue, child)
		}
	}
	// The scan order decides which clones fit the budget, but callers keep
	// listing them in byte order of the relative path. That is not always the
	// order the previous depth-first walk discovered: a directory named "a-b"
	// or "a.c" sorts before "a/x" here, while the walk visited a/x first. Only
	// names containing '-' or '.' are affected, and the changes panel's default
	// selection follows this list, so keep it stable and documented.
	sort.Strings(dirs)
	return dirs
}

// SameCheckoutOrigin compares the configured URL or local path with origin,
// without requiring the same spelling of the optional .git suffix.
func SameCheckoutOrigin(origin, remote string) bool {
	origin, remote = strings.TrimSpace(origin), strings.TrimSpace(remote)
	if filepath.IsAbs(origin) || filepath.IsAbs(remote) {
		return filepath.Clean(origin) == filepath.Clean(remote)
	}
	normalize := func(raw string) string {
		return strings.TrimSuffix(strings.TrimRight(raw, "/"), ".git")
	}
	origin, remote = normalize(origin), normalize(remote)
	return origin != "" && origin == remote
}

// ExistingSOPCheckout checks an occupied checkout target before LOOP checkout
// is allowed to modify it. An unrelated repository or a nonempty directory
// is left intact.
func ExistingSOPCheckout(ctx context.Context, dir, remote string) (bool, error) {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("检出路径 %q 不是普通目录", filepath.Base(dir))
	}
	if gitDir, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && (gitDir.IsDir() || gitDir.Mode().IsRegular()) {
		origin, err := checkoutGit(ctx, dir, "config", "--local", "--no-includes", "--get", "remote.origin.url")
		if err != nil || !SameCheckoutOrigin(origin, remote) {
			return false, domain.WithRunRecovery(fmt.Errorf("检出目录 %q 已有其他来源的仓库", filepath.Base(dir)), domain.RunRecoveryRepositoryMismatch)
		}
		return true, nil
	}
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) > 0 {
		err = fmt.Errorf("检出目录 %q 已有文件，请整理工作区后重试", filepath.Base(dir))
	}
	return false, err
}

// ContinueSOPCheckout starts the generated work branch at the conversation's
// current HEAD. Use a regular checkout so staged and unstaged edits survive.
func ContinueSOPCheckout(ctx context.Context, dir, branch string) error {
	if branch == "" {
		return nil
	}
	current, _ := checkoutGit(ctx, dir, "symbolic-ref", "--quiet", "HEAD")
	if current == "refs/heads/"+branch {
		return nil
	}
	args := []string{"checkout", "--quiet", "-b", branch}
	if _, err := checkoutGit(ctx, dir, "show-ref", "--verify", "refs/heads/"+branch); err == nil {
		args = []string{"checkout", "--quiet", branch}
	}
	if _, err := checkoutGit(ctx, dir, args...); err != nil {
		return fmt.Errorf("保留对话改动时无法切换到工作分支 %s：%w", branch, err)
	}
	return nil
}

// CleanupLocalSOPBranch removes a cancelled SOP run's local work branch from a
// shared workspace (such as a borrowed conversation checkout) without losing
// uncommitted working-tree edits. If HEAD is currently on branch, it first
// switches back to fallbackBranch (or a safe local/detached target) without
// --force before deleting the branch ref.
func CleanupLocalSOPBranch(ctx context.Context, dir, branch, fallbackBranch string) (bool, error) {
	branch = strings.TrimSpace(branch)
	if dir == "" || branch == "" {
		return false, nil
	}
	if _, err := checkoutGit(ctx, dir, "show-ref", "--verify", "refs/heads/"+branch); err != nil {
		return false, nil
	}
	current, _ := checkoutGit(ctx, dir, "symbolic-ref", "--quiet", "HEAD")
	if current == "refs/heads/"+branch {
		candidates := make([]string, 0, 4)
		if fb := strings.TrimSpace(fallbackBranch); fb != "" && fb != branch {
			candidates = append(candidates, fb)
		}
		for _, name := range []string{"main", "master"} {
			if name != branch {
				candidates = append(candidates, name)
			}
		}
		switched := false
		for _, candidate := range candidates {
			if _, err := checkoutGit(ctx, dir, "show-ref", "--verify", "refs/heads/"+candidate); err != nil {
				continue
			}
			if _, err := checkoutGit(ctx, dir, "checkout", "--quiet", candidate); err != nil {
				return false, err
			}
			switched = true
			break
		}
		if !switched {
			if _, err := checkoutGit(ctx, dir, "checkout", "--quiet", "--detach", "HEAD"); err != nil {
				return false, err
			}
		}
	}
	if _, err := checkoutGit(ctx, dir, "branch", "-D", branch); err != nil {
		return false, err
	}
	return true, nil
}

// checkoutGit reads a checkout the sandbox user controls from the platform or
// execution-machine host. safe.directory=* alone would let that repository's
// config run programs here, so it pins the repository to <dir>/.git, ignores
// the system config, and disables the config keys git executes (fsmonitor,
// hooks, pager, editor, askpass, credential helpers); config reads skip
// includes. Checkout uses the same restrictions and never forces a switch.
func checkoutGit(ctx context.Context, dir string, args ...string) (string, error) {
	gitDir, commonDir := filepath.Join(dir, ".git"), ""
	gitArgs := []string{"--git-dir=.git", "--work-tree=."}
	if info, err := os.Lstat(gitDir); err == nil && info.Mode().IsRegular() {
		root, checkout, err := openCheckoutWorkspace(ctx, dir)
		if err != nil {
			return "", err
		}
		defer root.Close()
		metadata, err := workspaceCheckoutMetadata(root, checkout)
		if err != nil {
			return "", err
		}
		gitArgs, err = linkedWorktreeGitArgs(checkout, metadata)
		if err != nil {
			return "", err
		}
		gitDir, commonDir = filepath.Join(root.Name(), metadata.dir), filepath.Join(root.Name(), metadata.common)
	}
	if run := workspaceExecutor(ctx); run != nil {
		out, err := run(ctx, dir, WorkspaceCommand{Args: append(gitArgs, args...), StdoutOnly: true})
		return strings.TrimSpace(out), err
	}
	cmd := checkoutCommand(ctx, dir, gitDir, args...)
	if commonDir != "" {
		cmd.Env = append(cmd.Env, "GIT_COMMON_DIR="+commonDir)
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func checkoutCommand(ctx context.Context, dir, gitDir string, args ...string) *exec.Cmd {
	base := []string{
		"--git-dir=" + gitDir, "--work-tree=" + dir,
		"-c", "safe.directory=*",
		"-c", "core.fsmonitor=",
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.pager=cat",
		"-c", "core.editor=true",
		"-c", "core.askPass=",
		"-c", "credential.helper=",
	}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat", "GIT_ASKPASS=", "SSH_ASKPASS=")
	return cmd
}

func uniqueLines(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !seen[line] {
			seen[line] = true
			out = append(out, line)
		}
	}
	sort.Strings(out)
	return out
}
