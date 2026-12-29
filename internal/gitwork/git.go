package gitwork

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/procwatch"
)

const (
	GitNetworkTimeoutEnv     = "AGENTFLOW_GIT_NETWORK_TIMEOUT"
	GitLowSpeedLimitEnv      = "AGENTFLOW_GIT_LOW_SPEED_LIMIT"
	GitLowSpeedTimeEnv       = "AGENTFLOW_GIT_LOW_SPEED_TIME"
	defaultGitNetworkTimeout = 60 * time.Second
	defaultGitLowSpeedLimit  = 1024
)

func gitNetworkTimeout() time.Duration {
	if d := procwatch.DurationEnv(GitNetworkTimeoutEnv, defaultGitNetworkTimeout); d > 0 {
		return d
	}
	return defaultGitNetworkTimeout
}

func withGitNetworkTimeout(ctx context.Context, args []string) (context.Context, context.CancelFunc) {
	if isGitPushArgs(args) {
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= gitNetworkTimeout() {
			return ctx, func() {}
		}
		return context.WithTimeout(ctx, gitNetworkTimeout())
	}
	return ctx, func() {}
}

func isGitPushArgs(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env":
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				continue
			}
			return args[i] == "push"
		}
	}
	return false
}

func gitLowSpeedLimit() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(GitLowSpeedLimitEnv))); err == nil && v > 0 {
		return v
	}
	return defaultGitLowSpeedLimit
}

func gitLowSpeedTime() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(GitLowSpeedTimeEnv))); err == nil && v > 0 {
		return v
	}
	return max(1, int(gitNetworkTimeout()/time.Second))
}

// Run executes git with the context's host-scoped credential helper or SSH
// key. Output is trimmed and redacted; on failure it is part of the error.
func Run(ctx context.Context, workspace string, args ...string) (string, error) {
	outerDeadline, _ := ctx.Deadline()
	ctx, cancel := withGitNetworkTimeout(ctx, args)
	ctx = context.WithValue(ctx, gitOuterDeadlineKey{}, outerDeadline)
	defer cancel()
	if run := workspaceExecutor(ctx); run != nil {
		started := time.Now().UTC()
		out, err := run(ctx, workspace, WorkspaceCommand{Args: args})
		err = gitContextError(ctx, err)
		recordGitDiagnostic(workspace, args, ctx, started, out, err)
		return strings.TrimSpace(out), err
	}
	token := TokenFrom(ctx)
	sshEnv, cleanup, err := sshCommandEnvironment(ctx, args)
	if err != nil {
		return "", err
	}
	defer cleanup()
	home, closeHome, err := privateHTTPHome(ctx)
	if err != nil {
		return "", err
	}
	defer closeHome()
	cmd := command(ctx, workspace, sshEnv, args)
	cmd.WaitDelay = time.Second
	if home != "" {
		cmd.Env = WithEnvValue(cmd.Env, "HOME", home)
	}
	started := time.Now().UTC()
	out, err := cmd.CombinedOutput()
	text := redactContextGitSecrets(ctx, Redact(strings.TrimSpace(string(out)), token))
	err = gitContextError(ctx, err)
	recordGitDiagnostic(workspace, args, ctx, started, text, err)
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%w: %s", err, text)
		}
		return text, err
	}
	return text, nil
}

// PushNetworkArgs applies the same validated HTTP safeguards on host and sandbox.
func PushNetworkArgs(args []string) []string {
	if !isGitPushArgs(args) {
		return args
	}
	return append([]string{"-c", fmt.Sprintf("http.lowSpeedLimit=%d", gitLowSpeedLimit()), "-c", fmt.Sprintf("http.lowSpeedTime=%d", gitLowSpeedTime())}, args...)
}

func gitContextError(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return errors.Join(ctx.Err(), err)
	}
	return err
}

type gitOuterDeadlineKey struct{}
type gitAttemptKey struct{}

func withGitAttempt(ctx context.Context, attempt int) context.Context {
	return context.WithValue(ctx, gitAttemptKey{}, attempt)
}
func gitAttempt(ctx context.Context) int { v, _ := ctx.Value(gitAttemptKey{}).(int); return v }

// Settings that bound a clone, read on whichever host runs it (the platform or
// an execution machine). See docs/deployment.md.
const (
	CloneStallEnv   = "AGENTFLOW_GIT_CLONE_STALL_TIMEOUT"
	CloneTimeoutEnv = "AGENTFLOW_GIT_CLONE_TIMEOUT"
)

