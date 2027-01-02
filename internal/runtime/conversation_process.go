package runtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/mcpserver"
)

// Only a confirmed preparation failure carries this marker. A lost start RPC
// response may hide a running CLI and must never be treated as safe to restart.
var ErrConversationNotStarted = errors.New("conversation process was not started")

// ConversationWorkspaceSetupError marks a failure specific to preparing
// or launching the workspace used by a conversation.
type ConversationWorkspaceSetupError struct{ Cause error }

func (e *ConversationWorkspaceSetupError) Error() string { return e.Cause.Error() }
func (e *ConversationWorkspaceSetupError) Unwrap() error { return e.Cause }

// ConversationProcessRequest travels only over the authenticated runner
// control connection. Keys and process input never enter durable task rows.
type ConversationProcessRequest struct {
	Transient  bool                 `json:"transient,omitempty"`
	Operation  string               `json:"operation"`
	ID         string               `json:"id,omitempty"`
	SessionKey string               `json:"sessionKey"`
	SourceRoot string               `json:"sourceRoot,omitempty"`
	Files      []ConversationFile   `json:"files,omitempty"`
	Command    *ConversationCommand `json:"command,omitempty"`
	Data       string               `json:"data,omitempty"`
	EOF        bool                 `json:"eof,omitempty"`
	After      int64                `json:"after,omitempty"`
	Gateway    string               `json:"gateway,omitempty"`
	Token      string               `json:"token,omitempty"`

	ReportVersion bool `json:"reportVersion,omitempty"`
}

type ConversationFile struct {
	Rewrite bool   `json:"rewrite,omitempty"`
	Path    string `json:"path"`
	Data    []byte `json:"data"`
	Mode    uint32 `json:"mode"`
	Offset  *int64 `json:"offset,omitempty"`
	Final   bool   `json:"final,omitempty"`
}

type ConversationCommand struct {
	RunnerLogin        bool `json:",omitempty"`
	Argv               []string
	Provider           string
	Bindings           []CredentialBinding
	Environment        map[string]string
	ExtraCredentialEnv map[string]string
	AgentCLI           AgentCLIOptions
	Credentials        RunCredentials
	Interactive        bool

	ProjectCredentialEnv map[string]string `json:"projectCredentialEnv,omitempty"`
}

func ConversationCommandFor(command CommandSpec, credentials RunCredentials) *ConversationCommand {
	return &ConversationCommand{Argv: command.Argv, Provider: command.Provider, Bindings: command.CredentialBindings, Environment: CommandEnvironment(command), ExtraCredentialEnv: command.ExtraCredentialEnv, AgentCLI: command.AgentCLI, Credentials: credentials, Interactive: command.Stdin != nil}
}

type ConversationProcessResult struct {
	Root             string                  `json:"root,omitempty"`
	WorkingDir       string                  `json:"workingDir,omitempty"`
	PromptInputFiles bool                    `json:"promptInputFiles,omitempty"`
	RoleProfileFiles bool                    `json:"roleProfileFiles,omitempty"`
	AssetChunks      bool                    `json:"assetChunks,omitempty"`
	ID               string                  `json:"id,omitempty"`
	Events           []domain.TelemetryEvent `json:"events,omitempty"`
	Sequence         int64                   `json:"sequence,omitempty"`
	Done             bool                    `json:"done,omitempty"`
	Error            string                  `json:"error,omitempty"`
	ErrorCode        string                  `json:"errorCode,omitempty"`
	NotStarted       bool                    `json:"notStarted,omitempty"`
	CLIVersion       string                  `json:"cliVersion,omitempty"`
	VersionSource    string                  `json:"versionSource,omitempty"`
	// GitScrubbed names the Git credentials the agent wrote by hand that were
	// removed when a workspace CLI finished; it never holds their values.
	GitScrubbed []string `json:"gitScrubbed,omitempty"`
	// Only conversation-relative paths are sent back to the platform.
	RemovedSkillLinks []string `json:"removedSkillLinks,omitempty"`
}

type ConversationSandboxFactory func(context.Context, string) (Sandbox, func(), error)

type ConversationToolForward func(context.Context, string, json.RawMessage) (json.RawMessage, error)

type ConversationProcessPool struct {
	assets  map[string]*conversationAssetFence // guarded by mu
	mu      sync.Mutex
	entries map[string]*conversationProcess
	roots   map[string]string
}
type conversationAssetFence struct {
	mu    sync.Mutex
	users int
}

func (p *ConversationProcessPool) Active() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.roots) != 0
}

