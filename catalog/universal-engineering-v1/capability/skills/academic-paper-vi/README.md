# Kỹ năng Tóm tắt Bài báo

Tóm tắt bài báo học thuật với khả năng lựa chọn SOP động dựa trên phân loại chủ đề bài báo.

## Cấu trúc thư mục

```
paper_summarize/
├── SKILL.md          # Skill definition and usage
├── README.md         # This file
├── scripts/          # Executable scripts (if any)
└── templates/        # SOP templates and prompt files
```

## Tích hợp

Kỹ năng này được thiết kế để hoạt động trong quy trình nghiên cứu tạo nhạc tổng thể:

1. **Đầu vào**: Các bài báo đã vượt qua bước lọc chất lượng
2. **Xử lý**: Áp dụng mẫu SOP phù hợp dựa trên phân loại chủ đề
3. **Đầu ra**: Lưu các bản tóm tắt chi tiết vào cấu trúc thư mục cục bộ có tổ chức
4. **Theo dõi**: Lưu giữ hồ sơ prompt để đảm bảo khả năng tái lập

## Sử dụng trong quy trình nghiên cứu

Khi xử lý các bài báo từ kết quả tìm kiếm arXiv:

```bash
# Example workflow integration
for paper in filtered_papers:
    topic = classify_paper(paper)  # method, dataset, multimodal, etc.
    summary = paper_summarize(
        title=paper.title,
        authors=paper.authors, 
        abstract=paper.abstract,
        topic=topic,
        domain="music_generation"
    )
    save_to_file(summary, f"research/music_generation/ai_summaries/{paper.title}.md")
```

## Đảm bảo chất lượng

- Mọi bản tóm tắt đều tuân thủ các tiêu chuẩn học thuật nghiêm ngặt
- Phần phê bình phương pháp luận được chú trọng đặc biệt (tối thiểu từ 1500 ký tự trở lên)
- Duy trì góc nhìn phản biện xuyên suốt (không chỉ thuật lại nội dung bài báo)
- Độ chính xác kỹ thuật cao với thuật ngữ chuẩn xác và các tham chiếu cụ thể
