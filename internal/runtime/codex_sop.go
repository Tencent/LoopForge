package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"strings"
)

// Seatbelt already enforces the filesystem boundary. In that configuration
// codex exec's implicit "never" policy auto-approves MCP prompts. Use the
// app-server so this client can explicitly decline approvals on each turn.
type codexSOP struct {
	prompt, resume, cwd      string
	thread                   map[string]any
	images, additionalDirs   []string
	outputSchema, outputLast string
	bypassHookTrust          bool
}

func prepareCodexSOP(command CommandSpec, resume string) (CommandSpec, error) {
	argv := command.Argv
	sop := &codexSOP{
		prompt: argv[len(argv)-1], resume: strings.TrimSpace(resume),
		thread: map[string]any{},
	}
	options := argv[1 : len(argv)-1]
	if sop.resume != "" {
		options = options[:len(options)-2] // Prepare appended "resume", session ID.
	}
	args := []string{argv[0], "app-server"}
	for i := 0; i < len(options); i++ {
		raw := options[i]
		flag, value, hasValue := strings.Cut(raw, "=")
		if len(flag) > 2 {
			switch flag[:2] {
			case "-c", "-m", "-C", "-i", "-o":
				flag, value, hasValue = flag[:2], raw[2:], true
			}
		}
		switch flag {
		case "exec", "e", "--json", "--experimental-json", "--skip-git-repo-check", "--":
			continue
		case "--dangerously-bypass-approvals-and-sandbox", "--yolo", "--approve-for-me", "--not-so-yolo":
			continue // All approvals for this turn are handled by the client.
		case "--strict-config":
			args = append(args, raw)
			continue
		case "--ephemeral":
			sop.thread["ephemeral"] = true
			continue
		case "--dangerously-bypass-hook-trust":
			sop.bypassHookTrust = true
			continue
		case "-c", "--config", "--enable", "--disable", "-m", "--model", "-C", "--cd",
			"-i", "--image", "--add-dir", "--thread-source", "--output-schema", "-o", "--output-last-message",
			"--sandbox", "--color":
			if !hasValue {
				i++
				if i == len(options) {
					return CommandSpec{}, fmt.Errorf("Codex option %s requires a value", flag)
				}
				value = options[i]
			}
		default:
			return CommandSpec{}, fmt.Errorf("Codex option %s is unsupported for unattended Seatbelt execution", flag)
		}
		switch flag {
		case "-c", "--config", "--enable", "--disable":
			args = append(args, flag, value)
		case "-m", "--model":
			sop.thread["model"] = value
		case "-C", "--cd":
			sop.cwd = value
		case "-i", "--image":
			sop.images = append(sop.images, strings.Split(value, ",")...)
		case "--add-dir":
			sop.additionalDirs = append(sop.additionalDirs, value)
		case "--thread-source":
			sop.thread["threadSource"] = value
		case "--output-schema":
			sop.outputSchema = value
		case "-o", "--output-last-message":
			sop.outputLast = value
		}
	}
	command.Argv = append(args, "--stdio")
	command.codexSOP = sop
	command.OwnProcessGroup = true
	return command, nil
}

type codexSOPClient struct {
	input                   io.WriteCloser
	thread, turn            map[string]any
	threadMethod, threadID  string
	usage                   map[string]any
	lastMessage, outputLast string
	workspace               string
	err                     error
	done                    bool
}

