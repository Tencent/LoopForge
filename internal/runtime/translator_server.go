package runtime

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
)

// TranslatorServer is a running protocol translator. It is bound to an
// ephemeral port and guarded by a per-invocation bearer token, so a sandbox
// CLI is the only caller that can reach it.
type TranslatorServer struct {
	// LoopbackURL is the address on the runner host (127.0.0.1:port).
	LoopbackURL string
	// authToken is the bearer token the CLI must present.
	authToken string
	server    *http.Server
	listener  net.Listener
}

// NewAuthToken returns a random bearer token for a single translator instance.
func NewAuthToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	}
	return hex.EncodeToString(b[:])
}

// StartTranslator starts a translator for target, listening on all interfaces
// so Docker sandboxes can reach it through host-gateway. The returned server
// must be closed by the caller.
func StartTranslator(target TranslateTarget, harnessAuth string) (*TranslatorServer, error) {
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: NewTranslator(target, harnessAuth)}
	go func() { _ = server.Serve(listener) }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return &TranslatorServer{
		LoopbackURL: "http://127.0.0.1:" + port,
		authToken:   harnessAuth,
		server:      server,
		listener:    listener,
	}, nil
}

// SandboxURL is the address a sandbox CLI uses to reach this translator. Docker
// sandboxes reach the host through host-gateway; native and bwrap sandboxes
// share the host loopback.
func (s *TranslatorServer) SandboxURL(driver string) string {
	if s == nil {
		return ""
	}
	if driver == "docker" {
		_, port, _ := net.SplitHostPort(s.listener.Addr().String())
		return "http://host.docker.internal:" + port
	}
	return s.LoopbackURL
}

// Close stops the translator and releases its port.
func (s *TranslatorServer) Close() error {
	if s == nil {
		return nil
	}
	if s.server != nil {
		_ = s.server.Close()
	}
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

// harnessNativeProtocol returns the fixed wire protocol of a built-in harness
// that the translator can adapt. It returns "" for flexible agent CLIs (which
// the platform reconfigures), for Codex (Responses, translation reserved) and
// for special harnesses (CodeBuddy, mock).
func harnessNativeProtocol(kind string) string {
	switch kind {
	case "claude-code":
		return AgentCLIProtocolMessages
	default:
		return ""
	}
}

// NeedsTranslation reports whether a fixed-protocol harness must go through the
// Messages↔Chat Completions translator to consume a provider of the given
// protocol.
func NeedsTranslation(kind, providerProtocol string) bool {
	native := harnessNativeProtocol(kind)
	if native == "" {
		return false // flexible or special harness
	}
	protocol := normalizeProviderProtocol(providerProtocol)
	return protocol != "" && protocol != native
}

func normalizeProviderProtocol(protocol string) string {
	switch protocol {
	case AgentCLIProtocolChat, AgentCLIProtocolMessages:
		return protocol
	}
	return ""
}
