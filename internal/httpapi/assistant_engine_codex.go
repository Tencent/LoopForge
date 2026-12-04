package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"agentflow/internal/runtime"
)

// prepareAssistantCodexInvocation runs one chat turn on `codex app-server`.
// `codex exec --json` reports only finished items; the app server also
// streams reasoning and reply deltas over its stdio JSON-RPC.
func prepareAssistantCodexInvocation(o assistantEngineInvocationOpts) (assistantCLIInvocation, error) {
	servers, err := readAssistantMCPServers(o.Config)
	if err != nil {
		return assistantCLIInvocation{}, err
	}
	thread := ""
	if o.Resume {
		if thread = readCodexThread(o.Root, o.SessionID); thread == "" || !codexConfigKeyRe.MatchString(thread) {
			return assistantCLIInvocation{resumeMissing: true}, nil
		}
	}
	guard := filepath.Join(o.Root, "codex-native-guard.py")
	if err = os.WriteFile(guard, []byte(assistantCodexGuard), 0o600); err != nil {
		return assistantCLIInvocation{}, err
	}
	argv := []string{o.Bin, "app-server", "-c", `web_search="disabled"`}
	for _, feature := range codexAssistantDisabledFeatures {
		if o.Workspace && (feature == "shell_tool" || feature == "unified_exec" || feature == "apply_patch_freeform" || feature == "view_image") {
			continue
		}
		argv = append(argv, "-c", "features."+feature+"=false")
	}
	if !o.Workspace {
		argv = append(argv, codexAssistantGuardArgs(guard)...)
	}
	argv = append(argv, codexAssistantMCPArgs(servers)...)
	if effort := strings.TrimSpace(o.Effort); effort != "" {
		argv = append(argv, "-c", "model_reasoning_effort="+strconv.Quote(effort))
	}
	argv = runtime.WithCodexContextWindow(argv, runtime.CodexModelContextWindow(o.User.Models, o.Model))
	// BindCodex inserts its provider overrides before the last argument.
	argv = append(argv, "--stdio")
	stdin, input, err := os.Pipe()
	if err != nil {
		return assistantCLIInvocation{}, err
	}
	server := &codexAppServer{input: input, opts: o, resume: thread, pending: map[string]string{}, started: map[string]bool{}}
	server.request("initialize", map[string]any{"clientInfo": map[string]string{"name": "agentflow", "title": "AgentFlow", "version": "1"}})
	return assistantCLIInvocation{
		command:     runtime.CommandSpec{Argv: argv, Provider: "codex", CredentialBindings: []runtime.CredentialBinding{runtime.BindCodex}, Stdin: stdin},
		credentials: runtime.RunCredentials{Codex: o.User},
		sessionRef:  thread,
		translate:   server.translate,
		finish: func(ok bool) {
			server.closeInput()
			_ = stdin.Close()
			if !o.ReviewOnly && server.threadID != "" && codexConfigKeyRe.MatchString(server.threadID) {
				_ = writeCodexThread(o.Root, o.SessionID, server.threadID)
			}
		},
	}, nil
}

// codexAppServer drives one turn: initialize, thread/start (or
// thread/resume), turn/start, then closes stdin on turn/completed so the
// server exits. translate runs on the process's stdout goroutine and rewrites
// notifications as the CodeBuddy-style stream-json lines the chat pipeline
// parses: deltas become stream_event blocks, finished messages and reasoning
// become assistant blocks, tool items become tool_use / tool_result, and the
// turn's end becomes the result line.
type codexAppServer struct {
	input        *os.File
	inputOnce    sync.Once
	opts         assistantEngineInvocationOpts
	resume       string
	nextID       int
	pending      map[string]string
	threadID     string
	turnID       string
	turnPending  bool
	turnAccepted bool
	lastMessage  string
	turnError    string
	usage        map[string]any
	usageSum     codexTokenUsage
	usageTotal   *codexTokenUsage
	started      map[string]bool

	resumeProvider string
	// block is the key of the open stream_event content block.
	block string
}

type codexRPCMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type codexAppItem struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Summary   []string        `json:"summary"`
	Content   []string        `json:"content"`
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Status    string          `json:"status"`
	Error     json.RawMessage `json:"error"`
	Command   string          `json:"command"`
	Query     string          `json:"query"`
	Changes   json.RawMessage `json:"changes"`
	ExitCode  *int            `json:"exitCode"`
}

func codexLine(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func (s *codexAppServer) write(message map[string]any) {
	data, err := json.Marshal(message)
	if err != nil {
		return
	}
	// A failed write means the server already exited; its exit status reports why.
	_, _ = s.input.Write(append(data, '\n'))
}

func (s *codexAppServer) request(method string, params any) {
	s.nextID++
	s.pending[strconv.Itoa(s.nextID)] = method
	s.write(map[string]any{"id": s.nextID, "method": method, "params": params})
}

func (s *codexAppServer) closeInput() {
	s.inputOnce.Do(func() { _ = s.input.Close() })
}

// fail ends the turn with an error line the pipeline reports.
func (s *codexAppServer) fail(message string) []string {
	s.closeInput()
	return append(s.closeBlock(), codexLine(map[string]any{"type": "error", "error": message, "usage": s.usage}))
}

func (s *codexAppServer) translate(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" || line[0] != '{' {
		return nil
	}
	var message codexRPCMessage
	if json.Unmarshal([]byte(line), &message) != nil {
		return nil
	}
	switch {
	case message.Method != "" && len(message.ID) > 0:
		// Approvals and elicitations cannot be answered in a chat turn; the
		// platform gateway applies the user's approval mode itself.
		s.write(map[string]any{"id": message.ID, "error": map[string]any{"code": -32601, "message": "AgentFlow 对话不支持该请求"}})
		return nil
	case message.Method == "":
		return s.response(message)
	default:
		return s.notification(message.Method, message.Params)
	}
}

func (s *codexAppServer) response(message codexRPCMessage) []string {
	id := string(message.ID)
	method := s.pending[id]
	delete(s.pending, id)
	failure := ""
	if message.Error != nil {
		failure = strings.TrimSpace(message.Error.Message)
		if failure == "" {
			failure = method + " failed"
		}
	}
	switch method {
	case "initialize":
		if failure != "" {
			return s.fail("Codex app-server 初始化失败：" + failure)
		}
		s.write(map[string]any{"method": "initialized", "params": map[string]any{}})
		switch {
		case s.resume == "":
			s.requestThread("")
		case strings.TrimSpace(s.opts.User.APIKey) != "":
			s.requestThread(runtime.CodexUserProviderID)
		default:
			s.request("config/read", map[string]any{"includeLayers": false})
		}
	case "config/read":
		if failure != "" {
			return s.fail("Codex app-server 读取模型配置失败：" + failure)
		}
		var result struct {
			Config *struct {
				ModelProvider string `json:"model_provider"`
			} `json:"config"`
		}
		if json.Unmarshal(message.Result, &result) != nil || result.Config == nil {
			return s.fail("Codex app-server 返回了无效的模型配置")
		}
		provider := strings.TrimSpace(result.Config.ModelProvider)
		if provider == "" {
			provider = "openai"
		}
		s.requestThread(provider)
	case "thread/start", "thread/resume":
		if failure != "" {
			if method == "thread/resume" {
				// runAssistantCLI recognises this text as a missing session.
				return s.fail("No conversation found with session ID: " + s.resume)
			}
			return s.fail(failure)
		}
		var result struct {
			ModelProvider string `json:"modelProvider"`
			Thread        struct {
				ID string `json:"id"`
			} `json:"thread"`
		}
		_ = json.Unmarshal(message.Result, &result)
		if method == "thread/resume" && result.ModelProvider != s.resumeProvider {
			// This invocation has sent no turn. Let the existing recovery
			// rebuild the conversation on the configured provider.
			return s.fail("No conversation found with session ID: " + s.resume + " for the configured Codex model provider")
		}
		s.threadID = strings.TrimSpace(result.Thread.ID)
		if !s.opts.ReviewOnly && codexConfigKeyRe.MatchString(s.threadID) {
			if err := writeCodexThread(s.opts.Root, s.opts.SessionID, s.threadID); err != nil {
				return s.fail("无法保存 Codex 原生会话引用")
			}
		}
		s.turnPending = true
		input := []map[string]any{{"type": "text", "text": s.opts.Prompt, "text_elements": []any{}}}
		for _, path := range s.opts.ImagePaths {
			input = append(input, map[string]any{"type": "localImage", "path": path})
		}
		s.request("turn/start", map[string]any{"threadId": s.threadID, "input": input})
		return []string{codexLine(map[string]any{"type": "system", "subtype": "init", "session_id": s.threadID})}
	case "turn/start":
		if failure != "" {
			return s.fail(failure)
		}
		s.turnAccepted = true
		var result struct {
			Turn struct {
				ID string `json:"id"`
			} `json:"turn"`
		}
		if json.Unmarshal(message.Result, &result) == nil && result.Turn.ID != "" {
			s.turnID = result.Turn.ID
		}
	}
	return nil
}