func newCodexSOPClient(cmd *exec.Cmd, sop *codexSOP) (*codexSOPClient, error) {
	thread, turn := maps.Clone(sop.thread), map[string]any{}
	policy := map[string]any{"granular": map[string]bool{
		"sandbox_approval": false, "rules": false, "mcp_elicitations": false,
	}}
	thread["sandbox"], thread["approvalsReviewer"], thread["approvalPolicy"] = "danger-full-access", "user", policy
	turn["approvalsReviewer"], turn["approvalPolicy"] = "user", policy
	if sop.bypassHookTrust {
		thread["config"] = map[string]bool{"bypass_hook_trust": true}
	}
	cwd := cmd.Dir
	if sop.cwd != "" {
		cwd = codexSOPPath(cwd, sop.cwd)
	}
	thread["cwd"] = cwd
	if len(sop.additionalDirs) != 0 {
		roots := []string{cwd}
		for _, dir := range sop.additionalDirs {
			roots = append(roots, codexSOPPath(cwd, dir))
		}
		thread["runtimeWorkspaceRoots"] = roots
	}
	userInput := []map[string]string{{"type": "text", "text": sop.prompt}}
	for _, image := range sop.images {
		userInput = append(userInput, map[string]string{"type": "localImage", "path": codexSOPPath(cwd, image)})
	}
	turn["input"] = userInput
	if sop.outputSchema != "" {
		raw, err := readWorkspaceFile(cmd.Dir, codexSOPPath(cwd, sop.outputSchema))
		if err != nil {
			return nil, fmt.Errorf("read Codex output schema: %w", err)
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("invalid Codex output schema JSON")
		}
		turn["outputSchema"] = json.RawMessage(raw)
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	client := &codexSOPClient{input: input, thread: thread, turn: turn, threadMethod: "thread/start", workspace: cmd.Dir}
	if sop.outputLast != "" {
		client.outputLast = codexSOPPath(cwd, sop.outputLast)
	}
	if sop.resume != "" {
		client.threadMethod = "thread/resume"
		thread["threadId"], thread["excludeTurns"] = sop.resume, true
	}
	err = client.send(map[string]any{
		"id": 1, "method": "initialize",
		"params": map[string]any{
			"clientInfo":   map[string]string{"name": "loopforge", "version": "1"},
			"capabilities": map[string]bool{"experimentalApi": true},
		},
	})
	if err != nil {
		_ = input.Close()
		return nil, err
	}
	return client, nil
}

func codexSOPPath(cwd, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(cwd, path)
}

func (c *codexSOPClient) send(message map[string]any) error {
	return json.NewEncoder(c.input).Encode(message)
}

func (c *codexSOPClient) translate(line string) string {
	if c.done {
		return ""
	}
	var message struct {
		ID     json.RawMessage
		Method string
		Params map[string]any
		Result json.RawMessage
		Error  *struct{ Message string }
	}
	if json.Unmarshal([]byte(line), &message) != nil {
		return line
	}
	if message.Method != "" && len(message.ID) != 0 {
		// Decline the app-server's noninteractive requests. Returning a
		// cancellation for MCP elicitation leaves the turn running.
		reply := map[string]any{"id": message.ID, "error": map[string]any{
			"code": -32601, "message": "Approval is unavailable for unattended LoopForge nodes.",
		}}
		if message.Method == "mcpServer/elicitation/request" {
			delete(reply, "error")
			reply["result"] = map[string]string{"action": "cancel"}
		}
		if err := c.send(reply); err != nil {
			return c.fail(err)
		}
		return ""
	}
	if message.Error != nil {
		if string(message.ID) == "2" && c.threadMethod == "thread/resume" &&
			(strings.HasPrefix(message.Error.Message, "no rollout found") || strings.HasPrefix(message.Error.Message, "thread not found")) {
			return c.fail(fmt.Errorf("Codex session not found: %s", message.Error.Message))
		}
		return c.fail(fmt.Errorf("Codex app-server: %s", message.Error.Message))
	}
	switch string(message.ID) {
	case "1":
		if err := c.send(map[string]any{"method": "initialized"}); err != nil {
			return c.fail(err)
		}
		if err := c.send(map[string]any{"id": 2, "method": c.threadMethod, "params": c.thread}); err != nil {
			return c.fail(err)
		}
	case "2":
		var result struct {
			Thread            struct{ ID string }
			ApprovalsReviewer string
			ApprovalPolicy    struct{ Granular *map[string]bool }
		}
		if err := json.Unmarshal(message.Result, &result); err != nil {
			return c.fail(fmt.Errorf("read Codex thread: %w", err))
		}
		if result.Thread.ID == "" || result.ApprovalsReviewer != "user" || result.ApprovalPolicy.Granular == nil {
			return c.fail(fmt.Errorf("Codex app-server did not apply unattended approval settings"))
		}
		c.threadID = result.Thread.ID
		c.turn["threadId"] = c.threadID
		if err := c.send(map[string]any{"id": 3, "method": "turn/start", "params": c.turn}); err != nil {
			return c.fail(err)
		}
		return c.event("thread.started", nil)
	}
	if stringValue(message.Params["threadId"]) != c.threadID || c.threadID == "" {
		return ""
	}
	switch message.Method {
	case "turn/started":
		return c.event("turn.started", nil)
	case "thread/tokenUsage/updated":
		usage, _ := message.Params["tokenUsage"].(map[string]any)
		total, _ := usage["total"].(map[string]any)
		c.usage = map[string]any{
			"input_tokens": total["inputTokens"], "cached_input_tokens": total["cachedInputTokens"],
			"output_tokens": total["outputTokens"], "reasoning_tokens": total["reasoningOutputTokens"],
		}
	case "item/started", "item/completed":
		item, _ := message.Params["item"].(map[string]any)
		return c.item(message.Method, item)
	case "turn/completed":
		turn, _ := message.Params["turn"].(map[string]any)
		if stringValue(turn["status"]) != "completed" {
			failure, _ := turn["error"].(map[string]any)
			return c.fail(fmt.Errorf("Codex turn %s: %s", turn["status"], stringValue(failure["message"])))
		}
		if c.outputLast != "" {
			if err := writeManagedFile(c.workspace, c.outputLast, []byte(c.lastMessage), 0o600); err != nil {
				return c.fail(fmt.Errorf("write Codex last message: %w", err))
			}
		}
		c.done = true
		_ = c.input.Close()
		return c.event("turn.completed", map[string]any{"usage": c.usage})
	}
	return ""
}

func (c *codexSOPClient) item(method string, item map[string]any) string {
	switch stringValue(item["type"]) {
	case "agentMessage":
		if method != "item/completed" {
			return ""
		}
		c.lastMessage = stringValue(item["text"])
		item["type"] = "agent_message"
	case "reasoning":
		summary, _ := item["summary"].([]any)
		var text []string
		for _, part := range summary {
			text = append(text, stringValue(part))
		}
		item = map[string]any{"type": "reasoning", "id": item["id"], "text": strings.Join(text, "\n")}
	case "commandExecution":
		item["type"], item["exit_code"], item["aggregated_output"] = "command_execution", item["exitCode"], item["aggregatedOutput"]
	case "mcpToolCall":
		item["type"] = "mcp_tool_call"
		if failure, ok := item["error"].(map[string]any); ok {
			item["text"] = failure["message"]
		}
	default:
		return ""
	}
	return c.event(strings.Replace(method, "/", ".", 1), map[string]any{"item": item})
}

func (c *codexSOPClient) fail(err error) string {
	c.err, c.done = err, true
	_ = c.input.Close()
	return c.event("turn.failed", map[string]any{"message": err.Error()})
}

func (c *codexSOPClient) event(kind string, fields map[string]any) string {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["type"], fields["thread_id"] = kind, c.threadID
	line, _ := json.Marshal(fields)
	return string(line)
}
