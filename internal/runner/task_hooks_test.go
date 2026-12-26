package runner

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

type hookRig struct {
	d    *Daemon
	dir  string
	mu   sync.Mutex
	sent strings.Builder
}

// events is everything the runner reported to the control plane.
func (r *hookRig) events() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sent.String()
}

func (r *hookRig) ended(t *testing.T) string {
	t.Helper()
	raw, _ := os.ReadFile(filepath.Join(r.dir, "ended"))
	return string(raw)
}

func sh(script string) taskHook { return taskHook{Command: []string{"/bin/sh", "-c", script}} }

// newHookRig is a runner whose operator declared hooks beside its state.json.
func newHookRig(t *testing.T, hooks taskHooks) *hookRig {
	t.Helper()
	rig := &hookRig{dir: t.TempDir()}
	t.Setenv("HOOK_RIG", rig.dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rig.mu.Lock()
		rig.sent.Write(body)
		rig.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	raw, _ := json.Marshal(hooks)
	if err := os.WriteFile(filepath.Join(rig.dir, taskHooksFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rig.d = &Daemon{
		cfg:             Config{DefaultWorkspaceRoot: t.TempDir(), StatePath: filepath.Join(rig.dir, "state.json")},
		client:          NewClient(server.URL),
		controls:        map[string]chan string{},
		pendingControls: map[string]string{},
	}
	return rig
}

// answering is a hook script that writes output to the hook's channel.
func answering(output string) string {
	return `printf '%s' '` + output + `' > "$AGENTFLOW_TASK_HOOK_OUTPUT"`
}

// endLog is a TaskEnd script that appends one line per call to ended beside the declaration.
const endLog = `echo "$AGENTFLOW_TASK_EVENT $AGENTFLOW_TASK_STATUS $AGENTFLOW_TASK_EXIT_CODE $AGENTFLOW_TASK_ID" >> "$HOOK_RIG/ended"`

func TestNoTaskHooksDeclaredLeavesTheTaskAsItWas(t *testing.T) {
	rig := newHookRig(t, taskHooks{})
	os.Remove(filepath.Join(rig.dir, taskHooksFile))
	result := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "plain"}, []string{"sh", "-c", "printf hello"})
	if result.status != domain.RunnerTaskSuccess || result.result != "hello" || strings.Contains(rig.events(), "task hook") {
		t.Fatalf("result=%+v events=%s", result, rig.events())
	}
}

func TestTaskStartRefusalFailsTheTaskBeforeItsCommand(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(answering(`{"decision":"refuse","reason":"held until the limit resets"}`))},
		TaskEnd: []taskHook{sh(endLog)}})
	marker := filepath.Join(rig.dir, "ran")
	result := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "refused"}, []string{"sh", "-c", `touch "$1"`, "sh", marker})
	_, ran := os.Stat(marker)
	if result.status != domain.RunnerTaskFailed || !strings.Contains(result.errMsg, "refused the task: held until the limit resets") || ran == nil {
		t.Fatalf("result=%+v command ran=%v", result, ran == nil)
	}
}

func TestTaskEndRunsAfterALaterTaskStartRefusesSoAnEarlierOneCanGiveBackWhatItTook(t *testing.T) {
	rig := newHookRig(t, taskHooks{
		TaskStart: []taskHook{sh(answering(`{"annotations":{"slot":"taken"}}`)), sh(answering(`{"decision":"refuse"}`))},
		TaskEnd:   []taskHook{sh(endLog)}})
	rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "t"}, []string{"sh", "-c", "true"})
	if rig.ended(t) != "TaskEnd refused 0 t\n" {
		t.Fatalf("TaskEnd=%q", rig.ended(t))
	}
}

