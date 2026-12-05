---
name: ppt-architect-vi
description: >-
  Bản Việt hóa chuẩn 100% từ SkillHub @user_3b34947d/ppt-generator-skill
  (1.2M lượt tải, 401 yêu thích). Kích hoạt khi cần lập dàn ý, thiết kế cấu trúc,
  làm giàu dữ liệu và xây dựng slide thuyết trình / Pitch Deck / báo cáo điều hành
  chuyên nghiệp (PowerPoint, Reveal.js, Slidev hoặc HTML Deck).
---

# Kiến Trúc Sư Slide Thuyết Trình Giàu Dữ Liệu (Việt hóa từ `ppt-generator-skill`)

Thiết kế bài thuyết trình chặt chẽ về lập luận, giàu bằng chứng thực tế và thẩm mỹ cao — không xuất ra các slide gạch đầu dòng rỗng tuếch.

## Quy Trình 3 Bước Bắt Buộc

### Bước 1 — Chốt Tham Số Đầu Vào
Xác định nhanh 6 yếu tố (nếu người dùng không nêu, chọn mặc định hợp lý và báo rõ):
1. **Chủ đề cốt lõi** (bắt buộc).
2. **Ngành nghề / Bối cảnh** (tự nhận diện: công nghệ, tài chính, giáo dục, y tế, bán lẻ, sáng tạo).
3. **Số lượng slide** (mặc định: 10–12 slide).
4. **Mục đích sử dụng** (mặc định: thuyết trình điều hành / Pitch Deck / báo cáo nội bộ).
5. **Phong cách thị giác** (mặc định: Tối giản sang trọng / Công nghệ hiện đại).
6. **Ngôn ngữ trình bày**.

### Bước 2 — Làm Giàu Nội Dung Bằng Dữ Liệu Thật
- Nếu đầu vào của người dùng ngắn gọn: chủ động tìm kiếm số liệu ngành uy tín (Gartner, IDC, McKinsey, báo cáo thị trường 6–12 tháng gần nhất), case study thật và thuật ngữ chuyên ngành chính xác.
- **Tiêu chuẩn mật độ thông tin mỗi slide nội dung:**
  - Tiêu đề slide phải là **1 kết luận hành động (Action Title)**, không phải tiêu đề chung chung (vd: dùng *"Tối ưu cache giảm 42% chi phí GPU"* thay vì *"Hiệu năng hệ thống"*).
  - 3–5 ý chính có số liệu hoặc lập luận đỡ lưng; mỗi ý gồm 2–3 câu giải thích súc tích (khoảng 80–150 từ tiếng Việt / slide nội dung, đủ sâu để hiểu ngay nhưng không biến thành văn bản Word).

### Bước 3 — Chọn Hệ Màu Chuẩn & Thiết Kế Từng Slide
Áp dụng bảng màu thống nhất theo lĩnh vực:
- **Doanh nghiệp / Tài chính (`Midnight Executive`):** Nền `#1E2761`, nhấn `#D4AF37`, chữ sáng `#F8FAFC`.
- **Công nghệ / AI (`Tech Deep Space`):** Nền `#0D1117`, nhấn `#22D3EE` & `#F59E0B`, chữ `#F4F2EC`.
- **Sáng tạo / Tăng trưởng (`Coral Energy`):** Nền `#FFFDF9`, nhấn `#F96167`, chữ `#111827`.
- **Xanh bền vững / Y tế (`Fresh Emerald`):** Nền `#06281E`, nhấn `#34D399`, chữ `#ECFDF5`.

Với mỗi slide, luôn chỉ rõ: **(1) Action Title**, **(2) Bố cục trực quan** (2 cột / So sánh / Biểu đồ / Timeline / Số liệu lớn), **(3) Nội dung chi tiết**, và **(4) Ghi chú diễn giả (Speaker Notes)** để người thuyết trình nói tự nhiên.

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Thư mục `references/` (**12 tệp gốc giữ nguyên 100%**)
- Thư mục `scripts/` (**5 tệp gốc giữ nguyên 100%**)
