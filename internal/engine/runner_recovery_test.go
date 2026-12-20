package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerTakeoverWaitsForRemoteExit(t *testing.T) {
	for _, tc := range []struct {
		name, provider string
		leased, parked bool
		sameInstance   bool
		approveDuring  string
		docker, expire bool
		dockerExit     string
		manualRetry    bool
	}{
		{name: "script", provider: "terminal"},
		{name: "agent", provider: "codex"},
		{name: "claimed before start", provider: "terminal", leased: true},
		{name: "parked while stopping", provider: "codex", parked: true},
		{name: "restart before lease release", provider: "codex", parked: true, sameInstance: true},
		{name: "parallel approval while stopping", provider: "codex", parked: true, approveDuring: "stop"},
		{name: "parallel approval while live", provider: "codex", approveDuring: "execution"},
		{name: "legacy docker cancellation", provider: "codex", parked: true, approveDuring: "stop", docker: true, manualRetry: true},
		{name: "docker confirmed", provider: "codex", docker: true, dockerExit: domain.RunnerDockerExitConfirmed},
		{name: "docker cleanup failed", provider: "terminal", docker: true, dockerExit: domain.RunnerDockerExitUnconfirmed, manualRetry: true},
		{name: "docker stopped before start", provider: "terminal", docker: true, leased: true},
		{name: "expired runner lease", provider: "terminal", expire: true, manualRetry: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, s := newRecoveryEngine(t)
			instance := "replacement"
			if tc.sameInstance {
				instance = "previous"
			}
			e.ConfigureExecution(instance, "host", time.Minute, true)
			now := time.Now().UTC()
			runner := domain.Runner{
				ID: "machine", OwnerUserID: 1, Name: "Machine", Status: domain.RunnerStatusOnline,
				RunnerVersion: domain.RunnerVersionRunLimitConcurrency, MaxConcurrency: 4, LastSeenAt: &now,
				Runtimes: []domain.RunnerRuntime{{Provider: tc.provider, Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthLocal}},
			}
			if err := s.PutRunner(runner); err != nil {
				t.Fatal(err)
			}
			node := domain.WorkflowNode{ID: "work", Name: "Work", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1}
			session := ""
			if tc.provider == "codex" {
				agent := domain.AgentDefinition{ID: "agent", Name: "Agent", ExecutorID: "codex"}
				if err := s.PutAgent(agent); err != nil {
					t.Fatal(err)
				}
				node = domain.WorkflowNode{ID: "work", Name: "Work", Type: "agent", AgentID: agent.ID, MaxAttempts: 1}
				session = "original-thread"
			}
			wf := domain.WorkflowDefinition{ID: "wf", Name: "Restart", SandboxSnapshot: &domain.RunnerSandboxSpec{}, Nodes: []domain.WorkflowNode{node}}
			run := domain.Run{
				ID: "interrupted", Status: "running", WorkflowID: wf.ID, WorkflowSnapshot: wf, CreatedAt: now, UpdatedAt: now,
				ExecutionContext: domain.TelemetryContext{
					ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID, ExecutionPinned: true,
					RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared, ResponsibleUserID: 1,
				},
				Nodes: map[string]*domain.NodeRun{node.ID: {NodeID: node.ID, Status: "running", StartedAt: now, Attempt: 1, SessionID: session}},
			}
			if tc.parked {
				resetInFlightNodesForResume(&run, "执行实例退出，等待恢复")
			}
			if tc.approveDuring != "" {
				run.WorkflowSnapshot.Nodes = append(run.WorkflowSnapshot.Nodes, domain.WorkflowNode{ID: "gate", Name: "Gate", Type: "approval"})
				run.Nodes["gate"] = &domain.NodeRun{NodeID: "gate", Status: "waiting_approval", Attempt: 1}
			}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			old := domain.RunnerTask{
				ID: "previous", RunnerID: runner.ID, RunID: run.ID, NodeID: node.ID, Provider: tc.provider,
				Workspace: runnerWorkspaceRel(run, node.ID), Command: node.Script,
				Invocation: &domain.RunnerInvocation{RunID: run.ID, NodeID: node.ID, ResumeSessionID: session},
			}
			if tc.docker {
				old.Sandbox = domain.RunnerSandbox(domain.SandboxProfile{Driver: "docker"})
			}
			if err := s.PutRunnerTask(old); err != nil {
				t.Fatal(err)
			}
			claim := func() domain.RunnerTask {
				t.Helper()
				task, ok, err := s.ClaimRunnerTask(runner.ID, []string{tc.provider}, time.Now().UTC(), time.Minute)
				if err != nil || !ok {
					t.Fatalf("claim: ok=%v err=%v", ok, err)
				}
				return task
			}
			if got := claim(); got.ID != old.ID {
				t.Fatalf("first task = %q", got.ID)
			}
			if !tc.leased {
				if err := s.StartRunnerTask(old.ID, runner.ID, time.Now().UTC()); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.TryAcquireRunLease(run.ID, "previous", 0, 10*time.Millisecond); err != nil {
				t.Fatal(err)
			}
			owned, _ := s.RunState(run.ID)
			if tc.parked {
				if err := s.CancelRunnerTask(old.ID, now); err != nil {
					t.Fatal(err)
				}
			}
			// A restart may reuse the same host and PID after a crash between
			// parking the node and releasing the scheduler lease.
			if tc.parked && !tc.sameInstance {
				if err := s.ReleaseRunLease(run.ID, "previous", owned.Generation); err != nil {
					t.Fatal(err)
				}
			} else {
				time.Sleep(time.Until(owned.LeaseUntil) + time.Millisecond)
			}
			dispatch := make(chan string, 4)
			e.SetRunnerDispatchNotify(func(provider string) { dispatch <- provider })
			var controls int
			e.SetRunnerControlNotify(func(id, taskID, state string) {
				if id == runner.ID && taskID == old.ID && state == domain.RunnerTaskDesiredCancel {
					controls++
				}
			})
			approve := func() {
				t.Helper()
				if err := e.Approve(run.ID, "gate", "approved"); err != nil {
					t.Fatal(err)
				}
				if got, _ := s.RunState(run.ID); got.Nodes["gate"].Status != "succeeded" {
					t.Fatal("lost approval of the parallel branch")
				}
			}
			for scan := range 2 {
				if resumed := e.ResumeInterruptedRuns(); len(resumed) != 0 {
					t.Fatalf("resumed before runner acknowledged cancellation: %v", resumed)
				}
				if tc.approveDuring == "stop" && scan == 0 {
					approve()
				}
				state, err := s.RenewRunnerTaskLease(old.ID, runner.ID, time.Minute, time.Now().UTC())
				if err != nil || state != domain.RunnerTaskDesiredCancel {
					t.Fatalf("runner did not receive durable stop: state=%q err=%v", state, err)
				}
				if tc.leased && s.StartRunnerTask(old.ID, runner.ID, time.Now().UTC()) == nil {
					t.Fatal("a canceled task started after its preparation phase")
				}
				got, _ := s.RunState(run.ID)
				if got.OwnerInstanceID != "" || e.isRunSchedulerActive(run.ID) || got.Nodes[node.ID].Status != run.Nodes[node.ID].Status || len(s.RunnerTasks()) != 1 {
					t.Fatalf("recovery changed the in-flight node or dispatched a duplicate: owner=%q node=%+v", got.OwnerInstanceID, got.Nodes[node.ID])
				}
			}
			if (!tc.parked && controls != 1) || (tc.parked && controls != 0) {
				t.Fatalf("unexpected stop notifications: %d", controls)
			}
			if tc.expire {
				if _, err := s.ExpireRunnerTasks(time.Now().UTC().Add(2 * time.Minute)); err != nil {
					t.Fatal(err)
				}
			} else {
				status := domain.RunnerTaskCanceled
				var report *domain.RunnerTaskOutputs
				if tc.dockerExit != "" {
					report = &domain.RunnerTaskOutputs{DockerExit: tc.dockerExit}
					if tc.dockerExit == domain.RunnerDockerExitUnconfirmed {
						status = domain.RunnerTaskFailed
					}
				}
				if err := s.CompleteRunnerTask(old.ID, runner.ID, status, nil, "", "", nil, report, time.Now().UTC()); err != nil {
					t.Fatal(err)
				}
			}
			attempt := 1
			if tc.manualRetry {
				_, err := e.awaitRunnerTask(t.Context(), old.ID, nil)
				if err == nil || shouldRetryFailedAttempt(domain.WorkflowNode{MaxAttempts: 3}, 1, err) {
					t.Fatal("an active scheduler could automatically retry the same task")
				}
				for range 2 {
					if resumed := e.ResumeInterruptedRuns(); len(resumed) != 0 {
						t.Fatalf("resumed without proof of process exit: %v", resumed)
					}
				}
				got, _ := s.RunState(run.ID)
				if got.Status != "failed" || got.Nodes[node.ID].Status != "failed" || !strings.Contains(got.Nodes[node.ID].Error, old.ID) ||
					got.OwnerInstanceID != "" || len(s.RunnerTasks()) != 1 || e.isRunSchedulerActive(run.ID) {
					t.Fatalf("expected a retryable stop for %s, got status=%s node=%+v", old.ID, got.Status, got.Nodes[node.ID])
				}
				if err := e.Retry(run.ID, node.ID, "verified previous process exited", ""); err != nil {
					t.Fatal(err)
				}
				attempt++
			} else if resumed := e.ResumeInterruptedRuns(); len(resumed) != 1 || resumed[0] != run.ID {
				t.Fatalf("not resumed after runner exit: %v", resumed)
			}
			select {
			case <-dispatch:
			case <-time.After(5 * time.Second):
				got, _ := s.RunState(run.ID)
				t.Fatalf("no replacement: %+v", got.Nodes[node.ID])
			}
			next := claim()
			if next.ID == old.ID || next.NodeID != node.ID || next.Workspace != old.Workspace || next.Invocation == nil || next.Invocation.ResumeSessionID != session {
				t.Fatalf("wrong replacement: id=%s node=%s workspace=%s", next.ID, next.NodeID, next.Workspace)
			}
			if err := s.StartRunnerTask(next.ID, runner.ID, time.Now().UTC()); err != nil {
				t.Fatal(err)
			}
			if tc.approveDuring == "execution" {
				approve()
				if task, ok := s.RunnerTaskControl(next.ID); !ok || task.DesiredState != "" || !e.isRunSchedulerActive(run.ID) {
					t.Fatal("approval interrupted a live parallel branch")
				}
			}
			var outputs *domain.RunnerTaskOutputs
			if tc.provider == "codex" {
				outputs = &domain.RunnerTaskOutputs{Files: map[string]string{
					next.Invocation.GateResultPath: `{"decision":"pass","reason":"finished"}`,
				}}
			}
			if err := s.CompleteRunnerTask(next.ID, runner.ID, domain.RunnerTaskSuccess, nil, "finished", "", nil, outputs, time.Now().UTC()); err != nil {
				t.Fatal(err)
			}
			e.NotifyRunnerTaskChanged(next.ID)
			got := waitRun(t, s, run.ID, 5*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
			if nr := got.Nodes[node.ID]; got.Status != "succeeded" || nr.Attempt != attempt || nr.Output != "finished" {
				t.Fatalf("unexpected recovery outcome: run=%s node=%+v", got.Status, nr)
			}
		})
	}
}

func TestRunnerTakeoverStaleDecisionCannotStopANewerLease(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	old, err := e.acquireLease(leaseRun(t, s, "run", "running", "running"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRunLease(old.ID, old.OwnerInstanceID, old.Generation); err != nil {
		t.Fatal(err)
	}
	next, err := e.acquireLease(old)
	if err != nil {
		t.Fatal(err)
	}
	task := domain.RunnerTask{ID: "new", RunID: next.ID, NodeID: "node", Provider: "terminal"}
	if err := s.QueueRunnerTaskAtLease(task, next.OwnerInstanceID, next.Generation); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.claimResumption(old); ok {
		t.Fatal("stale decision started a scheduler")
	}
	if got, ok := s.RunnerTaskControl(task.ID); !ok || got.Status != domain.RunnerTaskQueued {
		t.Fatalf("stale decision stopped the new owner's task: %q", got.Status)
	}
}

func TestRunnerTakeoverIsolatesQueueAndMaintenance(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	r := leaseRun(t, s, "interrupted", "running", "running")
	for _, task := range []domain.RunnerTask{
		{ID: "queued", RunID: r.ID, NodeID: "node", Provider: "terminal"},
		{ID: "other", RunID: "other-run", NodeID: "node", Provider: "terminal"},
		{ID: "archive", RunID: r.ID, NodeID: "node", Provider: "terminal", Action: domain.RunnerTaskActionArchivePreview},
	} {
		if err := s.PutRunnerTask(task); err != nil {
			t.Fatal(err)
		}
	}
	if resumed := e.ResumeInterruptedRuns(); len(resumed) != 0 {
		t.Fatalf("recovered on a scan with outstanding work: %v", resumed)
	}
	for id, want := range map[string]string{"queued": domain.RunnerTaskCanceled, "other": domain.RunnerTaskQueued, "archive": domain.RunnerTaskQueued} {
		if task, ok := s.RunnerTaskControl(id); !ok || task.Status != want {
			t.Errorf("task %s: status=%q, want %q", id, task.Status, want)
		}
	}
	if resumed := e.ResumeInterruptedRuns(); len(resumed) != 1 || resumed[0] != r.ID {
		t.Fatalf("unrelated tasks blocked recovery: %v", resumed)
	}
}
