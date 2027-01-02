package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
	"agentflow/internal/textclip"
)

const (
	eventFlushInterval = 500 * time.Millisecond
	resultTailBytes    = 32 << 10
	cancelGrace        = 10 * time.Second
	leaseRenewInterval = 30 * time.Second
	// HTTP control checks cover a missed WebSocket frame. Keep this well
	// under the lease renew interval so Pause/Cancel still feel immediate
	// when the control socket is down or stalled.
	controlFallbackInterval = time.Second
)

// eventBatcher buffers runner output and ships it in batches. The server
// deduplicates on (task_id, seq), so a failed batch is retried inside the
// next batch instead of being lost or duplicated.
type eventBatcher struct {
	mu           sync.Mutex
	taskID       string
	client       *Client
	seq          int64
	size         int
	buf          []domain.RunnerTaskEvent
	tail         runnerOutputTail
	sender       sync.Mutex
	stderrTail   []string
	observer     *flowruntime.ProtocolObserver
	lastActivity time.Time
}

func watchTaskGate(ctx context.Context, task domain.RunnerTask, workspace string) <-chan flowruntime.AgentStop {
	if task.Invocation == nil {
		return nil
	}
	return flowruntime.WatchAgentGate(ctx, workspace, task.Invocation.GateResultPath)
}

// taskCompletion is owned by the task select loop. Both process drivers
// must resolve a queued deadline the same way, regardless of select order.
type taskCompletion struct {
	gate      <-chan flowruntime.AgentStop
	drain     <-chan struct{}
	reclaimed bool
	gateErr   error
}

func (c *taskCompletion) observeStop(b *eventBatcher, reason *flowruntime.AgentStop) {
	// A timeout already sent by WatchAgentGate wins over a simultaneous
	// protocol drain. Never wait for a future timeout after process exit.
	if reason == nil {
		reason = flowruntime.PendingAgentStop(c.gate)
	}
	c.gate, c.drain = nil, nil
	if reason != nil {
		reason.Report(b.addObservation)
		c.gateErr = reason.Err
	}
}

func (c *taskCompletion) requestStop(b *eventBatcher, reason *flowruntime.AgentStop, interrupted bool, stop func() bool) {
	if interrupted {
		c.gate, c.drain = nil, nil
		return
	}
	c.observeStop(b, reason)
	// The exit may already be ready even when select chose the gate or
	// drain. Only suppress a process error if the driver initiated a stop.
	stopped := stop()
	c.reclaimed = stopped && c.gateErr == nil
}

func (c *taskCompletion) processError(b *eventBatcher, err error, interrupted bool) error {
	if !interrupted && c.gate != nil {
		// The process exited on its own. A pending successful gate did not
		// cause the exit, so it cannot mask an unrelated process failure.
		c.observeStop(b, nil)
	}
	if c.gateErr != nil {
		return c.gateErr
	}
	return b.protocolProcessError(err, c.reclaimed)
}

func cancelSandboxProcess(processDone <-chan struct{}, cancel context.CancelFunc) bool {
	select {
	case <-processDone:
		// A late cancel would also make a completed Docker task look unconfirmed.
		return false
	default:
		cancel()
		return true
	}
}

