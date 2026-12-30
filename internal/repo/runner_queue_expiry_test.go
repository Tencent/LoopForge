package repo

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestRunnerTaskExpiryExcludesOnlinePayloadsAcrossBatches(t *testing.T) {
	s := newTestRunner(t)
	if err := s.PutRunner(domain.Runner{ID: "busy", Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	old := now.Add(-time.Hour)
	var tasks []runnerTaskRow
	add := func(id, target string, ts *time.Time, action string) {
		tasks = append(tasks, runnerTaskRow{
			ID: id, RunnerID: target, Provider: "mock", Status: domain.RunnerTaskQueued,
			Created: &old, Updated: ts,
			Payload: runnerTaskPayloadBytes(domain.RunnerTask{Prompt: "kept", Action: action}),
		})
	}
	for i := 0; i < 69; i++ {
		add(fmt.Sprintf("busy-%02d", i), "busy", &old, "")
		add(fmt.Sprintf("gone-%02d", i), "missing", &old, "")
	}
	add("cleanup", "missing", &old, domain.RunnerTaskActionCleanupRun)
	add("untargeted", "", &old, "")
	add("recent", "missing", &now, "")
	if err := s.DB.CreateInBatches(&tasks, 32).Error; err != nil {
		t.Fatal(err)
	}
	// Fail even if a broad read eventually filters out online items in Go.
	const hook = "test:online_queue_not_loaded"
	q := s.DB.Callback().Query()
	if err := q.After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if rows, ok := tx.Statement.Dest.(*[]runnerTaskRow); ok {
			for _, row := range *rows {
				if row.RunnerID == "busy" && len(row.Payload) > 0 {
					t.Error("loaded online task payload")
					return
				}
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	expired, err := s.ExpireRunnerTasks(now)
	q.Remove(hook)
	if err != nil || len(expired) != 69 {
		t.Fatalf("expired=%d err=%v", len(expired), err)
	}
	for _, row := range tasks {
		task, ok := s.RunnerTask(row.ID)
		want := domain.RunnerTaskQueued
		if row.RunnerID == "missing" && row.ID != "cleanup" && row.ID != "recent" {
			want = domain.RunnerTaskFailed
		}
		if !ok || task.Status != want || task.Prompt != "kept" {
			t.Fatalf("task %s status=%q want=%q or missing payload", row.ID, task.Status, want)
		}
	}
}

// Change eligibility from another connection after the first read. The
// sweep must not undo a claim, cancellation, heartbeat or reassignment.
func TestMySQLRunnerTaskExpiryRechecksCandidates(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	old := now.Add(-time.Hour)
	prefix := fmt.Sprintf("change-%d-", time.Now().UnixNano())
	busy, returning := prefix+"busy", prefix+"returning"
	defer s.DB.Where("id IN ?", []string{busy, returning}).Delete(&runnerRow{})
	if err := s.PutRunner(domain.Runner{ID: busy, Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRunner(domain.Runner{ID: returning, Status: domain.RunnerStatusOffline}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"claim": domain.RunnerTaskLeased, "cancel": domain.RunnerTaskCanceled,
		"back": domain.RunnerTaskQueued, "fresh": domain.RunnerTaskQueued,
		"moved": domain.RunnerTaskQueued, "open": domain.RunnerTaskQueued,
		"online": domain.RunnerTaskQueued, "lost": domain.RunnerTaskFailed,
	}
	var rows []runnerTaskRow
	for name := range want {
		target := prefix + "gone"
		if name == "back" {
			target = returning
		}
		if name == "online" {
			target = busy
		}
		rows = append(rows, runnerTaskRow{
			ID: prefix + name, RunnerID: target, Provider: prefix + name, Status: domain.RunnerTaskQueued,
			Created: &old, Updated: &old, Payload: []byte("{}"),
		})
	}
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	defer s.DB.Where("id LIKE ?", prefix+"%").Delete(&runnerTaskRow{})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	other := newStore(s.DB.WithContext(ctx))
	change := func() error {
		task, ok, err := other.ClaimRunnerTask(prefix+"gone", []string{prefix + "claim"}, now, time.Minute)
		if err != nil || !ok || task.ID != prefix+"claim" {
			return fmt.Errorf("concurrent claim ok=%t err=%v", ok, err)
		}
		if err := other.CancelRunnerTask(prefix+"cancel", now); err != nil {
			return err
		}
		if err := other.DB.Model(&runnerRow{}).Where("id = ?", returning).UpdateColumn("status", domain.RunnerStatusOnline).Error; err != nil {
			return err
		}
		for name, target := range map[string]string{"moved": busy, "open": ""} {
			if err := other.DB.Model(&runnerTaskRow{}).Where("id = ?", prefix+name).UpdateColumn("runner_id", target).Error; err != nil {
				return err
			}
		}
		return other.DB.Model(&runnerTaskRow{}).Where("id = ?", prefix+"fresh").UpdateColumn("updated_at", now).Error
	}
	hit := false
	const hook = "test:recheck_expiry_candidates"
	q := s.DB.Callback().Query()
	if err := q.After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if hit || tx.Statement.Table != "runner_tasks" {
			return
		}
		ids, ok := tx.Statement.Dest.(*[]string)
		if !ok || !slices.Contains(*ids, prefix+"lost") {
			return
		}
		hit = true
		if slices.Contains(*ids, prefix+"online") {
			t.Error("online task in shortlist")
		}
		if err := change(); err != nil {
			_ = tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, err = newStore(s.DB.WithContext(ctx)).ExpireRunnerTasks(now)
	q.Remove(hook)
	if err != nil || !hit {
		t.Fatalf("overlap=%t expiry=%v", hit, err)
	}
	for name, status := range want {
		task, ok := s.RunnerTask(prefix + name)
		if !ok || task.Status != status {
			t.Errorf("%s status=%q want=%q", name, task.Status, status)
		}
	}
}
