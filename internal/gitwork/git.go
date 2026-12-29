package gitwork

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/procwatch"
)

// Run executes git with the context's host-scoped credential helper or SSH
// key. Output is trimmed and redacted; on failure it is part of the error.
func Run(ctx context.Context, workspace string, args ...string) (string, error) {
	if run := workspaceExecutor(ctx); run != nil {
		out, err := run(ctx, workspace, WorkspaceCommand{Args: args})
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
	if isGitPushArgs(args) {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, gitNetworkTimeout())
		defer cancel()
	}
	cmd := command(ctx, workspace, sshEnv, args)
	if home != "" {
		cmd.Env = WithEnvValue(cmd.Env, "HOME", home)
	}
	out, err := cmd.CombinedOutput()
	text := redactContextGitSecrets(ctx, Redact(strings.TrimSpace(string(out)), token))
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%w: %s", err, text)
		}
		return text, err
	}
	return text, nil
}

// Settings that bound a clone, read on whichever host runs it (the platform or
// an execution machine). See docs/deployment.md.
const (
	CloneStallEnv         = "AGENTFLOW_GIT_CLONE_STALL_TIMEOUT"
	CloneTimeoutEnv       = "AGENTFLOW_GIT_CLONE_TIMEOUT"
	NetworkTimeoutEnv     = "AGENTFLOW_GIT_NETWORK_TIMEOUT"
	defaultNetworkTimeout = 2 * time.Minute
)

func gitNetworkTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv(NetworkTimeoutEnv))
	if raw == "" {
		return defaultNetworkTimeout
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return defaultNetworkTimeout
}

func isGitPushArgs(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-c" || arg == "-C" {
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return arg == "push"
	}
	return false
}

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
		if isGitPushArgs(args) {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, gitNetworkTimeout())
			defer cancel()
		}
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
	if isGitPushArgs(args) {
		commandArgs = append(commandArgs, "-c", "http.lowSpeedLimit=1000", "-c", "http.lowSpeedTime=30")
	}
	cmd := exec.CommandContext(ctx, "git", append(commandArgs, args...)...)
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