func TestTaskStartEnvFillsOnlyNamesNothingElseSet(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(answering(`{"env":{"LAB_HOLD":"1","TAKEN":"hook","LAB_MODE":"hook"}}`))}})
	task := domain.RunnerTask{ID: "task-a", RunID: "run-a"}
	// The values themselves are masked in the output, so the command reports which ones it got.
	result := rig.d.executeProcess(context.Background(), task, []string{"sh", "-c",
		`printf '%s|%s|%s|%s' "${LAB_HOLD:+set}" "${TAKEN#task}" "${LAB_MODE:+set}" "$AGENTFLOW_RUN_ID"`},
		map[string]string{"TAKEN": "task", "lab_mode": "task"})
	if result.status != domain.RunnerTaskSuccess || result.result != "set|||run-a" {
		t.Fatalf("host env = %+v", result)
	}

	task.ProjectCredentialEnv = map[string]string{"CREDENTIAL": "secret"}
	task.Sandbox = &domain.RunnerSandboxSpec{}
	task.Sandbox.Profile.Environment = map[string]string{"profile": "profile"}
	command := flowruntime.WithCommandEnvironment(flowruntime.CommandSpec{Argv: []string{"x"}}, map[string]string{"TAKEN": "task"})
	got := freeTaskHookEnv(task, command, map[string]string{"LAB_HOLD": "1", "TAKEN": "hook", "credential": "hook", "PROFILE": "hook"})
	if len(got) != 1 || got["LAB_HOLD"] != "1" {
		t.Fatalf("sandbox command env = %v", got)
	}
}

func TestTaskStartOutputOutOfContractFailsTheTaskClosed(t *testing.T) {
	for name, output := range map[string]string{
		"identity":          `{"env":{"AGENTFLOW_RUN_ID":"other"}}`,
		"model credential":  `{"env":{"ANTHROPIC_API_KEY":"k"}}`,
		"proxy":             `{"env":{"https_proxy":"http://h"}}`,
		"loader":            `{"env":{"LD_PRELOAD":"/x.so"}}`,
		"unknown effect":    `{"command":["sh"]}`,
		"unknown decision":  `{"decision":"skip"}`,
		"annotation key":    `{"annotations":{"Bad Key":"v"}}`,
		"multi-line reason": `{"decision":"refuse","reason":"a\nb"}`,
		"not json":          `TOP-SECRET`,
		"over the size cap": `{"reason":"` + strings.Repeat("x", taskHookOutputLimit) + `"}`,
	} {
		rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(`echo TOP-SECRET; echo TOP-SECRET >&2; cat > "$AGENTFLOW_TASK_HOOK_OUTPUT" <<'EOF'` + "\n" + output + "\nEOF")}})
		marker := filepath.Join(rig.dir, "ran")
		result := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "t"}, []string{"sh", "-c", `touch "$1"`, "sh", marker})
		_, ran := os.Stat(marker)
		if result.status != domain.RunnerTaskFailed || ran == nil || strings.Contains(result.errMsg+rig.events(), "TOP-SECRET") {
			t.Errorf("%s: result=%+v command ran=%v events=%s", name, result, ran == nil, rig.events())
		}
	}
}

func TestTaskHooksFileOthersCanWriteFailsTheTaskClosed(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh("true")}})
	os.Chmod(filepath.Join(rig.dir, taskHooksFile), 0o666)
	result := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "t"}, []string{"sh", "-c", "true"})
	if result.status != domain.RunnerTaskFailed || !strings.Contains(result.errMsg, "writable by group or others") {
		t.Fatalf("result=%+v", result)
	}
}

func TestTaskStartTimeoutFailsTheTask(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{{Command: []string{"/bin/sleep", "30"}, TimeoutSec: 1}}})
	began := time.Now()
	result := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "slow"}, []string{"sh", "-c", "true"})
	if result.status != domain.RunnerTaskFailed || !strings.Contains(result.errMsg, "timed out after 1s") || time.Since(began) > 10*time.Second {
		t.Fatalf("result=%+v after %s", result, time.Since(began))
	}
}

func TestTaskStartTimeoutKillsTheProcessesTheHookStarted(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{{Command: []string{"/bin/sh", "-c",
		`sleep 30 & echo $! > "$HOOK_RIG/child"; wait`}, TimeoutSec: 1}}})
	rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "slow"}, []string{"sh", "-c", "true"})
	pid, _ := os.ReadFile(filepath.Join(rig.dir, "child"))
	alive := func() bool { return exec.Command("kill", "-0", strings.TrimSpace(string(pid))).Run() == nil }
	for deadline := time.Now().Add(5 * time.Second); alive() && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
	}
	if len(pid) == 0 || alive() {
		t.Fatalf("the hook's child %q outlived the hook's timeout", pid)
	}
}

