// Package procwatch runs the long external commands that prepare a workspace
// (git clone, docker build) so a slow step is visible and bounded instead of
// silent: output is read as it arrives, progress reaches an observer carried on
// the context, a command that stops printing is killed, and the error keeps
// only the last lines of output.
package procwatch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Kind is the lifecycle step of one watched command.
type Kind string

const (
	Started   Kind = "started"
	Progress  Kind = "progress"
	Completed Kind = "completed"
	Failed    Kind = "failed"
)

// Event reports one lifecycle step. Stage is a stable key ("clone", "image");
// Message is ready to show to a person.
type Event struct {
	Stage   string
	Kind    Kind
	Message string
	Output  string // bounded, redacted output tail, including on completion/failure
	Elapsed time.Duration
}

// Observer receives events. It is called from the goroutine reading output and
// must not block for long.
type Observer func(Event)

type observerKey struct{}

// WithObserver attaches the observer that Run reports to. Callers that do not
// attach one still get the watchdog, timeout and short errors.
func WithObserver(ctx context.Context, observer Observer) context.Context {
	return context.WithValue(ctx, observerKey{}, observer)
}

// WithAdditionalObserver preserves an existing observer, such as the run
// timeline, when also reporting output to the workspace-opening UI.
func WithAdditionalObserver(ctx context.Context, observer Observer) context.Context {
	previous := observerFrom(ctx)
	return WithObserver(ctx, func(event Event) {
		if previous != nil {
			previous(event)
		}
		observer(event)
	})
}

func observerFrom(ctx context.Context) Observer {
	observer, _ := ctx.Value(observerKey{}).(Observer)
	return observer
}

// Options describes one watched command.
type Options struct {
	Stage string // stable key reported on events
	Label string // what the command does, e.g. "克隆仓库 web"
	// Stall kills the command after this long without any output. Zero
	// disables it. StallEnv names the setting that changes it, for the error.
	Stall    time.Duration
	StallEnv string
	// Timeout bounds the whole command. Zero leaves only the caller's context.
	Timeout    time.Duration
	TimeoutEnv string
	// Redact scrubs secrets from every line before it is kept or reported.
	Redact func(string) string
	// OnLine receives each nonempty line after redaction, independently of
	// the throttled progress events. The callback should return promptly.
	OnLine func(string)
}

const (
	tailLines     = 20
	tailBytes     = 16 << 10
	maxLineBytes  = 64 << 10
	progressEvery = 10 * time.Second
	waitDelay     = 5 * time.Second
)

// WithinTimeout shares the configured command budget across its preparation
// stages. An earlier caller deadline still takes precedence.
func WithinTimeout(ctx context.Context, opts Options, work func(context.Context) error) error {
	if opts.Timeout <= 0 {
		return work(ctx)
	}
	started := time.Now()
	ctx, cancel := context.WithTimeoutCause(ctx, opts.Timeout, errTimeout)
	defer cancel()
	err := work(ctx)
	if err != nil && !Stopped(err) {
		return stopError(context.Cause(ctx), opts, time.Since(started), err)
	}
	return err
}

// Configure applies the same cancellation policy to short commands whose full
// output is needed by their caller, so they cannot use Run's tail-only capture.
func Configure(cmd *exec.Cmd) {
	killGroup(cmd)
	cmd.WaitDelay = waitDelay
}

// Run starts the command build returns and waits for it. build receives the
// context to bind with exec.CommandContext; Run owns Stdout and Stderr.
// The returned text is the redacted tail of the output; on failure the error
// says why (exit, stall, timeout) and does not repeat that tail.
func Run(ctx context.Context, build func(context.Context) *exec.Cmd, opts Options) (string, error) {
	return RunWithOutput(ctx, func(ctx context.Context, out io.Writer) error {
		cmd := build(ctx)
		killGroup(cmd)
		cmd.Stdout, cmd.Stderr = out, out
		// Git and Docker helpers can keep pipes open after cancellation.
		cmd.WaitDelay = waitDelay
		return cmd.Run()
	}, opts)
}

