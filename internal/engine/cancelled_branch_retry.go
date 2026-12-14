package engine

import (
	"agentflow/internal/domain"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// A cancelled run's remote work branches are checked against the code host
// once, when its workspace is cleaned. A review lookup that failed for a
// reason that may pass (network, timeout, rate limit, server error) is retried
// by the background sweep with backoff until the cleanup is
// cancelledBranchRetryWindow old. After that, and at once when the lookup
// cannot succeed without a configuration change (no tracker binding, no
// credential, access refused), the branch is kept and the run records why so
// a person can remove it. Failed lookups never delete: a leftover branch can
// be removed by hand, a review closed by deleting its branch cannot be
// reopened without it.
//
// Each step is a run event, which also carries a pending retry across a
// restart: a run whose last branch event is a retry notice is taken up again,
// and one whose window ran out while the platform was down gets one final
// lookup before its branch is reported as kept.
const (
	cancelledBranchRetryWindow = time.Hour
	cancelledBranchRetryFirst  = 30 * time.Second
	cancelledBranchRetryMax    = 10 * time.Minute
	// cancelledBranchRestoreLookback bounds how far back a start looks for
	// runs whose retry a stopped process left pending, so the scan does not
	// grow with the whole cancelled-run history.
	cancelledBranchRestoreLookback = 30 * 24 * time.Hour
	// cancelledBranchRetryWindowText names cancelledBranchRetryWindow in
	// run events.
	cancelledBranchRetryWindowText = "1 小时"

	cancelledBranchRetryEvent   = "workspace.branch_retry"
	cancelledBranchSettledEvent = "workspace.branch_settled"
	cancelledBranchKeptEvent    = "workspace.branch_kept"
)

// cancelledBranchLookupFailure is a remote work branch kept because its review
// lookup failed in a way a later attempt may not.
type cancelledBranchLookupFailure struct {
	repository string
	branch     string
	err        error
}

// cancelledBranchPass is what one pass over a cancelled run's work branches
// left: the lookups to retry and, on a retry, what became of each branch.
type cancelledBranchPass struct {
	failures []cancelledBranchLookupFailure
	outcomes []string
}

type cancelledBranchRetry struct {
	// cleanedAt is the workspace cleanup claim the retry belongs to. A run
	// whose claim changed is cleaned again and gets a fresh first pass.
	cleanedAt time.Time
	deadline  time.Time
	attempts  int
	next      time.Time
	// late marks a retry restored after its deadline had passed: the process
	// was down past the window and gets one final lookup.
	late bool
}

type cancelledBranchRetries struct {
	mu       sync.Mutex
	pending  map[string]cancelledBranchRetry
	restored bool
	running  bool
}

// settleCancelledBranchRetry schedules the next lookup for a run whose pass
// left failures, gives up past the retry window, or settles the run.
func (e *Engine) settleCancelledBranchRetry(run domain.Run, pass cancelledBranchPass, now time.Time) {
	q := &e.cancelledBranches
	q.mu.Lock()
	entry, ok := q.pending[run.ID]
	if len(pass.failures) == 0 {
		delete(q.pending, run.ID)
		q.mu.Unlock()
		if len(pass.outcomes) > 0 {
			e.AppendRunEvent(run.ID, cancelledBranchSettledEvent, strings.Join(pass.outcomes, "；"))
		}
		return
	}
	fresh := !ok || !entry.cleanedAt.Equal(run.WorkspaceCleanedAt)
	if fresh {
		start := run.WorkspaceCleanedAt
		if start.IsZero() {
			start = now
		}
		entry = cancelledBranchRetry{cleanedAt: run.WorkspaceCleanedAt, deadline: start.Add(cancelledBranchRetryWindow)}
	}
	entry.attempts++
	delay := cancelledBranchRetryFirst
	for i := 1; i < entry.attempts && delay < cancelledBranchRetryMax; i++ {
		delay *= 2
	}
	if delay > cancelledBranchRetryMax {
		delay = cancelledBranchRetryMax
	}
	entry.next = now.Add(delay)
	if entry.next.After(entry.deadline) {
		delete(q.pending, run.ID)
		q.mu.Unlock()
		for _, failure := range pass.failures {
			reason := fmt.Sprintf("取消后重试查询 %s仍无法确认它是否已有 MR/PR（%v）", cancelledBranchRetryWindowText, failure.err)
			if entry.late {
				reason = fmt.Sprintf("平台停机超过了取消后 %s的重试时限，重启后再次查询仍无法确认它是否已有 MR/PR（%v）", cancelledBranchRetryWindowText, failure.err)
			}
			e.noteCancelledBranchKept(run.ID, failure.repository, failure.branch, reason)
		}
		return
	}
	if q.pending == nil {
		q.pending = map[string]cancelledBranchRetry{}
	}
	q.pending[run.ID] = entry
	q.mu.Unlock()
	log.Printf("cancelled run %s: retry branch cleanup at %s (attempt %d)", run.ID, entry.next.Format(time.RFC3339), entry.attempts)
	if !fresh {
		return
	}
	for _, failure := range pass.failures {
		e.AppendRunEvent(run.ID, cancelledBranchRetryEvent, fmt.Sprintf("暂时无法确认工作分支 %s（%s）是否已有 MR/PR（%v），分支已保留，后台会在取消后 %s内重试", failure.branch, failure.repository, failure.err, cancelledBranchRetryWindowText))
	}
}

// kickCancelledBranchRetries runs due retries off the sweep goroutine; review
// lookups and ls-remote calls must not hold up workspace cleanup.
func (e *Engine) kickCancelledBranchRetries(now time.Time) {
	q := &e.cancelledBranches
	q.mu.Lock()
	if q.running {
		q.mu.Unlock()
		return
	}
	q.running = true
	q.mu.Unlock()
	go func() {
		defer func() {
			q.mu.Lock()
			q.running = false
			q.mu.Unlock()
		}()
		e.retryCancelledRunBranches(now)
	}()
}

// retryCancelledRunBranches repeats the remote branch pass for runs whose
// retry is due. The first call after a start takes up the retries a previous
// process left pending.
func (e *Engine) retryCancelledRunBranches(now time.Time) {
	q := &e.cancelledBranches
	q.mu.Lock()
	restore := !q.restored
	q.mu.Unlock()
	if restore && e.restoreCancelledBranchRetries(now) {
		q.mu.Lock()
		q.restored = true
		q.mu.Unlock()
	}
	q.mu.Lock()
	var due []string
	for id, entry := range q.pending {
		if !entry.next.After(now) {
			due = append(due, id)
		}
	}
	q.mu.Unlock()
	for _, id := range due {
		q.mu.Lock()
		entry, ok := q.pending[id]
		q.mu.Unlock()
		if !ok {
			continue
		}
		run, found := e.repo.RunState(id)
		if !found || run.Status != "cancelled" || !entry.cleanedAt.Equal(run.WorkspaceCleanedAt) {
			q.mu.Lock()
			delete(q.pending, id)
			q.mu.Unlock()
			continue
		}
		stored, pass := e.deleteCancelledRunBranches(run, true)
		e.settleCancelledBranchRetry(stored, pass, now)
	}
}

// restoreCancelledBranchRetries queues the runs whose last branch event
// announced a retry that never settled, wherever their retry window stands: a
// process stopped past the window owes them one final lookup, settled or given
// up by settleCancelledBranchRetry. It reports whether the scan ran; a failed
// read is tried again on the next sweep.
func (e *Engine) restoreCancelledBranchRetries(now time.Time) bool {
	ids, err := e.repo.CancelledRunIDsAwaitingEvent(now.Add(-cancelledBranchRestoreLookback),
		cancelledBranchRetryEvent, cancelledBranchSettledEvent, cancelledBranchKeptEvent)
	if err != nil {
		log.Printf("restore cancelled branch retries: %v", err)
		return false
	}
	for _, id := range ids {
		run, err := e.repo.RunHeader(id)
		if err != nil || run.ID == "" || run.WorkspaceCleanedAt.IsZero() {
			continue
		}
		deadline := run.WorkspaceCleanedAt.Add(cancelledBranchRetryWindow)
		q := &e.cancelledBranches
		q.mu.Lock()
		if _, exists := q.pending[id]; !exists {
			if q.pending == nil {
				q.pending = map[string]cancelledBranchRetry{}
			}
			q.pending[id] = cancelledBranchRetry{cleanedAt: run.WorkspaceCleanedAt, deadline: deadline, attempts: 1, next: now, late: !now.Before(deadline)}
		}
		q.mu.Unlock()
	}
	return true
}

// noteCancelledBranchKept tells the run's readers that a work branch was left
// on the remote and why. The same note is recorded once.
func (e *Engine) noteCancelledBranchKept(runID, repository, branch, reason string) {
	message := fmt.Sprintf("未删除工作分支 %s（%s）：%s。为避免关闭已有的 MR/PR，分支已保留；确认没有 MR/PR 后请手动删除。", branch, repository, reason)
	if run, ok := e.repo.RunProgress(runID); ok {
		for _, event := range run.Events {
			if event.Type == cancelledBranchKeptEvent && event.Message == message {
				return
			}
		}
	}
	log.Printf("cancelled run %s: %s", runID, message)
	e.AppendRunEvent(runID, cancelledBranchKeptEvent, message)
}
