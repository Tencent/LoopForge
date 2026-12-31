package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestTerminalRunnerReclaimVerifiesPreviousCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name, status, limit, failure string
	}{
		{"SQL", "cancelled", "0", ""},
		{"Runner", "succeeded", "32", ""},
		{"lost Runner archive", "cancelled", "32", "archive"},
		{"missing file in an existing checkout", "cancelled", "32", "file"},
		{"ambiguous status response", "cancelled", "0", "route"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("LOOPFORGE_RUNNER_CHECKPOINT_MAX_MIB", tc.limit)
			s, err := repo.OpenTest()
			check(err)
			defer s.Close()
			const id, owner = "terminal", "runner"
			check(s.PutRunner(domain.Runner{ID: owner, Name: owner, Status: domain.RunnerStatusOnline}))
			check(s.PutRun(domain.Run{ID: id, WorkflowID: "test", Status: "running", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{
				ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: owner, RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
			}}))
			run, _ := s.RunState(id)
			run.Status = tc.status
			check(s.PutRun(run))
			base := t.TempDir()
			root := filepath.Join(base, "runs", id, "workspace")
			check(os.MkdirAll(root, 0700))
			check(os.WriteFile(filepath.Join(root, "note"), []byte("saved"), 0600))
			d := &Daemon{cfg: Config{DefaultWorkspaceRoot: base}, state: daemonState{RunnerID: owner}}
			defer d.checkpointTransfers.Close()
			e := engine.New(s, runtime.NewManager(t.TempDir()))
			reclaiming := false
			e.WorkspaceCheckpointTransport = func(ctx context.Context, _ domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
				if reclaiming {
					if tc.failure == "file" && req.Operation == domain.RunnerWorkspaceOperationCheckpointExport {
						return domain.RunnerWorkspaceResponse{Status: 404, Code: domain.WorkspaceErrorMissing, Error: "missing file"}, nil
					}
					if tc.failure == "route" && req.Operation == domain.RunnerWorkspaceOperationCheckpointStatus {
						return domain.RunnerWorkspaceResponse{Status: 404, Error: "route not found"}, nil
					}
				}
				return d.readRunnerWorkspace(ctx, req), nil
			}
			token, err := e.BeginConversationWorkspaceUse(id)
			check(err)
			check(e.EndConversationWorkspaceUse(t.Context(), id, token))
			saved, _ := s.WorkspaceCheckpoint(id)
			if saved.SavedAt == nil || saved.ArchiveID == "" || saved.RunnerLocal() != (tc.limit != "0") {
				t.Fatal("missing initial checkpoint")
			}
			reclaiming = true
			if tc.failure != "file" {
				check(os.Rename(root, filepath.Join(base, "lost")))
			}
			if tc.failure == "archive" {
				check(os.Rename(filepath.Join(base, ".loopforge-checkpoints"), filepath.Join(base, "offline")))
			}
			check(e.ReleaseConversationWorkspace(id))
			e.ReleaseWorkspace(id)
			run, _ = s.RunState(id)
			got, _ := s.WorkspaceCheckpoint(id)
			_, queued := s.RunnerTask("rt-cleanup-" + id)
			if got.ArchiveID != saved.ArchiveID || got.SHA256 != saved.SHA256 || got.SavedAt == nil || !got.SavedAt.Equal(*saved.SavedAt) || got.LeaseToken != "" {
				t.Fatal("reclaim changed the saved generation or retained the lease")
			}
			if tc.failure != "" {
				if !run.WorkspaceCleanedAt.IsZero() || run.AdmissionState != "held" || queued || got.Error == "" || got.SaveRetryAt == nil {
					t.Fatal("inconclusive export or lost checkpoint must block cleanup")
				}
				return
			}
			if run.WorkspaceCleanedAt.IsZero() || run.AdmissionState != "released" || !queued || got.Error != "" || got.SaveRetryAt != nil {
				t.Fatalf("cleanup did not settle: admission=%s queued=%v error=%s", run.AdmissionState, queued, got.Error)
			}
			dst := filepath.Join(base, "restored")
			if got.RunnerLocal() {
				ref := domain.WorkspaceCheckpointTransfer{LocalKey: got.ArchiveID, Size: got.ArchiveBytes, SHA256: got.SHA256}
				check(runtime.ReadRunnerCheckpoint(t.Context(), base, dst, owner, id, ref))
			} else {
				data, err := s.WorkspaceCheckpointArchive(id)
				check(err)
				check(runtime.RestoreWorkspaceCheckpoint(dst, data))
			}
			data, err := os.ReadFile(filepath.Join(dst, "note"))
			check(err)
			if string(data) != "saved" {
				t.Fatal("recovered the wrong generation")
			}
		})
	}
}
