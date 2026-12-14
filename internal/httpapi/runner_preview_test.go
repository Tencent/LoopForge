package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerPreviewQueueAdmitsWorkspacesInTurn(t *testing.T) {
	var queue runnerPreviewQueue
	closed := make(chan struct{})
	release, err := queue.acquire(t.Context(), closed, "active", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	type admission struct {
		name    string
		release func()
		err     error
	}
	results := make(chan admission, 5)
	enqueue := func(ctx context.Context, workspace, name string, waiting int) {
		t.Helper()
		go func() {
			release, err := queue.acquire(ctx, closed, workspace, 1, 1)
			results <- admission{name, release, err}
		}()
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
			queue.mu.Lock()
			ready := queue.waiting == waiting
			queue.mu.Unlock()
			if ready {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("%s did not enter the queue", name)
	}
	receive := func() admission {
		t.Helper()
		select {
		case result := <-results:
			return result
		case <-time.After(time.Second):
			t.Fatal("no preview admission")
		}
		return admission{}
	}
	cancelled, cancel := context.WithCancel(t.Context())
	defer cancel()
	enqueue(t.Context(), "a", "a1", 1)
	enqueue(cancelled, "a", "a2", 2)
	enqueue(t.Context(), "a", "a3", 3)
	enqueue(t.Context(), "b", "b1", 4)
	enqueue(t.Context(), "b", "b2", 5)
	if _, err := queue.acquire(t.Context(), closed, "large-upload", previewQueueRequestBytes, 1); !errors.Is(err, errRunnerPreviewBusy) {
		t.Fatalf("queued byte limit: %v", err)
	}
	cancel()
	if got := receive(); got.name != "a2" || !errors.Is(got.err, context.Canceled) {
		t.Fatalf("cancelled entry: %+v", got)
	}
	release()
	for _, want := range []string{"a1", "b1", "a3", "b2"} {
		got := receive()
		if got.name != want || got.err != nil {
			t.Fatalf("admitted %s (%v), want %s", got.name, got.err, want)
		}
		got.release()
	}
	if queue.active != 0 || queue.waiting != 0 || queue.bytes != 0 || len(queue.queues) != 0 {
		t.Fatal("the preview queue retained an entry or slot")
	}
}

func TestLegacyRunnerPreviewQueuesAndYieldsControlCapacity(t *testing.T) {
	hub := quietRunnerHub()
	conn := testRunnerConn("legacy")
	registerTestConn(hub, conn)
	defer hub.unregister(conn)
	request := domain.RunnerWorkspaceRequest{
		RunID:     "preview",
		Operation: domain.RunnerWorkspaceOperationBrowser,
		Browser: &domain.BrowserRequest{
			Operation: "http",
			HTTP:      &domain.BrowserHTTPRequest{Port: 3000, Method: http.MethodGet, Path: "/module.js"},
		},
	}
	const requests = 40
	results := make([]<-chan workspaceResult, requests)
	for i := range results {
		results[i] = requestAsync(hub, conn.runnerID, request)
	}
	active := make([]string, legacyPreviewConcurrency)
	for i := range active {
		select {
		case message := <-conn.send:
			active[i] = message.RequestID
		case <-time.After(time.Second):
			t.Fatal("preview never reached the old runner")
		}
	}
	terminal := requestAsync(hub, conn.runnerID, domain.RunnerWorkspaceRequest{
		RunID: "other-workspace", Operation: domain.RunnerWorkspaceOperationTerminal,
	})
	success := domain.RunnerWorkspaceResponse{Status: http.StatusOK}
	if next := answerOnce(t, hub, conn, success); next.Operation != domain.RunnerWorkspaceOperationTerminal {
		t.Fatalf("preview used a slot reserved for control traffic: %+v", next)
	}
	if got := <-terminal; got.err != nil || got.response.Status != http.StatusOK {
		t.Fatalf("workspace terminal: %+v", got)
	}
	hub.resolveWorkspace(conn, active[0], domain.RunnerWorkspaceResponse{
		Status: http.StatusTooManyRequests, Error: "too many workspace requests",
	})
	for _, id := range active[1:] {
		hub.resolveWorkspace(conn, id, success)
	}
	for range requests - len(active) + 1 {
		answerOnce(t, hub, conn, success)
	}
	for _, result := range results {
		if got := <-result; got.err != nil || got.response.Status != http.StatusOK {
			t.Fatalf("legacy preview response: %+v", got)
		}
	}
}
