package runtime

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	acpTerminalMaxOutput     = 256 << 10
	acpTerminalDefaultOutput = 64 << 10
	acpTerminalMaxCalls      = 32
	acpTerminalTimeLimit     = 90 * time.Second
)

var (
	ErrACPTerminalDenied = errors.New("ACP terminal request denied")
	// The caller must quarantine the Runner workspace lease if a sandbox's
	// destruction cannot be verified. Do not retry on the same lease.
	ErrACPTerminalCleanup = errors.New("ACP terminal teardown could not be verified")
)

// An executor receives only a typed command and a relative working directory.
// It must isolate credentials, filesystem, process and network access, bound
// resources, and terminate all descendants before returning.
type ACPTerminalExecutor func(context.Context, *os.Root, string, string, io.Writer) (int, error)

type ACPTerminalBroker struct {
	mu                   sync.Mutex
	agentRoot, sessionID string
	workspace            *os.Root
	execute              ACPTerminalExecutor
	entries              map[string]*acpTerminal
	calls                int
	closed               bool
	poisoned             bool
	closeDone            chan struct{}
}

type acpTerminal struct {
	mu        sync.Mutex
	output    []byte
	limit     int
	truncated bool
	fatal     error
	code      int
	done      chan struct{}
	cancel    context.CancelFunc
}

func NewACPTerminalBroker(workspace, agentRoot, sessionID string, execute ACPTerminalExecutor) (*ACPTerminalBroker, error) {
	if execute == nil {
		return nil, ErrACPTerminalDenied
	}
	// Share the filesystem broker's root separation checks.
	fsb, err := NewACPWorkspaceFileBroker(workspace, agentRoot, sessionID)
	if err != nil {
		return nil, ErrACPTerminalDenied
	}
	defer fsb.Close()
	return newACPTerminalBroker(fsb, execute)
}

// Reuse the exact root pinned by the filesystem broker, not a pathname.
func newACPTerminalBroker(fsb *ACPWorkspaceFileBroker, execute ACPTerminalExecutor) (*ACPTerminalBroker, error) {
	if execute == nil || fsb == nil {
		return nil, ErrACPTerminalDenied
	}
	fsb.mu.Lock()
	defer fsb.mu.Unlock()
	if fsb.root == nil {
		return nil, ErrACPTerminalDenied
	}
	workspace, err := fsb.root.OpenRoot(".")
	if err != nil {
		return nil, ErrACPTerminalDenied
	}
	return &ACPTerminalBroker{workspace: workspace, agentRoot: fsb.agentRoot, sessionID: fsb.sessionID, execute: execute, entries: make(map[string]*acpTerminal), closeDone: make(chan struct{})}, nil
}

// Active remains true until release, including a completed terminal still
// holding its snapshot. Filesystem operations are serialized against it.
func (b *ACPTerminalBroker) Active() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed || b.poisoned || len(b.entries) > 0
}

func (b *ACPTerminalBroker) Close() error {
	b.mu.Lock()
	if b.closed {
		done := b.closeDone
		b.mu.Unlock()
		<-done
		b.mu.Lock()
		poisoned := b.poisoned
		b.mu.Unlock()
		if poisoned {
			return ErrACPTerminalCleanup
		}
		return nil
	}
	b.closed = true
	var entries []*acpTerminal
	for _, t := range b.entries {
		t.cancel()
		entries = append(entries, t)
	}
	b.entries = nil
	b.mu.Unlock()
	for _, t := range entries {
		<-t.done
	}
	_ = b.workspace.Close()
	b.mu.Lock()
	defer b.mu.Unlock()
	close(b.closeDone)
	if b.poisoned {
		return ErrACPTerminalCleanup
	}
	return nil
}

func (t *acpTerminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(p)
	if n >= t.limit {
		t.truncated = t.truncated || n > t.limit || len(t.output) > 0
		t.output = append(t.output[:0], p[n-t.limit:]...)
		return n, nil
	}
	if len(t.output)+n > t.limit {
		cut := len(t.output) + n - t.limit
		copy(t.output, t.output[cut:])
		t.output = t.output[:len(t.output)-cut]
		t.truncated = true
	}
	t.output = append(t.output, p...)
	return n, nil
}

func (b *ACPTerminalBroker) relativeCWD(path string) (string, error) {
	if path == "" || path == "." {
		return ".", nil
	}
	if len(path) > 4096 || strings.ContainsAny(path, "\\\x00") {
		return "", ErrACPTerminalDenied
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." {
			return "", ErrACPTerminalDenied
		}
	}
	if filepath.IsAbs(path) {
		if !acpPathWithin(b.agentRoot, path) {
			return "", ErrACPTerminalDenied
		}
		var err error
		path, err = filepath.Rel(b.agentRoot, path)
		if err != nil {
			return "", ErrACPTerminalDenied
		}
	}
	if path == "." {
		return ".", nil
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == "" || acpWorkspaceSensitiveName(part) {
			return "", ErrACPTerminalDenied
		}
	}
	return path, nil
}

