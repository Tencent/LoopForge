package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestBusySaveRecoversOnNextMaintenancePass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, id := checkpointFixture(t)
		run, _ := e.repo.RunState(id)
		run.ExecutionContext.ExecutionMode = domain.ExecutionModeRunner
		run.ExecutionContext.ExecutionRunnerID = "test-export"
		if err := e.repo.PutRun(run); err != nil {
			t.Fatal(err)
		}
		archive, err := runtime.CreateWorkspaceCheckpoint(e.RunWorkspace(id))
		if err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(map[string][]byte{"checkpoint": archive})
		if err != nil {
			t.Fatal(err)
		}
		var exports atomic.Int32
		var ready atomic.Bool
		e.WorkspaceCheckpointTransport = func(_ context.Context, _ domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
			if req.Operation != domain.RunnerWorkspaceOperationCheckpointExport {
				return domain.RunnerWorkspaceResponse{}, errors.New("unexpected workspace operation")
			}
			exports.Add(1)
			if !ready.Load() {
				return domain.RunnerWorkspaceResponse{Status: 409, Code: domain.WorkspaceErrorBusy, Error: "busy"}, nil
			}
			return domain.RunnerWorkspaceResponse{Status: 200, Payload: payload}, nil
		}

		token, err := e.BeginConversationWorkspaceUse(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.repo.MarkWorkspaceFollowUp(id, token, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		done, err := e.EndConversationWorkspaceUseAsync(t.Context(), id, token)
		if err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, repo.ErrWorkspaceInUse) {
			t.Fatalf("expected busy, got %v", err)
		}
		meta, ok := e.repo.WorkspaceCheckpoint(id)
		if !ok || meta.LeaseToken != "" || meta.SaveFailures != 1 || meta.SaveRetryAt == nil || meta.SavedAt != nil {
			t.Fatal("expected a pending save with no held lease")
		}
		if wait := time.Until(*meta.SaveRetryAt); wait <= 0 || wait > 15*time.Second {
			t.Fatalf("too early or too late to retry: %v", wait)
		}
		if got := exports.Load(); got != 11 {
			t.Fatalf("unexpected export count %d", got)
		}
		ready.Store(true)
		if _, claimed, _, err := e.claimIdleConversationWorkspace(run, time.Now().UTC()); err != nil || claimed || exports.Load() != 11 {
			t.Fatalf("retry before backoff: claimed=%t err=%v", claimed, err)
		}
		time.Sleep(time.Until(*meta.SaveRetryAt) + time.Second)
		if _, claimed, _, err := e.claimIdleConversationWorkspace(run, time.Now().UTC()); err != nil || claimed {
			t.Fatalf("retry after backoff: claimed=%t err=%v", claimed, err)
		}
		final, _ := e.repo.WorkspaceCheckpoint(id)
		got, err := e.repo.WorkspaceCheckpointArchive(id)
		if err != nil || !bytes.Equal(got, archive) || exports.Load() != 12 || final.Error != "" || final.SaveRetryAt != nil || final.SaveFailures != 0 {
			t.Fatalf("next pass did not publish the workspace: exports=%d err=%v", exports.Load(), err)
		}
	})
}

func TestWorkspaceSaveLeaseChecksOwnerAndExpiry(t *testing.T) {
	for _, tc := range []struct {
		name      string
		remaining time.Duration
	}{
		{"expired", -time.Minute}, {"near expiry", time.Second},
		{"publication margin", conversationSaveTimeout + 5*time.Second}, {"long lease", time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, id := checkpointFixture(t)
			run, _ := e.repo.RunState(id)
			token, err := e.BeginConversationWorkspaceUse(id)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Truncate(time.Second)
			save, err := e.repo.HandoffWorkspaceUseToSave(id, token, now)
			if err != nil {
				t.Fatal(err)
			}
			expiry := now.Add(tc.remaining)
			if err := e.repo.DB.Model(&repo.WorkspaceCheckpoint{}).Where("run_id = ?", id).Update("lease_until", expiry).Error; err != nil {
				t.Fatal(err)
			}
			if err := e.saveConversationWorkspace(t.Context(), run, save, nil); err != nil {
				t.Fatal(err)
			}
			meta, _ := e.repo.WorkspaceCheckpoint(id)
			if meta.SavedAt == nil || meta.LeaseUntil == nil || meta.LeaseUntil.Before(now.Add(conversationSaveTimeout+30*time.Second)) || meta.LeaseUntil.Before(expiry) {
				t.Fatal("lease unavailable for publication or shortened")
			}
			next, _, err := e.repo.BeginWorkspaceUsePreemptingSave(id, time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			if err := e.saveConversationWorkspace(t.Context(), run, save, nil); !errors.Is(err, repo.ErrWorkspaceInUse) {
				t.Fatalf("superseded owner: %v", err)
			}
			after, _ := e.repo.WorkspaceCheckpoint(id)
			if after.LeaseToken != next || after.ArchiveID != meta.ArchiveID {
				t.Fatal("new owner or snapshot changed")
			}
		})
	}
}

func TestWorkspaceSaveLeaseCannotPublishWithoutToken(t *testing.T) {
	e, id := checkpointFixture(t)
	run, _ := e.repo.RunState(id)
	owner, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.saveConversationWorkspace(t.Context(), run, "", nil); !errors.Is(err, repo.ErrWorkspaceInUse) {
		t.Fatalf("missing token: %v", err)
	}
	meta, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || meta.LeaseToken != owner || meta.SavedAt != nil {
		t.Fatal("tokenless save published a checkpoint or changed ownership")
	}
}
