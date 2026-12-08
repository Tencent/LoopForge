package runeval

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestBuildEnglishPromptLocalizesDefaultDimensionsAndKeepsRunFacts(t *testing.T) {
	policy := domain.DefaultRunEvalPolicy()
	policy.Threshold = 83
	controlQuestion := policy.Dimensions[0].Question
	policy.Dimensions[1].Name = "审批等待时间"
	policy.Dimensions[2].Question = "重复工具调用是否交付了可验证的文件？"
	policy.Dimensions = append(policy.Dimensions, domain.RunEvalDimension{
		ID: "handoff", Name: "交班复核", Weight: 5, Question: controlQuestion,
	})
	savedDimensions := slices.Clone(policy.Dimensions)
	facts := domain.RunEvalFacts{
		RunID:        "qa-run-17",
		WorkflowID:   "release-handoff",
		WorkflowName: "发布交接",
		Status:       "failed",
		Input:        "检查「审批门禁」\n请保留 \"error code\" 原样。",
		Nodes:        []domain.RunEvalNodeFact{{NodeID: "approve", Name: "人工验收", Status: "failed"}},
		Digest:       []domain.RunEvalDigestEvent{{Sequence: 4, NodeID: "approve", Message: "需要补充验收截图"}},
	}

	system, user := BuildPrompt(policy, facts, locale.English)
	for _, want := range []string{
		"Write the findings, summary and recommendations in English. Return a single JSON object",
		"The passing threshold is 83.",
		"- control (Control flow, weight 25): Did nodes loop or repeat rework?",
		"- latency (审批等待时间, weight 20): Did one node use most of the time?",
		"- tools (Tool efficiency, weight 20): 重复工具调用是否交付了可验证的文件？",
		"- handoff (交班复核, weight 5): " + controlQuestion,
	} {
		if !strings.Contains(system, want) {
			t.Errorf("English review instructions missing %q", want)
		}
	}
	if !reflect.DeepEqual(policy.Dimensions, savedDimensions) {
		t.Errorf("building the prompt changed the saved definitions: %+v", policy.Dimensions)
	}

	lines := strings.SplitN(system, "\n", 3)
	if len(lines) < 2 {
		t.Fatal("the English instructions did not include the result format")
	}
	var example struct {
		Dimensions map[string]int `json:"dimensions"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &example); err != nil {
		t.Fatal(err)
	}
	if len(example.Dimensions) != len(policy.Dimensions) {
		t.Errorf("result format dimensions = %v, want %d entries", example.Dimensions, len(policy.Dimensions))
	}
	for _, dim := range policy.Dimensions {
		if _, ok := example.Dimensions[dim.ID]; !ok {
			t.Errorf("result format is missing dimension %q", dim.ID)
		}
	}
	rawFacts, ok := strings.CutPrefix(user, "Evaluate this LOOP run. facts=")
	if !ok {
		t.Fatalf("English request did not include the expected facts payload: %q", user)
	}
	var sentFacts domain.RunEvalFacts
	if err := json.Unmarshal([]byte(rawFacts), &sentFacts); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sentFacts, facts) {
		t.Errorf("English request changed the run facts: %+v, want %+v", sentFacts, facts)
	}
}
