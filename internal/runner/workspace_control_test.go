package runner

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"github.com/gorilla/websocket"
)

func TestRunnerWorkspaceFileSlotsAreIndependent(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	root := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	for _, id := range []string{"busy", "available"} {
		if err := os.MkdirAll(filepath.Join(root, "runs", id, "workspace"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var held []func()
	for range 8 {
		release, err := d.workspaceRequests.Acquire(ctx, "busy")
		if err != nil {
			t.Fatal(err)
		}
		release = sync.OnceFunc(release)
		held = append(held, release)
		t.Cleanup(release)
	}

	result := make(chan error, 1)
	conn := controlTestServer(t, func(peer *websocket.Conn) {
		_ = peer.SetReadDeadline(time.Now().Add(3 * time.Second))
		tree := func(runID, owner string) controlMessage {
			return controlMessage{Type: "workspace.request", RequestID: runID, WorkspaceRequest: &domain.RunnerWorkspaceRequest{
				RunID: runID, WorkspaceRunID: owner,
				WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Operation: domain.RunnerWorkspaceOperationTree,
			}}
		}
		write := controlMessage{Type: "workspace.request", RequestID: "canceled-write", WorkspaceRequest: &domain.RunnerWorkspaceRequest{
			RunID: "busy", RunStatus: "succeeded", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
			Operation: domain.RunnerWorkspaceOperationWrite, Path: "canceled.txt", Content: "must not be written", ExpectedSHA256: "missing",
		}}
		for _, message := range []controlMessage{
			tree("busy", ""), tree("child", "busy"), write,
			{Type: "workspace.cancel", RequestID: write.RequestID}, tree("available", ""),
		} {
			if err := peer.WriteJSON(message); err != nil {
				result <- err
				return
			}
		}
		for _, wantID := range []string{"available", "busy", "child"} {
			var reply controlMessage
			if err := peer.ReadJSON(&reply); err != nil {
				result <- err
				return
			}
			if reply.RequestID != wantID || reply.WorkspaceResponse == nil || reply.WorkspaceResponse.Status != http.StatusOK {
				result <- fmt.Errorf("got workspace %s with response %+v, want successful response for %s", reply.RequestID, reply.WorkspaceResponse, wantID)
				return
			}
			if wantID == "available" {
				held[0]()
			}
		}
		result <- nil
	})
	finished := make(chan error, 1)
	go func() { finished <- d.readControls(ctx, conn) }()
	select {
	case err := <-result:
		if err != nil {
			t.Error(err)
		}
	case <-ctx.Done():
		t.Error("control requests timed out")
	}
	cancel()
	<-finished
	if _, err := os.Stat(filepath.Join(root, "runs", "busy", "workspace", "canceled.txt")); !os.IsNotExist(err) {
		t.Fatalf("canceled queued write left a file: %v", err)
	}
}

func TestWorkspacePreparationDoesNotBlockTaskControl(t *testing.T) {
	d, request, root := runnerPreparationFixture(t)
	request.Workflow.Nodes[0].Script = "touch preparation-started; sleep 2"
	d.controls = map[string]chan string{}
	d.pendingControls = map[string]string{}
	control := d.registerTaskControl("active-task")
	defer d.unregisterTaskControl("active-task")
	connections := make(chan *websocket.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err == nil {
			connections <- conn
		}
	}))
	defer server.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	peer := <-connections
	defer peer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = d.readControls(ctx, client)
	}()
	defer d.closeAllRunSandboxes(context.Background())
	shutdown := sync.OnceFunc(func() {
		cancel()
		select {
		case <-finished:
		case <-time.After(4 * time.Second):
			t.Fatal("control shutdown did not join preparation")
		}
	})
	defer shutdown()
	if err := peer.WriteJSON(controlMessage{Type: "workspace.request", RequestID: "slow-preparation", WorkspaceRequest: &request}); err != nil {
		t.Fatal(err)
	}
	// Allow for native sandbox startup on busy hosts. The cancellation
	// latency assertion below starts only once the script is running.
	waitFor(t, 5*time.Second, "preparation to start", func() bool {
		_, err := os.Stat(filepath.Join(root, "preparation-started"))
		return err == nil
	})
	if err := peer.WriteJSON(controlMessage{Type: "task.control", TaskID: "active-task", DesiredState: domain.RunnerTaskDesiredCancel}); err != nil {
		t.Fatal(err)
	}
	select {
	case state := <-control:
		if state != domain.RunnerTaskDesiredCancel {
			t.Fatalf("control = %q", state)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("long workspace preparation blocked task cancellation")
	}
	// A status read remains available while scripts run; responses share one
	// serialized writer, rather than concurrent gorilla websocket writes.
	request.Operation = domain.RunnerWorkspaceOperationPreparationStatus
	if err := peer.WriteJSON(controlMessage{Type: "workspace.request", RequestID: "status", WorkspaceRequest: &request}); err != nil {
		t.Fatal(err)
	}
	peer.SetReadDeadline(time.Now().Add(time.Second))
	var response controlMessage
	if err := peer.ReadJSON(&response); err != nil {
		t.Fatal(err)
	}
	if response.RequestID != "status" || response.WorkspaceResponse == nil || response.WorkspaceResponse.Status != 200 {
		t.Fatalf("status response: %+v", response)
	}
	shutdown()
	if _, active := d.workspacePreparing.Load(request.RunID); active {
		t.Fatal("control shutdown returned before preparation stopped")
	}
	gate := d.workspaceGate(request.RunID)
	if !gate.TryLock() {
		t.Fatal("control shutdown retained workspace preparation fence")
	}
	gate.Unlock()
}

func TestCheckpointCancellationReleasesRunnerWorkspaceForNextTurn(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "runs", "slow-export", "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(workspace, "slow.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Truncate(512 << 20); err != nil {
		file.Close()
		t.Fatal(err)
	}
	file.Close()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	request := domain.RunnerWorkspaceRequest{RunID: "slow-export", RunStatus: "succeeded", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Operation: domain.RunnerWorkspaceOperationCheckpointExport}
	result := make(chan error, 1)
	conn := controlTestServer(t, func(peer *websocket.Conn) {
		if err := peer.WriteJSON(controlMessage{Type: "workspace.request", RequestID: "export", WorkspaceRequest: &request}); err != nil {
			result <- err
			return
		}
		gate := d.requestGate(request)
		deadline := time.Now().Add(2 * time.Second)
		for gate.TryLock() {
			gate.Unlock()
			if time.Now().After(deadline) {
				result <- fmt.Errorf("export never acquired workspace fence")
				return
			}
			time.Sleep(time.Millisecond)
		}
		if err := peer.WriteJSON(controlMessage{Type: "workspace.cancel", RequestID: "export"}); err != nil {
			result <- err
			return
		}
		_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
		var response controlMessage
		if err := peer.ReadJSON(&response); err != nil {
			result <- err
			return
		}
		if response.WorkspaceResponse == nil || !strings.Contains(response.WorkspaceResponse.Error, "context canceled") {
			result <- fmt.Errorf("export did not stop: %+v", response)
			return
		}
		if !gate.TryLock() {
			result <- fmt.Errorf("stopped export retained workspace fence")
			return
		}
		gate.Unlock()
		request.Operation = domain.RunnerWorkspaceOperationTree
		if err := peer.WriteJSON(controlMessage{Type: "workspace.request", RequestID: "next-turn", WorkspaceRequest: &request}); err != nil {
			result <- err
			return
		}
		if err := peer.ReadJSON(&response); err != nil {
			result <- err
			return
		}
		if response.RequestID != "next-turn" || response.WorkspaceResponse == nil || response.WorkspaceResponse.Status != 200 {
			result <- fmt.Errorf("next turn blocked: %+v", response)
			return
		}
		result <- nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- d.readControls(ctx, conn) }()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("remote checkpoint cancellation timed out")
	}
	cancel()
	<-finished
}