func (p *ConversationProcessPool) lockAssets(ctx context.Context, root string) (func(), error) {
	p.mu.Lock()
	if p.assets == nil {
		p.assets = map[string]*conversationAssetFence{}
	}
	fence := p.assets[root]
	if fence == nil {
		fence = &conversationAssetFence{}
		p.assets[root] = fence
	}
	fence.users++
	p.mu.Unlock()
	releaseRef := func() {
		p.mu.Lock()
		fence.users--
		if fence.users == 0 {
			delete(p.assets, root)
		}
		p.mu.Unlock()
	}
	for {
		if err := ctx.Err(); err != nil {
			releaseRef()
			return nil, err
		}
		if fence.mu.TryLock() {
			return func() { fence.mu.Unlock(); releaseRef() }, nil
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
	}
}

type conversationProcess struct {
	mu              sync.Mutex
	cancel          context.CancelFunc
	input           *os.File
	codeBuddyStream *codeBuddyBackgroundStream
	startupExpired  atomic.Bool
	events          []domain.TelemetryEvent
	base            int64
	done            bool
	err             string
	errorCode       string
	wake            chan struct{}
	lastPoll        time.Time
	closeRelay      func()
	finished        chan struct{}
	root            string
	bytes           int
	notStarted      bool
	cliVersion      string
	versionSource   string
	// workspace replaces <root>/ws in stdin under seatbelt, which has no mount
	// namespace to map that path onto the run workspace.
	workspace     string
	stdinProvider string
	// gitScrubbed is set with done, under mu.
	gitScrubbed []string
}

func (p *conversationProcess) appendEvent(event domain.TelemetryEvent) {
	p.mu.Lock()
	if p.done {
		p.mu.Unlock()
		return
	}
	if p.bytes+len(event.Message) <= 8<<20 && len(p.events) < 32768 {
		p.events = append(p.events, event)
		p.bytes += len(event.Message)
	} else {
		p.err = "原生进程输出超过缓冲限制"
		p.cancel()
	}
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Handle owns the stable native HOME on the executing machine. Only generated
// configuration/assets are synchronized; CLI history stays on that machine.
func (p *ConversationProcessPool) Handle(ctx context.Context, root, workspace string, sandbox *domain.RunnerSandboxSpec, req ConversationProcessRequest, forward ConversationToolForward, factories ...ConversationSandboxFactory) (ConversationProcessResult, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return ConversationProcessResult{}, err
	}
	if req.Operation == "start" {
		return p.start(ctx, root, workspace, sandbox, req, forward, factories...)
	}
	var removedSkillLinks []string
	if req.Operation == "prepare" || req.Operation == "sync" || req.Operation == "resetAssets" || req.Operation == "discard" {
		// Serialize asset writes with reservation of a new process. Checking
		// roots and releasing the fence before a write allows start to race it.
		unlock, lockErr := p.lockAssets(ctx, root)
		if lockErr != nil {
			return ConversationProcessResult{}, lockErr
		}
		defer unlock()
		p.mu.Lock()
		active := p.roots[root] != ""
		p.mu.Unlock()
		if active {
			return ConversationProcessResult{}, fmt.Errorf("会话原生进程仍在运行，不能替换资产或启动新进程")
		}
		if req.Operation == "prepare" {
			removedSkillLinks, err = RemoveConversationSkillLinks(root)
		} else {
			err = ValidateConversationRoot(root)
		}
		if err != nil {
			return ConversationProcessResult{}, err
		}
		if req.Operation == "discard" {
			if !req.Transient {
				return ConversationProcessResult{}, fmt.Errorf("only transient conversations can be discarded")
			}
			return ConversationProcessResult{}, os.RemoveAll(root)
		}
		for _, dir := range []string{"home/tmp", "ws"} {
			if err = os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
				return ConversationProcessResult{}, NewConversationStateError("创建会话目录", dir, err)
			}
		}
	}
	if req.Operation == "prepare" {
		return ConversationProcessResult{Root: root, PromptInputFiles: true, RoleProfileFiles: true, AssetChunks: true, RemovedSkillLinks: removedSkillLinks}, nil
	}
	if req.Operation == "resetAssets" {
		for _, dir := range append([]string{conversationAssetStagingDir}, conversationAssetTrees...) {
			target := filepath.Join(root, filepath.FromSlash(dir))
			if err := conversationAssetPath(root, target); err != nil {
				return ConversationProcessResult{}, err
			}
			if err := os.RemoveAll(target); err != nil {
				return ConversationProcessResult{}, err
			}
		}
		return ConversationProcessResult{}, nil
	}
	if req.Operation == "sync" {
		total := 0
		for _, file := range req.Files {
			total += len(file.Data)
			allowed, rewrite := ConversationAsset(file.Path)
			if total > 16<<20 || !domain.SafeWorkspaceRelPath(file.Path) || !allowed || file.Rewrite != rewrite {
				return ConversationProcessResult{}, fmt.Errorf("invalid conversation asset")
			}
			target := filepath.Join(root, filepath.FromSlash(file.Path))
			if err := conversationAssetPath(root, target); err != nil {
				return ConversationProcessResult{}, err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return ConversationProcessResult{}, err
			}
			if file.Offset != nil {
				if err := writeConversationAssetChunk(root, file); err != nil {
					return ConversationProcessResult{}, err
				}
				continue
			}
			data := file.Data
			if file.Rewrite && req.SourceRoot != "" {
				data = []byte(strings.ReplaceAll(string(data), req.SourceRoot, root))
			}
			if err := os.WriteFile(target, data, os.FileMode(file.Mode)&0777); err != nil {
				return ConversationProcessResult{}, err
			}
			if err := os.Chmod(target, os.FileMode(file.Mode)&0777); err != nil {
				return ConversationProcessResult{}, err
			}
		}
		return ConversationProcessResult{Root: root}, nil
	}
	p.mu.Lock()
	proc := p.entries[req.ID]
	if proc == nil && req.Operation == "stop" {
		// Fence a dispatched start even if its goroutine has not registered yet.
		// Expired IDs cannot start, so the tombstone can be safely reaped.
		expires, idErr := conversationProcessIDExpiry(req.ID)
		if idErr == nil {
			if !time.Now().Before(expires) {
				p.mu.Unlock()
				return ConversationProcessResult{Done: true}, nil
			}
			proc = &conversationProcess{root: root, cancel: func() {}, done: true, wake: make(chan struct{}, 1), finished: make(chan struct{})}
			close(proc.finished)
			if p.entries == nil {
				p.entries = map[string]*conversationProcess{}
			}
			p.entries[req.ID] = proc
			p.reapProcessAfter(req.ID, proc, expires)
		}
	}
	p.mu.Unlock()
	if proc == nil || proc.root != root {
		return ConversationProcessResult{}, fmt.Errorf("原生对话进程已断开，请重试以续接原会话")
	}
	switch req.Operation {
	case "write":
		proc.mu.Lock()
		input, workspace := proc.input, proc.workspace
		background := proc.codeBuddyStream
		proc.mu.Unlock()
		if proc.startupExpired.Load() || background != nil && (req.EOF || background.isDrained()) {
			return ConversationProcessResult{}, nil
		}
		if input == nil {
			return ConversationProcessResult{}, fmt.Errorf("process has no stdin")
		}
		stopWrite := context.AfterFunc(ctx, func() {
			proc.cancel()
			_ = input.Close()
		})
		defer stopWrite()
		if req.EOF {
			err = input.Close()
			// A short-lived CLI can exit before the client relays its final EOF.
			if errors.Is(err, os.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
				err = nil
			}
		} else {
			data := remapConversationStdin(req.Data, req.SourceRoot, root, workspace, proc.stdinProvider)
			_, err = io.WriteString(input, data)
			if err != nil && (proc.startupExpired.Load() || background != nil && background.isDrained()) {
				// Stopping a silent process can break a blocked prompt write.
				// Let poll report the timeout or buffered terminal frame.
				err = nil
			}
		}
		return ConversationProcessResult{}, err
	case "stop":
		proc.cancel()
		proc.mu.Lock()
		input := proc.input
		proc.mu.Unlock()
		if input != nil {
			_ = input.Close()
		}
		select {
		case <-proc.finished:
			return ConversationProcessResult{Done: true}, nil
		case <-ctx.Done():
			return ConversationProcessResult{}, ctx.Err()
		}
	case "poll":
		if err := ctx.Err(); err != nil {
			return ConversationProcessResult{}, err
		}
		proc.mu.Lock()
		proc.lastPoll = time.Now()
		if len(proc.events) == 0 && !proc.done {
			wake := proc.wake
			proc.mu.Unlock()
			timer := time.NewTimer(time.Second)
			select {
			case <-wake:
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return ConversationProcessResult{}, ctx.Err()
			}
			timer.Stop()
			proc.mu.Lock()
		}
		defer proc.mu.Unlock()
		ack := req.After - proc.base
		if ack < 0 || ack > int64(len(proc.events)) {
			return ConversationProcessResult{}, fmt.Errorf("invalid process cursor")
		}
		for _, event := range proc.events[:ack] {
			proc.bytes -= len(event.Message)
		}
		proc.events = proc.events[ack:]
		proc.base = req.After
		n := min(len(proc.events), 256)
		result := ConversationProcessResult{
			ID: req.ID, Events: append([]domain.TelemetryEvent(nil), proc.events[:n]...), Sequence: proc.base + int64(n),
			Done: proc.done && n == len(proc.events), Error: proc.err, ErrorCode: proc.errorCode, NotStarted: proc.notStarted,
			CLIVersion: proc.cliVersion, VersionSource: proc.versionSource,
		}
		if result.Done {
			result.GitScrubbed = append([]string(nil), proc.gitScrubbed...)
		}
		return result, nil
	default:
		return ConversationProcessResult{}, fmt.Errorf("invalid conversation process operation")
	}
}

