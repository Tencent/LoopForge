package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBotRunnerCleanupScope(t *testing.T) {
	h, user, machine := botLoginFixture(t)
	machine.RunnerVersion = domain.RunnerVersionSafeBotCleanup
	if err := h.repo.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(machine.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	key := strings.Repeat("a", 64)
	due := []repo.BotNativeCleanup{
		{ID: "good", UserID: user.ID, Engine: "codex", StorageScope: botNativeScopeRunner, RunnerID: machine.ID, RunnerSessionKey: key},
		{ID: "duplicate", UserID: user.ID, Engine: "codex", StorageScope: botNativeScopeRunner, RunnerID: machine.ID, RunnerSessionKey: key},
		{ID: "traversal", UserID: user.ID, Engine: "codex", StorageScope: botNativeScopeRunner, RunnerID: machine.ID, RunnerSessionKey: "../home"},
		{ID: "foreign", UserID: user.ID + 1, Engine: "codex", StorageScope: botNativeScopeRunner, RunnerID: machine.ID, RunnerSessionKey: strings.Repeat("b", 64)},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan []repo.BotNativeCleanupResult, 1)
	go func() { done <- h.cleanBotNativeLogs(ctx, due) }()
	calls := 0
	for {
		select {
		case msg := <-conn.send:
			calls++
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil || req.Operation != "discard" || !req.Transient || req.SessionKey != key || req.SourceRoot != "" {
				t.Fatalf("unexpected request: %+v", req)
			}
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: json.RawMessage(`{}`)})
		case out := <-done:
			if calls != 1 || len(out) != 4 || out[0].Status != repo.BotNativeCleanupRemoved || out[1].Status != repo.BotNativeCleanupRemoved || out[2].Status != repo.BotNativeCleanupError || out[3].Status != repo.BotNativeCleanupError {
				t.Fatalf("calls=%d outcomes=%+v", calls, out)
			}
			return
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestBotRunnerCleanupRetryAndRestart(t *testing.T) {
	h, user, machine := botLoginFixture(t)
	item := repo.BotNativeCleanup{ID: "retry", UserID: user.ID, Engine: "codex", StorageScope: botNativeScopeRunner, RunnerID: machine.ID, RunnerSessionKey: strings.Repeat("c", 64)}
	out := h.cleanBotNativeLogs(t.Context(), []repo.BotNativeCleanup{item})
	if len(out) != 1 || out[0].Status != repo.BotNativeCleanupError {
		t.Fatalf("offline=%+v", out)
	}
	machine.RunnerVersion = domain.RunnerVersionSafeBotCleanup
	if err := h.repo.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(machine.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	for _, active := range []bool{true, false} {
		done := make(chan []repo.BotNativeCleanupResult, 1)
		go func() { done <- h.cleanBotNativeLogs(t.Context(), []repo.BotNativeCleanup{item}) }()
		msg := <-conn.send
		response := domain.RunnerWorkspaceResponse{Status: 200, Payload: json.RawMessage(`{}`)}
		if active {
			response.Status = 409
			response.Error = "会话原生进程仍在运行"
		}
		h.runnerControls.resolveWorkspace(conn, msg.RequestID, response)
		result := <-done
		want := repo.BotNativeCleanupRemoved
		if active {
			want = repo.BotNativeCleanupError
		}
		if len(result) != 1 || result[0].Status != want {
			t.Fatalf("active=%v result=%+v", active, result)
		}
	}
}

func TestBotRunnerCleanupAPIAssetLinks(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", t.TempDir())
	key := strings.Repeat("d", 64)
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "keep")
	if err := os.WriteFile(sentinel, []byte("Studio or login data"), 0600); err != nil {
		t.Fatal(err)
	}
	base := assistantSessionRoot(42)
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "bot-cli")); err != nil {
		t.Fatal(err)
	}
	if err := removeBotCLIAssets(42, key); err == nil {
		t.Fatal("followed symlinked Bot parent")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "Studio or login data" {
		t.Fatalf("outside data=%q %v", data, err)
	}
}

func TestBotRunnerCleanupOldRunnerRetainsLogs(t *testing.T) {
	h, user, machine := botLoginFixture(t)
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(machine.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	out := h.cleanBotNativeLogs(t.Context(), []repo.BotNativeCleanup{{ID: "old", UserID: user.ID, Engine: "codex", StorageScope: botNativeScopeRunner, RunnerID: machine.ID, RunnerSessionKey: strings.Repeat("a", 64)}})
	if len(out) != 1 || out[0].Status != repo.BotNativeCleanupError {
		t.Fatalf("out=%+v", out)
	}
	select {
	case <-conn.send:
		t.Fatal("unsafe discard sent to old Runner")
	default:
	}
}
