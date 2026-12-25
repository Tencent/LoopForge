package engine

import (
	"strings"
	"testing"
	"unicode/utf8"

	"agentflow/internal/domain"
)

func TestClipEventDetailKeepsLongChineseWithinLimit(t *testing.T) {
	// A gate failure detail is user-visible Chinese text; cutting it at a raw
	// byte offset used to leave a half character that MySQL rejected with
	// Error 1366 when run_events.message was written.
	got := clipEventDetail(strings.Repeat("评审未通过", 20000))
	if !utf8.ValidString(got) {
		t.Fatal("clipped event detail is not valid UTF-8")
	}
	if len(got) > maxRunHumanContextBytes || len(got) == 0 {
		t.Fatalf("clipped event detail = %d bytes", len(got))
	}
}

func TestRecordHumanContextCapsAccumulatedContextOnRuneBoundary(t *testing.T) {
	t.Parallel()
	run := domain.Run{ID: "run-human-context", Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work"}}}
	chunk := strings.Repeat("人工补充说明", 300) // 1,800 bytes
	for i := 0; i < 40; i++ {
		recordHumanContext(&run, "work", "需要修改", chunk)
		if len(run.HumanContext) > maxRunHumanContextBytes {
			t.Fatalf("iteration %d: human context = %d bytes, want <= %d", i, len(run.HumanContext), maxRunHumanContextBytes)
		}
		if !utf8.ValidString(run.HumanContext) {
			t.Fatalf("iteration %d: human context is not valid UTF-8", i)
		}
	}
	if strings.HasPrefix(run.HumanContext, chunk+humanContextSeparator) {
		t.Fatal("oldest context should have been dropped first")
	}
	if !strings.Contains(run.HumanContext, chunk) {
		t.Fatal("latest context should be kept")
	}
}

func TestComposeHumanFeedbackKeepsLongChineseContextWholeAndBounded(t *testing.T) {
	context := strings.Repeat("校验失败", 3000) // 36,000 bytes
	note := composeHumanFeedback("验证未通过\n\n人工补充上下文：\n"+context, context)
	if !utf8.ValidString(note) {
		t.Fatal("composed feedback is not valid UTF-8")
	}
	marker := "\n\n人工补充上下文：\n"
	idx := strings.Index(note, marker)
	if idx < 0 {
		t.Fatalf("feedback lost context marker: %q", note[:min(len(note), 80)])
	}
	if body := note[idx+len(marker):]; len(body) > maxHumanContextBytes {
		t.Fatalf("context body = %d bytes, want <= %d", len(body), maxHumanContextBytes)
	}
	if strings.Count(note, "人工补充上下文：") != 1 {
		t.Fatalf("feedback repeats the folded context: %d occurrences", strings.Count(note, "人工补充上下文："))
	}
}

func TestRejectEventStaysBoundedForLongChineseContext(t *testing.T) {
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	wf := domain.WorkflowDefinition{
		ID: "utf8-reject-wf", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "fix", Type: "agent", AgentID: "developer"},
			{ID: "gate", Type: "approval", RejectTo: "fix", MaxReworks: 2},
		},
		Edges: []domain.WorkflowEdge{{Source: "fix", Target: "gate"}},
	}
	run := domain.Run{
		ID: "utf8-reject-run", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "waiting",
		Nodes: map[string]*domain.NodeRun{
			"fix":  {NodeID: "fix", Status: "succeeded", Attempt: 1},
			"gate": {NodeID: "gate", Status: "waiting_approval", Attempt: 1},
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	context := strings.Repeat("校验失败", 5000) // 60,000 bytes
	if err := e.Reject(run.ID, domain.RejectRequest{
		NodeID: "gate", TargetID: "fix",
		Reason:  "验证未通过\n\n人工补充上下文：\n" + context,
		Context: context,
	}); err != nil {
		t.Fatalf("reject with long Chinese context: %v", err)
	}
	got, _ := s.Run(run.ID)
	var event string
	for _, ev := range got.Events {
		if ev.Type == "gate.rejected" {
			event = ev.Message
		}
	}
	if event == "" || !utf8.ValidString(event) || len(event) > maxHumanContextBytes {
		t.Fatalf("gate.rejected message: %d bytes, valid=%v", len(event), utf8.ValidString(event))
	}
	if !strings.Contains(event, "人工补充上下文：") {
		t.Fatal("gate.rejected message lost the human context marker")
	}
	if !utf8.ValidString(got.HumanContext) || len(got.HumanContext) > maxRunHumanContextBytes {
		t.Fatalf("human context: %d bytes, valid=%v", len(got.HumanContext), utf8.ValidString(got.HumanContext))
	}
	if !utf8.ValidString(got.Nodes["fix"].Feedback) {
		t.Fatal("node feedback is not valid UTF-8")
	}
}
