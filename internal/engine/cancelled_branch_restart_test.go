package engine

import (
	"errors"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// cancelledBranchRetryLeftPending cancels the run while the code host times
// out, so its last branch event is a retry notice, and returns when the
// cleanup was claimed.
func cancelledBranchRetryLeftPending(t *testing.T, eng *Engine, runID string) time.Time {
	t.Helper()
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{}, false, errors.New("dial tcp: i/o timeout")
	}
	eng.cleanupRunWorkspace(runID)
	run, ok := eng.repo.RunProgress(runID)
	if !ok || run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("cleanup claim missing")
	}
	return run.WorkspaceCleanedAt
}

// A platform down for longer than the retry window still owes the run an
// answer: on restart the pending retry is taken up once, and a lookup that
// now succeeds settles the branch as usual.
func TestCancelledRunBranchRestartPastRetryWindowSettlesPendingRetry(t *testing.T) {
	for _, tc := range []struct {
		name       string
		review     bool
		keepBranch bool
		settled    string
	}{
		{name: "no review", settled: "已删除"},
		{name: "open review", review: true, keepBranch: true, settled: "pull/9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, eng, run, remote := cancelledBranchEngine(t)
			cleanedAt := cancelledBranchRetryLeftPending(t, eng, run.ID)

			restarted := New(store, runtime.NewManager(t.TempDir()))
			lookups := 0
			restarted.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
				lookups++
				if tc.review {
					return domain.DeliveryMR{URL: "https://github.com/acme/demo/pull/9"}, true, nil
				}
				return domain.DeliveryMR{}, false, nil
			}
			restarted.retryCancelledRunBranches(cleanedAt.Add(2 * time.Hour))

			if lookups != 1 {
				t.Fatalf("restart past the retry window skipped the pending retry: lookups=%d", lookups)
			}
			if remoteHasBranch(t, remote, cancelledWorkBranch) != tc.keepBranch {
				t.Fatalf("branch kept = %v, want %v", !tc.keepBranch, tc.keepBranch)
			}
			settled := branchEvents(t, store, run.ID, cancelledBranchSettledEvent)
			if len(settled) != 1 || !strings.Contains(settled[0], tc.settled) || pendingBranchRetries(restarted) != 0 {
				t.Fatalf("settled events = %q, pending = %d", settled, pendingBranchRetries(restarted))
			}
		})
	}
}

// When the code host still cannot answer after such a restart, the run gives
// up at once instead of retrying for another window, and says so.
func TestCancelledRunBranchRestartPastRetryWindowReportsKeptBranch(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	cleanedAt := cancelledBranchRetryLeftPending(t, eng, run.ID)
	now := cleanedAt.Add(2 * time.Hour)

	restarted := New(store, runtime.NewManager(t.TempDir()))
	lookups := 0
	restarted.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		lookups++
		return domain.DeliveryMR{}, false, errors.New("github: 502 bad gateway")
	}
	restarted.retryCancelledRunBranches(now)
	restarted.retryCancelledRunBranches(now.Add(cancelledBranchRetryMax))

	if lookups != 1 || !remoteHasBranch(t, remote, cancelledWorkBranch) || pendingBranchRetries(restarted) != 0 {
		t.Fatalf("lookups=%d pending=%d: want one final lookup and the branch kept", lookups, pendingBranchRetries(restarted))
	}
	kept := branchKeptEvents(t, store, run.ID)
	if len(kept) != 1 || !strings.Contains(kept[0], "502 bad gateway") || !strings.Contains(kept[0], "手动删除") || !strings.Contains(kept[0], "重启") {
		t.Fatalf("kept-branch events = %q", kept)
	}

	again := New(store, runtime.NewManager(t.TempDir()))
	again.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		t.Fatal("a run that gave up must not be looked up after another restart")
		return domain.DeliveryMR{}, false, nil
	}
	again.retryCancelledRunBranches(now.Add(time.Hour))
}

// Runs cancelled long ago that settled on their first pass stay untouched by
// the restart scan, however old they are.
func TestCancelledRunBranchRestartPastRetryWindowSkipsSettledRuns(t *testing.T) {
	store, eng, run, remote := cancelledBranchEngine(t)
	eng.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		return domain.DeliveryMR{URL: "https://github.com/acme/demo/pull/3"}, true, nil
	}
	eng.cleanupRunWorkspace(run.ID)
	stored, _ := store.RunProgress(run.ID)

	restarted := New(store, runtime.NewManager(t.TempDir()))
	restarted.FindBranchMR = func(project, branch, _ string) (domain.DeliveryMR, bool, error) {
		t.Fatal("restart looked up a run without a pending retry")
		return domain.DeliveryMR{}, false, nil
	}
	restarted.retryCancelledRunBranches(stored.WorkspaceCleanedAt.Add(48 * time.Hour))
	if !remoteHasBranch(t, remote, cancelledWorkBranch) || pendingBranchRetries(restarted) != 0 {
		t.Fatal("restart touched a settled run")
	}
}
