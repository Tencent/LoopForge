package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

// Task lifecycle hooks are commands the runner's operator declares in
// task-hooks.json beside state.json. They run on the runner host, never in the
// task's sandbox, so a task cannot reach a hook or the file it answers in.
const (
	taskHooksFile          = "task-hooks.json"
	taskHookDefaultTimeout = 30 * time.Second
	// TaskEnd runs after a cancel, a lost lease or a shutdown: its time is fixed.
	taskHookEndTimeout  = 30 * time.Second
	taskHookOutputLimit = 64 << 10
	taskHookMaxEntries  = 16
	taskHookMaxEnvValue = 4096
	taskHookMaxText     = 256
)

var (
	errTaskCancelRequested = errors.New("task cancel requested")
	taskHookAnnotationKey  = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)
)

type taskHook struct {
	Command    []string `json:"command"`
	TimeoutSec int      `json:"timeoutSec,omitempty"`
}

type taskHooks struct {
	TaskStart []taskHook `json:"TaskStart,omitempty"`
	TaskEnd   []taskHook `json:"TaskEnd,omitempty"`
}

// taskHookOutput is all a hook may say, in the file AGENTFLOW_TASK_HOOK_OUTPUT names.
type taskHookOutput struct {
	Decision    string            `json:"decision,omitempty"` // "", "allow" or "refuse"
	Reason      string            `json:"reason,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

func decodeStrict(raw []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into)
}

// loadTaskHooks reads the operator's declaration; no file declares no hooks.
func (d *Daemon) loadTaskHooks() (taskHooks, error) {
	var hooks taskHooks
	if d.cfg.StatePath == "" {
		return hooks, nil
	}
	path := filepath.Join(filepath.Dir(d.cfg.StatePath), taskHooksFile)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return hooks, nil
	}
	if err != nil {
		return hooks, err
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o022 != 0 {
		return hooks, fmt.Errorf("%s is writable by group or others", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return hooks, err
	}
	if err := decodeStrict(raw, &hooks); err != nil {
		return hooks, fmt.Errorf("%s: %w", path, err)
	}
	for _, hook := range append(append([]taskHook{}, hooks.TaskStart...), hooks.TaskEnd...) {
		if len(hook.Command) == 0 || !filepath.IsAbs(hook.Command[0]) || hook.TimeoutSec < 0 {
			return hooks, fmt.Errorf("%s: a hook needs an absolute command and a timeoutSec of 0 or more", path)
		}
	}
	return hooks, nil
}

func printable(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func (o taskHookOutput) validate() error {
	if o.Decision != "" && o.Decision != "allow" && o.Decision != "refuse" {
		return errors.New("decision is neither allow nor refuse")
	}
	if len(o.Reason) > taskHookMaxText || !printable(o.Reason) {
		return errors.New("reason is over the size cap or not printable")
	}
	if len(o.Env) > taskHookMaxEntries || len(o.Annotations) > taskHookMaxEntries {
		return errors.New("too many env or annotation entries")
	}
	for name, value := range o.Env {
		if domain.ValidateProjectCredentialVariable(name) != nil {
			return fmt.Errorf("env name %.64q is invalid or reserved", name)
		}
		if len(value) > taskHookMaxEnvValue || strings.ContainsRune(value, 0) {
			return fmt.Errorf("env %s is over the size cap or holds a NUL", name)
		}
	}
	for key, value := range o.Annotations {
		if !taskHookAnnotationKey.MatchString(key) || len(value) > taskHookMaxText || !printable(value) {
			return fmt.Errorf("annotation %.64q is invalid", key)
		}
	}
	return nil
}

// runTaskHook runs one hook to its end or its timeout. Its stdout and stderr go
// nowhere: the output file is its only channel.
func runTaskHook(ctx context.Context, task domain.RunnerTask, hook taskHook, timeout time.Duration, env map[string]string) (taskHookOutput, error) {
	var out taskHookOutput
	dir, err := os.MkdirTemp("", "agentflow-task-hook-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(dir)
	hookCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(hookCtx, hook.Command[0], hook.Command[1:]...)
	// A timeout or a cancel kills the processes the hook started too.
	setProcessGroup(cmd)
	cmd.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return cmd.Process.Kill()
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	cmd.Env = os.Environ()
	for key, value := range flowruntime.TaskIdentityEnv(task) {
		cmd.Env = upsertProcessEnv(cmd.Env, key, value)
	}
	for key, value := range env {
		cmd.Env = upsertProcessEnv(cmd.Env, key, value)
	}
	file := filepath.Join(dir, "output.json")
	cmd.Env = upsertProcessEnv(cmd.Env, "AGENTFLOW_TASK_HOOK_OUTPUT", file)
	if err := cmd.Run(); err != nil {
		if errors.Is(hookCtx.Err(), context.DeadlineExceeded) {
			return out, fmt.Errorf("timed out after %s", timeout)
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if code := exitCode(err); code >= 0 {
			return out, fmt.Errorf("exited %d", code)
		}
		return out, errors.New("did not run")
	}
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, errors.New("output is unreadable")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, taskHookOutputLimit+1))
	if err != nil || len(raw) > taskHookOutputLimit {
		return out, errors.New("output is unreadable or over the size cap")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return out, nil
	}
	// The decoder's own message quotes the output: never passed on.
	if decodeStrict(raw, &out) != nil {
		return taskHookOutput{}, errors.New("output is not the hook output object")
	}
	if err := out.validate(); err != nil {
		return taskHookOutput{}, err
	}
	return out, nil
}

func annotateTaskHook(task domain.RunnerTask, batcher *eventBatcher, name string, annotations map[string]string) {
	if len(annotations) == 0 {
		return
	}
	keys := make([]string, 0, len(annotations))
	for key := range annotations {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	attributes := map[string]any{}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value := flowruntime.RedactProjectCredentials(task.ProjectCredentialEnv, annotations[key])
		attributes[key] = value
		parts = append(parts, key+"="+value)
	}
	message := "task hook " + name + ": " + strings.Join(parts, " ")
	batcher.addObservation(domain.TelemetryEvent{Category: "lifecycle", Name: "task.hook", Phase: "progress", Message: message, Attributes: attributes})
	batcher.addLine("system", message)
}

// startTaskHooks runs the TaskStart hooks in order, the task already marked
// running. A non-nil result ends the task before its command: a hook that
// fails, times out, answers out of contract or refuses fails it closed.
func (d *Daemon) startTaskHooks(ctx context.Context, task domain.RunnerTask, batcher *eventBatcher) (taskHooks, map[string]string, *execResult) {
	hooks, err := d.loadTaskHooks()
	if err != nil {
		return hooks, nil, stopTask(ctx, batcher, fmt.Sprintf("task hooks: %v", err))
	}
	// A cancel the platform pushes while a hook runs stops the hook, as it stops a command.
	hookCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		env  map[string]string
		stop *execResult
	}
	done := make(chan outcome, 1)
	go func() {
		env, stop := runTaskStartHooks(hookCtx, task, batcher, hooks.TaskStart, d.taskHookInput(task, "TaskStart"))
		done <- outcome{env, stop}
	}()
	controlCh := d.taskControl(task.ID)
	canceled := false
	for {
		select {
		case out := <-done:
			if canceled {
				batcher.addLine("system", "cancel requested by platform")
			}
			return hooks, out.env, out.stop
		case desiredState := <-controlCh:
			if strings.EqualFold(desiredState, domain.RunnerTaskDesiredCancel) {
				canceled = true
				cancel()
			}
		}
	}
}

func runTaskStartHooks(ctx context.Context, task domain.RunnerTask, batcher *eventBatcher, start []taskHook, input map[string]string) (map[string]string, *execResult) {
	env := map[string]string{}
	for i, hook := range start {
		name := fmt.Sprintf("TaskStart[%d]", i)
		timeout := taskHookDefaultTimeout
		if hook.TimeoutSec > 0 {
			timeout = time.Duration(hook.TimeoutSec) * time.Second
		}
		out, err := runTaskHook(ctx, task, hook, timeout, input)
		if err != nil {
			return nil, stopTask(ctx, batcher, fmt.Sprintf("task hook %s: %v", name, err))
		}
		// A value a hook hands the task, a short-lived secret say, is masked wherever it shows up.
		batcher.maskValues(out.Env)
		annotateTaskHook(task, batcher, name, out.Annotations)
		if out.Decision == "refuse" {
			return nil, stopTask(ctx, batcher, fmt.Sprintf("task hook %s refused the task: %s", name,
				flowruntime.RedactProjectCredentials(task.ProjectCredentialEnv, out.Reason)))
		}
		for key, value := range out.Env {
			env[key] = value
		}
	}
	return env, nil
}

// stopTask ends a task its TaskStart hooks did not let run.
func stopTask(ctx context.Context, batcher *eventBatcher, message string) *execResult {
	message = batcher.masked(message)
	if ctx.Err() != nil {
		return &execResult{status: domain.RunnerTaskCanceled, errMsg: "runner stopped"}
	}
	batcher.addLine("system", message)
	batcher.flush(ctx)
	return &execResult{status: domain.RunnerTaskFailed, errMsg: message}
}

// taskEndStatus names why the task ended. A canceled context does not say who
// canceled it: keepTaskLease gives the cause.
func taskEndStatus(ctx context.Context, result execResult, commandRan bool) string {
	switch result.status {
	case domain.RunnerTaskSuccess:
		return "success"
	case domain.RunnerTaskCanceled:
		cause := context.Cause(ctx)
		switch {
		case cause == nil || errors.Is(cause, errTaskCancelRequested):
			return "canceled"
		case errors.Is(cause, ErrTaskLeaseLost):
			return "lease_lost"
		}
		return "shutdown"
	}
	if !commandRan {
		return "refused"
	}
	return "failed"
}

// endTaskHooks runs the TaskEnd hooks once the task is over, whatever ended it,
// a TaskStart refusal included: a TaskStart hook that took something gets it back.
// Nothing a hook does here changes the task: only its annotations are kept.
func (d *Daemon) endTaskHooks(ctx context.Context, task domain.RunnerTask, batcher *eventBatcher, hooks taskHooks, result execResult, commandRan bool) {
	if len(hooks.TaskEnd) == 0 {
		return
	}
	env := d.taskHookInput(task, "TaskEnd")
	env["AGENTFLOW_TASK_STATUS"] = taskEndStatus(ctx, result, commandRan)
	env["AGENTFLOW_TASK_EXIT_CODE"] = strconv.Itoa(result.exitCode)
	endCtx := context.WithoutCancel(ctx)
	for i, hook := range hooks.TaskEnd {
		name := fmt.Sprintf("TaskEnd[%d]", i)
		timeout := taskHookEndTimeout
		if hook.TimeoutSec > 0 && time.Duration(hook.TimeoutSec)*time.Second < timeout {
			timeout = time.Duration(hook.TimeoutSec) * time.Second
		}
		out, err := runTaskHook(endCtx, task, hook, timeout, env)
		if err != nil {
			batcher.addLine("system", fmt.Sprintf("task hook %s ignored: %v", name, err))
			continue
		}
		annotateTaskHook(task, batcher, name, out.Annotations)
	}
	flushCtx, cancel := context.WithTimeout(endCtx, 10*time.Second)
	defer cancel()
	batcher.flush(flushCtx)
}

// taskHookInput is what every hook is told about its task besides its identity.
func (d *Daemon) taskHookInput(task domain.RunnerTask, event string) map[string]string {
	return map[string]string{"AGENTFLOW_TASK_EVENT": event, "AGENTFLOW_TASK_WORKSPACE": d.taskWorkspace(task),
		"AGENTFLOW_TASK_PROVIDER": task.Provider, "AGENTFLOW_TASK_SANDBOX": runnerTaskSandboxDriver(task),
		"AGENTFLOW_TASK_KIND": runnerTaskKind(task)}
}

// runnerTaskKind names what a task runs, from its fields rather than its id, in
// the order executeTask dispatches them; daemon actions run no hooks.
func runnerTaskKind(task domain.RunnerTask) string {
	switch {
	case task.Command != "" && task.Invocation != nil:
		return "script"
	case task.Command != "":
		return "command"
	}
	return "agent"
}

// freeTaskHookEnv keeps what the TaskStart hooks asked for under names no layer
// of a sandbox command has set, compared without case as the credential layer
// compares them.
func freeTaskHookEnv(task domain.RunnerTask, command flowruntime.CommandSpec, hookEnv map[string]string) map[string]string {
	layers := []map[string]string{flowruntime.CommandEnvironment(command), task.ProjectCredentialEnv}
	if task.Sandbox != nil {
		layers = append(layers, task.Sandbox.Profile.Environment)
	}
	taken := map[string]bool{}
	for _, layer := range layers {
		for key := range layer {
			taken[strings.ToUpper(key)] = true
		}
	}
	free := map[string]string{}
	for key, value := range hookEnv {
		if !taken[strings.ToUpper(key)] {
			free[key] = value
		}
	}
	return free
}