// Watch runs a long git command (clone) like Run, but through procwatch:
// output is streamed to the context's observer, a command that stops printing
// is killed, and the error carries only the last lines of output.
func Watch(ctx context.Context, workspace string, opts procwatch.Options, args ...string) (string, error) {
	token := TokenFrom(ctx)
	opts.Redact = func(line string) string { return redactContextGitSecrets(ctx, Redact(line, token)) }
	if run := workspaceExecutor(ctx); run != nil {
		return run(ctx, workspace, WorkspaceCommand{Args: args, Watch: &opts})
	}
	sshEnv, cleanup, err := sshCommandEnvironment(ctx, args)
	if err != nil {
		return "", err
	}
	defer cleanup()
	home, closeHome, err := privateHTTPHome(ctx)
	if err != nil {
		return "", err
	}
	defer closeHome()
	text, err := procwatch.Run(ctx, func(ctx context.Context) *exec.Cmd {
		cmd := command(ctx, workspace, sshEnv, args)
		if home != "" {
			cmd.Env = WithEnvValue(cmd.Env, "HOME", home)
		}
		return cmd
	}, opts)
	if err != nil && text != "" {
		return text, fmt.Errorf("%w: %s", err, text)
	}
	return text, err
}

func command(ctx context.Context, workspace string, sshEnv map[string]string, args []string) *exec.Cmd {
	dir := CommandDir(workspace)
	credential, endpoint, remote := httpCredentialForCommand(ctx, args)
	authArgs := scopedHTTPAuthArgs(credential)
	commandArgs := append([]string{"-c", "core.fsmonitor="}, authArgs...)

	cmd := exec.CommandContext(ctx, "git", append(commandArgs, PushNetworkArgs(args)...)...)
	cmd.Dir = dir
	cmd.Env = WithEnvValue(Env(""), "PWD", dir)
	if len(sshEnv) == 0 {
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_GLOBAL", os.DevNull)
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_NOSYSTEM", "1")
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_PARAMETERS", "")
		urlHost := ""
		if remote != nil {
			// The Git transport can send the original IPv6 authority to the helper.
			urlHost = strings.ToLower(remote.Host)
		}
		if endpoint.Scheme == "http" && credential.Token != "" {
			cmd.Env = WithPlainHTTPRedirectsDisabled(cmd.Env, remote)
		}
		cmd.Env = WithEnvValue(cmd.Env, gitHTTPHostEnv, endpoint.Authority)
		cmd.Env = WithEnvValue(cmd.Env, gitHTTPURLHostEnv, urlHost)
		cmd.Env = WithEnvValue(cmd.Env, gitHTTPSchemeEnv, endpoint.Scheme)
		cmd.Env = WithEnvValue(cmd.Env, gitHTTPUserEnv, credential.Username)
		cmd.Env = WithEnvValue(cmd.Env, gitHTTPPassEnv, credential.Token)
	}
	if len(sshEnv) > 0 {
		// Do not let URL rewrites switch a managed SSH operation to another
		// transport. SSH itself only connects to the requested pinned host.
		cmd.Env = WithEnvValue(cmd.Env, "GIT_ALLOW_PROTOCOL", "ssh")
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_GLOBAL", os.DevNull)
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_NOSYSTEM", "1")
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CONFIG_PARAMETERS", "")
		for k, v := range sshEnv {
			cmd.Env = WithEnvValue(cmd.Env, k, v)
		}
	}
	// A run without a checkout must not discover the platform's own .git
	// when the operator keeps workspaces below a source checkout.
	if absolute, err := filepath.Abs(dir); err == nil {
		cmd.Env = WithEnvValue(cmd.Env, "GIT_CEILING_DIRECTORIES", filepath.Dir(absolute))
	}
	return cmd
}

// C runs `git -C workspace args...`.
func C(ctx context.Context, workspace string, args ...string) (string, error) {
	if HasWorkspaceExecutor(ctx) {
		return Run(ctx, workspace, args...)
	}
	return Run(ctx, workspace, append([]string{"-C", workspace}, args...)...)
}

// RevParse resolves ref to a commit SHA.
func RevParse(ctx context.Context, workspace, ref string) (string, bool) {
	out, err := C(ctx, workspace, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(out), true
}

// FetchBranch updates the exact origin tracking ref, regardless of the clone's
// fetch refspec.
func FetchBranch(ctx context.Context, workspace, branch string, options ...string) error {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil
	}
	args := append([]string{"fetch"}, options...)
	refspec := "+refs/heads/" + branch + ":refs/remotes/origin/" + branch
	_, err := C(ctx, workspace, append(args, "origin", refspec)...)
	return err
}

func IsShallowRepository(ctx context.Context, workspace string) (bool, error) {
	shallow, err := C(ctx, workspace, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, fmt.Errorf("check Git history depth: %w", err)
	}
	return shallow == "true", nil
}

// FetchBranchHistory restores ancestry before operations that depend on it.
// On a full checkout it runs the same fetch as FetchBranch.
func FetchBranchHistory(ctx context.Context, workspace, branch string, options ...string) error {
	shallow, err := IsShallowRepository(ctx, workspace)
	if err != nil {
		return err
	}
	if shallow {
		options = append([]string{"--unshallow"}, options...)
	}
	return FetchBranch(ctx, workspace, branch, options...)
}

// TrackRemoteBranches lets push -u create the remote-tracking ref for a work
// branch even when the clone fetched only the base branch.
func TrackRemoteBranches(ctx context.Context, workspace string) error {
	if _, err := C(ctx, workspace, "remote", "set-branches", "origin", "*"); err != nil {
		return fmt.Errorf("track remote heads: %w", err)
	}
	return nil
}
