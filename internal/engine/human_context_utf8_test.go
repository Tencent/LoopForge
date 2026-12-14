package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

// longChineseContext is a pasted review note: 2,800 CJK characters are 8,400
// bytes, and the 8,000-byte cap is not a multiple of 3, so a byte cut lands
// inside a character.
func longChineseContext() string {
	return strings.Repeat("评审结论补充测试用例", 280)
}

func TestHumanContextCapKeepsWholeCharacters(t *testing.T) {
	ctx := longChineseContext()
	note := composeHumanFeedback("人工批准继续", ctx)
	if !utf8.ValidString(note) {
		t.Fatal("feedback note is not valid UTF-8")
	}
	run := domain.Run{Nodes: map[string]*domain.NodeRun{"gate": {Attempt: 1}}}
	recordHumanContext(&run, "gate", "", ctx)
	if !utf8.ValidString(run.HumanContext) || len(run.HumanContext) > maxHumanContextBytes {
		t.Fatalf("human context: %d bytes, valid=%v", len(run.HumanContext), utf8.ValidString(run.HumanContext))
	}
	for _, art := range run.Artifacts {
		if !utf8.ValidString(art.Content) {
			t.Fatalf("artifact %s is not valid UTF-8", art.Name)
		}
	}
}

func TestFoldedHumanContextIsClippedOnce(t *testing.T) {
	ctx := longChineseContext()
	const label = "人工补充上下文：\n"
	clipped := domain.ClipUTF8(ctx, maxHumanContextBytes)
	if got, want := composeHumanFeedback("请返工\n\n"+label+ctx, ctx), "请返工\n\n"+label+clipped; got != want {
		t.Error("folded context should appear once at the byte limit")
	}
	if got := composeHumanFeedback(ctx, ctx); got != label+clipped {
		t.Error("a context-only web payload should appear once at the byte limit")
	}
}

// A strict MySQL/MariaDB utf8mb4 column rejects a half character with
// "Error 1366: Incorrect string value", which failed the whole approve,
// reject or retry request. SQLite accepts the bytes, so the MySQL backend is
// the one that reproduces the failure.
func TestHumanContextOperationsPersistLongChineseContext(t *testing.T) {
	for _, backend := range []string{"sqlite", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			var st *repo.Store
			var err error
			if backend == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = repo.Open(dsn)
			} else {
				st, err = repo.OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, nil)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()

			ctx := longChineseContext()
			waitingRun := func(id string) domain.Run {
				return domain.Run{
					ID: id, Status: "waiting",
					WorkflowSnapshot: domain.WorkflowDefinition{
						ID:    "utf8-context-workflow",
						Nodes: []domain.WorkflowNode{{ID: "work", Type: "script"}, {ID: "gate", Type: "approval", RejectTo: "work", MaxReworks: 2}},
						Edges: []domain.WorkflowEdge{{Source: "work", Target: "gate"}},
					},
					Nodes: map[string]*domain.NodeRun{
						"work": {NodeID: "work", Status: "succeeded", Attempt: 1},
						"gate": {NodeID: "gate", Status: "waiting_approval", Attempt: 1},
					},
				}
			}
			suffix := time.Now().UnixNano()
			ops := []struct {
				name string
				do   func(runID string) error
			}{
				{"approve", func(id string) error { return e.Approve(id, "gate", ctx) }},
				{"reject", func(id string) error {
					return e.Reject(id, domain.RejectRequest{NodeID: "gate", TargetID: "work", Reason: "返工", Context: ctx})
				}},
				{"retry", func(id string) error { return e.Retry(id, "gate", "人工确认重试本节点", ctx) }},
			}
			for _, op := range ops {
				id := fmt.Sprintf("utf8-context-%s-%d", op.name, suffix)
				if err := st.PutRun(waitingRun(id)); err != nil {
					t.Fatal(err)
				}
				if err := op.do(id); err != nil {
					t.Fatalf("%s with a long Chinese context failed: %v", op.name, err)
				}
				stored, ok := st.RunState(id)
				if !ok {
					t.Fatalf("%s: run disappeared", op.name)
				}
				if !utf8.ValidString(stored.HumanContext) || stored.HumanContext == "" || len(stored.HumanContext) > maxHumanContextBytes {
					t.Fatalf("%s: stored context %d bytes, valid=%v", op.name, len(stored.HumanContext), utf8.ValidString(stored.HumanContext))
				}
				if !strings.HasPrefix(ctx, stored.HumanContext) {
					t.Fatalf("%s: stored context is not a prefix of the operator's text", op.name)
				}
			}
		})
	}
}

