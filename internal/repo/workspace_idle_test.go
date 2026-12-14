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
