package runtime

import (
	"agentflow/internal/domain"
	"agentflow/internal/managedcli"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

var defaultSOPNodeStallTimeout = 30 * time.Minute

// SOPNodeStallTimeout returns how long an SOP executor may stay completely
// silent (no stdout, stderr, or telemetry events) before being terminated as
// stalled. Set AGENTFLOW_SOP_NODE_STALL_TIMEOUT=0 to disable.
func SOPNodeStallTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT"))
	if raw == "" {
		return defaultSOPNodeStallTimeout
	}
	if raw == "0" {
		return 0
	}
	if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
		return d
	}
	return defaultSOPNodeStallTimeout
}

type ExecutorRunner struct{}

func NewExecutorRunner() *ExecutorRunner { return &ExecutorRunner{} }

func (r *ExecutorRunner) Run(ctx context.Context, sb Sandbox, invocationID string, ex domain.ExecutorDefinition, agent domain.AgentDefinition, assets domain.AgentAssetBundle, prompt string, options InvocationOptions, sink EventSink) (string, error) {
	if options.DisableBrowser {
		options.BrowserMCP = nil
	}
	provider := providerForKind(ex.Kind)
	if err := ProvisionMCPAssets(ctx, sb, sb.Workspace(), assets, sink); err != nil {
		return "", err
	}
	driver := sandboxDriver(sb)
	binary, cliLease, err := pinNativeExecutorCLI(ctx, driver, options.RunID, ex)
	if err != nil {
		return "", err
	}
	if cliLease != nil {
		defer cliLease.Close()
	}
	if binary != "" {
		ex.Binary = binary
	}
	if !options.DisableBrowser && options.BrowserMCP == nil && BrowserWantedForExecutor(ex.Kind) {
		options.BrowserMCP = EnsureSandboxBrowser(ctx, sb, sb.Workspace(), options.RunID, sink)
	}
	compiled, err := materializeInvocationForDriver(sb.Workspace(), invocationID, ex, agent, assets, options, driver)
	if err != nil {
		return "", err
	}
	if result, handled, err := provider.RunBuiltin(ctx, agent, prompt, sink); handled {
		if id := strings.TrimSpace(options.ResumeSessionID); id != "" && strings.Contains(agent.Prompt, "[[mock:session=lost]]") {
			return fmt.Sprintf("{\"type\":\"error\",\"error\":\"No conversation found with session ID: %s\"}", id), nil
		}
		if err == nil && mockShouldSubmitGate(sb.Workspace(), agent, options) {
			if writeErr := writeMockGateResult(sb.Workspace(), options.GateResultPath, agent); writeErr != nil {
				return result, writeErr
			}
			if sink != nil {
				success := true
				sessionID := strings.TrimSpace(options.ResumeSessionID)
				if sessionID == "" {
					sessionID = "mock-" + agent.ID
				}
				sink(domain.TelemetryEvent{Category: "tool", Name: "tool.call", Phase: "finish", Message: "submit_gate_result 完成", SessionID: sessionID, Tool: &domain.ToolObservation{Name: "submit_gate_result", Operation: "tool.result", Success: &success}})
			}
		}
		return result, err
	}
	promptRel, err := writeTaskPromptFile(sb.Workspace(), compiled.RuntimeRoot, prompt)
	if err != nil {
		return "", err
	}
	if len(prompt) > maxArgvPromptBytes {
		if err := appendTaskPromptToSystemFile(sb.Workspace(), compiled.AgentRoot, prompt); err != nil {
			return "", err
		}
	}
	command, err := provider.Prepare(providerInvocation{Executor: ex, Compiled: compiled, Prompt: prompt, PromptFile: promptRel, Driver: driver, Options: options, SOP: true})
	if err != nil {
		return "", err
	}
	command = withBwrapManagedCLI(command, driver)
	if cliLease != nil {
		command = WithCommandEnvironment(command, managedcli.AutoUpdateEnvironment(command.Provider))
	}
	if strings.EqualFold(command.Provider, "codex") {
		overlay := map[string]string{}
		for key, value := range sandboxIsolationEnv(sb) {
			overlay[key] = value
		}
		if driver == "local" || driver == domain.SandboxDriverBwrap || driver == domain.SandboxDriverSeatbelt {
			ceiling := filepath.Dir(sb.Workspace())
			// A conversation CLI runs at <ConversationRoot>/ws, which the
			// run workspace's parent does not cover; sandboxes that enforce
			// a discovery ceiling report it (both entries).
			if value := sandboxGitCeiling(sb); value != "" {
				ceiling = value
			}
			overlay["GIT_CEILING_DIRECTORIES"] = ceiling
		}
		command.Argv = withCodexIsolationEnv(command.Argv, overlay)
	}
	if compiled.HookOutput != "" {
		command.HookOutput = compiled.HookOutput
	}
	command = WithCommandEnvironment(command, hookExecutionEnvironment(options.Repositories))
	command.OwnProcessGroup = true
	adapter := provider.Protocol(ex, sink)
	command, closeInput, err := adapter.openSOPInput(command)
	if err != nil {
		return "", err
	}
	defer closeInput()
	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopObservation := provider.StartObservation(execCtx, compiled, sink)
	defer stopObservation()
	stopHookObservation := startHookObservation(execCtx, compiled, sink)
	defer stopHookObservation()
	var stoppedAfterDrain atomic.Bool
	var stalledOut atomic.Bool
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	go func() {
		if waitForProcessTerminalDrain(execCtx, adapter.Completed(), nil) {
			stoppedAfterDrain.Store(true)
			cancel()
		}
	}()
	stallTimeout := SOPNodeStallTimeout()
	if stallTimeout > 0 {
		go func() {
			checkInterval := min(stallTimeout/4, 30*time.Second)
			if checkInterval < 50*time.Millisecond {
				checkInterval = 50 * time.Millisecond
			}
			ticker := time.NewTicker(checkInterval)
			defer ticker.Stop()
			for {
				select {
				case <-execCtx.Done():
					return
				case now := <-ticker.C:
					if time.Duration(now.UnixNano()-lastActivity.Load()) >= stallTimeout {
						stalledOut.Store(true)
						cancel()
						return
					}
				}
			}
		}()
	}
	handleEvent := func(event domain.TelemetryEvent) {
		lastActivity.Store(time.Now().UnixNano())
		adapter.Handle(event)
	}
	var gateResult chan *AgentStop
	var dockerExit string
	gateCtx, stopGate := context.WithCancel(execCtx)
	defer stopGate()
	if stop := WatchAgentGate(gateCtx, sb.Workspace(), options.GateResultPath); stop != nil {
		gateResult = make(chan *AgentStop, 1)
		command.gracefulAgentStop = true
		if driver == domain.SandboxDriverDocker {
			command.runnerDockerExit = &dockerExit
		}
		go func() {
			select {
			case reason := <-stop:
				cancel()
				gateResult <- &reason
			case <-gateCtx.Done():
				gateResult <- PendingAgentStop(stop)
			}
		}()
	}
	raw, err := sb.Exec(execCtx, command, handleEvent)
	stopGate()
	var stopped *AgentStop
	if gateResult != nil {
		stopped = <-gateResult
	}
	adapter.finishProcessStream()
	// A valid gate cannot acknowledge process exit.
	// A failed supervisor stop or an interrupted unsupervised Docker exec
	// must block all automatic retries, including protocol-drain races.
	if command.runnerDockerExit != nil && (dockerExit == domain.RunnerDockerExitUnconfirmed ||
		execCtx.Err() != nil && dockerExit != domain.RunnerDockerExitConfirmed) {
		return clipExecutorOutput(strings.TrimSpace(adapter.VisibleOutput())), ErrAgentExitUnconfirmed
	}
	if stopped != nil {
		output := clipExecutorOutput(strings.TrimSpace(adapter.VisibleOutput()))
		if ctx.Err() != nil {
			return output, ctx.Err()
		}
		stopped.Report(adapter.emit)
		if stopped.Err != nil {
			return output, stopped.Err
		}
		stoppedAfterDrain.Store(true)
	}
	if stalledOut.Load() && ctx.Err() == nil {
		return clipExecutorOutput(strings.TrimSpace(adapter.VisibleOutput())), fmt.Errorf("executor produced no output for %s (stall timeout)", stallTimeout)
	}
	if stoppedAfterDrain.Load() && ctx.Err() == nil {
		err = nil
	}
	output := strings.TrimSpace(adapter.VisibleOutput())
	if adapter.Failed() {
		if isMaxTurnsBudget(adapter.Result(), "", nil) || isMaxTurnsBudget("", raw, err) {
			adapter.emit(domain.TelemetryEvent{
				Category: "lifecycle",
				Name:     "agent.completed",
				Phase:    "finish",
				Level:    "warn",
				Message:  "executor reached max turns; waiting for human retry decision",
			})
			if output == "" {
				output = strings.TrimSpace(raw)
			}
			return clipExecutorOutput(output), ErrMaxTurns
		}
		if output == "" {
			output = raw
		}
		if err == nil {
			err = executorReportedError(adapter.Result(), raw)
		}
		return clipExecutorOutput(output), err
	}
	if output != "" {
		if command.codexSOP != nil {
			return clipExecutorOutput(output), err
		}
		return clipExecutorOutput(output), nil
	}
	if !adapter.Finished() {
		if err == nil {
			// CodeBuddy often exits 0 after max-turns or hook drain without emitting
			// a terminal `result` frame even though deliverables are on disk. Gate
			// verification is the source of truth — do not fail the node here.
			adapter.emit(domain.TelemetryEvent{
				Category: "lifecycle",
				Name:     "agent.completed",
				Phase:    "finish",
				Level:    "warn",
				Message:  "executor exited without terminal result; deferring to gate verification",
			})
			return clipExecutorOutput(strings.TrimSpace(raw)), nil
		}
		return clipExecutorOutput(raw), err
	}
	return clipExecutorOutput(raw), err
}