// Every approval, rejection or retry with a new note appends it to the run's
// context. Without a bound the ninth long note pushed runs.human_context past
// the 65,535-byte TEXT column and every later write failed again.
func TestRepeatedLongHumanContextStaysWithinColumn(t *testing.T) {
	for _, backend := range []string{"sqlite", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			var st *repo.Store
			var err error
			if backend == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = repo.Open(dsn)
			} else {
				st, err = repo.OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, nil)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()
			id := fmt.Sprintf("utf8-context-accumulate-%d", time.Now().UnixNano())
			run := domain.Run{
				ID: id, Status: "waiting",
				WorkflowSnapshot: domain.WorkflowDefinition{ID: "utf8-context-workflow", Nodes: []domain.WorkflowNode{{ID: "gate", Type: "approval"}}},
				Nodes:            map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "waiting_approval", Attempt: 1}},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			var last string
			for i := 1; i <= 12; i++ {
				last = fmt.Sprintf("第%d轮：", i) + longChineseContext()
				if i > 1 {
					// Put the gate back in front of the operator, as the
					// engine does after the retried node runs again.
					waiting, _ := st.RunState(id)
					waiting.Status = "waiting"
					waiting.Nodes["gate"].Status = "waiting_approval"
					if err := st.PutRun(waiting); err != nil {
						t.Fatal(err)
					}
				}
				if err := e.Retry(id, "gate", "人工确认重试本节点", last); err != nil {
					t.Fatalf("round %d: %v", i, err)
				}
				stored, ok := st.RunState(id)
				if !ok {
					t.Fatal("run disappeared")
				}
				if n := len(stored.HumanContext); n > maxRunHumanContextBytes || !utf8.ValidString(stored.HumanContext) {
					t.Fatalf("round %d: stored context %d bytes, valid=%v", i, n, utf8.ValidString(stored.HumanContext))
				}
				if want := domain.ClipUTF8(last, maxHumanContextBytes); !strings.HasSuffix(stored.HumanContext, want) {
					t.Fatalf("round %d: the latest note is not kept whole", i)
				}
				if i >= 2 && !strings.Contains(stored.HumanContext, fmt.Sprintf("第%d轮：", i-1)) {
					t.Fatalf("round %d: the previous note was dropped too early", i)
				}
				if strings.HasPrefix(stored.HumanContext, "\n") || strings.HasPrefix(stored.HumanContext, "---") {
					t.Fatalf("round %d: trimmed context starts with a separator", i)
				}
			}
		})
	}
}

// The web folds the supplementary context into the reason of a rejection, so
// the raw reason can exceed run_events.message (a MySQL TEXT column) and fail
// the whole reject. The gate.rejected event and its telemetry carry the
// bounded note instead, like the retry event already does.
func TestRejectEventMessageStaysWithinTheTextColumn(t *testing.T) {
	for _, backend := range []string{"sqlite", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			var st *repo.Store
			var err error
			if backend == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = repo.Open(dsn)
			} else {
				st, err = repo.OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, nil)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()

			// 2,450 × 27 bytes = 66,150 bytes: past the 65,535-byte TEXT
			// column when an event message used the raw folded reason.
			ctx := strings.Repeat("评审结论补充测试用例", 2450)
			id := fmt.Sprintf("reject-event-bound-%d", time.Now().UnixNano())
			run := domain.Run{
				ID: id, Status: "waiting",
				WorkflowSnapshot: domain.WorkflowDefinition{
					ID:    "reject-event-bound-workflow",
					Nodes: []domain.WorkflowNode{{ID: "work", Type: "script"}, {ID: "gate", Type: "approval", RejectTo: "work", MaxReworks: 2}},
					Edges: []domain.WorkflowEdge{{Source: "work", Target: "gate"}},
				},
				Nodes: map[string]*domain.NodeRun{
					"work": {NodeID: "work", Status: "succeeded", Attempt: 1},
					"gate": {NodeID: "gate", Status: "waiting_approval", Attempt: 1},
				},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if err := e.Reject(id, domain.RejectRequest{NodeID: "gate", TargetID: "work", Reason: "返工\n\n人工补充上下文：\n" + ctx, Context: ctx}); err != nil {
				t.Fatalf("reject with a long folded reason failed: %v", err)
			}
			stored, ok := st.RunState(id)
			if !ok {
				t.Fatal("run disappeared")
			}
			if !utf8.ValidString(stored.HumanContext) || stored.HumanContext == "" || len(stored.HumanContext) > maxHumanContextBytes {
				t.Fatalf("stored context %d bytes, valid=%v", len(stored.HumanContext), utf8.ValidString(stored.HumanContext))
			}
			bound := 2*maxHumanContextBytes + len("打回到 work：")
			rejected := false
			for _, event := range stored.Events {
				if event.Type != "gate.rejected" {
					continue
				}
				rejected = true
				if len(event.Message) > bound || !utf8.ValidString(event.Message) {
					t.Fatalf("gate.rejected message is %d bytes (valid=%v), bound %d", len(event.Message), utf8.ValidString(event.Message), bound)
				}
				if !strings.Contains(event.Message, "人工补充上下文：") {
					t.Fatalf("gate.rejected message lost the note: %q", event.Message[:min(120, len(event.Message))])
				}
			}
			if !rejected {
				t.Fatal("gate.rejected event missing")
			}
			if nr := stored.Nodes["work"]; nr == nil || nr.ReworkCount != 1 || nr.Feedback == "" || len(nr.Feedback) > bound {
				t.Fatalf("rework feedback not the bounded note: %+v", nr)
			}
		})
	}
}

