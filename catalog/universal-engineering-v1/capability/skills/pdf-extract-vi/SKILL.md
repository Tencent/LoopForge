---
name: pdf-extract-vi
description: >-
  Trích xuất dữ liệu có cấu trúc, bảng biểu và văn bản sạch từ tài liệu PDF (SkillHub 130.8K lượt tải). Kích hoạt khi cần bóc tách hoặc chuyển đổi nội dung PDF.
---


# Trích xuất PDF

Trích xuất văn bản từ tệp PDF để xử lý bằng LLM. Sử dụng `pdftotext` từ gói poppler-utils để chuyển đổi tài liệu PDF thành văn bản thuần túy.

## Lệnh

```bash
# Extract all text from a PDF
pdf-extract "document.pdf"

# Extract text from specific pages
pdf-extract "document.pdf" --pages 1-5
```

## Cài đặt

```bash
sudo dnf install poppler-utils
```

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Tệp gốc: [_meta.json](./_meta.json)