// RemoteInvocation is the self-contained input a CLI Runner daemon needs to
// reconstruct one Agent node invocation in its own task workspace: the same
// executor/agent/asset bundle the control plane materializes locally, plus
// the fully compiled prompt.
type RemoteInvocation struct {
	InvocationID string
	Executor     domain.ExecutorDefinition
	Agent        domain.AgentDefinition
	Assets       domain.AgentAssetBundle
	Prompt       string
	Options      InvocationOptions
	// Driver controls provider flags and paths for the sandbox that will
	// execute this command on the runner machine.
	Driver string
}

// PreparedRemote is the result of preparing a remote invocation. Builtin
// executors (mock) need no process; otherwise Command holds the closed CLI
// argv that the runner machine should spawn in the task workspace.
type PreparedRemote struct {
	Builtin       bool
	BuiltinResult string
	Command       CommandSpec
}

// PrepareRemote materializes the Agent asset view and compiles the CLI
// command for execution on a CLI Runner machine. It performs no process
// execution and requests no credentials: Agent CLI credentials stay on the
// runner machine by design (cli-connect.md).
func (r *ExecutorRunner) PrepareRemote(workspace string, inv RemoteInvocation) (*PreparedRemote, error) {
	if inv.Options.DisableBrowser {
		inv.Options.BrowserMCP = nil
	}
	provider := providerForKind(inv.Executor.Kind)
	driver := strings.TrimSpace(inv.Driver)
	if driver == domain.SandboxDriverNative && goruntime.GOOS == "darwin" && provider.Kind() == "codex" {
		// Older control planes can send the native alias. Only the macOS
		// Codex path needs to prepare for Seatbelt in this case.
		driver = domain.SandboxDriverSeatbelt
	}
	if driver == "" || driver == "local" {
		// Driver "runner" keeps the CLI's own host login state usable: no
		// private HOME and no user-config isolation flags.
		driver = "runner"
	}
	compiled, err := materializeInvocationForDriver(workspace, inv.InvocationID, inv.Executor, inv.Agent, inv.Assets, inv.Options, driver)
	if err != nil {
		return nil, err
	}
	if result, handled, err := provider.RunBuiltin(context.Background(), inv.Agent, inv.Prompt, nil); handled {
		if err == nil && mockShouldSubmitGate(workspace, inv.Agent, inv.Options) {
			if writeErr := writeMockGateResult(workspace, inv.Options.GateResultPath, inv.Agent); writeErr != nil {
				return nil, writeErr
			}
		}
		return &PreparedRemote{Builtin: true, BuiltinResult: result}, err
	}
	promptRel, err := writeTaskPromptFile(workspace, compiled.RuntimeRoot, inv.Prompt)
	if err != nil {
		return nil, err
	}
	if len(inv.Prompt) > maxArgvPromptBytes {
		if err := appendTaskPromptToSystemFile(workspace, compiled.AgentRoot, inv.Prompt); err != nil {
			return nil, err
		}
	}
	command, err := provider.Prepare(providerInvocation{Executor: inv.Executor, Compiled: compiled, Prompt: inv.Prompt, PromptFile: promptRel, Driver: driver, Options: inv.Options, SOP: true})
	if err != nil {
		return nil, err
	}
	if compiled.HookOutput != "" {
		command.HookOutput = compiled.HookOutput
	}
	command = WithCommandEnvironment(command, hookExecutionEnvironment(inv.Options.Repositories))
	command.gracefulAgentStop = inv.Options.GateResultPath != ""
	return &PreparedRemote{Command: withBwrapManagedCLI(command, driver)}, nil
}

