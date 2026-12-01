package gitwork

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh/agent"
)

// SSHAgentRelayReady precedes the agent protocol on the helper's stdout.
const SSHAgentRelayReady = '\n'

// RunSSHAgentRelay listens on a socket local to the sandbox. The open stdin
// stream owns the listener's lifetime. Only SSH agent messages cross the stream.
func RunSSHAgentRelay(dir string, in io.Reader, out io.Writer) error {
	dir = filepath.Clean(dir)
	if filepath.Dir(dir) != "/tmp" {
		return fmt.Errorf("Git SSH agent relay directory must be directly under /tmp")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	listener, err := net.Listen("unix", filepath.Join(dir, "agent"))
	if err != nil {
		return err
	}
	defer listener.Close()

	// A single reader forwards responses and detects EOF even when no SSH
	// client is connected. agent.NewClient serializes requests on the stream.
	responses, writer := io.Pipe()
	defer responses.Close()
	agentClient := agent.NewClient(struct {
		io.Reader
		io.Writer
	}{responses, out})
	if _, err := out.Write([]byte{SSHAgentRelayReady}); err != nil {
		return err
	}
	stop := serveSSHAgent(listener, agentClient)
	defer stop()
	_, err = io.Copy(writer, in)
	_ = writer.CloseWithError(err)
	return err
}
