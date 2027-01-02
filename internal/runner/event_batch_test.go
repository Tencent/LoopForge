package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

// Enforce the limits of the existing Runner API, including JSON expansion.
func TestEventFlushSplitsBurstsAndRequeuesOnlyUnacknowledgedEvents(t *testing.T) {
	var mu sync.Mutex
	var calls int
	var accepted []domain.RunnerTaskEvent
	var rejected int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body struct {
			Events []domain.RunnerTaskEvent `json:"events"`
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, (2<<20)+1))
		if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, &body) != nil || len(body.Events) > 500 || len(body.Events) == 0 {
			rejected++
			w.WriteHeader(400)
			return
		}
		calls++
		if calls == 2 {
			w.WriteHeader(503)
			return
		}
		accepted = append(accepted, body.Events...)
		w.WriteHeader(204)
	}))
	defer server.Close()
	b := newEventBatcher(domain.RunnerTask{ID: "burst"}, NewClient(server.URL))
	var lines []string
	add := func(s string) { lines = append(lines, s); b.addLine("stdout", s) }
	for i := 0; i < 1201; i++ {
		add(fmt.Sprintf("row-%04d", i))
	}
	b.flush(t.Context())
	mu.Lock()
	first := len(accepted)
	mu.Unlock()
	if first != 500 || len(b.buf) != 701 || b.buf[0].Seq != 501 {
		t.Fatalf("first accepted=%d waiting=%d, want 500 and 701", first, len(b.buf))
	}
	for i := 0; i < 12; i++ {
		add(strings.Repeat("<&>\u0001", 16000))
	}
	add("final")
	b.flush(t.Context())
	mu.Lock()
	defer mu.Unlock()
	if rejected != 0 || len(accepted) != len(lines) || len(b.buf) != 0 || b.size != 0 {
		t.Fatalf("rejected=%d accepted=%d waiting=%d bytes=%d", rejected, len(accepted), len(b.buf), b.size)
	}
	for i, v := range accepted {
		if v.Seq != int64(i+1) || v.Data != lines[i] || v.Type != "stdout" {
			t.Fatalf("wrong event %d", i)
		}
	}
}

func TestEventFlushKeepsMovingAfterOneImpossibleEvent(t *testing.T) {
	var want []domain.RunnerTaskEvent
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Events []domain.RunnerTaskEvent }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		want = append(want, body.Events...)
		mu.Unlock()
		w.WriteHeader(204)
	}))
	defer server.Close()
	b := newEventBatcher(domain.RunnerTask{ID: "large"}, NewClient(server.URL))
	b.addLine("stdout", "before")
	b.addLine("observation", strings.Repeat("<", 400000))
	b.addLine("stdout", "after")
	b.flush(t.Context())
	mu.Lock()
	defer mu.Unlock()
	if len(want) != 3 || want[1].Seq != 2 || want[1].Type != "system" || strings.Contains(want[1].Data, "<") || want[2].Data != "after" || len(b.buf) != 0 {
		t.Fatalf("invalid fallback, delivered=%d queued=%d", len(want), len(b.buf))
	}
}

func TestRunnerTailStartsAtAFullCharacter(t *testing.T) {
	b := newEventBatcher(domain.RunnerTask{}, nil)
	suffix := strings.Repeat("x", resultTailBytes-1)
	b.add("stdout", "你好"+suffix)
	if got := b.result(); got != suffix {
		t.Fatalf("ring kept a partial character at %.3q", got)
	}
	if got := b.taskResult("🚀" + suffix); got != suffix {
		t.Fatal("fallback kept a partial character")
	}
}

func TestRunnerTailRetainsExactJoinedSuffix(t *testing.T) {
	b := newEventBatcher(domain.RunnerTask{}, nil)
	var old []string
	for _, n := range []int{0, 9, 137, resultTailBytes - 3, 1024, 1, 0, 1, resultTailBytes + 51, 0, 177} {
		line := strings.Repeat("x", n) + "行"
		b.add("stdout", line)
		b.add("stderr", "ignored")
		old = append(old, line)
		if got, want := b.result(), tailString(strings.Join(old, "\n"), resultTailBytes); got != want {
			t.Fatalf("tail lengths %d / %d after %d", len(got), len(want), n)
		}
	}
}
func TestRunnerLineStreamSplitAndFlush(t *testing.T) {
	b := newEventBatcher(domain.RunnerTask{}, nil)
	w := newLineStreamWriter("stdout", b)
	for _, p := range []string{"1\r", "\n2\n\n4\nhalf", "line\n", "last\r"} {
		if n, err := w.Write([]byte(p)); n != len(p) || err != nil {
			t.Fatal(n, err)
		}
	}
	w.Flush()
	var got []string
	for _, e := range b.buf {
		got = append(got, e.Data)
	}
	if !reflect.DeepEqual(got, []string{"1", "2", "4", "halfline", "last"}) {
		t.Fatal(got)
	}
}