func TestPlatformCancelDuringATaskStartHookStopsTheHookAndTheTask(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(`touch "$HOOK_RIG/started"; exec sleep 30`)}, TaskEnd: []taskHook{sh(endLog)}})
	rig.d.registerTaskControl("t")
	go func() {
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(rig.dir, "started")); err == nil {
				break
			}
		}
		rig.d.signalTaskControl("t", domain.RunnerTaskDesiredCancel)
	}()
	marker := filepath.Join(rig.dir, "ran")
	began := time.Now()
	result := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "t"}, []string{"sh", "-c", `touch "$1"`, "sh", marker})
	_, ran := os.Stat(marker)
	if result.status != domain.RunnerTaskCanceled || ran == nil || rig.ended(t) != "TaskEnd canceled 0 t\n" || time.Since(began) > 10*time.Second {
		t.Fatalf("result=%+v command ran=%v TaskEnd=%q after %s", result, ran == nil, rig.ended(t), time.Since(began))
	}
}

func TestTaskEndRunsOnceWithWhyTheTaskEnded(t *testing.T) {
	canceledBy := func(cause error) func() (context.Context, func()) {
		return func() (context.Context, func()) {
			ctx, cancel := context.WithCancelCause(context.Background())
			return ctx, func() { cancel(cause) }
		}
	}
	for _, tc := range []struct {
		name, script, want string
		wantStatus         string
		cancel             func() (context.Context, func())
	}{
		{name: "success", script: "true", want: "TaskEnd success 0 t\n", wantStatus: domain.RunnerTaskSuccess},
		{name: "failure", script: "exit 7", want: "TaskEnd failed 7 t\n", wantStatus: domain.RunnerTaskFailed},
		{name: "cancel", script: `touch "$1"; exec sleep 30`, want: "TaskEnd canceled 0 t\n", wantStatus: domain.RunnerTaskCanceled, cancel: canceledBy(errTaskCancelRequested)},
		{name: "lease lost", script: `touch "$1"; exec sleep 30`, want: "TaskEnd lease_lost 0 t\n", wantStatus: domain.RunnerTaskCanceled, cancel: canceledBy(ErrTaskLeaseLost)},
		{name: "shutdown", script: `touch "$1"; exec sleep 30`, want: "TaskEnd shutdown 0 t\n", wantStatus: domain.RunnerTaskCanceled, cancel: canceledBy(nil)},
	} {
		// A TaskEnd answer changes nothing: the refusal and the broken second hook are both ignored.
		rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh("true")}, TaskEnd: []taskHook{
			sh(endLog + "; " + answering(`{"decision":"refuse","annotations":{"cost.usd":"0.12"}}`)),
			sh("echo TOP-SECRET; exit 3")}})
		ctx, stop := context.Background(), func() {}
		started := filepath.Join(rig.dir, "started")
		if tc.cancel != nil {
			ctx, stop = tc.cancel()
			go func() {
				for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
					if _, err := os.Stat(started); err == nil {
						break
					}
				}
				stop()
			}()
		}
		result := rig.d.executeProcess(ctx, domain.RunnerTask{ID: "t"}, []string{"sh", "-c", tc.script, "sh", started})
		if result.status != tc.wantStatus || rig.ended(t) != tc.want {
			t.Errorf("%s: result=%+v TaskEnd=%q, want %q", tc.name, result, rig.ended(t), tc.want)
		}
		if events := rig.events(); !strings.Contains(events, "cost.usd=0.12") || !strings.Contains(events, "TaskEnd[1] ignored: exited 3") || strings.Contains(events, "TOP-SECRET") {
			t.Errorf("%s: events=%s", tc.name, events)
		}
	}
}

func TestSandboxTaskRunsItsHooksAroundTheCommand(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(answering(`{"annotations":{"hold":"none"}}`))}, TaskEnd: []taskHook{sh(endLog)}})
	sb := &cvRRunnerSandbox{workspace: t.TempDir(), output: "sandbox result"}
	result := rig.d.executeSandboxProcess(context.Background(), domain.RunnerTask{ID: "t"}, sb, flowruntime.CommandSpec{Argv: []string{"x"}})
	if result.status != domain.RunnerTaskSuccess || rig.ended(t) != "TaskEnd success 0 t\n" || !strings.Contains(rig.events(), "hold=none") {
		t.Fatalf("success: result=%+v TaskEnd=%q events=%s", result, rig.ended(t), rig.events())
	}

	os.Remove(filepath.Join(rig.dir, "ended"))
	blocking := &cvRBlockingRunnerSandbox{workspace: t.TempDir(), started: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-blocking.started
		cancel()
	}()
	result = rig.d.executeSandboxProcess(ctx, domain.RunnerTask{ID: "t"}, blocking, flowruntime.CommandSpec{Argv: []string{"x"}})
	if result.status != domain.RunnerTaskCanceled || rig.ended(t) != "TaskEnd shutdown 0 t\n" {
		t.Fatalf("cancel: result=%+v TaskEnd=%q", result, rig.ended(t))
	}
}

