package runeval

import (
	"encoding/json"
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

// vietnamesePrompt localizes only platform-authored evaluation instructions.
// Dynamic dimension labels, questions, IDs and run facts remain user-owned.
func vietnamesePrompt(policy domain.RunEvalPolicy, facts domain.RunEvalFacts) (string, string) {
	var b strings.Builder
	b.WriteString("Bạn đánh giá một lần chạy LOOP của LoopForge dựa trên dữ liệu cấu trúc và bản tóm lược sự kiện thực thi. Viết nhận định, tóm tắt và đề xuất bằng tiếng Việt. Chỉ trả về một đối tượng JSON, không Markdown.\n")
	scores := make(map[string]int, len(policy.Dimensions))
	for _, dim := range policy.Dimensions {
		scores[dim.ID] = 0
	}
	example, _ := json.Marshal(map[string]any{
		"dimensions":      scores,
		"findings":        []domain.RunEvalFinding{{Severity: "warn", Dimension: "control"}},
		"summary":         "",
		"recommendations": []domain.RunEvalRecommendation{},
	})
	b.Write(example)
	fmt.Fprintf(&b, "\nNgưỡng đạt là %d. Chấm từng chiều bằng điểm từ 0 đến 100. Máy chủ tự tính tổng điểm theo trọng số.\n", policy.Threshold)
	b.WriteString(`Mỗi finding cần severity (chỉ info, warn hoặc error), dimension, nodeId, ruleId khi có, message và evidence trích dẫn thứ tự sự kiện trace (sequence) hoặc event cụ thể. Tóm tắt phải mở đầu bằng kết quả, rồi nêu vấn đề quan trọng nhất hoặc bước xử lý tiếp theo. recommendations có thể rỗng; mỗi đề xuất cần title dễ hiểu và rationale giải thích lý do.
Với đề xuất có thể thực thi, dùng targetId và nodeId thực tế từ facts, kèm đầy đủ nội dung thay đổi. Với workflow dùng target=workflow, action=update_node, nodeId và đối tượng set chỉ chứa maxAttempts, maxReworks, onFailure, retryStrategy khi cần cập nhật. Với vai trò dùng target=agent, action=append_task_prompt cùng toàn văn text, action=upsert_gate cùng gate đầy đủ gồm id, name, mode, required và các trường stage, commands, executionScope, onFailure khi áp dụng, hoặc action=remove_gate cùng gate.id. Không viết lại toàn bộ LOOP hay vai trò, không sửa cạnh hoặc xóa nút. Nếu chưa đủ căn cứ thực thi, chỉ nêu title, rationale và nodeId liên quan.
Các chiều đánh giá:
`)
	defaults := domain.DefaultRunEvalPolicy().Dimensions
	translations := [][2]string{
		{"Luồng điều khiển", "Nút có lặp lại hoặc phải làm lại nhiều lần không? Số lượt thử hay làm lại có vượt giới hạn cấu hình không?"},
		{"Thời gian và chờ đợi", "Có nút nào chiếm phần lớn thời gian? Thời gian thực tế có vượt xa thời gian thực thi do chờ hoặc xếp hàng không?"},
		{"Hiệu quả công cụ", "Công cụ có liên tục lỗi, đọc lặp cùng tài liệu mà không tiến triển, hoặc chạy mà không tạo kết quả không?"},
		{"Hiệu quả token", "Token có tập trung vào một nút, hoặc đầu vào lớn ít được dùng lại qua bộ nhớ đệm không?"},
		{"Khôi phục sau lỗi", "Lỗi hoặc bước kiểm tra có lặp lại mà không có thay đổi khắc phục hiệu quả không?"},
		{"Đầy đủ bàn giao", "Lần chạy đã thành công, có đủ kết quả và bằng chứng xác minh hoặc bàn giao như mong đợi không?"},
	}
	for _, dim := range policy.Dimensions {
		for i, def := range defaults {
			if dim.ID != def.ID {
				continue
			}
			if dim.Name == def.Name {
				dim.Name = translations[i][0]
			}
			if dim.Question == def.Question {
				dim.Question = translations[i][1]
			}
			break
		}
		fmt.Fprintf(&b, "- %s (%s, trọng số %d): %s\n", dim.ID, dim.Name, dim.Weight, dim.Question)
	}
	raw, _ := json.Marshal(facts)
	return b.String(), "Đánh giá lần chạy LOOP này. facts=" + string(raw)
}
