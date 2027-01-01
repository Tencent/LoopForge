package repo

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestPutRunLocksAncestorsTopDownBeforeChild(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	grandparent := admissionRun("gp", "proj")
	if err := s.PutRun(grandparent); err != nil {
		t.Fatal(err)
	}
	parent := admissionRun("parent", "proj")
	parent.ExecutionContext.ParentRunID = grandparent.ID
	if err := s.PutRun(parent); err != nil {
		t.Fatal(err)
	}

	var (
		recording bool
		txOrder   []gorm.ConnPool
		locksByTx map[gorm.ConnPool][]string
	)
	resetLog := func() {
		txOrder = nil
		locksByTx = map[gorm.ConnPool][]string{}
		recording = true
	}
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:record-run-locks", func(tx *gorm.DB) {
		if !recording || tx.Statement.Table != "runs" || len(tx.Statement.Selects) != 0 || len(tx.Statement.Vars) == 0 {
			return
		}
		id, ok := tx.Statement.Vars[0].(string)
		if !ok {
			return
		}
		pool := tx.Statement.ConnPool
		if _, seen := locksByTx[pool]; !seen {
			txOrder = append(txOrder, pool)
		}
		locksByTx[pool] = append(locksByTx[pool], id)
	}); err != nil {
		t.Fatal(err)
	}

	t.Run("one-level child locks parent before child in a single tx", func(t *testing.T) {
		child := admissionRun("child-1", "proj")
		child.ExecutionContext.ParentRunID = grandparent.ID
		resetLog()
		err := s.PutRun(child)
		recording = false
		if err != nil {
			t.Fatal(err)
		}
		if len(txOrder) != 1 || !slices.Equal(locksByTx[txOrder[0]], []string{grandparent.ID, child.ID}) {
			t.Fatalf("unexpected lock order: %v", txLockSequences(txOrder, locksByTx))
		}
	})

	t.Run("two-level child locks grandparent then parent then child", func(t *testing.T) {
		child := admissionRun("child-2", "proj")
		child.ExecutionContext.ParentRunID = parent.ID
		resetLog()
		err := s.PutRun(child)
		recording = false
		if err != nil {
			t.Fatal(err)
		}
		seqs := txLockSequences(txOrder, locksByTx)
		wantLast := []string{grandparent.ID, parent.ID, child.ID}
		if len(seqs) == 0 || !slices.Equal(seqs[len(seqs)-1], wantLast) {
			t.Fatalf("final tx lock order = %v, want %v (all=%v)", seqs[len(seqs)-1], wantLast, seqs)
		}
		for _, seq := range seqs {
			assertNoBottomUpLock(t, seq, []string{grandparent.ID, parent.ID, child.ID})
		}
	})

	t.Run("existing child with omitted parent id rolls back and retries top-down", func(t *testing.T) {
		child, ok := s.RunState("child-2")
		if !ok {
			t.Fatal("child-2 missing")
		}
		child.ExecutionContext.ParentRunID = ""
		resetLog()
		err := s.PutRun(child)
		recording = false
		if err != nil {
			t.Fatal(err)
		}
		seqs := txLockSequences(txOrder, locksByTx)
		wantLast := []string{grandparent.ID, parent.ID, child.ID}
		if len(seqs) != 2 || !slices.Equal(seqs[0], []string{child.ID}) || !slices.Equal(seqs[1], wantLast) {
			t.Fatalf("unexpected retry lock order: %v", seqs)
		}
	})

	t.Run("non-running child does not lock ancestors", func(t *testing.T) {
		child, ok := s.RunState("child-2")
		if !ok {
			t.Fatal("child-2 missing")
		}
		child.Status = "waiting"
		resetLog()
		err := s.PutRun(child)
		recording = false
		if err != nil {
			t.Fatal(err)
		}
		if len(txOrder) != 1 || !slices.Equal(locksByTx[txOrder[0]], []string{child.ID}) {
			t.Fatalf("non-running child locked extra rows: %v", txLockSequences(txOrder, locksByTx))
		}
	})
}

