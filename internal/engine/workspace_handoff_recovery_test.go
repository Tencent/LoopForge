package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func expireHandoff(t *testing.T, e *Engine, id string) domain.Run {
	t.Helper()
	if err := e.repo.DB.Exec("UPDATE runs SET workspace_takeover=json_set(workspace_takeover,'$.until',?) WHERE id=?", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), id).Error; err != nil {
		t.Fatal(err)
	}
	r, _ := e.repo.RunState(id)
	return r
}

func TestTakeoverPartialDirectoryCannotReplaceSnapshot(t *testing.T) {
	e, r, root := takeoverFixture(t, false)
	r = takeAction(t, e, r.ID, "claim")
	file := filepath.Join(root, "kept.txt")
	if err := os.WriteFile(file, []byte("manual changes"), 0600); err != nil {
		t.Fatal(err)
	}
	r = expireHandoff(t, e, r.ID)
	e.cleanupWorkspace(r, time.Now().Add(9*time.Hour))
	saved, _ := e.repo.WorkspaceCheckpoint(r.ID)
	if saved.SavedAt == nil {
		t.Fatal("expected snapshot")
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	residual := filepath.Join(root, ".DS_Store")
	if err := os.WriteFile(residual, []byte("recreated"), 0600); err != nil {
		t.Fatal(err)
	}
	r, _ = e.repo.RunState(r.ID)
	if err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "claim", ""); err == nil || !strings.Contains(err.Error(), "残留") {
		t.Fatalf("claim: %v", err)
	}
	if err := e.RestoreConversationWorkspaceIfNeeded(t.Context(), r.ID); err == nil {
		t.Fatal("ordinary restore accepted partial checkout")
	}
	r, _ = e.repo.RunState(r.ID)
	if r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("rebound partial directory")
	}
	e.cleanupWorkspace(r, time.Now().Add(18*time.Hour))
	if !slices.Contains(e.liveSandboxRunIDs(), r.ID) {
		t.Fatal("residual files left for orphan sweep")
	}
	current, _ := e.repo.WorkspaceCheckpoint(r.ID)
	if current.SHA256 != saved.SHA256 {
		t.Fatal("overwrote good snapshot")
	}
	if data, err := os.ReadFile(residual); err != nil || string(data) != "recreated" {
		t.Fatal("lost local residual file")
	}
	if err := os.Rename(root, root+"-backup"); err != nil {
		t.Fatal(err)
	}
	takeAction(t, e, r.ID, "claim")
	if data, err := os.ReadFile(file); err != nil || string(data) != "manual changes" {
		t.Fatal("failed to recover original edits")
	}
}

