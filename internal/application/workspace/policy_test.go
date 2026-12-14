package workspace

import (
	"agentflow/internal/domain"
	"testing"
	"time"
)

func TestActionsRespectIdleWindowAndScope(t *testing.T) {
	now := time.Now()
	old := now.Add(-time.Hour)
	run := domain.Run{ID: "run-a", Status: "failed", UpdatedAt: old}
	w := Window{LastUsed: old, Failed: true}
	for _, tc := range []struct {
		name                  string
		admin, leased, remote bool
		task                  string
		want                  Actions
	}{
		{"platform", true, false, false, "", Actions{true, true, true}},
		{"runner owner", false, false, true, "", Actions{Release: true}},
		{"active lease", true, true, true, "", Actions{}},
		{"claimed", true, false, true, "leased", Actions{}},
		{"cleanup", true, false, true, "cleanup", Actions{}},
		{"waiting for runner", true, false, true, "queued", Actions{Release: true}},
		{"platform queue", true, false, false, "queued", Actions{}},
	} {
		if got := w.Actions(run, now, time.Hour, tc.admin, tc.leased, tc.remote, tc.task); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
	run.ExecutionContext.WorkspaceRunID = "run-parent"
	if w.CanArchive(run, now, time.Minute) {
		t.Fatal("borrower offered archive")
	}
	run.ExecutionContext.WorkspaceRunID = ""
	run.WorkspaceEditUntil = now.Add(time.Second)
	if got := w.Actions(run, now, time.Minute, true, false, false, ""); got != (Actions{}) {
		t.Fatal("editor not protected")
	}
	run.WorkspaceEditUntil = time.Time{}
	run.Status = "succeeded"
	w.LastUsed = now.Add(-time.Second)
	if got := w.Actions(run, now, time.Minute, true, false, false, ""); !got.Archive || got.Discard {
		t.Fatalf("recent failed checkpoint: %+v", got)
	}
}
