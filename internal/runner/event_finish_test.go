package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

type finalBurstSandbox struct {
	cvRBlockingRunnerSandbox
	calls int
}

func (s *finalBurstSandbox) Exec(_ context.Context, _ flowruntime.CommandSpec, sink flowruntime.EventSink) (string, error) {
	s.calls++
	for range 1001 {
		sink(domain.TelemetryEvent{Name: "process.stdout", Message: "last"})
	}
	return "done", nil
}

func TestRunnerRetriesUnacknowledgedEventsOnProcessExit(t *testing.T) {
	for _, mode := range []string{"native", "sandbox"} {
		t.Run(mode, func(t *testing.T) {
			var mu sync.Mutex
			var final []int64
			var accepted []int64
			starts := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if strings.HasSuffix(r.URL.Path, "/start") {
					starts++
				}
				if strings.HasSuffix(r.URL.Path, "/events") {
					var body struct{ Events []domain.RunnerTaskEvent }
					if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Events) == 0 {
						w.WriteHeader(400)
						return
					}
					fail := false
					for _, ev := range body.Events {
						if (mode == "native" && ev.Type == "observation" && strings.Contains(ev.Data, "process.finished")) || (mode == "sandbox" && ev.Seq == 1001) {
							fail = true
						}
					}
					if fail {
						final = append(final, body.Events[0].Seq)
						if len(final) == 1 {
							w.WriteHeader(503)
							return
						}
					}
					for _, ev := range body.Events {
						accepted = append(accepted, ev.Seq)
					}
				}
				w.WriteHeader(204)
			}))
			defer srv.Close()
			work := t.TempDir()
			d := &Daemon{client: NewClient(srv.URL)}
			task := domain.RunnerTask{ID: "last-events", Workspace: work}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			var got execResult
			if mode == "native" {
				got = d.executeProcess(ctx, task, []string{"/bin/sh", "-c", "echo once >> marker; echo done"})
				if p, err := os.ReadFile(filepath.Join(work, "marker")); err != nil || string(p) != "once\n" {
					t.Fatalf("native invocation count changed: %q %v", p, err)
				}
			} else {
				sb := &finalBurstSandbox{cvRBlockingRunnerSandbox: cvRBlockingRunnerSandbox{workspace: work}}
				got = d.executeSandboxProcess(ctx, task, sb, flowruntime.CommandSpec{Argv: []string{"synthetic"}})
				if sb.calls != 1 {
					t.Fatalf("sandbox invoked %d times", sb.calls)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if got.status != domain.RunnerTaskSuccess || got.result != "done" || starts != 1 ||
				len(final) != 2 || final[0] != final[1] || len(accepted) == 0 || (mode == "sandbox" && len(accepted) != 1001) {
				t.Fatalf("status=%s result=%q starts=%d final attempts=%v accepted=%d", got.status, got.result, starts, final, len(accepted))
			}
			for i, seq := range accepted {
				if seq != int64(i+1) {
					t.Fatalf("unexpected sequence %d at %d", seq, i)
				}
			}
		})
	}
}

func TestFinalEventRetryHonorsRejectionAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		stop   bool
		want   int
	}{
		{"rejected session", http.StatusUnauthorized, false, 1},
		{"lease lost", http.StatusConflict, false, 1},
		{"invalid request", http.StatusBadRequest, false, 1},
		{"shutdown", http.StatusServiceUnavailable, true, 1},
		{"rate limited", http.StatusTooManyRequests, false, 3},
		{"unavailable", http.StatusServiceUnavailable, false, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				if tc.status == http.StatusConflict {
					_ = json.NewEncoder(w).Encode(map[string]string{"error": ErrTaskLeaseLost.Error()})
				}
			}))
			defer srv.Close()
			b := newEventBatcher(domain.RunnerTask{ID: "last"}, NewClient(srv.URL))
			b.addLine("stdout", "answer")
			if tc.stop {
				cancel()
			}
			b.flushFinal(ctx)
			if int(calls.Load()) != tc.want || len(b.buf) != 1 || b.buf[0].Seq != 1 || b.result() != "answer" {
				t.Fatalf("requests=%d want=%d pending=%d", calls.Load(), tc.want, len(b.buf))
			}
		})
	}
}

type retryTimerTransport struct {
	retries  []time.Time
	attempts int
}

func (p *retryTimerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	p.attempts++
	if p.attempts > 1 {
		deadline, _ := r.Context().Deadline()
		p.retries = append(p.retries, deadline)
	}
	status := http.StatusServiceUnavailable
	if p.attempts == 3 {
		status = http.StatusNoContent
	}
	return &http.Response{StatusCode: status, Body: http.NoBody, Header: make(http.Header)}, nil
}

func TestFinalEventRetriesShareOneShortDeadline(t *testing.T) {
	transport := &retryTimerTransport{}
	c := NewClient("http://runner.invalid")
	c.http.Transport = transport
	b := newEventBatcher(domain.RunnerTask{ID: "deadline"}, c)
	b.addLine("stdout", "completed")
	b.flushFinal(t.Context())
	if transport.attempts != 3 || len(transport.retries) != 2 || len(b.buf) != 0 {
		t.Fatalf("attempts=%d pending=%d", transport.attempts, len(b.buf))
	}
	first, second := transport.retries[0], transport.retries[1]
	if first.IsZero() || !first.Equal(second) || time.Until(second) > 3*time.Second {
		t.Fatalf("retry deadlines %v", transport.retries)
	}
}
