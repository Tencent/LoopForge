package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
)

// GrokTextTurn is the deliberately narrow, runner-owned headless transport.
// It does not accept tools, a workspace, MCP settings, credential values or
// executable arguments from the platform.
type GrokTextTurn struct {
	Model        string
	SessionID    string
	SystemPrompt string
	Prompt       string
	Resume       bool
}

// GrokTextExecution binds an API-side native chat turn to a fixed model and
// stable native session. It never carries arbitrary command-line options.
type GrokTextExecution struct {
	Model        string
	SessionID    string
	SystemPrompt string
	Resume       bool
}

const grokTextToolDenyList = "run_terminal_command,read_file,search_replace,list_dir,grep,todo_write,search_tool,use_tool,send_feedback,write,exit_plan_mode,ask_user_question,image_gen,image_edit,image_to_video,reference_to_video,Delete,glob"

var grokTextModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
var grokTextSessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (t GrokTextTurn) valid() bool {
	return grokTextModelID.MatchString(t.Model) && t.Model != "default" && grokTextSessionID.MatchString(t.SessionID) &&
		strings.TrimSpace(t.Prompt) != "" && len(t.Prompt) <= 8<<20 &&
		len(t.SystemPrompt) <= 256<<10 && !strings.ContainsRune(t.Prompt, '\x00') && !strings.ContainsRune(t.SystemPrompt, '\x00')
}

func grokTextArgs(t GrokTextTurn, scratch string) []string {
	sessionFlag := "--session-id"
	if t.Resume {
		sessionFlag = "--resume"
	}
	// The unified 2.0.6 build advertises native names, not Claude aliases.
	// --tools "" alone does not disable its tools. Require both the explicit
	// removal and deny-all, then verify the actual capability frame.
	args := []string{"--permission-mode", "dontAsk", "--sandbox", "strict", "--disallowed-tools", grokTextToolDenyList,
		"--deny", "*", "--deny", "MCPTool(*)", "--disable-web-search", "--no-subagents", "--no-memory", "--no-plan", "--max-turns", "1",
		"--model", t.Model, "--output-format", "streaming-messages-json", sessionFlag, t.SessionID,
		"--leader-socket", filepath.Join(scratch, "leader.sock"), "--prompt-file", filepath.Join(scratch, "prompt.txt")}
	if strings.TrimSpace(t.SystemPrompt) != "" {
		args = append(args, "--system-prompt-file", filepath.Join(scratch, "system.txt"))
	}
	return args
}

// RunGrokTextTurn uses the owner's opted-in profile, without copying it into
// an agent workspace or inheriting any environment credentials. Only verified
// and sanitized protocol messages are forwarded.
func RunGrokTextTurn(ctx context.Context, binary string, turn GrokTextTurn, sink EventSink) error {
	if !turn.valid() || !filepath.IsAbs(binary) {
		return errors.New("Invalid Grok text turn")
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return errors.New("Grok account home unavailable")
	}
	profile := filepath.Join(home, ".loopforge-grok-account")
	for _, dir := range []string{profile, filepath.Join(profile, ".grok")} {
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return errors.New("Grok account profile must be a private directory; sign in on the Runner")
		}
		if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
			return errors.New("Grok account profile is not owned by the Runner user")
		}
	}
	// Grok journals are scoped to a working directory as well as a UUID.
	// Keep only a private, empty directory for each native session. Prompt
	// files and leader sockets remain per-turn temporary assets.
	sessions := filepath.Join(profile, "loopforge-text-sessions")
	if err := os.Mkdir(sessions, 0700); err != nil && !os.IsExist(err) {
		return errors.New("Cannot prepare Grok session directory")
	}
	if err := grokPrivateDirectory(sessions); err != nil {
		return err
	}
	cwd := filepath.Join(sessions, turn.SessionID)
	if !turn.Resume {
		if err := os.Mkdir(cwd, 0700); err != nil {
			return errors.New("Cannot allocate a fresh Grok session directory")
		}
	}
	if err := grokPrivateDirectory(cwd); err != nil {
		return err
	}
	lock, err := os.Open(cwd)
	if err != nil {
		return errors.New("Cannot open Grok session directory")
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("Grok session is already running")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	scratch, err := os.MkdirTemp("", "lf-grok-text-")
	if err != nil {
		return errors.New("Cannot prepare Grok text turn")
	}
	defer os.RemoveAll(scratch)
	if err = os.WriteFile(filepath.Join(scratch, "prompt.txt"), []byte(turn.Prompt), 0600); err != nil {
		return errors.New("Cannot prepare Grok prompt")
	}
	if strings.TrimSpace(turn.SystemPrompt) != "" {
		if err = os.WriteFile(filepath.Join(scratch, "system.txt"), []byte(turn.SystemPrompt), 0600); err != nil {
			return errors.New("Cannot prepare Grok system prompt")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, grokTextArgs(turn, scratch)...)
	cmd.Dir = cwd
	cmd.Env = []string{"HOME=" + profile, "GROK_HOME=" + filepath.Join(profile, ".grok"), "PATH=" + os.Getenv("PATH"), "TMPDIR=" + scratch, "LANG=C.UTF-8", "CI=1", "NO_COLOR=1", "GROK_DISABLE_AUTOUPDATER=1"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errors.New("Cannot open Grok output")
	}
	if err = cmd.Start(); err != nil {
		return errors.New("Cannot start Grok CLI")
	}
	defer syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	protocol := newGrokTextProtocol(turn, sink)
	readErr := protocol.read(stdout)
	if readErr != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if readErr != nil {
		return readErr
	}
	if waitErr != nil {
		return errors.New("Grok CLI exited unsuccessfully; check account and model access")
	}
	return protocol.finish()
}

func grokPrivateDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("Grok session directory is missing or not private")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return errors.New("Grok session directory is not owned by the Runner user")
	}
	return nil
}