func TestTaskStartHookEnvValueIsMaskedInTheTaskLogAndResult(t *testing.T) {
	hook := sh(answering(`{"env":{"DEPLOY_TOKEN":"short-lived-9f2c"},"annotations":{"minted":"short-lived-9f2c"}}`))
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{hook}})
	host := rig.d.executeProcess(context.Background(), domain.RunnerTask{ID: "host"}, []string{"sh", "-c", `printf 'got %s' "$DEPLOY_TOKEN"`})
	sandbox := rig.d.executeSandboxProcess(context.Background(), domain.RunnerTask{ID: "sandbox"},
		&cvRRunnerSandbox{workspace: t.TempDir(), output: "got short-lived-9f2c"}, flowruntime.CommandSpec{Argv: []string{"x"}})
	if host.result != "got [redacted]" || sandbox.result != "got [redacted]" || strings.Contains(rig.events(), "short-lived-9f2c") {
		t.Fatalf("host=%q sandbox=%q events=%s", host.result, sandbox.result, rig.events())
	}

	refusing := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(answering(`{"env":{"DEPLOY_TOKEN":"short-lived-9f2c"},"decision":"refuse","reason":"minted short-lived-9f2c"}`))}})
	refused := refusing.d.executeProcess(context.Background(), domain.RunnerTask{ID: "refused"}, []string{"sh", "-c", "true"})
	if !strings.HasSuffix(refused.errMsg, "minted [redacted]") {
		t.Fatalf("refusal reason = %q", refused.errMsg)
	}
}

func TestHooksAreToldTheTaskWorkspaceProviderAndSandbox(t *testing.T) {
	told := `echo "$AGENTFLOW_TASK_EVENT $AGENTFLOW_TASK_WORKSPACE $AGENTFLOW_TASK_PROVIDER $AGENTFLOW_TASK_SANDBOX" >> "$HOOK_RIG/ended"`
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(told)}, TaskEnd: []taskHook{sh(told)}})
	task := domain.RunnerTask{ID: "t", Provider: "terminal"}
	rig.d.executeProcess(context.Background(), task, []string{"sh", "-c", "true"})
	ws := rig.d.taskWorkspace(task)
	if want := "TaskStart " + ws + " terminal local\nTaskEnd " + ws + " terminal local\n"; rig.ended(t) != want {
		t.Fatalf("hooks were told %q, want %q", rig.ended(t), want)
	}
}

func TestHooksAreToldWhatKindOfTaskRuns(t *testing.T) {
	agent := &domain.RunnerInvocation{}
	agent.Agent.ID = "reviewer"
	for _, tc := range []struct {
		want string
		task domain.RunnerTask
	}{
		{"agent", domain.RunnerTask{ID: "a", Provider: "claude", Invocation: agent}},
		{"agent", domain.RunnerTask{ID: "p", Provider: "claude", Prompt: "summarize"}},
		{"script", domain.RunnerTask{ID: "s", Provider: "terminal", Command: "python3 run.py", Invocation: &domain.RunnerInvocation{}}},
		{"command", domain.RunnerTask{ID: "c", Provider: "terminal", Command: "git push"}},
	} {
		rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(`echo "$AGENTFLOW_TASK_KIND" >> "$HOOK_RIG/ended"`)}})
		rig.d.executeProcess(context.Background(), tc.task, []string{"sh", "-c", "true"})
		if got := rig.ended(t); got != tc.want+"\n" {
			t.Fatalf("task %s's hook was told %q, want %s", tc.task.ID, got, tc.want)
		}
	}
}

func TestTaskHookTextIsRedactedOfProjectCredentials(t *testing.T) {
	rig := newHookRig(t, taskHooks{TaskStart: []taskHook{sh(answering(`{"decision":"refuse","reason":"saw hunter2-token","annotations":{"note":"hunter2-token"}}`))}})
	task := domain.RunnerTask{ID: "t", ProjectCredentialEnv: map[string]string{"DEPLOY_TOKEN": "hunter2-token"}}
	result := rig.d.executeProcess(context.Background(), task, []string{"sh", "-c", "true"})
	if result.status != domain.RunnerTaskFailed || strings.Contains(result.errMsg+rig.events(), "hunter2-token") {
		t.Fatalf("result=%+v events=%s", result, rig.events())
	}
}