func txLockSequences(order []gorm.ConnPool, byTx map[gorm.ConnPool][]string) [][]string {
	out := make([][]string, 0, len(order))
	for _, pool := range order {
		out = append(out, byTx[pool])
	}
	return out
}

func assertNoBottomUpLock(t *testing.T, seq, topDown []string) {
	t.Helper()
	rank := make(map[string]int, len(topDown))
	for i, id := range topDown {
		rank[id] = i
	}
	prev := -1
	for _, id := range seq {
		r, ok := rank[id]
		if !ok {
			continue
		}
		if r < prev {
			t.Fatalf("bottom-up lock order %v violates top-down order %v", seq, topDown)
		}
		prev = r
	}
}

func TestPutRunParentAdmissionEdgeCases(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	t.Run("missing parent fails without retrying", func(t *testing.T) {
		child := admissionRun("orphan-child", "proj")
		child.ExecutionContext.ParentRunID = "no-such-parent"
		err := s.PutRun(child)
		if err == nil || !strings.Contains(err.Error(), "parent run unavailable") || !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("missing parent err = %v", err)
		}
	})

	t.Run("guard and lease errors take precedence over missing parent", func(t *testing.T) {
		now := time.Now().UTC()
		row := runRow{
			ID: "guarded-child", Status: "running", AdmissionState: "held", Revision: 5, Generation: 2,
			ExecutionContext: jsonBytes(domain.TelemetryContext{ProjectID: "proj", ParentRunID: "vanished-parent"}),
			Updated:          &now,
		}
		if err := s.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		stale := admissionRun("guarded-child", "proj")
		stale.ExecutionContext.ParentRunID = "vanished-parent"
		stale.Generation = 2
		if err := s.PutRunAtRevision(stale, 4); !errors.Is(err, ErrRunDecisionStale) {
			t.Fatalf("stale revision err = %v, want ErrRunDecisionStale", err)
		}
		lost := admissionRun("guarded-child", "proj")
		lost.ExecutionContext.ParentRunID = "vanished-parent"
		lost.Generation = 1
		if err := s.PutRun(lost); !errors.Is(err, ErrRunLeaseLost) {
			t.Fatalf("lost lease err = %v, want ErrRunLeaseLost", err)
		}
	})

	t.Run("cyclic parent chains are rejected cleanly", func(t *testing.T) {
		self := admissionRun("self-cycle", "proj")
		self.ExecutionContext.ParentRunID = self.ID
		if err := s.PutRun(self); err == nil || !strings.Contains(err.Error(), "cyclic parent run") {
			t.Fatalf("self cycle err = %v", err)
		}

		now := time.Now().UTC()
		for _, pair := range [][2]string{{"cyc-a", "cyc-b"}, {"cyc-b", "cyc-a"}} {
			if err := s.DB.Create(&runRow{
				ID: pair[0], Status: "running", AdmissionState: "held", Updated: &now,
				ExecutionContext: jsonBytes(domain.TelemetryContext{ProjectID: "proj", ParentRunID: pair[1]}),
			}).Error; err != nil {
				t.Fatal(err)
			}
		}
		child := admissionRun("cyc-child", "proj")
		child.ExecutionContext.ParentRunID = "cyc-a"
		if err := s.PutRun(child); err == nil || !strings.Contains(err.Error(), "cyclic parent run") {
			t.Fatalf("ancestor cycle err = %v", err)
		}
	})
}