// executeSandboxProcess runs a prepared command through a sandbox created on
// the execution machine while retaining the runner task lease and streaming
// process events back to the control plane.
func (d *Daemon) executeSandboxProcess(ctx context.Context, task domain.RunnerTask, sandbox flowruntime.Sandbox, command flowruntime.CommandSpec) execResult {
	batcher := newEventBatcher(task, d.client)
	command, closeInput, err := batcher.observer.OpenSOPInput(command)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}
	}
	defer closeInput()
	if err := d.client.StartTask(ctx, task.ID); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("start: %v", err)}
	}
	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	completion := taskCompletion{drain: batcher.observer.SOPDrainDeadline(execCtx), gate: watchTaskGate(execCtx, task, sandbox.Workspace())}
	var completed struct {
		output, dockerExit string
		err                error
	}
	processDone := make(chan struct{})
	stop := func() bool { return cancelSandboxProcess(processDone, cancel) }
	sink := func(event domain.TelemetryEvent) {
		if event.Name == "process.stdout" {
			batcher.addLine("stdout", event.Message)
		} else if event.Name == "process.stderr" {
			batcher.addLine("stderr", event.Message)
		} else {
			batcher.addObservation(event)
			batcher.addLine("system", event.Message)
		}
	}
	command = flowruntime.WithCommandActivity(command, batcher.touchActivity)
	go func() {
		completed.output, completed.dockerExit, completed.err = flowruntime.ExecRunnerCommand(execCtx, sandbox, command, sink)
		close(processDone) // Publish the result without consuming it when checking for a late stop.
	}()
	renewTicker := time.NewTicker(leaseRenewInterval)
	defer renewTicker.Stop()
	controlTicker := time.NewTicker(controlFallbackInterval)
	defer controlTicker.Stop()
	controlCh := d.taskControl(task.ID)
	flushTicker := time.NewTicker(eventFlushInterval)
	defer flushTicker.Stop()
	canceled := false
	stalledOut := false
	stallTimeout := flowruntime.SOPNodeStallTimeout()
	batcher.touchActivity()
	ctxDone := ctx.Done()
	for {
		select {
		case <-ctxDone:
			ctxDone = nil
			canceled = true
			cancel()
		case reason := <-completion.gate:
			completion.requestStop(batcher, &reason, canceled || stalledOut, stop)
		case <-completion.drain:
			completion.requestStop(batcher, nil, canceled || stalledOut, stop)
		case <-processDone:
			err := completion.processError(batcher, completed.err, canceled || stalledOut)
			if execCtx.Err() != nil && runnerTaskSandboxDriver(task) == "docker" && completed.dockerExit == "" {
				completed.dockerExit = domain.RunnerDockerExitUnconfirmed
			}
			if completed.dockerExit == domain.RunnerDockerExitUnconfirmed {
				// A protocol drain or cancellation must not hide a failed stop.
				err = errors.New("无法确认 Docker 任务已退出，请在执行机器核实后重试")
			}
			batcher.finalizeProtocol(err == nil)
			batcher.flushFinal(ctx)
			result := execResult{result: batcher.taskResult(completed.output), dockerExit: completed.dockerExit}
			if result.dockerExit == domain.RunnerDockerExitUnconfirmed {
				result.status, result.errMsg = domain.RunnerTaskFailed, err.Error()
				return result
			}
			if stalledOut {
				result.status = domain.RunnerTaskFailed
				result.errMsg = fmt.Sprintf("executor produced no output for %s (stall timeout)", stallTimeout)
				return result
			}
			if canceled || ctx.Err() != nil {
				result.status = domain.RunnerTaskCanceled
				result.errMsg = "runner stopped"
				return result
			}
			result.exitCode = exitCode(err)
			if err != nil {
				result.status = domain.RunnerTaskFailed
				result.errMsg = batcher.failureError(err)
				result.recoveryState = runnerErrorRecoveryState(err)
			} else {
				result.status = domain.RunnerTaskSuccess
			}
			return result
		case <-flushTicker.C:
			batcher.flushAsync(ctx)
			if stallTimeout > 0 && !canceled && !completion.reclaimed && completion.gateErr == nil && !stalledOut && batcher.idleFor() >= stallTimeout {
				stalledOut = true
				batcher.addLine("system", fmt.Sprintf("executor produced no output for %s; stopping stalled process", stallTimeout))
				cancel()
			}
		case <-renewTicker.C:
			if taskLeaseManaged(ctx) {
				continue
			}
			renewCtx, renewCancel := context.WithTimeout(ctx, 20*time.Second)
			resp, renewErr := d.client.RenewLease(renewCtx, task.ID)
			renewCancel()
			if renewErr == nil && resp != nil && strings.EqualFold(resp.DesiredState, domain.RunnerTaskDesiredCancel) && !canceled {
				canceled = true
				batcher.addLine("system", "cancel requested by platform")
				cancel()
			}
		case <-controlTicker.C:
			controlCtx, controlCancel := context.WithTimeout(ctx, 5*time.Second)
			resp, controlErr := d.client.TaskControl(controlCtx, task.ID)
			controlCancel()
			if controlErr == nil && resp != nil && strings.EqualFold(resp.DesiredState, domain.RunnerTaskDesiredCancel) && !canceled {
				canceled = true
				batcher.addLine("system", "cancel requested by platform")
				cancel()
			}
		case desiredState := <-controlCh:
			if strings.EqualFold(desiredState, domain.RunnerTaskDesiredCancel) && !canceled {
				canceled = true
				batcher.addLine("system", "cancel requested by platform")
				cancel()
			}
		}
	}
}

