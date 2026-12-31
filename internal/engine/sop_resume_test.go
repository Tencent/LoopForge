package engine

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

func TestResumePausedSOPChecksAllChildren(t *testing.T) {
	for _, tc := range []string{"read failure", "unconfirmed writer", "deferred admission", "nested writer", "ready"} {
		t.Run(tc, func(t *testing.T) {
			e, st := newRecoveryEngine(t)
			e.ConfigureExecution("api", "api", time.Minute, false)
			now := time.Now().UTC()
			parent := domain.Run{ID: "parent", Status: "waiting", PauseRequested: true, Nodes: map[string]*domain.NodeRun{}}
			if tc == "deferred admission" {
				parent.AdmissionState = "released"
			}
			ids := []string{"a", "b"}
			if tc == "nested writer" {
				ids = append(ids, "nested")
			}
			for _, id := range ids {
				child := domain.Run{ID: id, Status: "waiting", PauseRequested: true,
					ExecutionContext: domain.TelemetryContext{ParentRunID: parent.ID, ParentNodeID: id, WorkspaceRunID: parent.ID},
					Nodes:            map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "waiting_approval", Activity: "已由用户暂停", StartedAt: now}}}
				if id == "nested" {
					child.ExecutionContext.ParentRunID = "b"
					child.ExecutionContext.ParentNodeID = "work"
				} else {
					parent.Nodes[id] = &domain.NodeRun{NodeID: id, Status: "waiting_approval", Activity: "已由用户暂停", ChildRunID: id}
					if id == "b" && tc == "nested writer" {
						child.Nodes["work"].ChildRunID = "nested"
					}
				}
				if err := st.PutRun(child); err != nil {
					t.Fatal(err)
				}
			}
			if err := st.PutRun(parent); err != nil {
				t.Fatal(err)
			}
			var wantErr error
			switch tc {
			case "read failure":
				wantErr = errors.New("temporarily unavailable")
				// Fail the second distinct child lookup regardless of map order.
				first := ""
				failed := false
				if err := st.DB.Callback().Query().After("gorm:query").Register("test:paused_child", func(q *gorm.DB) {
					if failed || q.Statement.Table != "runs" || len(q.Statement.Vars) == 0 {
						return
					}
					id, _ := q.Statement.Vars[0].(string)
					if id != "a" && id != "b" {
						return
					}
					if first == "" {
						first = id
					} else if first != id {
						failed = true
						q.AddError(wantErr)
					}
				}); err != nil {
					t.Fatal(err)
				}
			case "unconfirmed writer", "deferred admission", "nested writer":
				wantErr = errRunnerExitUnconfirmed
				if err := st.PutRunnerTask(domain.RunnerTask{ID: "old", RunID: ids[len(ids)-1], NodeID: "work", Provider: "codex", StartedAt: &now, CreatedAt: now, Status: domain.RunnerTaskFailed, Error: domain.RunnerTaskLeaseExpired}); err != nil {
					t.Fatal(err)
				}
			}
			err := e.ResumePaused(parent.ID, "continue")
			if !errors.Is(err, wantErr) {
				t.Errorf("resume = %v, want %v", err, wantErr)
			}
			for _, id := range append(ids, parent.ID) {
				got, ok := st.RunState(id)
				if !ok {
					t.Fatalf("missing run %s", id)
				}
				if wantErr == nil {
					if got.Status != "running" || got.PauseRequested {
						t.Errorf("%s did not resume: %s paused=%t", id, got.Status, got.PauseRequested)
					}
				} else if got.Status != "waiting" || !got.PauseRequested || got.HumanContext != "" {
					t.Errorf("%s changed despite failed preflight: %s paused=%t context=%q", id, got.Status, got.PauseRequested, got.HumanContext)
				}
			}
		})
	}
}
