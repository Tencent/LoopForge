package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// A one-time binding code must not be required after a valid server-bound
// session was saved; absent, foreign or expired sessions fail closed.
func TestBootstraplessRunnerRestartRequiresValidSavedSession(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := Config{ServerURL: "http://127.0.0.1:18090", StatePath: statePath, DefaultWorkspaceRoot: t.TempDir()}
	if _, err := New(cfg); err == nil || !strings.Contains(err.Error(), "binding code") {
		t.Fatalf("no binding code or saved session: %v", err)
	}
	for _, tc := range []struct {
		name  string
		state daemonState
		want  string
	}{
		{"expired", daemonState{RunnerID: "old", SessionToken: "old-token", ServerURL: cfg.ServerURL, ExpiresAt: time.Now().Add(-time.Minute)}, "binding code"},
		{"foreign server", daemonState{RunnerID: "old", SessionToken: "old-token", ServerURL: "http://127.0.0.1:28090", ExpiresAt: time.Now().Add(time.Hour)}, "different server"},
		{"missing identity", daemonState{SessionToken: "old-token", ServerURL: cfg.ServerURL, ExpiresAt: time.Now().Add(time.Hour)}, "binding code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.state)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(statePath, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := New(cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid state must be rejected with %q: %v", tc.want, err)
			}
		})
	}
	data, err := json.Marshal(daemonState{RunnerID: "old", SessionToken: "old-token", ServerURL: cfg.ServerURL, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := New(cfg)
	if err != nil {
		t.Fatalf("saved session must permit restart without binding code: %v", err)
	}
	if err := d.ensureRegistered(context.Background()); err != nil {
		t.Fatalf("saved session must authenticate without registering anew: %v", err)
	}
	if d.runnerID() != "old" || d.clientSession() != "old-token" {
		t.Fatalf("identity changed: runner=%q session=%q", d.runnerID(), d.clientSession())
	}
	if len(d.runtimes) != len(builtinRuntimes()) {
		t.Fatalf("runner lost built-in runtime advertisement: %+v", d.runtimes)
	}
	// Never send an empty one-time binding code if the stored session is rejected.
	if err := d.registerLocked(context.Background(), d.runnerID()); err == nil || !strings.Contains(err.Error(), "binding code") {
		t.Fatalf("unbound registration must fail before network access: %v", err)
	}
}

func TestWorkspaceGitReadClassificationKeepsOrdinaryBrowsingUnprivileged(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		operation string
		ref       string
		want      bool
	}{
		{domain.RunnerWorkspaceOperationInfo, "", true},
		{domain.RunnerWorkspaceOperationReviewDiff, "", true},
		{domain.RunnerWorkspaceOperationDiff, "", true},
		{domain.RunnerWorkspaceOperationLog, "", true},
		{domain.RunnerWorkspaceOperationCommit, "", true},
		{domain.RunnerWorkspaceOperationFile, "HEAD", true},
		{domain.RunnerWorkspaceOperationFile, "", false},
		{domain.RunnerWorkspaceOperationTree, "", false},
		{domain.RunnerWorkspaceOperationSearch, "", false},
		{domain.RunnerWorkspaceOperationWrite, "", false},
		{domain.RunnerWorkspaceOperationTerminal, "", false},
		{"unknown", "HEAD", false},
	} {
		request := domain.RunnerWorkspaceRequest{Operation: tc.operation, Ref: tc.ref}
		if got := request.ReadsGit(); got != tc.want {
			t.Errorf("operation=%q ref=%q: ReadsGit()=%t, want %t", tc.operation, tc.ref, got, tc.want)
		}
	}
}
