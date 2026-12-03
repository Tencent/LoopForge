package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"agentflow/internal/gitwork"
)

// Use a flag so an older Linux Runner helper rejects the invocation without
// falling through to its daemon startup.
const gitSSHAgentRelayCommand = "--git-ssh-agent-relay"

type dockerGitSSHRelay struct {
	dir      string
	serve    func(io.ReadWriter) error
	optional bool
}

// Enable only after real acceptance on the operator's macOS Docker setup.
func macDockerSSHRelayEnabled() bool {
	return os.Getenv("AGENTFLOW_MAC_DOCKER_SSH_RELAY") == "1"
}

func (s *dockerSandbox) gitSSHRelayPolicyError() error {
	if !s.requirements.SinglePrincipalGitSSH || s.profile.Privileged || s.requirements.ConversationRoot != "" {
		return errors.New("Docker Git SSH relay requires a non-privileged single-principal task sandbox")
	}
	if !macDockerSSHRelayEnabled() {
		return errors.New("macOS Docker Git SSH relay is disabled; use HTTPS or a native sandbox")
	}
	return nil
}

func (s *dockerSandbox) startGitSSHRelay(ctx context.Context, relay *dockerGitSSHRelay) (func(), error) {
	if err := s.gitSSHRelayPolicyError(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	root := s.gitToolsRoot
	s.mu.Unlock()
	if root == "" {
		return nil, errDockerGitToolsMountMissing
	}
	if err := installWorkspaceGitHelper(ctx, s, root); err != nil {
		return nil, fmt.Errorf("prepare Docker Git SSH relay: %w", err)
	}

	relayCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(relayCtx, "docker", "exec", "-i", "--workdir", "/", s.name,
		dockerGitToolsMount+"/bin/agentflow-helper", gitSSHAgentRelayCommand, relay.dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		_ = stdin.Close()
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Deliver EOF to the helper first so it can remove its Linux socket.
	// Bound the wait if the Docker connection is unresponsive.
	cmd.Cancel = func() error {
		_ = stdin.Close()
		return nil
	}
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start Docker Git SSH relay: %w", err)
	}

	ready, done := make(chan struct{}), make(chan struct{})
	var relayErr error
	go func() {
		defer close(done)
		var marker [1]byte
		if _, relayErr = io.ReadFull(stdout, marker[:]); relayErr == nil {
			if marker[0] == gitwork.SSHAgentRelayReady {
				close(ready)
				relayErr = relay.serve(struct {
					io.Reader
					io.Writer
				}{stdout, stdin})
			} else {
				relayErr = errors.New("unexpected Git SSH relay response")
			}
		}
		_ = stdin.Close()
		_ = stdout.Close()
		relayErr = errors.Join(relayErr, cmd.Wait())
	}()

	stop := func() {
		cancel()
		<-done
	}
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-ready:
		return stop, nil
	case <-done:
		cancel()
		if detail := conversationSetupOutput(stderr.Bytes()); detail != "" {
			return nil, fmt.Errorf("start Docker Git SSH relay: %w: %s", relayErr, detail)
		}
		return nil, fmt.Errorf("start Docker Git SSH relay: %w", relayErr)
	case <-ctx.Done():
		stop()
		return nil, ctx.Err()
	case <-timer.C:
		stop()
		return nil, fmt.Errorf("start Docker Git SSH relay: waiting for the socket timed out")
	}
}