// The self-correction loop's hand-off event carries the last iteration's
// error. A command gate appends up to 2,000 bytes of its own output, so a long
// Chinese failure reason can push the message past the 65,535-byte TEXT column
// and fail the same write that parks the node for a human.
func TestAgentLoopExhaustedEventStaysWithinTheTextColumn(t *testing.T) {
	for _, backend := range []string{"sqlite", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			var st *repo.Store
			var err error
			if backend == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = repo.Open(dsn)
			} else {
				st, err = repo.OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, nil)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()

			ctx := strings.Repeat("评审结论补充测试用例", 2450) // 66,150 bytes
			id := fmt.Sprintf("loop-exhausted-bound-%d", time.Now().UnixNano())
			run := domain.Run{
				ID: id, Status: "running",
				WorkflowSnapshot: domain.WorkflowDefinition{ID: "loop-exhausted-bound-workflow", Nodes: []domain.WorkflowNode{{ID: "check", Type: "agent"}}},
				Nodes:            map[string]*domain.NodeRun{"check": {NodeID: "check", Status: "running", Attempt: 1}},
			}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			message := agentLoopHumanMessage(locale.Language("zh"), 3, 3, "loop") + ctx
			if err := e.updateRunErr(id, func(r *domain.Run) {
				nr := r.Nodes["check"]
				nr.Output, nr.Error, nr.Status, nr.FinishedAt = "out", ctx, "waiting_approval", time.Now().UTC()
				e.event(r, "check", "agent.loop.exhausted", clipEventDetail(message))
			}); err != nil {
				t.Fatalf("loop hand-off write: %v", err)
			}
			stored, ok := st.RunState(id)
			if !ok || stored.Nodes["check"].Status != "waiting_approval" {
				t.Fatalf("loop hand-off write was lost: ok=%v run=%+v", ok, stored)
			}
			for _, event := range stored.Events {
				if event.Type != "agent.loop.exhausted" {
					continue
				}
				if !utf8.ValidString(event.Message) || len(event.Message) > 2*maxHumanContextBytes {
					t.Fatalf("agent.loop.exhausted message is %d bytes (valid=%v), bound %d", len(event.Message), utf8.ValidString(event.Message), 2*maxHumanContextBytes)
				}
			}
		})
	}
}

// An integration conflict lists the conflicting paths in the feedback and in
// the integration.conflict event. Filenames are arbitrary UTF-8; a long
// Chinese one must not push the event past the 65,535-byte TEXT column and
// drop the rework reset.
func TestIntegrationConflictEventStaysWithinTheTextColumn(t *testing.T) {
	for _, backend := range []string{"sqlite", "mysql"} {
		t.Run(backend, func(t *testing.T) {
			var st *repo.Store
			var err error
			if backend == "mysql" {
				dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
				}
				st, err = repo.Open(dsn)
			} else {
				st, err = repo.OpenTest()
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			e := New(st, nil)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()

			name := strings.Repeat("文档", 11_000) + ".md" // 66,003 bytes
			id := fmt.Sprintf("integration-conflict-bound-%d", time.Now().UnixNano())
			run := domain.Run{
				ID: id, Status: "running",
				WorkflowSnapshot: domain.WorkflowDefinition{ID: "integration-conflict-bound-workflow", Nodes: []domain.WorkflowNode{{ID: "impl", Type: "agent"}, {ID: "review", Type: "agent", RejectTo: "impl"}}},
				Nodes: map[string]*domain.NodeRun{
					"impl":   {NodeID: "impl", Status: "succeeded", Attempt: 1},
					"review": {NodeID: "review", Status: "running", Attempt: 1},
				},
			}
			t.Cleanup(func() {
				for _, table := range []string{"run_artifacts", "run_logs", "run_telemetry", "run_events", "run_nodes"} {
					st.DB.Exec("DELETE FROM "+table+" WHERE run_id = ?", id)
				}
				st.DB.Exec("DELETE FROM runs WHERE id = ?", id)
			})
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if err := e.requeueIntegrationConflict(id, "agentflow/integration", []string{name}); err != nil {
				t.Fatalf("integration conflict reset failed: %v", err)
			}
			stored, ok := st.RunState(id)
			if !ok || stored.Nodes["impl"].ReworkCount != 1 {
				t.Fatalf("integration conflict reset was lost: ok=%v reworks=%d", ok, stored.Nodes["impl"].ReworkCount)
			}
			found := false
			for _, event := range stored.Events {
				if event.Type != "integration.conflict" {
					continue
				}
				found = true
				if !utf8.ValidString(event.Message) || len(event.Message) > 2*maxHumanContextBytes {
					t.Fatalf("integration.conflict message is %d bytes (valid=%v)", len(event.Message), utf8.ValidString(event.Message))
				}
			}
			for _, event := range stored.Telemetry {
				if event.Name == "integration.conflict" && len(event.Message) > 2*maxHumanContextBytes {
					t.Fatalf("integration.conflict telemetry is %d bytes", len(event.Message))
				}
			}
			if !found {
				t.Fatal("integration.conflict event missing")
			}
		})
	}
}