func TestRunnerSlowEventUploadKeepsOneSenderAndJoinsAtFinish(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var seq []int64
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Events []domain.RunnerTaskEvent }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Events) == 0 {
			w.WriteHeader(400)
			return
		}
		if req.Events[0].Seq == 1 {
			close(started)
			<-release
		}
		mu.Lock()
		for _, e := range req.Events {
			seq = append(seq, e.Seq)
		}
		mu.Unlock()
		w.WriteHeader(204)
	}))
	defer s.Close()
	defer unblock()
	b := newEventBatcher(domain.RunnerTask{ID: "slow"}, NewClient(s.URL))
	b.addLine("stdout", "one")
	b.flushAsync(t.Context())
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("POST did not start")
	}
	b.addLine("stdout", "two")
	b.flushAsync(t.Context())
	final := make(chan struct{})
	go func() { b.flush(t.Context()); close(final) }()
	select {
	case <-final:
		t.Fatal("task completed before the first upload")
	case <-time.After(30 * time.Millisecond):
	}
	unblock()
	select {
	case <-final:
	case <-time.After(3 * time.Second):
		t.Fatal("sender blocked completion")
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(seq, []int64{1, 2}) {
		t.Fatalf("sequences %v", seq)
	}
}

func TestRunnerOutputTailUsesBoundedStorage(t *testing.T) {
	var tail runnerOutputTail
	line := strings.Repeat("log", 1024)
	for i := 0; i < 30000; i++ {
		tail.add(line)
	}
	if len(tail.buf) != resultTailBytes || cap(tail.buf) != resultTailBytes {
		t.Fatalf("stdout buffer len=%d cap=%d", len(tail.buf), cap(tail.buf))
	}
}

// Exercise both the Runner transport and the real API limit. A single oversized
// flush used to leave the queue permanently unable to deliver later events.
func TestEventBurstVisibleThroughPlatform(t *testing.T) {
	server, store, _ := newDaemonTestServer(t)
	d, err := New(Config{ServerURL: server.URL, BootstrapToken: "boot-secret", StatePath: filepath.Join(t.TempDir(), "state.json"), DefaultWorkspaceRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err = d.ensureRegistered(t.Context()); err != nil {
		t.Fatal(err)
	}
	task := domain.RunnerTask{ID: "rt-burst", Provider: "mock", Status: domain.RunnerTaskQueued, MaxAttempts: 1}
	if err = store.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	claimed, ok, err := store.ClaimRunnerTask(d.runnerID(), []string{"mock"}, time.Now().UTC(), time.Minute)
	if err != nil || !ok {
		t.Fatalf("claim ok=%v err=%v", ok, err)
	}
	b := newEventBatcher(claimed, d.client)
	for i := 0; i < 1201; i++ {
		b.addLine("stdout", fmt.Sprintf("item-%d", i))
	}
	b.flush(t.Context())
	b.addLine("stdout", "next")
	b.flush(t.Context())
	rows := store.RunnerTaskEvents(task.ID)
	if len(rows) != 1202 || rows[1201].Data != "next" || rows[1201].Seq != 1202 {
		t.Fatalf("incomplete delivery: %d events", len(rows))
	}
}

type uploadingSandbox struct {
	cvRBlockingRunnerSandbox
	stopped chan struct{}
}

func (s *uploadingSandbox) Exec(ctx context.Context, _ flowruntime.CommandSpec, sink flowruntime.EventSink) (string, error) {
	sink(domain.TelemetryEvent{Name: "process.stdout", Message: "queued"})
	<-ctx.Done()
	close(s.stopped)
	return "", ctx.Err()
}

func TestSlowEventUploadDoesNotBlockRenewOrPlatformCancel(t *testing.T) {
	started, renewed, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var first, noteRenew, unblock sync.Once
	resume := func() { unblock.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/events"):
			first.Do(func() { close(started); <-release })
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/lease/renew"):
			select {
			case <-started:
				noteRenew.Do(func() { close(renewed) })
			default:
			}
			_ = json.NewEncoder(w).Encode(RenewResponse{LeaseUntil: time.Now().Add(time.Minute)})
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	defer resume()
	sb := &uploadingSandbox{cvRBlockingRunnerSandbox: cvRBlockingRunnerSandbox{workspace: t.TempDir()}, stopped: make(chan struct{})}
	d := &Daemon{client: NewClient(server.URL), controls: map[string]chan string{}, pendingControls: map[string]string{}}
	task := domain.RunnerTask{ID: "cancel-while-uploading"}
	d.registerTaskControl(task.ID)
	defer d.unregisterTaskControl(task.ID)
	ctx, stop := d.keepTaskLease(t.Context(), task, 50*time.Millisecond)
	defer stop()
	done := make(chan execResult, 1)
	go func() { done <- d.executeSandboxProcess(ctx, task, sb, flowruntime.CommandSpec{Argv: []string{"x"}}) }()
	select {
	case <-renewed:
	case <-time.After(5 * time.Second):
		t.Fatal("lease was not renewed during the upload")
	}
	d.signalTaskControl(task.ID, domain.RunnerTaskDesiredCancel)
	select {
	case <-sb.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("cancel was blocked by the upload")
	}
	resume()
	select {
	case result := <-done:
		if result.status != domain.RunnerTaskCanceled {
			t.Fatalf("status=%s", result.status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sender was not joined")
	}
}