func tailString(value string, limit int) string {
	return textclip.Suffix(value, limit)
}

func newEventBatcher(task domain.RunnerTask, client *Client) *eventBatcher {
	b := &eventBatcher{taskID: task.ID, client: client, lastActivity: time.Now()}
	if task.Invocation != nil {
		b.observer = flowruntime.NewProtocolObserver(task.Invocation.Executor, b.addObservation)
	}
	return b
}

func (b *eventBatcher) touchActivity() {
	b.mu.Lock()
	b.lastActivity = time.Now()
	b.mu.Unlock()
}

func (b *eventBatcher) idleFor() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lastActivity.IsZero() {
		return 0
	}
	return time.Since(b.lastActivity)
}

func (b *eventBatcher) add(typ, data string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastActivity = time.Now()
	b.seq++
	b.buf = append(b.buf, domain.RunnerTaskEvent{Seq: b.seq, Type: typ, Data: data, Ts: time.Now().UTC()})
	b.size += len(data)
	if typ == "stdout" {
		b.tail.add(data)
	}
	if typ == "stderr" {
		b.stderrTail = append(b.stderrTail, data)
		if len(b.stderrTail) > 40 {
			b.stderrTail = b.stderrTail[len(b.stderrTail)-40:]
		}
	}
}

func (b *eventBatcher) addLine(typ, line string) {
	if line == "" {
		return
	}
	b.add(typ, line)
	if b.observer != nil && (typ == "stdout" || typ == "stderr") {
		level := "info"
		if typ == "stderr" {
			level = "error"
		}
		b.observer.Handle(domain.TelemetryEvent{Category: "process", Name: "process." + typ, Phase: "progress", Level: level, Message: line, Timestamp: time.Now().UTC()})
	}
}

func (b *eventBatcher) addObservation(event domain.TelemetryEvent) {
	// Plain stdout already travels through the raw runner channel. The server
	// turns non-protocol lines into process observations, while JSONL frames are
	// discarded after normalization. Stderr remains a structured observation,
	// matching local/cloud execution.
	if event.Name == "process.stdout" {
		return
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	raw, err := json.Marshal(event)
	if err != nil {
		b.add("system", "encode observation: "+err.Error())
		return
	}
	b.add("observation", string(raw))
}

func (b *eventBatcher) finalizeProtocol(success bool) {
	if b.observer != nil {
		b.observer.Finalize(success)
	}
}

func (b *eventBatcher) protocolProcessError(err error, stoppedAfterDrain bool) error {
	protocolErr := b.observer.SOPResultError()
	if err == nil || stoppedAfterDrain || errors.Is(protocolErr, flowruntime.ErrMaxTurns) {
		return protocolErr
	}
	return err
}

func (b *eventBatcher) failureError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	b.mu.Lock()
	stderr := strings.TrimSpace(strings.Join(b.stderrTail, "\n"))
	b.mu.Unlock()
	if stderr == "" || strings.Contains(message, stderr) {
		return message
	}
	return message + "\n最近的 stderr：" + tailString(stderr, 4000)
}

func (b *eventBatcher) visibleOutput() string {
	if b == nil || b.observer == nil {
		return ""
	}
	return strings.TrimSpace(b.observer.VisibleOutput())
}

