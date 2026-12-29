package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestChildFailureDetail(t *testing.T) {
	child := domain.Run{
		WorkflowSnapshot: domain.WorkflowDefinition{
			Nodes: []domain.WorkflowNode{
				{ID: "n1", Name: "Build"},
				{ID: "n2", Name: "Gate"},
			},
		},
		Nodes: map[string]*domain.NodeRun{
			"n1": {Status: "succeeded"},
			"n2": {Status: "failed", Error: "lint\n  failed:\t" + strings.Repeat("错", 450)},
		},
	}
	got := childFailureDetail(child, locale.Chinese)
	if !strings.Contains(got, "Gate") || !strings.Contains(got, "lint failed:") || !strings.HasSuffix(got, "...") {
		t.Fatalf("unexpected zh detail: %q", got)
	}
	if len([]rune(got)) > maxChildFailureErrorRunes+40 {
		t.Fatalf("detail not bounded: %d runes", len([]rune(got)))
	}

	gotEN := childFailureDetail(child, locale.English)
	if !strings.Contains(gotEN, `node "Gate" failed:`) {
		t.Fatalf("unexpected en detail: %q", gotEN)
	}

	empty := domain.Run{Nodes: map[string]*domain.NodeRun{"n1": {Status: "failed"}}}
	if got := childFailureDetail(empty, locale.Chinese); got != "" {
		t.Fatalf("expected empty detail, got %q", got)
	}
}