func mockShouldSubmitGate(workspace string, agent domain.AgentDefinition, options InvocationOptions) bool {
	if strings.TrimSpace(options.GateResultPath) == "" {
		return false
	}
	if strings.Contains(agent.Prompt, "[[mock:session=lost]]") {
		// The first call omits the gate file so the engine resumes. That
		// resume reports the session missing. The following fresh start
		// finds the marker and submits.
		marker := filepath.Join(workspace, ".agentflow-mock-lost-session")
		if _, err := os.Stat(marker); err != nil {
			_ = os.MkdirAll(filepath.Dir(marker), 0o700)
			_ = os.WriteFile(marker, []byte("1"), 0o600)
			return false
		}
		return strings.TrimSpace(options.ResumeSessionID) == ""
	}
	// This one fixture intentionally omits the first terminal call so the
	// engine's same-session recovery path remains covered.
	return agent.ID != "submit-gate-agent" || strings.TrimSpace(options.ResumeSessionID) != ""
}

func writeTaskPromptFile(workspace, runtimeRel, prompt string) (string, error) {
	rel := filepath.ToSlash(filepath.Join(runtimeRel, "task-prompt.md"))
	path := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := writeManagedFile(workspace, path, []byte(prompt), 0o600); err != nil {
		return "", err
	}
	return rel, nil
}