// taskResult prefers the protocol's visible text (terminal result, else the
// latest assistant message). Raw stdout is only the fallback for commands
// that are not an Agent stream, and for CLIs that emitted neither.
func (b *eventBatcher) taskResult(rawFallback string) string {
	if text := b.visibleOutput(); text != "" {
		if len(text) <= resultTailBytes {
			return text
		}
		return textclip.Prefix(text, resultTailBytes) + fmt.Sprintf("\n… [output truncated, %d bytes]", len(text))
	}
	return tailString(rawFallback, resultTailBytes)
}

// execResult is the outcome reported to the control plane.
type execResult struct {
	status        string
	exitCode      int
	result        string
	errMsg        string
	dockerExit    string
	recoveryState string
	outputs       *domain.RunnerTaskOutputs
}

func runnerErrorRecoveryState(err error) string {
	if errors.Is(err, flowruntime.ErrMaxTurns) {
		return domain.RunRecoveryRetryDecision
	}
	return domain.RunRecoveryForError(err)
}

// executeProcess spawns the Agent CLI in its own process group so a cancel
// reliably reaches the CLI's shell and MCP children, streams output through
// the batcher, renews the task lease while running, and honors a cancel
// requested through the lease renewal response. extraEnv injects
// task-scoped credentials (e.g. CODEBUDDY_API_KEY for CodeBuddy tasks).
func (d *Daemon) executeProcess(ctx context.Context, task domain.RunnerTask, argv []string, extraEnv ...map[string]string) execResult {
	return d.executeHostCommand(ctx, task, flowruntime.CommandSpec{Argv: argv}, extraEnv...)
}