func conversationAssetPath(root, target string) error {
	for path := target; path != root; path = filepath.Dir(path) {
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("conversation asset contains symlink")
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		if filepath.Dir(path) == path {
			return fmt.Errorf("conversation asset outside root")
		}
	}
	return nil
}

// ConversationTerminalResultDrain gives a CLI time to flush its output and
// session journal after its protocol result, before the process is stopped.
const ConversationTerminalResultDrain = 2500 * time.Millisecond

// Only a parent frame can finish the CodeBuddy turn. A child may complete
// well before the parent sends its result. The background stream handles
// CodeBuddy workspaces separately to keep stdin open for pending agents.
func conversationStdoutTerminal(provider, line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || line[0] != '{' {
		return false
	}
	var event struct {
		Type   string          `json:"type"`
		Parent json.RawMessage `json:"parent_tool_use_id"`
	}
	if json.Unmarshal([]byte(line), &event) != nil {
		return false
	}
	if provider == "codebuddy" {
		parent := string(event.Parent)
		return (parent == "" || parent == "null" || parent == "\"\"") && (event.Type == "result" || event.Type == "error")
	}
	return event.Type == "result"
}

// watchFirstProcessOutput starts at process.started (not sandbox admission).
// Disarm on either stream's first byte, even without a newline. An active turn
// can legitimately spend a long time on tools or waiting for approval.
func watchFirstProcessOutput(cmd CommandSpec, sink EventSink, limit time.Duration, expired func()) (CommandSpec, EventSink) {
	var mu sync.Mutex
	var timer *time.Timer
	stop := func() {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
			timer = nil
		}
	}
	start := func() {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		var current *time.Timer
		current = time.AfterFunc(limit, func() {
			mu.Lock()
			defer mu.Unlock()
			// Stop cannot retract a queued callback. Only the timer for the
			// current process may expire, even if the sandbox retries exec.
			if timer == current {
				timer = nil
				expired()
			}
		})
		timer = current
	}
	return WithCommandActivity(cmd, stop), func(ev domain.TelemetryEvent) {
		switch ev.Name {
		case "process.started":
			start()
		case "process.stdout", "process.stderr", "process.finished":
			stop()
		}
		sink(ev)
	}
}