func (s *codexAppServer) requestThread(provider string) {
	// App-server builds each thread's hook trust from its own config. The
	// platform guard and workspace approval hook are generated by LoopForge.
	params := map[string]any{"developerInstructions": s.opts.SystemPrompt, "sandbox": "read-only", "approvalPolicy": "never", "cwd": filepath.Join(s.opts.Root, "ws"), "config": map[string]any{"bypass_hook_trust": true}}
	if s.opts.Model != "" {
		params["model"] = s.opts.Model
	}
	if s.opts.Workspace {
		params["sandbox"] = "danger-full-access"
	}
	if s.resume == "" {
		s.request("thread/start", params)
		return
	}
	// Codex may restore the thread's saved provider when the request omits it.
	// An incompatible provider change must be rejected before turn/start.
	s.resumeProvider = provider
	params["threadId"] = s.resume
	params["modelProvider"] = provider
	s.request("thread/resume", params)
}

func (s *codexAppServer) notification(method string, raw json.RawMessage) []string {
	var params struct {
		ThreadID     string       `json:"threadId"`
		TurnID       string       `json:"turnId"`
		ItemID       string       `json:"itemId"`
		Delta        string       `json:"delta"`
		SummaryIndex int          `json:"summaryIndex"`
		ContentIndex int          `json:"contentIndex"`
		Item         codexAppItem `json:"item"`
		WillRetry    bool         `json:"willRetry"`
		Error        struct {
			Message string `json:"message"`
		} `json:"error"`
		TokenUsage struct {
			Last  codexTokenUsage  `json:"last"`
			Total *codexTokenUsage `json:"total"`
		} `json:"tokenUsage"`
		Turn struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"turn"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return nil
	}
	if params.ThreadID != "" && params.ThreadID != s.threadID {
		return nil
	}
	turnID := firstNonEmpty(params.TurnID, params.Turn.ID)
	if method == "turn/started" {
		if s.turnPending && s.turnID == "" {
			s.turnID = turnID
		}
		return nil
	}
	if method == "turn/completed" && s.turnAccepted && s.turnID == "" {
		s.turnID = turnID
	}
	if turnID != "" && turnID != s.turnID {
		return nil
	}
	switch method {
	case "item/agentMessage/delta":
		return s.delta(params.ItemID, "text", params.Delta)
	case "item/reasoning/summaryTextDelta":
		return s.delta(fmt.Sprintf("%s#%d", params.ItemID, params.SummaryIndex), "thinking", params.Delta)
	case "item/reasoning/textDelta":
		return s.delta(fmt.Sprintf("%s#raw%d", params.ItemID, params.ContentIndex), "thinking", params.Delta)
	case "item/started":
		return s.item(params.Item, false)
	case "item/completed":
		return s.item(params.Item, true)
	case "thread/tokenUsage/updated":
		if s.turnPending {
			return s.collectUsage(params.TokenUsage.Last, params.TokenUsage.Total)
		}
	case "error":
		if !params.WillRetry {
			s.turnError = strings.TrimSpace(params.Error.Message)
		}
	case "turn/completed":
		if params.Turn.Status == "completed" {
			s.closeInput()
			return append(s.closeBlock(), codexLine(map[string]any{"type": "result", "result": s.lastMessage, "is_error": false, "usage": s.usage, "session_id": s.threadID}))
		}
		message := s.turnError
		if params.Turn.Error != nil && strings.TrimSpace(params.Turn.Error.Message) != "" {
			message = strings.TrimSpace(params.Turn.Error.Message)
		}
		if message == "" {
			message = "Codex turn " + params.Turn.Status
		}
		return s.fail(message)
	}
	return nil
}