func (d *Daemon) executeHostCommand(ctx context.Context, task domain.RunnerTask, command flowruntime.CommandSpec, extraEnv ...map[string]string) execResult {
	batcher := newEventBatcher(task, d.client)
	command, closeInput, err := batcher.observer.OpenSOPInput(command)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}
	}
	defer closeInput()
	if err := d.client.StartTask(ctx, task.ID); err != nil {
		if err == ErrUnauthorized {
			return execResult{status: domain.RunnerTaskFailed, errMsg: "runner session rejected"}
		}
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("start: %v", err)}
	}

	dir := d.taskWorkspace(task)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("workspace %s: %v", dir, err)}
	}

	command = flowruntime.PrepareHostOpenCodeCommand(ctx, dir, command)
	argv := command.Argv
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdin = command.Stdin
	// Agent CLI credentials live in the user environment on this machine;
	// the platform additionally injects task-scoped credentials (currently
	// the CodeBuddy API key, which cannot come from a local CLI login).
	cmd.Env = os.Environ()
	for _, env := range extraEnv {
		for key, value := range env {
			cmd.Env = upsertProcessEnv(cmd.Env, key, value)
		}
	}
	setProcessGroup(cmd)
	stdoutWriter := newLineStreamWriter("stdout", batcher)
	stderrWriter := newLineStreamWriter("stderr", batcher)
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter
	// Bound how long os/exec waits for inherited stdout/stderr descriptors
	// after the main executor process exits (e.g. a detached child/hook/MCP
	// process that kept the pipe open).
	cmd.WaitDelay = time.Second
	drainCtx, stopDrain := context.WithCancel(ctx)
	defer stopDrain()
	completion := taskCompletion{gate: watchTaskGate(drainCtx, task, dir)}
	if err := cmd.Start(); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("spawn %s: %v", argv[0], err)}
	}
	batcher.addLine("system", fmt.Sprintf("spawned pid=%d workspace=%s", cmd.Process.Pid, dir))
	batcher.addObservation(domain.TelemetryEvent{Category: "process", Name: "process.started", Phase: "start", Message: fmt.Sprintf("spawned pid=%d workspace=%s", cmd.Process.Pid, dir)})

	// One goroutine owns Wait, including cancellation and early control failures.
	// Closing processDone publishes processErr after output writers are flushed.
	processDone := make(chan struct{})
	stop := func() bool { return terminateProcessGroup(cmd, processDone) }
	var processErr error
	go func() {
		processErr = cmd.Wait()
		if errors.Is(processErr, exec.ErrWaitDelay) {
			processErr = nil
		}
		stdoutWriter.Flush()
		stderrWriter.Flush()
		close(processDone)
	}()
	defer func() {
		select {
		case <-processDone:
		default:
			terminateProcessGroup(cmd, processDone)
			<-processDone
		}
	}()

	renewTicker := time.NewTicker(leaseRenewInterval)
	defer renewTicker.Stop()
	controlTicker := time.NewTicker(controlFallbackInterval)
	defer controlTicker.Stop()
	controlCh := d.taskControl(task.ID)
	flushTicker := time.NewTicker(eventFlushInterval)
	defer flushTicker.Stop()

	completion.drain = batcher.observer.SOPDrainDeadline(drainCtx)
	canceled := false
	stalledOut := false
	stallTimeout := flowruntime.SOPNodeStallTimeout()
	batcher.touchActivity()
	ctxDone := ctx.Done()
	for {
		select {
		case <-ctxDone:
			ctxDone = nil
			if !canceled {
				canceled = true
				terminateProcessGroup(cmd, processDone)
			}
		case reason := <-completion.gate:
			completion.requestStop(batcher, &reason, canceled || stalledOut, stop)
		case <-completion.drain:
			completion.requestStop(batcher, nil, canceled || stalledOut, stop)
		case <-processDone:
			err := completion.processError(batcher, processErr, canceled || stalledOut)
			canceled = canceled || ctx.Err() != nil
			if canceled {
				err = nil
			}
			code := exitCode(err)
			level := "info"
			if err != nil || stalledOut {
				level = "error"
			}
			batcher.addObservation(domain.TelemetryEvent{Category: "process", Name: "process.finished", Phase: "finish", Level: level, Message: fmt.Sprintf("executor exited %d", code), Attributes: map[string]any{"exitCode": code}})
			batcher.finalizeProtocol(err == nil && !stalledOut)
			batcher.flushFinal(ctx)
			result := execResult{result: batcher.taskResult(batcher.result())}
			if stalledOut {
				result.status = domain.RunnerTaskFailed
				result.errMsg = fmt.Sprintf("executor produced no output for %s (stall timeout)", stallTimeout)
				return result
			}
			if canceled {
				result.status = domain.RunnerTaskCanceled
				result.errMsg = "runner stopped"
				return result
			}
			result.exitCode = code
			if err != nil {
				result.status = domain.RunnerTaskFailed
				result.errMsg = batcher.failureError(err)
				result.recoveryState = runnerErrorRecoveryState(err)
			} else {
				result.status = domain.RunnerTaskSuccess
			}
			return result
		case <-flushTicker.C:
			batcher.flushAsync(ctx)
			if stallTimeout > 0 && !canceled && !completion.reclaimed && completion.gateErr == nil && !stalledOut && batcher.idleFor() >= stallTimeout {
				stalledOut = true
				batcher.addLine("system", fmt.Sprintf("executor produced no output for %s; stopping stalled process", stallTimeout))
				terminateProcessGroup(cmd, processDone)
			}
		case <-renewTicker.C:
			if taskLeaseManaged(ctx) {
				continue
			}
			renewCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			resp, renewErr := d.client.RenewLease(renewCtx, task.ID)
			cancel()
			if renewErr != nil {
				if renewErr == ErrUnauthorized {
					return execResult{status: domain.RunnerTaskFailed, errMsg: "runner session rejected"}
				}
				continue
			}
			if resp != nil && strings.EqualFold(resp.DesiredState, domain.RunnerTaskDesiredCancel) && !canceled {
				canceled = true
				batcher.addLine("system", "cancel requested by platform")
				terminateProcessGroup(cmd, processDone)
			}
		case <-controlTicker.C:
			controlCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			resp, controlErr := d.client.TaskControl(controlCtx, task.ID)
			cancel()
			if controlErr == ErrUnauthorized {
				return execResult{status: domain.RunnerTaskFailed, errMsg: "runner session rejected"}
			}
			if controlErr == nil && resp != nil && strings.EqualFold(resp.DesiredState, domain.RunnerTaskDesiredCancel) && !canceled {
				canceled = true
				batcher.addLine("system", "cancel requested by platform")
				terminateProcessGroup(cmd, processDone)
			}
		case desiredState := <-controlCh:
			if strings.EqualFold(desiredState, domain.RunnerTaskDesiredCancel) && !canceled {
				canceled = true
				batcher.addLine("system", "cancel requested by platform")
				terminateProcessGroup(cmd, processDone)
			}
		}
	}
}

