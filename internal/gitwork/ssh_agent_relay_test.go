package gitwork

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func TestSSHAgentRelaySignsWithSessionKey(t *testing.T) {
	t.Setenv(SSHKnownHostsEnv, "")
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.MarshalPrivateKey(private, "Git SSH relay test")
	if err != nil {
		t.Fatal(err)
	}

	dir := "/tmp/lf-git-ssh-test-" + rand.Text()
	socket := filepath.Join(dir, "agent")
	root := t.TempDir()
	env := make(map[string]string)
	session, err := StartSSH(t.Context(), env, map[string]string{
		"git@github.com:team/repo.git": string(pem.EncodeToMemory(key)),
	}, SSHSessionOptions{Root: root, ClientRoot: "/workspace/runtime", AgentSocket: socket})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 1 {
		t.Fatalf("SSH configuration directory: %v %v", files, err)
	}
	config, err := os.ReadFile(filepath.Join(root, files[0].Name(), "config"))
	if err != nil || !strings.Contains(string(config), "IdentityAgent "+socket+"\n") {
		t.Fatalf("SSH configuration does not point to its sandbox socket: %s (%v)", config, err)
	}
	if _, err := os.Stat(filepath.Join(root, files[0].Name(), "agent")); !os.IsNotExist(err) {
		t.Fatalf("relay should not open a socket in the shared directory: %v", err)
	}
	if session.ServeRelay == nil {
		t.Fatal("missing host side of Git SSH relay")
	}

	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	deadline := time.Now().Add(5 * time.Second)
	_ = host.SetDeadline(deadline)
	_ = guest.SetDeadline(deadline)
	done := make(chan error, 1)
	go func() { done <- RunSSHAgentRelay(dir, guest, guest) }()
	var ready [1]byte
	if _, err := io.ReadFull(host, ready[:]); err != nil || ready[0] != SSHAgentRelayReady {
		t.Fatalf("relay readiness marker: %q (%v)", ready, err)
	}
	go func() { _ = session.ServeRelay(host) }()

	conn, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)
	client := agent.NewClient(conn)
	keys, err := client.List()
	if err != nil || len(keys) != 1 || ssh.FingerprintSHA256(keys[0]) != ssh.FingerprintSHA256(publicKey) {
		t.Fatalf("sandbox agent must offer the session's key: %d keys (%v)", len(keys), err)
	}
	message := []byte("Git SSH test request")
	signature, err := client.Sign(publicKey, message)
	if err != nil {
		t.Fatal(err)
	}
	if err := publicKey.Verify(message, signature); err != nil {
		t.Fatal(err)
	}

	// Runner shutdown must also close clients that leave the socket open.
	_ = host.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relay stayed open after the Docker connection closed")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("sandbox agent directory remained after EOF: %v", err)
	}
	if _, err := client.List(); err == nil {
		t.Fatal("SSH client can still use the relay after EOF")
	}
}
