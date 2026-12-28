package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestQuestionNeedsAnswerNotApproval(t *testing.T) {
	e, s := newRecoveryEngine(t)
	e.executeRuns = false
	root := t.TempDir()
	write := func(body string) *domain.GateResult {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "question.json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		result, err := readGateResult(root, "question.json")
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	result := write(`{"decision":"human","reason":"unknown","actionRequired":"请选择","answerOptions":["预览","仅提交"]}`)
	n := &domain.NodeRun{NodeID: "choice", Attempt: 2, Status: "waiting_approval", Activity: "等待人工确认", GateResult: result}
	r := domain.Run{ID: "answer", WorkflowID: "ask", Status: "waiting", WorkflowSnapshot: domain.WorkflowDefinition{ID: "ask", Nodes: []domain.WorkflowNode{{ID: "choice", Type: "agent"}}}, Nodes: map[string]*domain.NodeRun{"choice": n}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if n.Question() != "请选择\n- 预览\n- 仅提交" {
		t.Fatalf("text fallback: %q", n.Question())
	}
	if err := e.Approve(r.ID, "choice", ""); err == nil {
		t.Fatal("approved a question without answering")
	}
	expected := NodeExpectation{NodeID: "choice", Status: "waiting_approval", Attempt: 2}
	for _, answer := range []string{"", "   \n", strings.Repeat("界", 3000)} {
		if err := e.Retry(r.ID, "choice", "manual", answer, expected); err == nil {
			t.Fatal("accepted an invalid answer")
		}
	}
	stale := expected
	stale.Attempt--
	if err := e.Retry(r.ID, "choice", "manual", "预览", stale); err == nil {
		t.Fatal("accepted stale attempt")
	}
	if err := e.Retry(r.ID, "choice", "", "预览\n0.2.18rc1", expected); err != nil {
		t.Fatal(err)
	}
	if err := e.Retry(r.ID, "choice", "", "重复提交", expected); err == nil {
		t.Fatal("accepted duplicate answer")
	}
	current, _ := s.Run(r.ID)
	node := current.Nodes["choice"]
	if node.AnswerCount != 1 || node.Status != "pending" || node.ReworkCount != 0 || current.HumanContext != "预览\n0.2.18rc1" || strings.Count(node.Feedback, "0.2.18rc1") != 1 {
		t.Fatalf("answer state: %+v", node)
	}
	if len(current.Events) == 0 || current.Events[len(current.Events)-1].Type != "node.answered" {
		t.Fatalf("events=%+v", current.Events)
	}
	if len(current.Telemetry) == 0 || current.Telemetry[len(current.Telemetry)-1].Name != "node.answered" {
		t.Fatalf("telemetry=%+v", current.Telemetry)
	}
	view, _ := s.RunView(r.ID)
	if view.Nodes["choice"].AnswerCount != 1 {
		t.Fatal("missing answer count in run detail")
	}
}

func TestReadGateResultRejectsInvalidAnswerOptions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "gate.json"), []byte(`{"decision":"human","reason":"question","actionRequired":"choose","answerOptions":["yes","yes"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readGateResult(root, "gate.json"); err == nil {
		t.Fatal("duplicate choice in direct gate result accepted")
	}
}
