package engine

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func claimedRunnerCleanup(t *testing.T, saved bool) (*Engine, domain.Run, domain.RunnerTask) {
	t.Helper()
	e, s := newRecoveryEngine(t)
	e.ConfigureExecution("api", "api", time.Minute, false)
	runner := cvERunner(t, e, "remote", domain.RunnerStatusOnline, "terminal")
	run := cvERunnerRun("parallel", runner.ID)
	run.Status, run.WorkflowID = "cancelled", run.WorkflowSnapshot.ID
	run.AdmissionState, run.WorkspaceCleanedAt = "held", time.Now().UTC()
	for _, id := range []string{"start", "left", "right", "join"} {
		run.WorkflowSnapshot.Nodes = append(run.WorkflowSnapshot.Nodes, scriptNode(id, "true"))
		run.Nodes[id] = &domain.NodeRun{NodeID: id, Status: "cancelled", Attempt: 1}
	}
	run.WorkflowSnapshot.Edges = []domain.WorkflowEdge{edge("start", "left"), edge("start", "right"), edge("left", "join"), edge("right", "join")}
	run.Nodes["start"].Status = "succeeded"
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if saved {
		token, err := s.BeginWorkspaceUse(run.ID, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		if err := s.FinishWorkspaceUse(run.ID, token, time.Now().UTC(), runtime.EmptyWorkspaceCheckpoint(), ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.queueRunnerRunCleanup(run); err != nil {
		t.Fatal(err)
	}
	task, ok, err := s.ClaimRunnerTask(runner.ID, []string{"terminal"}, time.Now().UTC(), time.Minute)
	if err != nil || !ok || task.Action != domain.RunnerTaskActionCleanupRun {
		t.Fatalf("claim cleanup: ok=%v err=%v", ok, err)
	}
	run, _ = s.RunState(run.ID)
	return e, run, task
}

// The synchronous HTTP retry preflights the workspace before making the
// control decision. A Runner can still be reclaiming it after lease release.
func TestRetryAfterParallelCancelWaitsForRunnerCleanup(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved bool
	}{
		{"leased without snapshot", false},
		{"running with snapshot", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e, run, task := claimedRunnerCleanup(t, tc.saved)
				if tc.saved {
					if err := e.repo.StartRunnerTask(task.ID, task.RunnerID, time.Now().UTC()); err != nil {
						t.Fatal(err)
					}
				}
				probes, restores := 0, 0
				e.WorkspaceCheckpointTransport = func(ctx context.Context, _ domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
					current, _ := e.repo.RunnerTaskControl(task.ID)
					if current.Status != domain.RunnerTaskSuccess || ConversationWorkspaceToken(ctx, run.ID) == "" {
						t.Errorf("unsafe restore: operation=%q cleanup=%q", req.Operation, current.Status)
					}
					if req.Operation == domain.RunnerWorkspaceOperationCheckpointStatus {
						probes++
						return domain.RunnerWorkspaceResponse{Status: 404}, nil
					}
					if req.Operation != domain.RunnerWorkspaceOperationRestore || len(req.Checkpoint) == 0 {
						t.Errorf("unexpected workspace request %q", req.Operation)
					}
					restores++
					return domain.RunnerWorkspaceResponse{Status: 200}, nil
				}
				ready := make(chan error, 1)
				go func() { ready <- e.RestoreConversationWorkspaceIfNeeded(t.Context(), run.ID) }()
				time.Sleep(250 * time.Millisecond)
				synctest.Wait()
				select {
				case err := <-ready:
					t.Fatalf("preflight returned during cleanup: %v", err)
				default:
				}
				if cp, _ := e.repo.WorkspaceCheckpoint(run.ID); cp.LeaseToken != "" || probes != 0 {
					t.Fatal("preflight held the workspace lease or probed before cleanup finished")
				}
				if !e.stateMu.TryLock() {
					t.Fatal("waiting for cleanup held the scheduler lock")
				}
				e.stateMu.Unlock()
				// Cleanup queues the remote task before releasing the admission slot.
				if released, err := e.repo.ReleaseCleanedRunAdmission(run.ID, ""); err != nil || !released {
					t.Fatalf("release admission: released=%v err=%v", released, err)
				}
				if err := e.repo.CompleteRunnerTask(task.ID, task.RunnerID, domain.RunnerTaskSuccess, nil, "", "", nil, nil, time.Now().UTC()); err != nil {
					t.Fatal(err)
				}
				if err := <-ready; err != nil {
					t.Fatal(err)
				}
				if err := e.RetryContext(t.Context(), run.ID, "left", "restore parallel stage", ""); err != nil {
					t.Fatal(err)
				}
				current, _ := e.repo.Run(run.ID)
				if current.Status != "running" || !current.WorkspaceCleanedAt.IsZero() || current.Nodes["left"].Status != "pending" || current.Nodes["right"].Status != "pending" ||
					current.Nodes["start"].Status != "succeeded" || current.Nodes["start"].Attempt != 1 || nodeEvents(current, "left", "node.retry_requested") != 1 {
					t.Fatalf("incorrect replay: run=%s nodes=%+v", current.Status, current.Nodes)
				}
				if probes != restores || probes > 1 || (probes == 1) != tc.saved || current.Revision < run.Revision+2 {
					t.Fatalf("checkpoint probes=%d, restores=%d, saved=%t, revision=%d", probes, restores, tc.saved, current.Revision)
				}
			})
		})
	}
}

func TestRunnerCleanupPreflightBoundAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
		wait time.Duration
	}{
		{"busy", repo.ErrWorkspaceInUse, 5 * time.Second},
		{"cancelled", context.Canceled, 250 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e, run, task := claimedRunnerCleanup(t, true)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.want == context.Canceled {
					time.AfterFunc(tc.wait, cancel)
				}
				start := time.Now()
				err := e.RestoreConversationWorkspaceIfNeeded(ctx, run.ID)
				if !errors.Is(err, tc.want) || time.Since(start) != tc.wait {
					t.Fatalf("preflight returned %v after %v", err, time.Since(start))
				}
				current, _ := e.repo.RunState(run.ID)
				cleanup, _ := e.repo.RunnerTaskControl(task.ID)
				cp, _ := e.repo.WorkspaceCheckpoint(run.ID)
				if cleanup.Status != domain.RunnerTaskLeased || cleanup.DesiredState != "" || current.Revision != run.Revision || current.WorkspaceCleanedAt.IsZero() || cp.LeaseToken != "" {
					t.Fatal("preflight changed the cleanup, lease or run while the Runner was busy")
				}
			})
		})
	}
}

func TestRunnerCleanupPreflightRejectsNewGeneration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, run, task := claimedRunnerCleanup(t, true)
		ready := make(chan error, 1)
		go func() { ready <- e.RestoreConversationWorkspaceIfNeeded(t.Context(), run.ID) }()
		synctest.Wait()
		if err := e.repo.TryAcquireRunLease(run.ID, "new-owner", run.Generation, time.Minute); err != nil {
			t.Fatal(err)
		}
		if err := e.repo.CompleteRunnerTask(task.ID, task.RunnerID, domain.RunnerTaskSuccess, nil, "", "", nil, nil, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		if err := <-ready; !errors.Is(err, repo.ErrRunDecisionStale) {
			t.Fatalf("stale preflight: %v", err)
		}
		current, _ := e.repo.RunState(run.ID)
		if current.OwnerInstanceID != "new-owner" || current.WorkspaceCleanedAt.IsZero() || current.Revision != run.Revision {
			t.Fatal("the old request changed its successor's workspace")
		}
	})
}