// IDs are generated before dispatch, so cancellation can address a start whose
// response is lost. Their bounded acceptance window lets us retire cancellation
// tombstones without ever allowing the same delayed start to execute later.
const conversationStartWindow = 5 * time.Minute

func NewConversationProcessID() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%016x", time.Now().UnixMilli()) + hex.EncodeToString(random[:]), nil
}

func conversationProcessIDExpiry(id string) (time.Time, error) {
	if len(id) != 48 {
		return time.Time{}, fmt.Errorf("invalid conversation process ID")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return time.Time{}, fmt.Errorf("invalid conversation process ID")
	}
	stamp, err := strconv.ParseInt(id[:16], 16, 64)
	issued := time.UnixMilli(stamp)
	now := time.Now()
	if err != nil || issued.After(now.Add(30*time.Second)) {
		return time.Time{}, fmt.Errorf("expired conversation process ID")
	}
	return issued.Add(conversationStartWindow), nil
}

// Caller holds p.mu. Retain completed IDs throughout their start window.
func (p *ConversationProcessPool) reapProcessAfter(id string, proc *conversationProcess, expires time.Time) {
	time.AfterFunc(max(time.Until(expires), time.Minute), func() {
		p.mu.Lock()
		if p.entries[id] == proc {
			delete(p.entries, id)
		}
		p.mu.Unlock()
	})
}

