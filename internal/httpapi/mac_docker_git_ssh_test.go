package httpapi

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestMacDockerGitSSHRelayOnLiveDaemon(t *testing.T) {
	if goruntime.GOOS != "darwin" || os.Getenv("AGENTFLOW_SANDBOX_SMOKE") != "1" {
		t.Skip("run with AGENTFLOW_SANDBOX_SMOKE=1 on a macOS Runner with Docker")
	}
	image := os.Getenv("AGENTFLOW_ISOLATED_IMAGE")
	if image == "" {
		t.Fatal("set AGENTFLOW_ISOLATED_IMAGE to a local image with Git and OpenSSH")
	}
	t.Setenv("AGENTFLOW_DOCKER_NETWORK", "")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if output, err := exec.CommandContext(ctx, "docker", "image", "inspect", image).CombinedOutput(); err != nil {
		t.Fatalf("expected the test image on the local Docker daemon: %v (%s)", err, output)
	}
	remote, privateKey, bare, pins := localSSHGit(t, nil)
	origin, err := gitwork.ParseSSHRemote(remote)
	if err != nil {
		t.Fatal(err)
	}
	host := os.Getenv("AGENTFLOW_DOCKER_TEST_HOST")
	if host == "" {
		host = "host.docker.internal"
	}
	endpoint := net.JoinHostPort(host, origin.Port)
	remote = "ssh://git@" + endpoint + "/team/app.git"
	contents, err := os.ReadFile(pins)
	if err != nil {
		t.Fatal(err)
	}
	_, _, serverKey, _, _, err := ssh.ParseKnownHosts(contents)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pins, []byte(knownhosts.Line([]string{endpoint}, serverKey)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(gitwork.SSHKnownHostsEnv, pins)

	// Colima shares the checkout with the VM and normally skips /var/folders.
	root, err := os.MkdirTemp(".", ".mac-docker-git-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	workspace, err := filepath.Abs(filepath.Join(root, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	profile := domain.SandboxProfile{Driver: domain.SandboxDriverDocker, ReadOnlyRootFS: true}
	resources := runtime.SandboxResources{Dockerfile: domain.DockerfileDefinition{Content: runtime.IsolatedDockerfile}}
	id := fmt.Sprintf("mac-docker-git-%d", time.Now().UnixNano())
	sandbox, err := runtime.OpenRemoteSandbox(ctx, id, workspace, profile, runtime.SandboxRequirements{}, resources)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := sandbox.Close(cleanup); err != nil {
			t.Error(err)
		}
	})

	// Shared LOOP preparation executes Git inside the sandbox with a
	// repository-scoped key.
	creds := runtime.RunCredentials{GitSSHKeys: map[string]string{remote: privateKey}}
	gitCtx := runtime.WithSandboxGit(ctx, sandbox, creds)
	if output, err := gitwork.Run(gitCtx, workspace, "clone", "--", remote, "managed"); err != nil {
		t.Fatalf("LOOP SSH checkout from Docker: %v (%s)", err, output)
	}
	// Conversation agents use host-scoped keys and discover their own URLs.
	creds = runtime.RunCredentials{GitSSHHostKeys: map[string]string{endpoint: privateKey}}
	conversation := runtime.WithSandboxCredentials(sandbox, creds)
	for _, args := range [][]string{
		{"git", "clone", "--", remote, "agent"},
		{"git", "-C", "agent", "fetch", "origin", "main"},
		{"git", "-C", "agent", "push", "origin", "HEAD:refs/heads/docker-ssh-test"},
	} {
		command := runtime.CommandSpec{Argv: args, CredentialBindings: []runtime.CredentialBinding{runtime.BindGitWorkspace}}
		if output, err := conversation.Exec(ctx, command, nil); err != nil {
			t.Fatalf("Docker %v: %v (%s)", args, err, output)
		}
	}
	if got, want := sshTestGit(t, bare, "--git-dir=.", "rev-parse", "refs/heads/docker-ssh-test"),
		sshTestGit(t, filepath.Join(workspace, "managed"), "rev-parse", "HEAD"); got != want {
		t.Fatalf("pushed %s, want checkout commit %s", got, want)
	}

	nodeCtx, stopNode := context.WithCancel(ctx)
	defer stopNode()
	node := runtime.CommandSpec{Argv: []string{"sh", "-ec",
		"git ls-remote \"$1\" HEAD && touch node-git-ready && sleep 30", "git-node", remote}}
	stopSSH, err := runtime.BindRunGitTransport(nodeCtx, sandbox, workspace, &node, map[string]string{remote: privateKey})
	if err != nil {
		t.Fatal(err)
	}
	defer stopSSH()
	nodeDone := make(chan error, 1)
	go func() {
		_, err := sandbox.Exec(nodeCtx, node, nil)
		nodeDone <- err
	}()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(filepath.Join(workspace, "node-git-ready")); err == nil {
			break
		}
		select {
		case err := <-nodeDone:
			t.Fatalf("node exited before completing Git SSH: %v", err)
		case <-tick.C:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	stopNode()
	if err := <-nodeDone; err == nil {
		t.Fatal("expected the Git node to be cancelled")
	}

	command := runtime.CommandSpec{Argv: []string{"sh", "-ec", "for dir in /tmp/lf-git-ssh-*; do test ! -e \"$dir\"; done"}}
	if output, err := sandbox.Exec(ctx, command, nil); err != nil {
		t.Fatalf("a Docker command left an SSH relay behind: %v (%s)", err, output)
	}
}