func TestTakeoverOrphanSweepOnlyPreservesReclaimedHandbacks(t *testing.T) {
	e, s := newRecoveryEngine(t)
	now := time.Now().UTC()
	for _, id := range []string{"stopped", "ordinary"} {
		r := domain.Run{ID: id, Status: "cancelled", WorkspaceCleanedAt: now, Nodes: map[string]*domain.NodeRun{
			"n": {NodeID: "n", Status: "cancelled", HandbackCancelled: id == "stopped"},
		}}
		if err := s.PutRun(r); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Create(&repo.WorkspaceCheckpoint{RunID: id, LastUsedAt: now, SavedAt: &now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if ids := e.liveSandboxRunIDs(); !slices.Contains(ids, "stopped") || slices.Contains(ids, "ordinary") {
		t.Fatalf("protected IDs: %v", ids)
	}
}

func TestTakeoverTimestampOnlyRoundTrip(t *testing.T) {
	e, r, root := takeoverFixture(t, false)
	file := filepath.Join(root, "kept.txt")
	then := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(file, then, then); err != nil {
		t.Fatal(err)
	}
	takeAction(t, e, r.ID, "claim")
	r = expireHandoff(t, e, r.ID)
	e.cleanupWorkspace(r, time.Now().Add(10*time.Hour))
	takeAction(t, e, r.ID, "claim")
	got := takeAction(t, e, r.ID, "return")
	if got.Status != "waiting" || got.WorkspaceTakeover != nil {
		t.Fatal("identical checkout not returned")
	}
}

func TestTakeoverRetiresQueuedCardWithoutSpendingAttempt(t *testing.T) {
	e, r, _ := takeoverFixture(t, false)
	old := NodeExpectation{Status: "waiting_approval", NodeID: "accept", Attempt: 1, FromCard: true}
	takeAction(t, e, r.ID, "claim")
	r = takeAction(t, e, r.ID, "return")
	if r.Nodes["accept"].Attempt != 1 || r.CardRetired("accept", 2) || !r.CardRetired("accept", 1) {
		t.Fatal("wrong notification scope")
	}
	for _, err := range []error{e.Approve(r.ID, "accept", "", old), e.Retry(r.ID, "accept", "", "", old), e.Reject(r.ID, domain.RejectRequest{NodeID: "accept"}, old)} {
		if !errors.Is(err, ErrNodeDecisionChanged) {
			t.Fatalf("old card: %v", err)
		}
	}
	old.FromCard = false
	if err := e.Approve(r.ID, "accept", "from current web page", old); err != nil {
		t.Fatal(err)
	}
}

func TestTakeoverResumeUsesCurrentSource(t *testing.T) {
	for _, step := range []string{"edit", "review"} {
		for _, changed := range []bool{true, false} {
			t.Run(step+map[bool]string{true: "-modified", false: "-same"}[changed], func(t *testing.T) {
				e, r, root := takeoverFixture(t, false)
				r.Nodes[step].SessionID = "old-session"
				r.Nodes[step].Activity = "已由用户暂停"
				r.Nodes[step].Status = "waiting_approval"
				r.Nodes["accept"].Status = "pending"
				if step == "edit" {
					r.Nodes["review"].Status = "pending"
				}
				cvEPutRun(t, e, r)
				if _, err := e.repo.RequestRunPause(r.ID); err != nil {
					t.Fatal(err)
				}
				r = takeAction(t, e, r.ID, "claim")
				if changed {
					if err := os.WriteFile(filepath.Join(root, "kept.txt"), []byte("edited"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "resume", ""); err != nil {
					t.Fatal(err)
				}
				r, _ = e.repo.RunState(r.ID)
				n := r.Nodes[step]
				if changed && (n.SessionID != "" || n.ResumeSessionID != "" || !strings.Contains(n.Feedback, "Git 差异")) {
					t.Fatalf("stale session: %+v", n)
				}
				if !changed && n.ResumeSessionID != "old-session" {
					t.Fatal("unchanged session dropped")
				}
				if r.Nodes["mr"].Attempt != 0 || r.Nodes["edit"].ReworkCount != 1 {
					t.Fatal("unrelated step changed")
				}
			})
		}
	}
}

func TestTakeoverEmergencyStopKeepsArchiveAndReleasesSlot(t *testing.T) {
	e, r, root := takeoverFixture(t, false)
	e.cleanupWorkspace(r, time.Now().Add(2*time.Hour))
	r = takeAction(t, e, r.ID, "claim")
	saved, _ := e.repo.WorkspaceCheckpoint(r.ID)
	if saved.SavedAt == nil {
		t.Fatal("no archive")
	}
	if err := os.Rename(root, root+"-unavailable"); err != nil {
		t.Fatal(err)
	}
	r = expireHandoff(t, e, r.ID)
	if err := e.CancelWorkspaceTakeover(r.ID, r.Revision, 9, false); err == nil {
		t.Fatal("unauthorized cancel")
	}
	if err := e.CancelWorkspaceTakeover(r.ID, r.Revision-1, 7, false); err == nil {
		t.Fatal("stale cancel")
	}
	token, err := e.repo.BeginWorkspaceHandoff(r.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = e.CancelWorkspaceTakeover(r.ID, r.Revision, 7, false); !errors.Is(err, repo.ErrWorkspaceInUse) {
		t.Fatalf("ignored competing handback: %v", err)
	}
	if err = e.repo.FinishWorkspaceUse(r.ID, token, time.Now(), nil, ""); err != nil {
		t.Fatal(err)
	}
	if err = e.CancelWorkspaceTakeover(r.ID, r.Revision, 7, false); err != nil {
		t.Fatal(err)
	}
	r, _ = e.repo.RunState(r.ID)
	if r.Status != "cancelled" || r.WorkspaceTakeover != nil || r.AdmissionState != "released" || r.Nodes["accept"].Status != "cancelled" || r.Nodes["mr"].Attempt != 0 {
		t.Fatalf("bad stop: %+v", r.Nodes)
	}
	if err = os.Rename(root+"-unavailable", root); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "additional.txt")
	if err = os.WriteFile(file, []byte("not backed up"), 0600); err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	if _, err = os.Stat(file); err != nil {
		t.Fatal("remaining files reclaimed")
	}
	after, _ := e.repo.WorkspaceCheckpoint(r.ID)
	if after.SHA256 != saved.SHA256 {
		t.Fatal("replaced last successful backup")
	}
}

func TestTakeoverRunnerCleanupAndLegacyFingerprint(t *testing.T) {
	for _, mode := range []string{"queued", "legacy", "running", "partial", "offline"} {
		t.Run(mode, func(t *testing.T) {
			e, r, _ := takeoverFixture(t, false)
			r.ExecutionContext = domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: "restore-runner", ExecutionPinned: true}
			cvEPutRun(t, e, r)
			if err := e.repo.PutRunner(domain.Runner{ID: "restore-runner", Name: "Runner", Status: domain.RunnerStatusOnline, OwnerUserID: 7}); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			writeSOPIdleFile(t, root)
			transfers := new(runtime.CheckpointTransfers)
			t.Cleanup(transfers.Close)
			e.WorkspaceCheckpointTransport = func(ctx context.Context, run domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
				if req.Operation == domain.RunnerWorkspaceOperationCheckpointStatus {
					return runtime.WorkspaceCheckpointStatus(root), nil
				}
				if mode == "legacy" {
					req.CheckpointFingerprintOnly = false
				}
				return transfers.Handle(ctx, root, req), nil
			}
			r, _ = e.repo.RunState(r.ID)
			e.cleanupWorkspace(r, time.Now().Add(2*time.Hour))
			r, _ = e.repo.RunState(r.ID)
			id := "rt-cleanup-" + r.ID
			task, _ := e.repo.RunnerTask(id)
			if r.WorkspaceCleanedAt.IsZero() || task.Status != domain.RunnerTaskQueued {
				t.Fatal("cleanup not queued")
			}
			if mode == "running" {
				if err := e.repo.DB.Table("runner_tasks").Where("id = ?", id).Update("status", domain.RunnerTaskRunning).Error; err != nil {
					t.Fatal(err)
				}
			}
			if mode == "partial" {
				if err := os.WriteFile(filepath.Join(root, "kept.txt"), []byte("incomplete"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "claim", "")
			task, _ = e.repo.RunnerTask(id)
			if mode == "running" {
				if err == nil || task.Status != domain.RunnerTaskRunning || task.DesiredState != "" {
					t.Fatalf("in-flight cleanup interrupted: %v", err)
				}
				return
			}
			if task.Status != domain.RunnerTaskCanceled {
				t.Fatal("pending cleanup not retracted")
			}
			if mode == "partial" {
				if err == nil {
					t.Fatal("partial checkout accepted")
				}
				e.cleanupWorkspace(r, time.Now().Add(3*time.Hour))
				got, _ := e.repo.RunState(r.ID)
				if got.WorkspaceCleanedAt.IsZero() {
					t.Fatal("cleanup retry erased recovery guard")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "offline" {
				e.WorkspaceCheckpointTransport = func(context.Context, domain.Run, domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
					t.Fatal("cancellation contacted offline machine")
					return domain.RunnerWorkspaceResponse{}, nil
				}
				r = expireHandoff(t, e, r.ID)
				if err = e.CancelWorkspaceTakeover(r.ID, r.Revision, 9, true); err != nil {
					t.Fatal(err)
				}
			} else {
				takeAction(t, e, r.ID, "return")
			}
			if transfers.Active() {
				t.Fatal("export handle leaked")
			}
		})
	}
}