// RunWithOutput watches a process launched by an execution environment that
// streams output to a writer and observes cancellation on the supplied context.
func RunWithOutput(ctx context.Context, run func(context.Context, io.Writer) error, opts Options) (string, error) {
	observer := observerFrom(ctx)
	emit := func(kind Kind, message, output string, elapsed time.Duration) {
		if observer != nil {
			observer(Event{Stage: opts.Stage, Kind: kind, Message: message, Output: output, Elapsed: elapsed})
		}
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if opts.Timeout > 0 {
		var stop context.CancelFunc
		runCtx, stop = context.WithTimeoutCause(runCtx, opts.Timeout, errTimeout)
		defer stop()
	}
	started := time.Now()
	out := &lineWriter{redact: opts.Redact, last: started}
	out.onLine = func(line string, now time.Time) {
		if opts.OnLine != nil {
			opts.OnLine(line)
		}
		if now.Sub(out.lastEmit) < progressEvery {
			return
		}
		out.lastEmit = now
		emit(Progress, opts.Label+"："+line, strings.Join(out.lines, "\n"), now.Sub(started))
	}
	emit(Started, "正在"+opts.Label, "", 0)

	done := make(chan struct{})
	if opts.Stall > 0 {
		go watchStall(runCtx, cancel, out, opts.Stall, done)
	}
	err := run(runCtx, out)
	close(done)
	out.flush()
	elapsed := time.Since(started)
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	tail := out.tail()
	if err == nil {
		emit(Completed, fmt.Sprintf("%s 完成，耗时 %s", opts.Label, roundDuration(elapsed)), tail, elapsed)
		return tail, nil
	}
	err = stopError(context.Cause(runCtx), opts, elapsed, err)
	emit(Failed, failureMessage(opts.Label, elapsed, err, tail), tail, elapsed)
	return tail, err
}

// stopError wraps err in a StoppedError when cause shows Run's watchdog, its
// own timeout or the caller's deadline stopped the command; any other failure
// is returned unchanged.
func stopError(cause error, opts Options, elapsed time.Duration, err error) error {
	switch {
	case errors.Is(cause, errStalled):
		return &StoppedError{fmt.Sprintf("%s 已 %s 没有任何输出，判定卡住并停止%s", opts.Label, roundDuration(opts.Stall), settingHint(opts.StallEnv)), err}
	case errors.Is(cause, errTimeout):
		return &StoppedError{fmt.Sprintf("%s 超过 %s 仍未完成，已停止%s", opts.Label, roundDuration(opts.Timeout), settingHint(opts.TimeoutEnv)), err}
	case errors.Is(cause, context.DeadlineExceeded):
		// The caller's own limit (an assistant turn, a preparation request).
		return &StoppedError{fmt.Sprintf("%s 在调用方时限内没有完成（已运行 %s），已停止", opts.Label, roundDuration(elapsed)), err}
	}
	return err
}

// failureMessage is the Failed event text: the error plus the last few lines
// of output.
func failureMessage(label string, elapsed time.Duration, err error, tail string) string {
	message := fmt.Sprintf("%s 失败（耗时 %s）：%v", label, roundDuration(elapsed), err)
	if last := lastLines(tail, 3); last != "" {
		message += "\n" + last
	}
	return message
}

var (
	errStalled = errors.New("procwatch: no output")
	errTimeout = errors.New("procwatch: timeout")
)

// StoppedError is a command Run killed because it stalled or ran past its
// timeout. Running the same command again would wait just as long, so callers
// use Stopped to skip their retries.
type StoppedError struct {
	reason string
	err    error
}

func (e *StoppedError) Error() string { return e.reason + ": " + e.err.Error() }
func (e *StoppedError) Unwrap() error { return e.err }

// Stopped reports whether err comes from a command Run killed for a stall or
// timeout.
func Stopped(err error) bool {
	var stopped *StoppedError
	return errors.As(err, &stopped)
}

func watchStall(ctx context.Context, cancel context.CancelCauseFunc, out *lineWriter, stall time.Duration, done <-chan struct{}) {
	tick := min(stall/4, time.Second)
	if tick <= 0 {
		tick = time.Millisecond
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if now.Sub(out.lastActivity()) >= stall {
				cancel(errStalled)
				return
			}
		}
	}
}

func settingHint(env string) string {
	if env == "" {
		return ""
	}
	return "（可用 " + env + " 调整）"
}

// DurationEnv reads a Go duration such as "10m" from name. "0" disables the
// limit; a missing or malformed value keeps def.
func DurationEnv(name string, def time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def
	}
	if raw == "0" {
		return 0
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed < 0 {
		return def
	}
	return parsed
}

func roundDuration(d time.Duration) string {
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}

func lastLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// lineWriter splits output on \n and \r (git redraws progress with \r), keeps
// the last lines, and records when output last arrived.
type lineWriter struct {
	mu          sync.Mutex
	redact      func(string) string
	onLine      func(string, time.Time)
	pending     bytes.Buffer
	discardLine bool
	lines       []string
	last        time.Time
	lastEmit    time.Time
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	w.last = now
	for _, b := range p {
		if b == '\n' || b == '\r' {
			w.endLine(now)
			continue
		}
		if !w.discardLine {
			w.pending.WriteByte(b)
			if w.pending.Len() > maxLineBytes {
				// Never publish a fragment of an oversized line: a credential
				// split across writes must be redacted as a whole or discarded.
				w.pending.Reset()
				w.discardLine = true
			}
		}
	}
	return len(p), nil
}

func (w *lineWriter) endLine(now time.Time) {
	if w.discardLine {
		w.discardLine = false
		return
	}
	line := strings.TrimSpace(w.pending.String())
	w.pending.Reset()
	if line == "" {
		return
	}
	if w.redact != nil {
		line = w.redact(line)
	}
	if len(line) > tailBytes {
		start := len(line) - tailBytes
		for start < len(line) && !utf8.RuneStart(line[start]) {
			start++
		}
		line = line[start:]
	}
	// "Receiving objects: 27% ..." redraws the same counter; keep only the
	// newest so the tail shows what happened, not 20 copies of one counter.
	if n := len(w.lines); n > 0 && sameCounter(w.lines[n-1], line) {
		w.lines[n-1] = line
	} else {
		w.lines = append(w.lines, line)
		if len(w.lines) > tailLines {
			w.lines = w.lines[len(w.lines)-tailLines:]
		}
	}
	for size := len(strings.Join(w.lines, "\n")); size > tailBytes && len(w.lines) > 1; {
		size -= len(w.lines[0]) + 1
		w.lines = w.lines[1:]
	}
	if w.onLine != nil {
		w.onLine(line, now)
	}
}

func sameCounter(previous, line string) bool {
	i := strings.Index(line, ": ")
	if i <= 0 || !strings.Contains(line[i:], "%") {
		return false
	}
	return strings.HasPrefix(previous, line[:i+2])
}

func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.endLine(time.Now())
}

func (w *lineWriter) tail() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.lines, "\n")
}

func (w *lineWriter) lastActivity() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}