// delta streams text into the content block key, opening it first.
func (s *codexAppServer) delta(key, kind, text string) []string {
	if text == "" {
		return nil
	}
	var out []string
	if s.block != key {
		out = append(s.closeBlock(), codexLine(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_start", "content_block": map[string]any{"type": kind}}}))
		s.block = key
	}
	delta := map[string]any{"type": "text_delta", "text": text}
	if kind == "thinking" {
		delta = map[string]any{"type": "thinking_delta", "thinking": text}
	}
	return append(out, codexLine(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "delta": delta}}))
}

func (s *codexAppServer) closeBlock() []string {
	if s.block == "" {
		return nil
	}
	s.block = ""
	return []string{codexLine(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_stop"}})}
}

func codexAssistantBlock(block map[string]any) string {
	return codexLine(map[string]any{"type": "assistant", "message": map[string]any{"content": []map[string]any{block}}})
}

func (s *codexAppServer) item(item codexAppItem, completed bool) []string {
	id := strings.TrimSpace(item.ID)
	var name string
	var input any
	switch item.Type {
	case "agentMessage":
		if !completed || strings.TrimSpace(item.Text) == "" {
			return nil
		}
		s.lastMessage = item.Text
		return append(s.closeBlock(), codexAssistantBlock(map[string]any{"type": "text", "text": item.Text}))
	case "reasoning":
		// Models without reasoning summaries (e.g. DeepSeek) return raw reasoning text instead.
		text := strings.Join(item.Summary, "\n\n")
		if strings.TrimSpace(text) == "" {
			text = strings.Join(item.Content, "\n\n")
		}
		if !completed || strings.TrimSpace(text) == "" {
			return nil
		}
		return append(s.closeBlock(), codexAssistantBlock(map[string]any{"type": "thinking", "thinking": text}))
	case "mcpToolCall":
		name = "mcp__" + item.Server + "__" + item.Tool
		input = item.Arguments
		if len(item.Arguments) == 0 || string(item.Arguments) == "null" {
			input = map[string]any{}
		}
	case "commandExecution":
		name, input = "Bash", map[string]string{"command": item.Command}
	case "fileChange":
		name, input = "apply_patch", map[string]any{"changes": item.Changes}
	case "webSearch":
		name, input = "WebSearch", map[string]string{"query": item.Query}
	default:
		return nil
	}
	if id == "" {
		return nil
	}
	out := s.closeBlock()
	if !s.started[id] {
		s.started[id] = true
		out = append(out, codexAssistantBlock(map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}))
	}
	if completed {
		failed := item.Status == "failed" || item.Status == "declined" || (len(item.Error) > 0 && string(item.Error) != "null") || (item.ExitCode != nil && *item.ExitCode != 0)
		out = append(out, codexLine(map[string]any{"type": "user", "message": map[string]any{"content": []map[string]any{{"type": "tool_result", "tool_use_id": id, "is_error": failed, "content": ""}}}}))
	}
	return out
}