const maxStreamLineBytes = 1 << 20

type lineStreamWriter struct {
	mu      sync.Mutex
	typ     string
	batcher *eventBatcher
	pending []byte
}

func newLineStreamWriter(typ string, batcher *eventBatcher) *lineStreamWriter {
	return &lineStreamWriter{typ: typ, batcher: batcher}
}

func (w *lineStreamWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	if n > 0 {
		w.batcher.touchActivity()
	}
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			break
		}
		w.pending = append(w.pending, p[:i]...)
		w.batcher.addLine(w.typ, strings.TrimSuffix(string(w.pending), "\r"))
		w.pending = w.pending[:0]
		p = p[i+1:]
	}
	w.pending = append(w.pending, p...)
	if len(w.pending) >= maxStreamLineBytes {
		w.batcher.addLine(w.typ, string(w.pending))
		w.pending = w.pending[:0]
	}
	return n, nil
}

func (w *lineStreamWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pending) == 0 {
		return
	}
	line := strings.TrimSuffix(string(w.pending), "\r")
	w.pending = w.pending[:0]
	w.batcher.addLine(w.typ, line)
}

func streamPipe(r io.Reader, typ string, batcher *eventBatcher, done chan struct{}) {
	defer func() { done <- struct{}{} }()
	writer := newLineStreamWriter(typ, batcher)
	reader := bufio.NewReaderSize(r, 64<<10)
	_, err := io.Copy(writer, reader)
	writer.Flush()
	if err != nil && !isBenignStreamClose(err) {
		batcher.addLine("system", fmt.Sprintf("stream %s: %v", typ, err))
	}
}

func isBenignStreamClose(err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, os.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "file already closed") || strings.Contains(msg, "use of closed file")
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if ok := asExitError(err, &exitErr); ok {
		return exitErr.ExitCode()
	}
	return -1
}

func asExitError(err error, target **exec.ExitError) bool {
	if e, ok := err.(*exec.ExitError); ok {
		*target = e
		return true
	}
	return false
}

// setProcessGroup puts the CLI and all of its children into a new process
// group so a cancel cannot leave orphaned shells or MCP servers behind.
func setProcessGroup(cmd *exec.Cmd) {
	if runtime.GOOS == "windows" {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// terminateProcessGroup sends SIGTERM to the whole group, waits a grace
// period, then escalates to SIGKILL. It reports whether a signal was sent.
// processDone belongs to the single Wait caller; termination must not reap it.
func terminateProcessGroup(cmd *exec.Cmd, processDone <-chan struct{}) bool {
	select {
	case <-processDone:
		return false
	default:
	}
	if cmd.Process == nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return cmd.Process.Kill() == nil
	}
	pgid := -cmd.Process.Pid
	signaled := syscall.Kill(pgid, syscall.SIGTERM) == nil
	timer := time.NewTimer(cancelGrace)
	defer timer.Stop()
	select {
	case <-processDone:
	case <-timer.C:
	}
	// The CLI can exit on TERM while a child keeps writing to the checkout.
	// Keep the final signal scoped to the process group that we created.
	killed := syscall.Kill(pgid, syscall.SIGKILL) == nil
	return signaled || killed
}

func upsertProcessEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			if !found {
				out = append(out, prefix+value)
				found = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, prefix+value)
	}
	return out
}
