package runtime

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"

	"agentflow/internal/gitwork"
)

// BindGitSSH attaches a command-scoped agent for the repositories it can access.
func BindGitSSH(ctx context.Context, sandbox Sandbox, workspace string, command *CommandSpec, keys map[string]string) (func(), error) {
	return bindSandboxGitSSH(ctx, sandbox, workspace, command, keys, false)
}

func bindCommandGitSSH(ctx context.Context, sandbox Sandbox, workspace string, command *CommandSpec, credentials RunCredentials) (func(), error) {
	if slices.Contains(command.CredentialBindings, BindGitWorkspace) {
		return bindSandboxGitSSH(ctx, sandbox, workspace, command, credentials.GitSSHHostKeys, true)
	}
	if !slices.Contains(command.CredentialBindings, BindGit) {
		return func() {}, nil
	}
	return BindGitSSH(ctx, sandbox, workspace, command, credentials.GitSSHKeys)
}

func bindSandboxGitSSH(ctx context.Context, sandbox Sandbox, workspace string, command *CommandSpec, keys map[string]string, byHost bool) (func(), error) {
	return bindSandboxGitSSHOnPlatform(ctx, sandbox, workspace, command, keys, byHost, goruntime.GOOS)
}

// Explicit platform input keeps the Mac-specific binding policy covered on Linux CI.
func bindSandboxGitSSHOnPlatform(ctx context.Context, sandbox Sandbox, workspace string, command *CommandSpec, keys map[string]string, byHost bool, goos string) (func(), error) {
	if len(keys) == 0 {
		return func() {}, nil
	}
	if sandboxDriver(sandbox) == "docker" && goos == "darwin" {
		docker, ok := unwrapSandbox(sandbox).(*dockerSandbox)
		var policyErr error
		if !ok || command.NetworkIsolated {
			policyErr = fmt.Errorf("Docker Git SSH relay requires a single-principal task sandbox")
		} else {
			policyErr = docker.gitSSHRelayPolicyError()
		}
		if policyErr != nil {
			if !byHost {
				return nil, policyErr
			}
			command.environment = mergeEnvironmentMaps(command.environment, map[string]string{"GIT_ALLOW_PROTOCOL": gitwork.AllowedProtocols})
			workspaceGitSSHUnavailable(command.environment, policyErr)
			return func() {}, nil
		}
	}
	root, err := EnsureControlDirectory(filepath.Clean(workspace), "runtime")
	if err != nil {
		return nil, err
	}
	opts := gitwork.SSHSessionOptions{Root: root}
	var relay *dockerGitSSHRelay
	if sandboxDriver(sandbox) == "docker" {
		opts.ClientRoot = mcpCallGuestPath("")
		if goos == "darwin" {
			// A macOS socket on the workspace bind mount cannot be used
			// from a Linux VM. The Docker exec owns an in-container socket.
			relay = &dockerGitSSHRelay{dir: "/tmp/lf-git-ssh-" + rand.Text(), optional: byHost}
			opts.AgentSocket = relay.dir + "/agent"
		}
	}
	env := mergeEnvironmentMaps(command.environment, map[string]string{"GIT_ALLOW_PROTOCOL": gitwork.AllowedProtocols})
	start := gitwork.StartSSH
	if byHost {
		start = gitwork.StartSSHHosts
	}
	session, err := start(ctx, env, keys, opts)
	if err != nil {
		if !byHost {
			return nil, err
		}
		// Keep the conversation usable with HTTPS and surface the cause
		// when the agent tries SSH.
		workspaceGitSSHUnavailable(env, err)
	}
	command.environment = env
	if session.ServeRelay != nil {
		relay.serve = session.ServeRelay
		command.gitSSHRelay = relay
	}
	return session.Close, nil
}

func workspaceGitSSHUnavailable(env map[string]string, err error) {
	env["GIT_SSH_VARIANT"] = "ssh"
	env["GIT_SSH_COMMAND"] = "sh -c 'echo " + shellSingleQuoted("个人 Git SSH 密钥不可用："+err.Error()+"；可改用 HTTPS 地址（使用个人 Git Token）") + " >&2; exit 1' --"
}

func shellSingleQuoted(value string) string {
	return `"` + strings.NewReplacer(`"`, `'`, "`", "'", "$", "", `\`, "", "'", "").Replace(value) + `"`
}

// terminalGitSSHUnavailable is the GIT_SSH_COMMAND of a terminal whose sandbox
// cannot keep the requester's SSH agent private to that one terminal.
const terminalGitSSHUnavailable = `sh -c 'echo "当前工作区环境无法把个人 Git SSH 密钥只开放给这个终端，终端内不能直接用 SSH 访问仓库；请使用平台的提交/推送" >&2; exit 1' --`

// BindTerminalGitSSH gives one interactive terminal its requester's SSH
// identity. Unlike BindGitSSH, the agent socket never lives in the workspace:
// the workspace is shared by every terminal and Agent of the run, all running
// as the same uid, so a socket there would let anyone sign as the requester.
//
//   - bwrap: the session lives in a fresh 0700 directory under the host /tmp.
//     Every bwrap process gets its own tmpfs /tmp, and only this terminal's
//     process binds the directory back in.
//   - local: no filesystem isolation exists; the session at least stays
//     outside the workspace in a 0700 directory.
//   - docker, seatbelt and anything else share one filesystem view among all
//     processes of the workspace, so the requester's key is not offered and
//     SSH remotes fail with a hint to use the platform's submit/push.
func BindTerminalGitSSH(ctx context.Context, sandbox Sandbox, command *CommandSpec, keys map[string]string) (func(), error) {
	if len(keys) == 0 {
		return func() {}, nil
	}
	if command.environment == nil {
		command.environment = map[string]string{}
	}
	command.environment["GIT_ALLOW_PROTOCOL"] = gitwork.AllowedProtocols
	driver := sandboxDriver(sandbox)
	if driver != "bwrap" && driver != "local" {
		command.environment["GIT_SSH_VARIANT"] = "ssh"
		command.environment["GIT_SSH_COMMAND"] = terminalGitSSHUnavailable
		return func() {}, nil
	}
	root, err := os.MkdirTemp("/tmp", "lf-term-ssh-")
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(root, 0o700); err != nil {
		_ = os.RemoveAll(root)
		return nil, err
	}
	session, err := gitwork.StartSSH(ctx, command.environment, keys, gitwork.SSHSessionOptions{Root: root})
	if err != nil {
		_ = os.RemoveAll(root)
		return nil, err
	}
	if driver == "bwrap" {
		command.privateBinds = append(command.privateBinds, root)
	}
	return func() {
		session.Close()
		_ = os.RemoveAll(root)
	}, nil
}