// Handle processes only ACP terminal RPCs. The Grok ACP terminal client
// passes a shell command string with an empty args array. Agent-supplied
// environment is deliberately ignored, never inherited or passed to the executor.
func (b *ACPTerminalBroker) Handle(ctx context.Context, method string, raw json.RawMessage) (map[string]any, error) {
	if len(raw) > 128<<10 || !json.Valid(raw) || ctx.Err() != nil {
		return nil, ErrACPTerminalDenied
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if method == "terminal/create" {
		var req struct {
			SessionID string   `json:"sessionId"`
			Command   string   `json:"command"`
			Args      []string `json:"args"`
			Env       []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"env"`
			CWD             string          `json:"cwd"`
			OutputByteLimit *int            `json:"outputByteLimit"`
			Meta            json.RawMessage `json:"_meta"`
		}
		if decoder.Decode(&req) != nil || req.SessionID != b.sessionID || len(req.Args) != 0 ||
			len(req.Command) > 32<<10 || strings.TrimSpace(req.Command) == "" || strings.ContainsRune(req.Command, 0) ||
			len(req.Env) > 128 || !utf8.ValidString(req.Command) {
			return nil, ErrACPTerminalDenied
		}
		cwd, err := b.relativeCWD(req.CWD)
		if err != nil {
			return nil, err
		}
		limit := acpTerminalDefaultOutput
		if req.OutputByteLimit != nil {
			if *req.OutputByteLimit < 1 {
				return nil, ErrACPTerminalDenied
			}
			limit = min(*req.OutputByteLimit, acpTerminalMaxOutput)
		}
		idBytes := make([]byte, 16)
		if _, err = rand.Read(idBytes); err != nil {
			return nil, ErrACPTerminalDenied
		}
		id := hex.EncodeToString(idBytes)
		b.mu.Lock()
		if b.closed || b.poisoned || len(b.entries) != 0 || b.calls >= acpTerminalMaxCalls {
			b.mu.Unlock()
			return nil, ErrACPTerminalDenied
		}
		runCtx, cancel := context.WithTimeout(ctx, acpTerminalTimeLimit)
		t := &acpTerminal{limit: limit, done: make(chan struct{}), cancel: cancel, code: 1}
		b.entries[id] = t
		b.calls++
		b.mu.Unlock()
		go func() {
			defer close(t.done)
			defer cancel()
			code, err := b.execute(runCtx, b.workspace, cwd, req.Command, t)
			if errors.Is(err, ErrACPTerminalCleanup) {
				b.mu.Lock()
				b.poisoned = true
				b.mu.Unlock()
				t.mu.Lock()
				t.fatal = ErrACPTerminalCleanup
				t.mu.Unlock()
			}
			if err != nil || code < 0 {
				code = 1
				_, _ = io.WriteString(t, "\nACP terminal execution unavailable or cancelled\n")
			}
			t.mu.Lock()
			t.code = code
			t.mu.Unlock()
		}()
		return map[string]any{"terminalId": id}, nil
	}
	var req struct {
		SessionID  string          `json:"sessionId"`
		TerminalID string          `json:"terminalId"`
		Meta       json.RawMessage `json:"_meta"`
	}
	if decoder.Decode(&req) != nil || req.SessionID != b.sessionID || len(req.TerminalID) != 32 {
		return nil, ErrACPTerminalDenied
	}
	b.mu.Lock()
	t := b.entries[req.TerminalID]
	closed := b.closed
	b.mu.Unlock()
	if t == nil || closed {
		return nil, ErrACPTerminalDenied
	}
	switch method {
	case "terminal/wait_for_exit":
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-t.done:
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.fatal != nil {
			return nil, t.fatal
		}
		return map[string]any{"exitCode": t.code}, nil
	case "terminal/output":
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.fatal != nil {
			return nil, t.fatal
		}
		result := map[string]any{"output": strings.ToValidUTF8(string(t.output), "\uFFFD"), "truncated": t.truncated}
		select {
		case <-t.done:
			result["exitStatus"] = map[string]any{"exitCode": t.code}
		default:
		}
		return result, nil
	case "terminal/kill", "terminal/release":
		t.cancel()
		// Do not release the entry until the isolated command and all
		// descendants have stopped; this also serializes terminal calls.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-t.done:
		}
		t.mu.Lock()
		fatal := t.fatal
		t.mu.Unlock()
		if fatal != nil {
			return nil, fatal
		}
		if method == "terminal/release" {
			b.mu.Lock()
			delete(b.entries, req.TerminalID)
			b.mu.Unlock()
		}
		return map[string]any{}, nil
	default:
		return nil, ErrACPTerminalDenied
	}
}
