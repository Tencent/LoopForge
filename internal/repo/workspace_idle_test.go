package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestWorkspaceIdleTimeoutReadsEnvironment(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want time.Duration
	}{
		{"", time.Hour},
		{"2m", 2 * time.Minute},
		{"4h", 4 * time.Hour},
		{"0", time.Hour},
		{"-1h", time.Hour},
		{"nonsense", time.Hour},
	} {
		t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", tc.raw)
		if got := WorkspaceIdleTimeout(); got != tc.want {
			t.Fatalf("WorkspaceIdleTimeout(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

// The store re-checks idleness under the run lock before it reclaims a failed
// or waiting LOOP checkout. It must use the configured window: with a shorter
// one the engine selects the run but the store kept it until a fixed hour, so
// the run held its slot; with a longer one the store must not reclaim early.
func TestClaimCheckpointWorkspaceCleanupHonorsConfiguredIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		idle      time.Duration
	}{
		{"shorter", "2m", 2 * time.Minute},
		{"longer", "4h", 4 * time.Hour},
	} {
		for _, status := range []string{"failed", "waiting"} {
			t.Run(tc.name+"/"+status, func(t *testing.T) {
				t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", tc.raw)
				s, err := OpenTest()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(s.Close)
				now := time.Now().UTC().Truncate(time.Second)
				idleSince := now.Add(-tc.idle)
				row := runRow{ID: status, Status: status, Revision: 3, Updated: &idleSince}
				if err := s.DB.Create(&row).Error; err != nil {
					t.Fatal(err)
				}
				if err := s.ReleaseWorkspace(row.ID, idleSince); err != nil {
					t.Fatal(err)
				}
				token, err := s.BeginWorkspaceCheckpointSave(row.ID, now.Add(-time.Minute))
				if err != nil {
					t.Fatal(err)
				}
				if err := s.SaveWorkspaceCheckpoint(row.ID, token, now, []byte("snapshot")); err != nil {
					t.Fatal(err)
				}
				if claimed, err := s.ClaimCheckpointWorkspaceCleanup(row.ID, token, row.Revision, now.Add(-time.Second)); err != nil || claimed {
					t.Fatalf("claim before %s idle = %v, %v", tc.raw, claimed, err)
				}
				if claimed, err := s.ClaimCheckpointWorkspaceCleanup(row.ID, token, row.Revision, now); err != nil || !claimed {
					t.Fatalf("claim after %s idle = %v, %v", tc.raw, claimed, err)
				}
			})
		}
	}
}

// ReleaseIdleBorrowedSOPAdmission frees the slot of a LOOP that borrows a
// conversation workspace through the same idle check.
func TestSOPWorkspaceIdleAtHonorsConfiguredIdleTimeout(t *testing.T) {
	t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", "2m")
	now := time.Now().UTC()
	run := domain.Run{UpdatedAt: now.Add(-3 * time.Minute)}
	if !sopWorkspaceIdleAt(run, WorkspaceCheckpoint{}, now) {
		t.Fatal("run idle for 3m is not idle under a 2m timeout")
	}
	if sopWorkspaceIdleAt(run, WorkspaceCheckpoint{LastUsedAt: now.Add(-time.Minute)}, now) {
		t.Fatal("workspace used 1m ago is idle under a 2m timeout")
	}
}

// A finished run kept for follow-up chat is reclaimed by the same window.
func TestClaimCheckpointWorkspaceCleanupFollowUpHonorsConfiguredIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		raw        string
		early, due time.Duration
	}{
		{"2m", time.Minute, 2 * time.Minute},
		{"4h", time.Hour, 4 * time.Hour},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", tc.raw)
			s, err := OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			now := time.Now().UTC().Truncate(time.Second)
			r := domain.Run{ID: "follow-up", Status: "succeeded", Nodes: map[string]*domain.NodeRun{}}
			if err = s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			r, _ = s.RunState(r.ID)
			token, err := s.BeginWorkspaceUse(r.ID, now)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.MarkWorkspaceFollowUp(r.ID, token, now); err != nil {
				t.Fatal(err)
			}
			if err = s.FinishWorkspaceUse(r.ID, token, now, []byte("snapshot"), ""); err != nil {
				t.Fatal(err)
			}
			if token, err = s.BeginWorkspaceCheckpointSave(r.ID, now.Add(tc.early)); err != nil {
				t.Fatal(err)
			}
			if claimed, err := s.ClaimCheckpointWorkspaceCleanup(r.ID, token, r.Revision, now.Add(tc.early)); err != nil || claimed {
				t.Fatalf("follow-up reclaimed after %v under %s = %v, %v", tc.early, tc.raw, claimed, err)
			}
			if err = s.RenewWorkspaceUse(r.ID, token, now.Add(tc.due)); err != nil {
				t.Fatal(err)
			}
			if claimed, err := s.ClaimCheckpointWorkspaceCleanup(r.ID, token, r.Revision, now.Add(tc.due)); err != nil || !claimed {
				t.Fatalf("follow-up kept after %v under %s = %v, %v", tc.due, tc.raw, claimed, err)
			}
		})
	}
}

// A LOOP borrowing a conversation can release its slot at the configured
// deadline, but the checkout still belongs to the conversation.
func TestReleaseIdleBorrowedSOPAdmissionUsesConfiguredWindow(t *testing.T) {
	for _, window := range []time.Duration{2 * time.Minute, 4 * time.Hour} {
		t.Run(window.String(), func(t *testing.T) {
			t.Setenv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", window.String())
			s, err := OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			now := time.Now().UTC().Truncate(time.Second)
			idleSince := now.Add(-window)
			owner := domain.TelemetryContext{WorkspaceRunID: "conversation", ExecutionPinned: true}
			row := runRow{ID: "borrower", Status: "waiting", Revision: 7, AdmissionState: "admitted", Updated: &idleSince, ExecutionContext: jsonBytes(owner)}
			if err := s.DB.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			if ok, err := s.ReleaseIdleBorrowedSOPAdmission(row.ID, row.Revision, now.Add(-time.Second)); err != nil || ok {
				t.Fatalf("before deadline: released=%t err=%v", ok, err)
			}
			if ok, err := s.ReleaseIdleBorrowedSOPAdmission(row.ID, row.Revision, now); err != nil || !ok {
				t.Fatalf("at deadline: released=%t err=%v", ok, err)
			}
			if got, ok := s.RunState(row.ID); !ok || got.AdmissionState != "released" || !got.WorkspaceCleanedAt.IsZero() {
				t.Fatal("expected a released slot and untouched checkout")
			}
		})
	}
}