func appendTaskPromptToSystemFile(workspace, agentRel, prompt string) error {
	path := filepath.Join(workspace, filepath.FromSlash(agentRel), "agent-system.md")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "\n\n# 本次节点任务书\n\n%s\n", prompt)
	return err
}

const maxExecutorOutputBytes = 32 << 10

// clipOnRuneBoundary cuts s to at most n bytes without splitting a UTF-8
// sequence. It backs off at most utf8.UTFMax-1 bytes, so malformed input
// cannot shrink the result to nothing.
func clipOnRuneBoundary(s string, n int) string {
	if len(s) <= n {
		return s
	}
	end := n
	for i := 0; i < utf8.UTFMax-1 && end > 0 && !utf8.RuneStart(s[end]); i++ {
		end--
	}
	if !utf8.RuneStart(s[end]) {
		// Not valid UTF-8 here anyway; keep the byte cut.
		end = n
	}
	return s[:end]
}

func clipExecutorOutput(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxExecutorOutputBytes {
		return s
	}
	return clipOnRuneBoundary(s, maxExecutorOutputBytes) + fmt.Sprintf("\n… [output truncated, %d bytes]", len(s))
}

var ErrMaxTurns = errors.New("executor reached max turns")

func isMaxTurnsBudget(adapterResult, raw string, processErr error) bool {
	if processErr != nil {
		return false
	}
	blob := strings.ToLower(adapterResult + "\n" + raw)
	return strings.Contains(blob, "max turns") || strings.Contains(blob, "max-turns") || strings.Contains(blob, "maximum turns")
}

func executorReportedError(adapterResult, raw string) error {
	blob := adapterResult + "\n" + raw
	lower := strings.ToLower(blob)
	if strings.Contains(lower, "401") && strings.Contains(lower, "unauthorized") {
		return fmt.Errorf("executor reported an error: 401 Unauthorized")
	}
	msg := strings.TrimSpace(adapterResult)
	if msg == "" {
		return fmt.Errorf("executor reported an error")
	}
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if len(msg) > 240 {
		msg = msg[:240]
	}
	return fmt.Errorf("executor reported an error: %s", msg)
}

func hasArg(values []string, wanted string) bool {
	return slices.Contains(values, wanted)
}

// dropArgWithValue removes every occurrence of the given flags together with
// their value, accepting both the "--flag value" and "--flag=value" forms.
func dropArgWithValue(values []string, flags ...string) []string {
	out := make([]string, 0, len(values))
	skip := false
	for _, value := range values {
		if skip {
			skip = false
			continue
		}
		if slices.Contains(flags, value) {
			skip = true
			continue
		}
		if slices.ContainsFunc(flags, func(flag string) bool { return strings.HasPrefix(value, flag+"=") }) {
			continue
		}
		out = append(out, value)
	}
	return out
}

func sandboxDriver(sb Sandbox) string {
	if value, ok := sb.(interface{ Driver() string }); ok {
		if driver := strings.TrimSpace(value.Driver()); driver != "" {
			return driver
		}
	}
	// Sandboxes without a declared driver predate filesystem isolation and must
	// retain the conservative local compatibility policy.
	return "local"
}
