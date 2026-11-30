package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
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
