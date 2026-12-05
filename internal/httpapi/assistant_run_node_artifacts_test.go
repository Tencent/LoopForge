package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func nodeHistoryRun() domain.Run {
	wf := domain.WorkflowDefinition{ID: "wf", Name: "写方案 LOOP"}
	wf.Nodes = []domain.WorkflowNode{
		{ID: "write", Name: "写方案", Type: "agent", TaskPrompt: "输出 docs/plan.md 和 docs/risk.md"},
		{ID: "approve", Name: "审批", Type: "approval"},
	}
	wf.Edges = []domain.WorkflowEdge{{Source: "write", Target: "approve"}}
	node := &domain.NodeRun{NodeID: "write", Status: "succeeded", Attempt: 2, Output: "方案已写好", StartedAt: time.Now(), FinishedAt: time.Now()}
	return domain.Run{
		ID: "run-1", WorkflowID: "wf", WorkflowSnapshot: wf, Status: "waiting_approval",
		Input: "写一份上线方案",
		Nodes: map[string]*domain.NodeRun{"write": node, "approve": {NodeID: "approve", Status: "waiting_approval", Attempt: 1}},
		Artifacts: []domain.Artifact{
			{ID: "art-plan-2", NodeID: "write", Attempt: 2, Path: "docs/plan.md", Name: "plan.md", MediaType: "text/markdown", Content: "# 方案\n第一步：备份数据库。\n"},
			{ID: "art-risk-2", NodeID: "write", Attempt: 2, Path: "docs/risk.md", Name: "risk.md", MediaType: "text/markdown", Content: strings.Repeat("风险", 900)},
			{ID: "art-plan-1", NodeID: "write", Attempt: 1, Path: "docs/plan.md", Name: "plan.md", MediaType: "text/markdown", Content: "# 旧方案\n第一步：先上线。"},
			{ID: "art-note", NodeID: "approve", Attempt: 1, Path: "result.md", Name: "result.md", Content: "审批记录"},
		},
		UpdatedAt: time.Now(),
	}
}

func decodeNodeHistory(t *testing.T, run domain.Run, index int) []domain.AssistantMessage {
	t.Helper()
	history := runNodeConversationHistory(run, index, run.Nodes[run.WorkflowSnapshot.Nodes[index].ID])
	if len(history) != 2 || history[1].Role != "assistant" {
		t.Fatalf("history = %+v", history)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(history[1].Content), &payload); err != nil {
		t.Fatal(err)
	}
	return []domain.AssistantMessage{history[0], {Role: "assistant", Content: payload["message"]}}
}

func TestRunNodeHistoryNamesThisAttemptArtifacts(t *testing.T) {
	reply := decodeNodeHistory(t, nodeHistoryRun(), 0)[1].Content
	for _, want := range []string{"docs/plan.md（artifactId: art-plan-2）", "docs/risk.md（artifactId: art-risk-2）", "第 2 次执行的这个节点", "runs_artifact_get"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("missing %q in:\n%s", want, reply)
		}
	}
	// Another attempt's file with the same path must not lend its ID or content.
	if strings.Contains(reply, "art-plan-1") || strings.Contains(reply, "先上线") {
		t.Fatalf("earlier attempt leaked:\n%s", reply)
	}
	if strings.Contains(reply, "art-note") {
		t.Fatalf("other node's artifact leaked:\n%s", reply)
	}
	// Small text deliverables are inlined so the answer need not guess a path.
	if !strings.Contains(reply, "第一步：备份数据库。") {
		t.Fatalf("small artifact content missing:\n%s", reply)
	}
}

func TestRunNodeHistoryPreviewStaysBounded(t *testing.T) {
	reply := decodeNodeHistory(t, nodeHistoryRun(), 0)[1].Content
	risk := reply[strings.Index(reply, "art-risk-2"):]
	if n := strings.Count(risk, "风险"); n > nodeArtifactPreviewRunes {
		t.Fatalf("preview not truncated: %d runes", n)
	}
	big := domain.Artifact{ID: "a-big", Path: "docs/big.md", MediaType: "text/markdown", Content: strings.Repeat("x", nodeArtifactPreviewBytes+1)}
	if preview := nodeArtifactPreview(big); preview != "" {
		t.Fatalf("large file must not be inlined: %d bytes", len(preview))
	}
	image := domain.Artifact{ID: "a-img", Path: "docs/shot.png", MediaType: "image/png", Content: "png"}
	if preview := nodeArtifactPreview(image); preview != "" {
		t.Fatalf("binary must not be inlined: %q", preview)
	}
	if line := nodeArtifactLine(domain.Artifact{ID: "a-empty", Path: "docs/plan.md"}); strings.Contains(line, "```") {
		t.Fatalf("empty content must not open a fence: %q", line)
	}
}

func TestAssistantRunDetailListsArtifactIDs(t *testing.T) {
	run := nodeHistoryRun()
	raw, _ := json.Marshal(run)
	var view assistantRunView
	if err := json.Unmarshal((&assistantHandlers{}).assistantRunResult("runs_get", raw), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Artifacts) != 4 {
		t.Fatalf("artifacts = %+v", view.Artifacts)
	}
	first := view.Artifacts[0]
	if first.ID != "art-plan-2" || first.NodeID != "write" || first.Attempt != 2 || first.Path != "docs/plan.md" {
		t.Fatalf("first artifact = %+v", first)
	}
	if !strings.Contains(view.Note, "runs_artifact_get") {
		t.Fatalf("note must point at runs_artifact_get: %q", view.Note)
	}
	if strings.Contains(string(raw), "第一步：备份数据库。") == false {
		t.Fatal("fixture lost content")
	}
	detail, _ := json.Marshal(view)
	if strings.Contains(string(detail), "第一步：备份数据库。") {
		t.Fatal("runs_get must not inline artifact content")
	}
}