func (p *ConversationProcessPool) start(ctx context.Context, root, workspace string, spec *domain.RunnerSandboxSpec, req ConversationProcessRequest, forward ConversationToolForward, factories ...ConversationSandboxFactory) (result ConversationProcessResult, err error) {
	if req.Command == nil || len(req.Command.Argv) == 0 {
		return ConversationProcessResult{}, fmt.Errorf("missing conversation command")
	}
	id := req.ID
	if id == "" {
		id, err = NewConversationProcessID()
		if err != nil {
			return ConversationProcessResult{}, err
		}
	}
	expires, err := conversationProcessIDExpiry(id)
	if err != nil {
		return ConversationProcessResult{}, err
	}
	procCtx, cancel := context.WithCancel(ctx)
	proc := &conversationProcess{cancel: cancel, wake: make(chan struct{}, 1), finished: make(chan struct{}), root: root, lastPoll: time.Now(), stdinProvider: req.Command.Provider}
	p.mu.Lock()
	// Expiry and reservation share the same lock as stop's expired-ID reply.
	// A start paused across its deadline must not register after stop said Done.
	if !time.Now().Before(expires) {
		p.mu.Unlock()
		cancel()
		return ConversationProcessResult{}, fmt.Errorf("expired conversation process ID")
	}
	if p.entries == nil {
		p.entries = map[string]*conversationProcess{}
	}
	if p.roots == nil {
		p.roots = map[string]string{}
	}
	if p.entries[id] != nil || p.roots[root] != "" {
		p.mu.Unlock()
		cancel()
		return ConversationProcessResult{}, fmt.Errorf("会话原生进程仍在运行或启动已取消")
	}
	p.entries[id] = proc
	p.roots[root] = id
	p.mu.Unlock()
	var sb Sandbox
	var release func()
	var stdin io.Closer
	var cleanupLogin func() error
	var background *codeBuddyBackgroundStream
	// Set once a terminal result line has been followed by the drain window
	// and this process is stopped so a lingering CLI cannot pin the turn.
	var stopAfterTerminalResult atomic.Bool
	finish := func(runErr error, notStarted bool) {
		cancel()
		var backgroundWarning domain.TelemetryEvent
		if background != nil {
			background.stop()
			backgroundWarning = background.timeoutEvent()
		}
		if req.SourceRoot != "" && req.SourceRoot != root {
			_ = os.RemoveAll(filepath.Join(root, conversationPromptInputDir))
		}
		// Cancellation can skip the shell EXIT trap. Clean ephemeral ZCode
		// credentials before publishing completion or releasing this root.
		credentialCleanupErr := cleanupConversationCredentialFiles(root, req.Command.Provider)
		if cleanupLogin != nil {
			credentialCleanupErr = errors.Join(credentialCleanupErr, cleanupLogin())
		}
		var gitScrubbed []string
		if slices.Contains(req.Command.Bindings, BindGitWorkspace) {
			gitScrubbed = scrubConversationGitSecrets(root, sb)
		}
		if stdin != nil {
			_ = stdin.Close()
		}
		if proc.closeRelay != nil {
			proc.closeRelay()
		}
		if release != nil {
			release()
		}
		proc.mu.Lock()
		if proc.input != nil {
			_ = proc.input.Close()
		}
		if backgroundWarning.Name != "" {
			proc.events = append(proc.events, backgroundWarning)
			proc.bytes += len(backgroundWarning.Message)
		}
		if credentialCleanupErr != nil {
			proc.err = "清理 CLI 临时凭证失败"
			proc.notStarted = notStarted
		}
		proc.gitScrubbed = gitScrubbed
		// The process was stopped because its protocol already emitted a
		// terminal result. The kill is not a failed turn; the result line is.
		if runErr != nil && stopAfterTerminalResult.Load() {
			runErr = nil
			notStarted = false
		}
		if runErr != nil && proc.err == "" {
			proc.err = runErr.Error()
			proc.notStarted = notStarted
		}
		if proc.notStarted {
			proc.errorCode = domain.WorkspaceErrorConversationProcess
			var workspaceErr *ConversationWorkspaceSetupError
			if errors.As(runErr, &workspaceErr) {
				proc.errorCode = domain.WorkspaceErrorConversationSetup
			}
		}
		// A poll returning Done lets the caller immediately sync assets or
		// start the next turn. Release the root before publishing that result.
		p.mu.Lock()
		if p.roots[root] == id {
			delete(p.roots, root)
		}
		p.reapProcessAfter(id, proc, expires)
		p.mu.Unlock()
		proc.done = true
		proc.mu.Unlock()
		select {
		case proc.wake <- struct{}{}:
		default:
		}
		close(proc.finished)
	}
	started := false
	defer func() {
		if !started {
			finish(err, true)
		}
	}()
	unlock, err := p.lockAssets(procCtx, root)
	if err != nil {
		return ConversationProcessResult{}, err
	}
	defer unlock()
	if err = procCtx.Err(); err != nil {
		return ConversationProcessResult{}, err
	}
	if err = ValidateConversationRoot(root); err != nil {
		return ConversationProcessResult{}, err
	}
	if err := checkConversationAssetSync(root); err != nil {
		return ConversationProcessResult{}, err
	}
	for _, dir := range []string{"home/tmp", "ws"} {
		if err = os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			return ConversationProcessResult{}, NewConversationStateError("创建会话目录", dir, err)
		}
	}
	if spec != nil {
		profile := spec.Profile
		if profile.Driver == domain.SandboxDriverNative {
			if profile.Driver, err = domain.ResolveSandboxDriver(profile.Driver, goruntime.GOOS); err != nil {
				return ConversationProcessResult{}, &ConversationWorkspaceSetupError{Cause: err}
			}
		}
		if profile.Driver != domain.SandboxDriverDocker && profile.Driver != domain.SandboxDriverBwrap && profile.Driver != domain.SandboxDriverSeatbelt {
			return ConversationProcessResult{}, &ConversationWorkspaceSetupError{Cause: errors.New("对话工作区只支持 Docker 或 native 沙箱")}
		}
		resolved := *spec
		resolved.Profile = profile
		spec = &resolved
		if len(factories) > 0 && factories[0] != nil {
			sb, release, err = factories[0](procCtx, root)
		} else {
			resources := SandboxResources{}
			if spec.Dockerfile != nil {
				resources.Dockerfile = *spec.Dockerfile
			}
			sb, err = OpenRemoteSandbox(procCtx, "conversation-"+id, workspace, spec.Profile, SandboxRequirements{ConversationRoot: root}, resources)
			if sb != nil {
				release = func() { _ = sb.Close(context.Background()) }
			}
		}
		if err != nil {
			return ConversationProcessResult{}, &ConversationWorkspaceSetupError{Cause: err}
		}
	} else if len(factories) > 0 && factories[0] != nil {
		sb, release, err = factories[0](procCtx, root)
		if err != nil {
			return ConversationProcessResult{}, err
		}
	}
	command := CommandSpec{Argv: append([]string(nil), req.Command.Argv...), Provider: req.Command.Provider, CredentialBindings: req.Command.Bindings, ExtraCredentialEnv: req.Command.ExtraCredentialEnv, AgentCLI: req.Command.AgentCLI}
	for i, arg := range command.Argv {
		command.Argv[i] = conversationRemap(arg, req.SourceRoot, root)
	}
	if command.Provider == AgentCLICursor {
		plugin := filepath.Join(root, ConversationCursorRolePlugin)
		if _, err := os.Stat(filepath.Join(plugin, ".cursor-plugin", "plugin.json")); err == nil {
			command.Argv = slices.Insert(command.Argv, 1, "--plugin-dir", plugin)
		} else if !os.IsNotExist(err) {
			return ConversationProcessResult{}, err
		}
	}
	env := map[string]string{}
	for key, value := range req.Command.Environment {
		env[key] = conversationRemap(value, req.SourceRoot, root)
	}
	command = WithCommandEnvironment(command, env)
	if len(req.Command.ProjectCredentialEnv) > 0 {
		if spec == nil {
			return ConversationProcessResult{}, fmt.Errorf("项目凭据只能在项目工作区中使用")
		}
		procCtx = WithProjectCredentialEnv(procCtx, req.Command.ProjectCredentialEnv)
	}
	command = command.WithPrivateHomeDir(filepath.Join(root, "home"))
	command.AgentCLI.SystemPromptFile = conversationRemap(command.AgentCLI.SystemPromptFile, req.SourceRoot, root)
	command.AgentCLI.PromptFile = conversationRemap(command.AgentCLI.PromptFile, req.SourceRoot, root)
	command.WorkingDir = filepath.Join(root, "ws")
	if spec != nil && spec.Profile.Driver == domain.SandboxDriverSeatbelt {
		// macOS seatbelt has no mount namespace to map <root>/ws onto the run
		// workspace, so point the sandboxed CLI directly at the run workspace.
		switch {
		case sb != nil && strings.TrimSpace(sb.Workspace()) != "":
			command.WorkingDir = sb.Workspace()
		case strings.TrimSpace(workspace) != "":
			command.WorkingDir = workspace
		}
		if command.WorkingDir != filepath.Join(root, "ws") {
			proc.mu.Lock()
			proc.workspace = command.WorkingDir
			proc.mu.Unlock()
		}
	}
	command.OwnProcessGroup = true
	if spec != nil {
		command.Argv[0] = conversationBinary(command.Provider)
	}
	if forward != nil && req.Token != "" {
		if command.Provider == AgentCLIKimi {
			forwardApproval := forward
			forward = func(ctx context.Context, token string, body json.RawMessage) (json.RawMessage, error) {
				result, err := forwardApproval(ctx, token, body)
				if err == nil {
					if line := kimiApprovedSubagent(body, result); line != "" {
						proc.appendEvent(domain.TelemetryEvent{Name: "process.stdout", Message: line})
					}
				}
				return result, err
			}
		}
		url, closeRelay, err := startConversationRelay(procCtx, req.Token, forward, spec != nil && spec.Profile.Driver == domain.SandboxDriverDocker)
		if err != nil {
			return ConversationProcessResult{}, err
		}
		proc.closeRelay = closeRelay
		for i, arg := range command.Argv {
			command.Argv[i] = strings.ReplaceAll(arg, req.Gateway, url)
		}
		for key, value := range command.environment {
			command.environment[key] = strings.ReplaceAll(value, req.Gateway, url)
		}
		if err := replaceConversationGateway(root, req.Gateway, url); err != nil {
			return ConversationProcessResult{}, err
		}
	}
	// Some CLIs continue after a hook interpreter cannot be spawned. Both
	// the platform guard and the native approval hook must fail closed.
	if (spec == nil || spec.Profile.Driver != domain.SandboxDriverDocker) && (command.Provider == AgentCLIKimi || command.Provider == "codex" || command.Provider == AgentCLICursor || command.Provider == AgentCLIAntigravity || command.Provider == AgentCLIZCode) {
		check := exec.CommandContext(procCtx, "python3", "-c", "import json,urllib.request")
		if err = check.Run(); err != nil {
			return ConversationProcessResult{}, fmt.Errorf("原生工具审批需要 Python3：%w", err)
		}
	}
	// These providers load hooks/extensions from persistent HOME in platform
	// mode too. Refresh them on every start so returning from a workspace never
	// runs a stale hook (Pi's codemode wrapper must reach its concrete tools).
	if spec != nil || command.Provider == AgentCLIKimi || command.Provider == AgentCLIPi || command.Provider == AgentCLIOpenCode || command.Provider == AgentCLICursor || command.Provider == AgentCLIAntigravity || command.Provider == AgentCLIZCode {
		command, err = InstallConversationApproval(root, command.Provider, command)
		if err != nil {
			return ConversationProcessResult{}, err
		}
	} else if command.Provider == AgentCLIDeepSeek {
		command, err = installConversationDSHPlugin(root, command, conversationDSHObserver)
		if err != nil {
			return ConversationProcessResult{}, err
		}
	}
	if spec != nil {
		binary, err := ensureConversationCLI(procCtx, sb, command.Provider, filepath.Join(root, "home"))
		if err != nil {
			return ConversationProcessResult{}, &ConversationWorkspaceSetupError{Cause: err}
		}
		command.Argv[0] = binary
	}
	if sb == nil {
		binary, lookupErr := exec.LookPath(command.Argv[0])
		if lookupErr != nil {
			return ConversationProcessResult{}, fmt.Errorf("执行机器未安装 CLI %s：%w", command.Provider, lookupErr)
		}
		command.Argv[0] = binary
	}
	cliBinary := command.Argv[0]
	bindSandbox := sb
	bindWorkspace := filepath.Join(root, "ws")
	if bindSandbox == nil {
		bindSandbox = &localSandbox{id: "conversation", workspace: bindWorkspace}
	} else {
		bindWorkspace = bindSandbox.Workspace()
	}
	var localEnv map[string]string
	login, supported := runnerLoginSpec(command.Provider)
	if req.Command.RunnerLogin && !supported {
		return ConversationProcessResult{}, fmt.Errorf("该 CLI 不支持使用执行机器的本机登录")
	}
	if supported {
		cleanupLogin, localEnv, err = prepareConversationRunnerLogin(root, login, req.Command.RunnerLogin, spec != nil && spec.Profile.Driver == domain.SandboxDriverDocker)
		if err != nil {
			return ConversationProcessResult{}, err
		}
		if req.Command.RunnerLogin {
			command.CredentialBindings = slices.DeleteFunc(slices.Clone(command.CredentialBindings), func(binding CredentialBinding) bool {
				return binding == login.binding
			})
			if command.Provider == AgentCLIAntigravity && command.AgentCLI.ReadOnly {
				settings, _ := json.Marshal(map[string]any{"permissions": agyChatPermissions})
				command.Argv = insertBeforeFlag(command.Argv, "-p", "--settings", string(settings))
			}
		}
	}
	nativeArgv := append([]string(nil), command.Argv...)
	command = withBwrapManagedCLI(command, sandboxDriver(bindSandbox))
	command, err = bindCommand(procCtx, bindSandbox, bindWorkspace, command, req.Command.Credentials)
	if err != nil {
		return ConversationProcessResult{}, err
	}
	command = WithCommandEnvironment(command, localEnv)
	if command.Provider == AgentCLIZCode {
		command.Argv = conversationZCodeResumeArgv(root, nativeArgv, command.Argv)
	}
	command.bindingsPrepared = true
	if req.Command.Interactive {
		input, writer, err := os.Pipe()
		if err != nil {
			return ConversationProcessResult{}, err
		}
		// The API relays one user frame. CodeBuddy needs this pipe to stay
		// open through asynchronous Agents even after that frame reaches EOF.
		if spec != nil && command.Provider == "codebuddy" &&
			valueAfter(nativeArgv, "--input-format") == "stream-json" &&
			valueAfter(nativeArgv, "--output-format") == "stream-json" {
			background = newCodeBuddyBackgroundStream(writer)
		}
		proc.mu.Lock()
		proc.input = writer
		proc.codeBuddyStream = background
		proc.mu.Unlock()
		stdin = input
		command.Stdin = input
	}
	if err = procCtx.Err(); err != nil {
		return ConversationProcessResult{}, err
	}
	started = true
	go func(command CommandSpec) {
		var runErr error
		defer func() { finish(runErr, errors.Is(runErr, errProcessNotStarted)) }()
		watchDone := make(chan struct{})
		defer close(watchDone)
		go func() {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-watchDone:
					return
				case <-procCtx.Done():
					return
				case <-ticker.C:
					proc.mu.Lock()
					stale := time.Since(proc.lastPoll) > 45*time.Second
					proc.mu.Unlock()
					if stale {
						cancel()
						return
					}
				}
			}
		}()
		// Hook interpreters and browser helpers can keep the CLI alive after
		// it has already emitted its terminal result. Same drain as
		// ExecutorRunner: let the trailing output land, then stop the process
		// so the turn can be marked finished and a queued follow-up can send.
		// For CodeBuddy background work, wait for stdin to close before draining.
		terminalResult := make(chan struct{})
		if background != nil {
			terminalResult = background.drained
		}
		var terminalOnce sync.Once
		go func() {
			if waitForProcessTerminalDrain(procCtx, terminalResult, watchDone) {
				stopAfterTerminalResult.Store(true)
				cancel()
			}
		}()
		var agySubagents *antigravitySubagentObserver
		if command.Provider == AgentCLIAntigravity {
			agySubagents = &antigravitySubagentObserver{home: filepath.Join(root, "home")}
			defer watchConversationActivity(procCtx, func() {
				for _, frame := range agySubagents.collect() {
					proc.appendEvent(domain.TelemetryEvent{Name: "process.stdout", Message: frame})
				}
			})()
		}
		var cursorSubagents *cursorSubagentObserver
		publishActivity := func(line string) {
			proc.appendEvent(domain.TelemetryEvent{Name: "process.stdout", Message: line})
		}
		if command.Provider == AgentCLICursor {
			cursorSubagents = &cursorSubagentObserver{
				home: filepath.Join(root, "home"), publish: publishActivity,
			}
			defer cursorSubagents.watch(procCtx)()
		}
		var claudeSubagents *claudeCodeSubagentObserver
		if command.Provider == "claude-code" {
			claudeSubagents = &claudeCodeSubagentObserver{home: filepath.Join(root, "home"), publish: publishActivity}
			defer watchConversationActivity(procCtx, claudeSubagents.collect)()
		}
		var kimiSubagents *kimiSubagentObserver
		if command.Provider == AgentCLIKimi {
			kimiSubagents = newKimiSubagentObserver(filepath.Join(root, "home"), publishActivity)
			defer watchConversationActivity(procCtx, kimiSubagents.collect)()
		}
		sink := func(ev domain.TelemetryEvent) {
			if ev.Name != "process.stdout" && ev.Name != "process.stderr" {
				return
			}
			native := func() { proc.appendEvent(ev) }
			if ev.Name == "process.stderr" {
				proc.appendEvent(ev)
				return
			}
			if cursorSubagents != nil {
				cursorSubagents.forward(ev.Message, native)
			} else if claudeSubagents != nil {
				claudeSubagents.forward(ev.Message, native)
			} else {
				if kimiSubagents != nil && strings.Contains(ev.Message, `"session.resume_hint"`) {
					kimiSubagents.collect()
				}
				native()
			}
			if agySubagents != nil {
				for _, outcome := range agySubagents.observe(ev.Message) {
					publishActivity(outcome)
				}
			}
			if background != nil {
				background.observeStdout(ev.Message)
			} else if conversationStdoutTerminal(command.Provider, ev.Message) {
				terminalOnce.Do(func() { close(terminalResult) })
			}
		}
		if req.ReportVersion {
			defer ObserveCLIVersion(procCtx, sb, command.Provider, cliBinary, func(version, source string) {
				proc.mu.Lock()
				if !proc.done {
					proc.cliVersion, proc.versionSource = version, source
				}
				proc.mu.Unlock()
				select {
				case proc.wake <- struct{}{}:
				default:
				}
			})()
		}
		// Polls only tell us the caller is still connected. A CodeBuddy CLI
		// that hangs before emitting any bytes must not occupy the turn forever.
		var limit time.Duration
		if command.Provider == "codebuddy" && valueAfter(nativeArgv, "--output-format") == "stream-json" {
			limit = configuredProcessTimeout("AGENTFLOW_CODEBUDDY_FIRST_OUTPUT_TIMEOUT", 5*time.Minute)
		}
		if limit > 0 {
			command, sink = watchFirstProcessOutput(command, sink, limit, func() {
				proc.startupExpired.Store(true)
				cancel()
			})
		}
		if sb != nil {
			_, runErr = WithSandboxCredentials(sb, req.Command.Credentials).Exec(procCtx, command, sink)
		} else {
			_, runErr = ExecuteLocalCommand(procCtx, filepath.Join(root, "ws"), command, req.Command.Credentials, sink)
		}
		if proc.startupExpired.Load() && !errors.Is(runErr, ErrAgentExitUnconfirmed) {
			// The process did start. Do not mark it as safe to launch again.
			runErr = fmt.Errorf("CodeBuddy first output timeout after %s", limit)
		}
	}(command)
	return ConversationProcessResult{Root: root, WorkingDir: command.WorkingDir, ID: id}, nil
}

