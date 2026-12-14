package httpapi

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func openPassTestStore(t *testing.T) *repo.Store {
	t.Helper()
	if dsn := strings.TrimSpace(os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")); dsn != "" {
		s, err := repo.Open(dsn)
		if err != nil {
			t.Fatalf("open mysql: %v", err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func waitRunStatus(t *testing.T, s *repo.Store, runID, want string) domain.Run {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	var current domain.Run
	for time.Now().Before(deadline) {
		current, _ = s.Run(runID)
		if current.Status == want {
			return current
		}
		time.Sleep(25 * time.Millisecond)
	}
	details := map[string]string{}
	for nodeID, node := range current.Nodes {
		details[nodeID] = node.Status + ": " + node.Error
	}
	t.Fatalf("run status = %s, want %s; nodes=%+v", current.Status, want, details)
	return current
}

func TestPassFailedScriptContinuesDownstreamHTTP(t *testing.T) {
	root := t.TempDir()
	s := openPassTestStore(t)
	suffix := time.Now().UTC().UnixNano()
	wfID := fmt.Sprintf("pass-http-%d", suffix)
	wf := domain.WorkflowDefinition{ID: wfID, Name: "pass http", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{
		{ID: "hard", Name: "hard", Type: "script", ScriptLanguage: "shell", Script: "exit 1", OnFailure: "fail", MaxAttempts: 1},
		{ID: "next", Name: "next", Type: "script", ScriptLanguage: "shell", Script: "printf 'ok\\n'", MaxAttempts: 1},
	}, Edges: []domain.WorkflowEdge{{ID: "e1", Source: "hard", Target: "next", When: "success"}}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := engine.New(s, runtime.NewManager(filepath.Join(root, "workspaces")))
	h := New(s, e, tracker.NewService(), "", "")
	run, err := e.Start(wf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Cancel(run.ID) })
	waitRunStatus(t, s, run.ID, "failed")
	resp := requestJSON[map[string]any](t, h, http.MethodPost, "/api/runs/"+run.ID+"/pass", map[string]any{"nodeId": "hard", "context": "脚本误报"}, http.StatusOK)
	if ok, _ := resp["ok"].(bool); !ok {
		t.Fatalf("pass response = %+v", resp)
	}
	final := waitRunStatus(t, s, run.ID, "succeeded")
	// The terminal status is persisted before workspace cleanup. Keep the
	// test store and TempDir alive until the scheduler releases the checkout.
	deadline := time.Now().Add(8 * time.Second)
	for e.ActiveRunCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("workspace cleanup did not finish after pass")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if final.Nodes["hard"].Status != "succeeded" || final.Nodes["next"].Status != "succeeded" {
		t.Fatalf("nodes after pass: hard=%+v next=%+v", final.Nodes["hard"], final.Nodes["next"])
	}
	if final.HumanContext != "脚本误报" {
		t.Fatalf("humanContext = %q", final.HumanContext)
	}
}

func TestPassOnlyOverridesTheConfirmedScriptAttemptHTTP(t *testing.T) {
	s := openPassTestStore(t)
	e := engine.New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("", "", 0, false)
	h := New(s, e, tracker.NewService(), "", "")
	run := domain.Run{ID: "script-pass-expectation", Status: "failed", CreatedAt: time.Now(), UpdatedAt: time.Now(),
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "script-recovery", Nodes: []domain.WorkflowNode{{ID: "hard", Type: "script"}}},
		Nodes:            map[string]*domain.NodeRun{"hard": {NodeID: "hard", Status: "failed", Attempt: 3, ReworkCount: 1}},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	path := "/api/runs/" + run.ID
	requestJSON[map[string]any](t, h, http.MethodPost, path+"/approve", domain.HumanDecision{NodeID: "hard"}, http.StatusBadRequest)
	expected := domain.NodeDecisionExpectation{Status: "failed", Attempt: 2, ReworkCount: 1}
	requestJSON[map[string]any](t, h, http.MethodPost, path+"/pass", domain.HumanDecision{NodeID: "hard", Expected: &expected}, http.StatusBadRequest)
	expected.Attempt = 3
	requestJSON[map[string]any](t, h, http.MethodPost, path+"/pass", domain.HumanDecision{NodeID: "hard", Expected: &expected}, http.StatusOK)
	saved, _ := s.Run(run.ID)
	if node := saved.Nodes["hard"]; node.Status != "succeeded" || !strings.Contains(node.Activity, "人工跳过脚本") {
		t.Fatalf("override not recorded: %+v", node)
	}
}

func TestApproveDoesNotTurnTechnicalRecoveryIntoSuccess(t *testing.T) {
	s := openPassTestStore(t)
	e := engine.New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("", "", 0, false)
	h := New(s, e, tracker.NewService(), "", "")
	for _, test := range []struct {
		name, runStatus, failure, stored, state, kind string
		canApprove                                    bool
	}{
		{"legacy-result", "waiting", "未收到 submit_gate_result，恢复 CLI session 后仍未提交", "", domain.RunRecoveryMissingResult, domain.RunRecoveryMissingResult, false},
		{"legacy-repository", "waiting", "repository example: origin differs from the frozen clone URL", "", domain.RunRecoveryRepositoryMismatch, domain.RunRecoveryRepositoryMismatch, false},
		{"legacy-turns", "waiting", "executor reached max turns", "", domain.RunRecoveryRetryDecision, "", false},
		{"structured-result", "waiting", "Worker stopped", domain.RunRecoveryMissingResult, domain.RunRecoveryMissingResult, domain.RunRecoveryMissingResult, false},
		{"structured-repository", "waiting", "Checkout needs attention", domain.RunRecoveryRepositoryMismatch, domain.RunRecoveryRepositoryMismatch, domain.RunRecoveryRepositoryMismatch, false},
		{"structured-turns", "waiting", "Budget reached", domain.RunRecoveryRetryDecision, domain.RunRecoveryRetryDecision, "", false},
		{"ordinary-approval", "waiting", "Please confirm; the notes mention max turns and submit_gate_result", domain.RunRecoveryNone, domain.RunRecoveryNone, "", true},
		{"terminal-run", "failed", "", "", domain.RunRecoveryNone, "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			id := fmt.Sprintf("approve-guard-%s-%d", test.name, time.Now().UnixNano())
			run := domain.Run{ID: id, Status: test.runStatus, CreatedAt: time.Now(), UpdatedAt: time.Now(),
				WorkflowSnapshot: domain.WorkflowDefinition{ID: "approval", Nodes: []domain.WorkflowNode{{ID: "gate", Type: "approval"}}},
				Nodes:            map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "waiting_approval", Error: test.failure, RecoveryState: test.stored}},
			}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			path := "/api/runs/" + id
			before := requestJSON[domain.Run](t, h, http.MethodGet, path, nil, http.StatusOK)
			if node := before.Nodes["gate"]; node.RecoveryState != test.state || node.FailureKind != test.kind || node.Error != test.failure {
				t.Fatalf("recovery details = %+v", node)
			}
			if test.canApprove {
				requestJSON[map[string]any](t, h, http.MethodPost, path+"/approve", domain.HumanDecision{NodeID: "gate"}, http.StatusOK)
				after, _ := s.Run(id)
				if after.Nodes["gate"].Status != "succeeded" {
					t.Fatalf("ordinary approval not recorded: %+v", after.Nodes["gate"])
				}
				return
			}
			requestJSON[map[string]any](t, h, http.MethodPost, path+"/approve", domain.HumanDecision{NodeID: "gate"}, http.StatusBadRequest)
			after, _ := s.Run(id)
			if after.Status != run.Status || after.Nodes["gate"].Status != "waiting_approval" {
				t.Fatalf("approval unexpectedly changed the run: %+v", after)
			}
		})
	}
}

func TestPassRejectsAgentNodeHTTP(t *testing.T) {
	s := openPassTestStore(t)
	now := time.Now().UTC()
	runID := fmt.Sprintf("pass-agent-%d", now.UnixNano())
	if err := s.PutRun(domain.Run{
		ID: runID, Status: "failed", CreatedAt: now, UpdatedAt: now,
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID:    "wf",
			Nodes: []domain.WorkflowNode{{ID: "agent", Name: "提交工蜂 MR", Type: "agent"}},
		},
		Nodes: map[string]*domain.NodeRun{"agent": {NodeID: "agent", Status: "failed"}},
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")
	resp := requestJSON[map[string]any](t, h, http.MethodPost, "/api/runs/"+runID+"/pass", map[string]any{"nodeId": "agent"}, http.StatusBadRequest)
	errMsg, _ := resp["error"].(string)
	if !strings.Contains(errMsg, "script") {
		t.Fatalf("unexpected error: %+v", resp)
	}
}

func TestPassRejectsWaitingRunHTTP(t *testing.T) {
	s := openPassTestStore(t)
	now := time.Now().UTC()
	runID := fmt.Sprintf("pass-waiting-%d", now.UnixNano())
	if err := s.PutRun(domain.Run{
		ID: runID, Status: "waiting", CreatedAt: now, UpdatedAt: now,
		Nodes: map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "waiting_approval"}},
	}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")
	resp := requestJSON[map[string]any](t, h, http.MethodPost, "/api/runs/"+runID+"/pass", map[string]any{"nodeId": "gate"}, http.StatusBadRequest)
	errMsg, _ := resp["error"].(string)
	if !strings.Contains(errMsg, "still active") {
		t.Fatalf("unexpected error: %+v", resp)
	}
}