type grokTextProtocol struct {
	turn        GrokTextTurn
	sink        EventSink
	initialized bool
	terminal    bool
	result      string
	stream      ClaudeStream
}

func newGrokTextProtocol(turn GrokTextTurn, sink EventSink) *grokTextProtocol {
	return &grokTextProtocol{turn: turn, sink: sink}
}

func (p *grokTextProtocol) emit(lines []string) {
	if p.sink == nil {
		return
	}
	for _, line := range lines {
		p.sink(domain.TelemetryEvent{Name: "process.stdout", Provider: "grok", Message: line})
	}
}

func (p *grokTextProtocol) read(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	total := 0
	for scanner.Scan() {
		line := scanner.Bytes()
		total += len(line)
		if total > 8<<20 {
			return errors.New("Grok output exceeds limit")
		}
		if err := p.consume(line); err != nil {
			return err
		}
	}
	if scanner.Err() != nil {
		return errors.New("Grok output could not be read")
	}
	return nil
}

func (p *grokTextProtocol) consume(line []byte) error {
	var e struct {
		Type           string                                          `json:"type"`
		Subtype        string                                          `json:"subtype"`
		Model          string                                          `json:"model"`
		SessionID      string                                          `json:"session_id"`
		APIKeySource   string                                          `json:"apiKeySource"`
		PermissionMode string                                          `json:"permissionMode"`
		Tools          []json.RawMessage                               `json:"tools"`
		MCPServers     []json.RawMessage                               `json:"mcp_servers"`
		IsError        *bool                                           `json:"is_error"`
		Result         string                                          `json:"result"`
		Message        struct{ Content []struct{ Type, Text string } } `json:"message"`
	}
	invalid := errors.New("Grok returned an unsupported or unsafe protocol event")
	if p.terminal || json.Unmarshal(line, &e) != nil {
		return invalid
	}
	if e.SessionID != "" && e.SessionID != p.turn.SessionID {
		return invalid
	}
	if !p.initialized {
		if e.Type != "system" || e.Subtype != "init" || e.SessionID != p.turn.SessionID || e.Model != p.turn.Model || e.APIKeySource != "oauth" || e.PermissionMode != "dontAsk" || e.Tools == nil || len(e.Tools) != 0 || e.MCPServers == nil || len(e.MCPServers) != 0 {
			return invalid
		}
		p.initialized = true
		p.emit(p.stream.Init(e.SessionID, e.Model))
		return nil
	}
	switch e.Type {
	case "assistant":
		for _, part := range e.Message.Content {
			switch part.Type {
			case "text", "thinking":
			default:
				return invalid
			}
		}
		for _, part := range e.Message.Content {
			if part.Type == "text" {
				p.emit(p.stream.Text(part.Text))
			}
		}
	case "result":
		if e.SessionID != p.turn.SessionID {
			return errors.New("Grok result session mismatch")
		}
		if e.Subtype != "success" || e.IsError == nil || *e.IsError {
			return errors.New("Grok reported an unsuccessful terminal result")
		}
		if strings.TrimSpace(e.Result) == "" {
			return errors.New("Grok result contains no answer")
		}
		p.terminal = true
		p.result = e.Result
	default:
		return invalid
	}
	return nil
}

func (p *grokTextProtocol) finish() error {
	if !p.initialized || !p.terminal {
		return fmt.Errorf("Grok stream ended without a verified result")
	}
	p.emit(p.stream.Result(p.result, false))
	return nil
}