// Read provider-owned activity while the main process is quiet, and drain it
// once more after that process has exited.
func watchConversationActivity(ctx context.Context, collect func()) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				collect()
			}
		}
	}()
	return func() {
		cancel()
		<-done
		collect()
	}
}

// scrubConversationGitSecrets cleans the HOMEs a workspace CLI used (the
// conversation's, and the private ones bindCommand gives docker commands) and
// the checkouts in the workspace it worked in.
func scrubConversationGitSecrets(root string, sb Sandbox) []string {
	workspace := filepath.Join(root, "ws")
	if sb != nil && strings.TrimSpace(sb.Workspace()) != "" {
		workspace = sb.Workspace()
	}
	homes := []string{filepath.Join(root, "home")}
	privateHomes := filepath.Join(workspace, ".agentflow", "private-home")
	if entries, err := os.ReadDir(privateHomes); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				homes = append(homes, filepath.Join(privateHomes, entry.Name()))
			}
		}
	}
	return ScrubWorkspaceGitSecrets(context.Background(), homes, workspace)
}

func cleanupConversationCredentialFiles(root, provider string) error {
	if provider != AgentCLIZCode {
		return nil
	}
	home, err := openAgentCLIHome(AgentCLIHome{Base: root, Rel: "home"})
	if err != nil {
		return err
	}
	defer home.Close()
	dir, err := home.Open(zcodeProviderDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	// This HOME is fenced to one conversation process. Native journals and
	// unrelated CLI configuration are retained; only per-call key files go.
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "provider_config.") && strings.HasSuffix(entry.Name(), ".json") {
			if err := home.Remove(zcodeProviderDir + "/" + entry.Name()); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func conversationBinary(provider string) string {
	switch provider {
	case "codebuddy":
		return "codebuddy"
	case "codex":
		return "codex"
	case "claude-code":
		return "claude"
	default:
		return AgentCLIBinary(provider)
	}
}

func startConversationRelay(ctx context.Context, token string, forward ConversationToolForward, docker bool) (string, func(), error) {
	address := "127.0.0.1:0"
	if docker {
		address = "0.0.0.0:0"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return "", nil, err
	}
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/agent-tools/"+token+"/mcp" || r.Method != "POST" {
			http.NotFound(w, r)
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, (4<<20)+1))
		if err != nil || len(data) > 4<<20 {
			http.Error(w, "invalid request", 400)
			return
		}
		if mcpserver.AcceptsEventStream(r) {
			var request struct {
				Method string          `json:"method"`
				ID     json.RawMessage `json:"id"`
			}
			if json.Unmarshal(data, &request) == nil && request.Method == "tools/call" &&
				len(request.ID) > 0 && string(request.ID) != "null" {
				mcpserver.WriteToolResponse(w, r, request.ID, func() (json.RawMessage, error) {
					return forward(r.Context(), token, data)
				})
				return
			}
		}
		result, err := forward(r.Context(), token, data)
		if err != nil {
			http.Error(w, "gateway unavailable", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if len(result) == 0 {
			w.WriteHeader(202)
			return
		}
		_, _ = w.Write(result)
	})}
	go server.Serve(listener)
	stop := func() { _ = server.Close() }
	stopContext := context.AfterFunc(ctx, stop)
	host := "127.0.0.1"
	if docker {
		host, _, err = conversationDockerAccess(ctx)
		if err != nil {
			stopContext()
			stop()
			return "", nil, &ConversationWorkspaceSetupError{Cause: err}
		}
	}
	return "http://" + net.JoinHostPort(host, fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)), func() { stopContext(); stop() }, nil
}

