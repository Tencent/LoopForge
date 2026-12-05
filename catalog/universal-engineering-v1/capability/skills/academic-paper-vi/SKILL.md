---
name: academic-paper-vi
description: >-
  Đọc sâu, tóm tắt chuẩn học thuật và trích xuất đóng góp/phương pháp/giới hạn từ bài báo khoa học (kèm mẫu SOP TypeScript).
---


# Kỹ năng Paper Summarize

Kỹ năng này cung cấp khả năng tóm tắt bài báo đạt chuẩn học thuật với việc lựa chọn Quy trình Vận hành Chuẩn (SOP) động dựa trên phân loại chủ đề bài báo.

## Khả năng

- **Lựa chọn SOP động**: Tự động chọn mẫu phân tích phù hợp dựa trên loại bài báo (phương pháp, bộ dữ liệu, đa phương thức, v.v.)
- **Phân tích chặt chẽ**: Tuân thủ tiêu chí phản biện của các hội nghị hàng đầu (NeurIPS/ICML/ICLR/ACL)
- **Đầu ra có cấu trúc**: Tạo bản tóm tắt toàn diện kèm phản biện phương pháp luận, đánh giá thực nghiệm, điểm mạnh/điểm yếu
- **Lưu trữ tệp cục bộ**: Lưu bản tóm tắt vào cấu trúc thư mục được tổ chức gọn gàng với quy tắc đặt tên chuẩn
- **Theo dõi Prompt**: Lưu lại nhật ký các prompt thực tế đã sử dụng để đảm bảo khả năng tái lập
- **Trọng tâm Bộ dữ liệu**: Chú trọng rõ ràng vào các bộ dữ liệu huấn luyện/đánh giá được sử dụng trong thực nghiệm

## Các loại bài báo được hỗ trợ

- `method`: Bài báo về thuật toán/kiến trúc
- `dataset`: Bài báo về bộ dữ liệu/chuẩn đánh giá
- `multimodal`: Bài báo về học liên phương thức
- `tech_report`: Bài báo công bố hệ thống/mô hình
- `application`: Bài báo về AI ứng dụng
- `survey`: Bài báo tổng quan/khảo sát
- `rl_alignment`: Bài báo về Học tăng cường/Căn chỉnh/An toàn (RL/Alignment/Safety)
- `speech_audio`: Bài báo về xử lý tiếng nói/âm thanh
- `benchmark`: Bài báo về đánh giá/chuẩn đối sánh
- `analysis`: Bài báo về phân tích thực nghiệm

## Cách sử dụng

### Yêu cầu đầu vào
- Tiêu đề bài báo, tác giả, tóm tắt (abstract)
- Phân loại chủ đề (một trong các loại được hỗ trợ)
- Ngữ cảnh nghiên cứu (từ khóa, chủ đề phụ)

### Định dạng đầu ra
- **Tệp cục bộ**: `{paper_title}.md` trong `research/{domain}/ai_summaries/`
- **Cấu trúc nội dung**:
  - Thông tin bài báo (tiêu đề, tác giả, hội nghị/tạp chí công bố, liên kết)
  - Tóm tắt đóng góp cốt lõi
  - Phản biện phương pháp luận (2000+ từ)
  - Đánh giá thực nghiệm (1000+ từ, tập trung vào bộ dữ liệu)
  - Điểm mạnh và điểm yếu
  - Các câu hỏi phản biện dành cho tác giả
  - Đánh giá mức độ ảnh hưởng

### Tiêu chuẩn chất lượng
- **Phản biện phương pháp luận**: 2000+ ký tự, phân tích kỹ thuật chuyên sâu bao gồm quy trình (pipeline), tính mới, nguyên lý toán học, các giả định, so sánh với công trình trước đó, chi phí tính toán và các chế độ lỗi
- **Đánh giá thực nghiệm**: 1000+ ký tự, đánh giá nghiêm ngặt với trọng tâm rõ ràng vào **các bộ dữ liệu dùng cho huấn luyện và kiểm thử**, tính chặt chẽ của quy trình thực nghiệm, sự công bằng của mô hình cơ sở (baseline), tính đầy đủ của nghiên cứu cắt bỏ (ablation) và ý nghĩa thống kê
- **Phân tích tổng thể**: 3000+ ký tự, góc nhìn phản biện
- **Độ chính xác kỹ thuật**: Thuật ngữ chuẩn xác, tên phương pháp cụ thể, chỉ số đo lường chính xác

## Tích hợp quy trình làm việc

Kỹ năng này tích hợp với quy trình nghiên cứu tổng thể:

1. **Tìm kiếm bài báo**: Hoạt động với kết quả tìm kiếm từ arXiv
2. **Lọc chất lượng**: Xử lý các bài báo vượt qua bước sàng lọc mức độ liên quan
3. **Xử lý hàng loạt**: Có thể được gọi lặp lại cho nhiều bài báo
4. **Tạo báo cáo**: Đầu ra được đưa vào báo cáo nghiên cứu cuối cùng

## Cấu hình

Các mẫu SOP được định nghĩa trong:
- `src/lib/agents/topic-sops.ts` (vị trí chính)
- `summarization_prompt.ts` (bản dự phòng/tham khảo)

Cả hai tệp đều chứa các định nghĩa SOP giống hệt nhau với yêu cầu định dạng đầu ra dùng chung.

## Ví dụ

```bash
# Summarize a method paper
paper_summarize --title "SongEcho: Cover Song Generation" --topic "method" --abstract "..." --authors "..."

# Summarize a dataset paper  
paper_summarize --title "MusicSem: Language-Audio Dataset" --topic "dataset" --abstract "..." --authors "..."
```

## Các tệp được tạo

- `research/{domain}/ai_summaries/{paper_title}.md`
- `research/{domain}/prompts/{paper_title}_prompt.txt`
- Cấu trúc thư mục được tự động tạo nếu chưa tồn tại

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Thư mục `templates/` (**1 tệp giữ nguyên cấu trúc gốc**)
- Tệp gốc: [README.md](./README.md)
- Tệp gốc: [USAGE_EXAMPLE.md](./USAGE_EXAMPLE.md)
- Tệp gốc: [_meta.json](./_meta.json)
