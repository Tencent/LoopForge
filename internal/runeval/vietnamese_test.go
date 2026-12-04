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

func TestBuildVietnamesePromptKeepsFactsAndCustomDimensions(t *testing.T) {
	policy := domain.DefaultRunEvalPolicy()
	policy.Threshold = 83
	policy.Dimensions[1].Name = "审批等待时间" // User-owned dimension label.
	policy.Dimensions[2].Question = "自定义问题: công cụ tạo file nào?"
	policy.Dimensions = append(policy.Dimensions, domain.RunEvalDimension{
		ID: "handoff", Name: "复核 riêng", Question: "Có cần xác nhận bằng tay?", Weight: 5,
	})
	before := slices.Clone(policy.Dimensions)
	facts := domain.RunEvalFacts{
		RunID: "run-vi-17", WorkflowID: "release-loop", WorkflowName: "发布任务 · Hướng dẫn gốc",
		Status: "failed", Input: "请保留 \"error code\" 原样。 Dữ liệu người dùng",
		Nodes:  []domain.RunEvalNodeFact{{NodeID: "approve", Name: "人工验收", Status: "failed"}},
		Digest: []domain.RunEvalDigestEvent{{Sequence: 4, NodeID: "approve", Message: "需要补充验收截图"}},
	}

	system, user := BuildPrompt(policy, facts, locale.Vietnamese)
	for _, want := range []string{
		"Viết nhận định, tóm tắt và đề xuất bằng tiếng Việt",
		"Chỉ trả về một đối tượng JSON",
		"Ngưỡng đạt là 83",
		"điểm từ 0 đến 100",
		"nodeId", "targetId", "ruleId", "message", "evidence",
		"target=workflow", "action=update_node", "set chỉ chứa maxAttempts, maxReworks, onFailure, retryStrategy",
		"target=agent", "append_task_prompt", "upsert_gate", "remove_gate", "gate.id",
		"gate đầy đủ gồm id, name, mode, required", "stage", "commands", "executionScope",
		"- control (Luồng điều khiển, trọng số 25):",
		"- latency (审批等待时间, trọng số 20):",
		"- tools (Hiệu quả công cụ, trọng số 20): 自定义问题: công cụ tạo file nào?",
		"- handoff (复核 riêng, trọng số 5): Có cần xác nhận bằng tay?",
	} {
		if !strings.Contains(system, want) {
			t.Errorf("Vietnamese evaluation instructions missing %q", want)
		}
	}
	if !reflect.DeepEqual(policy.Dimensions, before) {
		t.Fatalf("prompt builder mutated stored custom dimensions: %+v", policy.Dimensions)
	}
	parts := strings.SplitN(system, "\n", 3)
	if len(parts) < 2 {
		t.Fatal("JSON result example is missing")
	}
	var example struct {
		Dimensions map[string]int `json:"dimensions"`
	}
	if err := json.Unmarshal([]byte(parts[1]), &example); err != nil {
		t.Fatalf("example must be JSON: %v", err)
	}
	if len(example.Dimensions) != len(policy.Dimensions) {
		t.Fatalf("example has %d dimensions, want %d", len(example.Dimensions), len(policy.Dimensions))
	}
	for _, dim := range policy.Dimensions {
		if _, exists := example.Dimensions[dim.ID]; !exists {
			t.Fatalf("example lost dimension ID %q", dim.ID)
		}
	}
	raw, ok := strings.CutPrefix(user, "Đánh giá lần chạy LOOP này. facts=")
	if !ok {
		t.Fatalf("Vietnamese request does not include facts payload: %q", user)
	}
	var actual domain.RunEvalFacts
	if err := json.Unmarshal([]byte(raw), &actual); err != nil {
		t.Fatalf("facts JSON changed or malformed: %v", err)
	}
	if !reflect.DeepEqual(actual, facts) {
		t.Fatalf("provider/user facts were altered during translation: %+v", actual)
	}
}

func TestVietnamesePromptLeavesEnglishAndChineseLegacyContractsUntouched(t *testing.T) {
	policy := domain.DefaultRunEvalPolicy()
	facts := domain.RunEvalFacts{RunID: "run-source", Input: "原始信息 nguyên văn"}
	zhSystem, zhUser := BuildPrompt(policy, facts, locale.Chinese)
	legacySystem, legacyUser := BuildPrompt(policy, facts)
	if zhSystem != legacySystem || zhUser != legacyUser {
		t.Fatal("adding Vietnamese changed the default Chinese integration contract")
	}
	if !strings.Contains(zhSystem, "你是 AgentFlow 的 LOOP Run 评测员") ||
		!strings.Contains(zhUser, facts.Input) {
		t.Fatal("Chinese instructions or raw facts changed")
	}
	enSystem, enUser := BuildPrompt(policy, facts, locale.English)
	if !strings.Contains(enSystem, "Write the findings, summary and recommendations in English") ||
		!strings.HasPrefix(enUser, "Evaluate this LOOP run. facts=") ||
		!strings.Contains(enUser, facts.Input) {
		t.Fatal("English evaluation format or original facts changed")
	}
	viSystem, viUser := BuildPrompt(policy, facts, locale.Vietnamese)
	if locale.ContainsHan(viSystem) ||
		strings.HasPrefix(viSystem, "You evaluate") ||
		!strings.Contains(viSystem, "bằng tiếng Việt") || !strings.Contains(viUser, facts.Input) {
		t.Fatalf("Vietnamese source instructions or user facts are wrong: %q / %q", viSystem, viUser)
	}
}