func replaceConversationGateway(root, source, target string) error {
	if source == "" || source == target {
		return nil
	}
	// Only touch platform-generated rewriteable assets (conversationAssetFiles,
	// top-level *-system.md, and prompt-input/*). Never walk CLI-mutated caches
	// such as home/.npm or home/.cursor/*, where background helpers can create
	// and remove temporary entries concurrently across workspace handoffs.
	for _, rel := range conversationAssetFiles {
		if err := rewriteConversationGatewayFile(root, filepath.Join(root, filepath.FromSlash(rel)), source, target); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(entry.Name(), "-system.md") {
			continue
		}
		if err := rewriteConversationGatewayFile(root, filepath.Join(root, entry.Name()), source, target); err != nil {
			return err
		}
	}
	promptDir := filepath.Join(root, conversationPromptInputDir)
	if err := conversationAssetPath(root, promptDir); err != nil {
		return err
	}
	info, err := os.Lstat(promptDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(promptDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		return rewriteConversationGatewayFile(root, path, source, target)
	})
}

func rewriteConversationGatewayFile(root, path, source, target string) error {
	if err := conversationAssetPath(root, path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 4<<20 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(data), source) {
		return os.WriteFile(path, []byte(strings.ReplaceAll(string(data), source, target)), info.Mode().Perm())
	}
	return nil
}

func conversationRemap(value, source, target string) string {
	if source == "" {
		return value
	}
	return strings.ReplaceAll(value, source, target)
}

// ConversationStdinPath returns the bytes a path occupies inside the CLI's
// stdin stream. Codex app-server frames use JSON strings, so paths must be
// remapped in their encoded form even when a frame spans multiple writes.
func ConversationStdinPath(path, provider string) string {
	if provider != "codex" {
		return path
	}
	raw, _ := json.Marshal(path)
	return string(raw[1 : len(raw)-1])
}

func remapConversationStdin(data, source, root, workspace, provider string) string {
	data = conversationRemap(data, ConversationStdinPath(source, provider), ConversationStdinPath(root, provider))
	if workspace != "" {
		data = conversationRemap(data, ConversationStdinPath(filepath.Join(root, "ws"), provider), ConversationStdinPath(workspace, provider))
	}
	return data
}