func TestPutRunRetriesMySQLDeadlock(t *testing.T) {
	deadlock := &mysqldriver.MySQLError{Number: 1213, Message: "Deadlock found when trying to get lock; try restarting transaction"}

	t.Run("retries wrapped deadlock on parent lock", func(t *testing.T) {
		s, err := OpenTest()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		parent := admissionRun("dl-parent", "proj")
		if err := s.PutRun(parent); err != nil {
			t.Fatal(err)
		}
		var parentLockHits atomic.Int32
		if err := s.DB.Callback().Query().After("gorm:query").Register("test:deadlock-parent-lock", func(tx *gorm.DB) {
			if tx.Statement.Table != "runs" || len(tx.Statement.Selects) != 0 {
				return
			}
			// Inject deadlock on the first two parent lock attempts for dl-child.
			for _, v := range tx.Statement.Vars {
				if id, ok := v.(string); ok && id == parent.ID {
					if parentLockHits.Add(1) <= 2 {
						tx.AddError(deadlock)
					}
					return
				}
			}
		}); err != nil {
			t.Fatal(err)
		}

		child := admissionRun("dl-child", "proj")
		child.ExecutionContext.ParentRunID = parent.ID
		if err := s.PutRun(child); err != nil {
			t.Fatalf("PutRun failed after transient parent deadlock: %v", err)
		}
		if got := parentLockHits.Load(); got != 3 {
			t.Fatalf("parent lock attempts = %d, want 3", got)
		}
		saved, ok := s.RunState(child.ID)
		if !ok || saved.Status != "running" || saved.Revision != 1 {
			t.Fatalf("saved child = %+v, ok=%v", saved, ok)
		}
	})

	t.Run("retries PutRunSettlement deadlock and bumps revision once", func(t *testing.T) {
		s, err := OpenTest()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		run := admissionRun("dl-settle", "proj")
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		run, _ = s.RunState(run.ID)
		wantRev := run.Revision + 1

		var createHits atomic.Int32
		if err := s.DB.Callback().Create().Before("gorm:create").Register("test:deadlock-settle", func(tx *gorm.DB) {
			if tx.Statement.Table == "runs" && createHits.Add(1) <= 2 {
				tx.AddError(deadlock)
			}
		}); err != nil {
			t.Fatal(err)
		}

		run.Status = "waiting"
		if err := s.PutRunSettlement(run); err != nil {
			t.Fatalf("PutRunSettlement failed: %v", err)
		}
		if got := createHits.Load(); got != 3 {
			t.Fatalf("settlement write attempts = %d, want 3", got)
		}
		saved, ok := s.RunState(run.ID)
		if !ok || saved.Status != "waiting" || saved.Revision != wantRev {
			t.Fatalf("saved run = status:%q rev:%d (want waiting, rev %d)", saved.Status, saved.Revision, wantRev)
		}
	})

	t.Run("stops after 6 attempts on persistent deadlock", func(t *testing.T) {
		s, err := OpenTest()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		var hits atomic.Int32
		if err := s.DB.Callback().Create().Before("gorm:create").Register("test:persistent-deadlock", func(tx *gorm.DB) {
			if tx.Statement.Table == "runs" {
				hits.Add(1)
				tx.AddError(deadlock)
			}
		}); err != nil {
			t.Fatal(err)
		}

		err = s.PutRun(admissionRun("dl-exhaust", "proj"))
		var sqlErr *mysqldriver.MySQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 1213 {
			t.Fatalf("err = %v, want MySQL 1213", err)
		}
		if got := hits.Load(); got != 6 {
			t.Fatalf("attempts = %d, want 6", got)
		}
	})

	t.Run("does not retry lock wait timeout 1205", func(t *testing.T) {
		s, err := OpenTest()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		timeoutErr := &mysqldriver.MySQLError{Number: 1205, Message: "Lock wait timeout exceeded"}
		var hits atomic.Int32
		if err := s.DB.Callback().Create().Before("gorm:create").Register("test:no-retry-1205", func(tx *gorm.DB) {
			if tx.Statement.Table == "runs" {
				hits.Add(1)
				tx.AddError(timeoutErr)
			}
		}); err != nil {
			t.Fatal(err)
		}

		err = s.PutRun(admissionRun("dl-timeout", "proj"))
		if !errors.Is(err, timeoutErr) || hits.Load() != 1 {
			t.Fatalf("err = %v, hits = %d, want single 1205 attempt", err, hits.Load())
		}
	})
}
