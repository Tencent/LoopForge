package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"agentflow/internal/domain"
)

// GrokWorkspaceTurn is a typed, owner-scoped ACP turn. The real workspace,
// executable, terminal implementation and OAuth profile are resolved by the
// Runner; none are supplied by the model or the API's generic argv path.
type GrokWorkspaceTurn struct {
	Model        string `json:"model"`
	SessionID    string `json:"sessionId"`
	SystemPrompt string `json:"systemPrompt,omitempty"`
	Prompt       string `json:"prompt"`
	Resume       bool   `json:"resume,omitempty"`
}

func (t GrokWorkspaceTurn) valid() bool {
	return (GrokTextTurn{Model: t.Model, SessionID: t.SessionID, SystemPrompt: t.SystemPrompt, Prompt: t.Prompt, Resume: t.Resume}).valid()
}

// Frozen native profiles only. ACP uses a stricter, disposable terminal
// sandbox, never a generic Docker/environment/privileged substitute.
func GrokACPWorkspaceSandboxSupported(spec *domain.RunnerSandboxSpec) bool {
	if spec == nil {
		return false
	}
	p := spec.Profile
	return (p.Driver == domain.SandboxDriverNative || p.Driver == domain.SandboxDriverBwrap) && !p.Privileged && !p.NetworkDisabled && len(p.Environment) == 0 && !p.HasCPUMemoryLimits() && p.StorageMiB == 0 && spec.Dockerfile == nil && p.Dockerfile == nil && p.DockerfileID == "" && strings.TrimSpace(p.Toolchain) == ""
}

var grokACPNativeSession = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
var ErrGrokACPSessionMissing = errors.New("Grok ACP native session is missing")
var errGrokACPProtocol = errors.New("Grok returned an invalid or unexpected ACP message")

type grokACPFrame struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

// grokACPWritePermission grants only allow_once for the exact Write tool
// schema observed on the pinned public Grok Build. The broker subsequently
// enforces path, version, size and session checks on the actual fs RPC;
// permission is not authority to bypass any of them.
func grokACPWritePermission(b *ACPWorkspaceFileBroker, params json.RawMessage) (map[string]string, string) {
	deny := map[string]string{"outcome": "cancelled"}
	if b == nil || len(params) > 6*acpWorkspaceMaxText+8192 {
		return deny, "invalid broker or size"
	}
	var req struct {
		SessionID string `json:"sessionId"`
		ToolCall  struct {
			Kind     string          `json:"kind"`
			RawInput json.RawMessage `json:"rawInput"`
		} `json:"toolCall"`
		Options []struct {
			Kind     string `json:"kind"`
			OptionID string `json:"optionId"`
		} `json:"options"`
	}
	if json.Unmarshal(params, &req) != nil || len(req.Options) > 8 {
		return deny, "invalid permission envelope"
	}
	if req.SessionID != b.sessionID {
		return deny, "foreign session"
	}
	if req.ToolCall.Kind != "edit" {
		// Keep diagnostics categorical, never expose provider-controlled payloads.
		switch req.ToolCall.Kind {
		case "read", "execute", "delete", "move", "search", "think", "fetch", "switch_mode", "other":
			return deny, "unsupported permission kind " + req.ToolCall.Kind
		}
		return deny, "unknown permission kind"
	}
	var raw struct {
		Variant string  `json:"variant"`
		Path    string  `json:"file_path"`
		Content *string `json:"content"`
	}
	dec := json.NewDecoder(bytes.NewReader(req.ToolCall.RawInput))
	dec.DisallowUnknownFields()
	if dec.Decode(&raw) != nil || raw.Variant != "Write" || raw.Content == nil || !acpWorkspaceText(*raw.Content) {
		return deny, "unsupported write payload"
	}
	if _, err := b.relativePath(raw.Path); err != nil {
		return deny, "disallowed write path"
	}
	id := ""
	seen := map[string]bool{}
	for _, opt := range req.Options {
		if !grokACPNativeSession.MatchString(opt.OptionID) || seen[opt.OptionID] {
			return deny, "invalid or duplicate option"
		}
		seen[opt.OptionID] = true
		if opt.Kind != "allow_once" {
			continue
		}
		if id != "" || !grokACPNativeSession.MatchString(opt.OptionID) {
			return deny, "ambiguous allow-once option"
		}
		id = opt.OptionID
	}
	if id == "" {
		return deny, "missing allow-once option"
	}
	return map[string]string{"outcome": "selected", "optionId": id}, ""
}

func runGrokACPProtocol(ctx context.Context, in io.Reader, out io.Writer, workspace, agentRoot string, turn GrokWorkspaceTurn, resumeID string, persist func(string) error, execute ACPTerminalExecutor, sink EventSink) (turnErr error) {
	// The pinned public ACP CLI accepts system policy as session metadata.
	if !turn.valid() || execute == nil || (turn.Resume && !grokACPNativeSession.MatchString(resumeID)) || (!turn.Resume && resumeID != "") {
		return errGrokACPProtocol
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The real launcher must pass child-process pipes (io.Closers).
	stopClose := context.AfterFunc(ctx, func() {
		if c, ok := in.(io.Closer); ok {
			_ = c.Close()
		}
		if c, ok := out.(io.Closer); ok {
			_ = c.Close()
		}
	})
	defer stopClose()
	const maxWireBytes = 32 << 20
	const maxRPC = 512
	sent, calls := 0, 0
	var sendMu sync.Mutex
	var pending sync.WaitGroup
	var waiting atomic.Bool
	defer func() { cancel(); pending.Wait() }()
	send := func(frame map[string]any) error {
		sendMu.Lock()
		defer sendMu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		frame["jsonrpc"] = "2.0"
		data, err := json.Marshal(frame)
		if err != nil || len(data)+1 > maxWireBytes-sent {
			return errGrokACPProtocol
		}
		data = append(data, '\n')
		n, err := out.Write(data)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if n != len(data) {
			return io.ErrShortWrite
		}
		sent += n
		return nil
	}
	replyRPC := func(id json.RawMessage, result map[string]any, callErr error) error {
		reply := map[string]any{"id": id}
		if errors.Is(callErr, ErrACPWorkspaceFileNotFound) {
			reply["error"] = map[string]any{"code": -32002, "message": "Resource not found"}
		} else if callErr != nil {
			reply["error"] = map[string]any{"code": -32602, "message": "ACP request denied"}
		} else {
			reply["result"] = result
		}
		return send(reply)
	}
	request := func(id int, method string, params map[string]any) error {
		return send(map[string]any{"id": id, "method": method, "params": params})
	}
	if err := request(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{"fs": map[string]bool{"readTextFile": true, "writeTextFile": true}, "terminal": true}, "clientInfo": map[string]string{"name": "LoopForge", "version": "1"}}); err != nil {
		return err
	}
	var fsb *ACPWorkspaceFileBroker
	var terminal *ACPTerminalBroker
	defer func() {
		if terminal != nil {
			if err := terminal.Close(); err != nil {
				turnErr = err
			}
		}
		if fsb != nil {
			_ = fsb.Close()
		}
	}()
	var stream ClaudeStream
	emit := func(lines []string) {
		if sink != nil {
			for _, line := range lines {
				sink(domain.TelemetryEvent{Name: "process.stdout", Provider: "grok", Message: line})
			}
		}
	}
	var answer strings.Builder
	lastPermissionDenial := ""
	session := ""
	expected := "1"
	defer func() {
		if errors.Is(turnErr, errGrokACPProtocol) {
			turnErr = fmt.Errorf("%w (ACP stage %s)", turnErr, expected)
		}
	}()
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 8192), 8<<20)
	total := 0
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := scanner.Bytes()
		total += len(line)
		if total > maxWireBytes {
			return errGrokACPProtocol
		}
		var frame grokACPFrame
		if json.Unmarshal(line, &frame) != nil || frame.JSONRPC != "2.0" {
			return fmt.Errorf("%w: invalid wire frame", errGrokACPProtocol)
		}
		if frame.Method != "" {
			if len(frame.ID) > 0 {
				calls++
				if calls > maxRPC {
					return errGrokACPProtocol
				}
				if string(frame.ID) == "null" || !json.Valid(frame.ID) {
					return errGrokACPProtocol
				}
				// Waiting must not block the agent's concurrent kill request.
				// At most one wait goroutine may be outstanding.
				if expected == "3" && terminal != nil && frame.Method == "terminal/wait_for_exit" {
					if !waiting.CompareAndSwap(false, true) {
						if err := replyRPC(frame.ID, nil, ErrACPTerminalDenied); err != nil {
							return err
						}
						continue
					}
					pending.Add(1)
					go func(id, params json.RawMessage, b *ACPTerminalBroker) {
						defer pending.Done()
						defer waiting.Store(false)
						result, err := b.Handle(ctx, "terminal/wait_for_exit", params)
						if replyRPC(id, result, err) != nil {
							cancel()
						}
					}(frame.ID, frame.Params, terminal)
					continue
				}
				// No tool calls are serviced until the negotiated session has
				// been validated and the prompt phase has begun.
				var result map[string]any
				callErr := ErrACPWorkspaceDenied
				if expected == "3" && fsb != nil && terminal != nil {
					switch {
					case strings.HasPrefix(frame.Method, "fs/") && !terminal.Active():
						result, callErr = fsb.Handle(frame.Method, frame.Params)
					case strings.HasPrefix(frame.Method, "terminal/"):
						result, callErr = terminal.Handle(ctx, frame.Method, frame.Params)
					case frame.Method == "session/request_permission":
						result = map[string]any{"outcome": map[string]string{"outcome": "cancelled"}}
						lastPermissionDenial = "terminal active"
						if !terminal.Active() {
							decision, reason := grokACPWritePermission(fsb, frame.Params)
							lastPermissionDenial = reason
							result = map[string]any{"outcome": decision}
						}
						callErr = nil
					}
				}
				if err := replyRPC(frame.ID, result, callErr); err != nil {
					return err
				}
				continue
			}
			if frame.Method != "session/update" {
				continue
			}
			var n struct {
				SessionID string `json:"sessionId"`
				Update    struct {
					Kind    string          `json:"sessionUpdate"`
					Content json.RawMessage `json:"content"`
				} `json:"update"`
			}
			if json.Unmarshal(frame.Params, &n) != nil {
				return errGrokACPProtocol
			}
			// A load may replay old updates; never emit them into the
			// current turn. Metadata before session/new is ignored.
			if expected != "3" {
				continue
			}
			if n.SessionID != session {
				return errGrokACPProtocol
			}
			if n.Update.Kind == "agent_message_chunk" {
				var content struct{ Type, Text string }
				if json.Unmarshal(n.Update.Content, &content) != nil || content.Type != "text" {
					return fmt.Errorf("%w: invalid message chunk", errGrokACPProtocol)
				}
				if answer.Len()+len(content.Text) > 1<<20 {
					return errGrokACPProtocol
				}
				answer.WriteString(content.Text)
				emit(stream.Delta("grok-acp-answer", "text", content.Text))
			}
			continue
		}
		if string(frame.ID) != expected || len(frame.Error) != 0 && string(frame.Error) != "null" || len(frame.Result) == 0 {
			// The pinned Grok CLI reports provider throttling as -32003
			// during session/prompt. Recognize the observed code/message
			// pair only on the matching error response; never expose
			// provider text or turn a failed/partially executed turn into success.
			if expected == "3" && string(frame.ID) == expected && len(frame.Result) == 0 {
				var rpcErr struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				}
				if json.Unmarshal(frame.Error, &rpcErr) == nil && rpcErr.Code == -32003 && strings.Contains(strings.ToLower(rpcErr.Message), "rate limit") {
					return fmt.Errorf("%w: Grok ACP provider rate limit (JSON-RPC -32003)", errGrokACPProtocol)
				}
			}
			return fmt.Errorf("%w: response mismatch or RPC error", errGrokACPProtocol)
		}
		switch expected {
		case "1":
			var result struct {
				ProtocolVersion   int `json:"protocolVersion"`
				AgentCapabilities struct {
					LoadSession bool `json:"loadSession"`
				} `json:"agentCapabilities"`
			}
			if json.Unmarshal(frame.Result, &result) != nil || result.ProtocolVersion != 1 || (turn.Resume && !result.AgentCapabilities.LoadSession) {
				return errGrokACPProtocol
			}
			params := map[string]any{"cwd": agentRoot, "mcpServers": []any{}}
			if strings.TrimSpace(turn.SystemPrompt) != "" {
				params["_meta"] = map[string]string{"systemPromptOverride": turn.SystemPrompt}
			}
			method := "session/new"
			if turn.Resume {
				method = "session/load"
				params["sessionId"] = resumeID
			}
			expected = "2"
			if err := request(2, method, params); err != nil {
				return err
			}
		case "2":
			var result struct {
				SessionID string `json:"sessionId"`
				Models    struct {
					CurrentModelID string `json:"currentModelId"`
				} `json:"models"`
			}
			if json.Unmarshal(frame.Result, &result) != nil {
				return errGrokACPProtocol
			}
			session = result.SessionID
			if turn.Resume && session == "" {
				session = resumeID
			}
			if !grokACPNativeSession.MatchString(session) || (turn.Resume && session != resumeID) || result.Models.CurrentModelID != turn.Model {
				return fmt.Errorf("%w: session/model mismatch", errGrokACPProtocol)
			}
			var err error
			fsb, err = NewACPWorkspaceFileBroker(workspace, agentRoot, session)
			if err != nil {
				return err
			}
			terminal, err = newACPTerminalBroker(fsb, execute)
			if err != nil {
				return err
			}
			if !turn.Resume && persist != nil {
				if err = persist(session); err != nil {
					return err
				}
			}
			emit(stream.Init(turn.SessionID, turn.Model))
			expected = "3"
			if err = request(3, "session/prompt", map[string]any{"sessionId": session, "prompt": []map[string]string{{"type": "text", "text": turn.Prompt}}}); err != nil {
				return err
			}
		case "3":
			var result struct {
				StopReason string `json:"stopReason"`
			}
			if json.Unmarshal(frame.Result, &result) != nil {
				return fmt.Errorf("%w: malformed prompt result", errGrokACPProtocol)
			}
			if result.StopReason != "end_turn" {
				// Only protocol-enumerated values are exposed; never echo arbitrary CLI text.
				switch result.StopReason {
				case "cancelled":
					if lastPermissionDenial != "" {
						return fmt.Errorf("%w: turn cancelled after permission denial (%s)", errGrokACPProtocol, lastPermissionDenial)
					}
					return fmt.Errorf("%w: turn ended with cancelled", errGrokACPProtocol)
				case "max_tokens", "max_turn_requests", "refusal":
					return fmt.Errorf("%w: turn ended with %s", errGrokACPProtocol, result.StopReason)
				}
				return fmt.Errorf("%w: unexpected stop reason", errGrokACPProtocol)
			}
			if strings.TrimSpace(answer.String()) == "" {
				return fmt.Errorf("%w: turn ended without an assistant response", errGrokACPProtocol)
			}
			// Never publish a successful turn while terminal shutdown is
			// unresolved. Close is idempotent and returns a fatal lease error.
			if terminal != nil {
				err := terminal.Close()
				terminal = nil
				if err != nil {
					return err
				}
			}
			emit(stream.Result(answer.String(), false))
			return nil
		default:
			return errGrokACPProtocol
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: unexpected end of ACP stream", errGrokACPProtocol)
}
