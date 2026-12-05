---
name: humanizer-vi
description: >-
  Bản Việt hóa chuẩn 100% từ SkillHub @user_ab5ae6ee/unclecheng-reduce-ai-perception-v2
  (1.58M lượt tải, 843 yêu thích, 4.6/5.0). Kích hoạt khi viết bài, biên tập,
  nhuận sắc blog, tài liệu, bài mạng xã hội hoặc copy bán hàng để khử hoàn toàn
  "mùi AI" mà vẫn giữ trọn độ sắc nét và chính xác kỹ thuật.
---

# Khử "Mùi AI" Chuẩn Biên Tập (Humanizer — Việt hóa từ `reduce-ai-perception-v2`)

Loại bỏ các mẫu văn bản máy móc đặc trưng của AI (cấu trúc đối xứng giả tạo, sự khách quan vô hồn, từ nối rập khuôn, câu kết hô khẩu hiệu) để văn bản đọc tự nhiên, sắc bén và có cá tính con người thật.

## 4 Nguyên Tắc Vàng Khi Biên Tập

### Nguyên tắc 1 — Sửa "Mùi", Không Chỉ Sửa Ngữ Pháp
Văn AI thường đúng ngữ pháp 100% nhưng vẫn khiến người đọc nhận ra ngay vì 6 bệnh kinh điển:
1. **Cấu trúc đối xứng quá mức:** Liên tục dùng cặp "Không chỉ A, mà còn B", "Không phải X, mà là Y" (tạo bù nhìn rơm giả).
2. **Đóng khung sáo rỗng:** Mở đầu bằng "Trong kỷ nguyên số ngày nay...", "Trong thế giới phát triển nhanh chóng..."; kết bằng "Tóm lại, bằng cách kết hợp..., chúng ta sẽ mở ra tương lai...".
3. **Từ nối cơ học dày đặc:** Lạm dụng "Hơn nữa", "Bên cạnh đó", "Ngoài ra", "Đáng chú ý là", "Điều quan trọng cần lưu ý là".
4. **Chồng chất danh từ trừu tượng:** Dùng "tối ưu hóa trải nghiệm toàn diện", "nâng tầm hệ sinh thái đột phá" thay cho động từ và chi tiết cụ thể.
5. **Liệt kê bao vây an toàn:** Lúc nào cũng chia đúng 3 ý hoặc 5 ý dài bằng nhau chằn chặn.
6. **Trung lập giả tạo:** Mọi nhận định đều rào trước đón sau khiến bài viết không có lập trường.

### Nguyên tắc 1.5 — Vượt Qua "Thung Lũng Kỳ Lạ Của Văn Bản" (Cảm giác kiệt sức)
AI luôn chọn những token an toàn nhất có xác suất cao nhất, tạo ra cảm giác đều đều gây mệt mỏi cho người đọc. Khử mùi AI là khôi phục **chi tiết cụ thể, nhịp câu dài-ngắn đan xen và quan điểm rõ ràng**.

### Nguyên tắc 1.6 — Tự Nhiên ≠ Lạm Dụng Tiếng Lóng Quá Đà
- Mặc định dùng tiếng Việt chuẩn, mạch lạc, gần gũi như người có chuyên môn trò chuyện trực tiếp.
- Tránh cố ép từ lóng mạng gượng gạo hoặc khẩu ngữ thái quá làm giảm uy tín nội dung.
- **Kiểm tra 4 tiêu chí** trước khi giữ khẩu ngữ/cá tính riêng của tác giả: (1) Nhất quán toàn bài, (2) Mang nghĩa thật thay vì đệm cho vui, (3) Đúng vai người nói, (4) Mật độ vừa phải. Nếu phân vân, giữ nguyên và đánh dấu `[Cần tác giả xác nhận]`.

### Nguyên tắc 1.7 — Tách Bạch Thái Độ Và Độ Chính Xác Kỹ Thuật
- **Cho phép dùng ẩn dụ:** Khi thể hiện thái độ, ví von trực quan cho người mới, hoặc kể chuyện dẫn nhập.
- **Cấm dùng ẩn dụ mơ hồ:** Khi giải thích cơ chế kỹ thuật, tham số, kiến trúc, API hoặc số liệu — bắt buộc gọi đúng thuật ngữ, đúng cơ chế và nêu rõ sự khác biệt cụ thể.

## Quy Trình Chỉnh Sửa 3 Vòng
1. **Vòng 1 (Cắt mỡ):** Xóa bỏ 100% câu mở đầu thừa, câu kết tổng kết lặp lại và từ nối vô nghĩa.
2. **Vòng 2 (Cụ thể hóa):** Thay mọi tính từ thổi phồng ("đột phá", "mạnh mẽ", "vượt trội") bằng số liệu, ví dụ thực tế hoặc hành động đo được.
3. **Vòng 3 (Đọc thành tiếng):** Đảo nhịp độ câu (kết hợp câu ngắn 6–10 từ để tạo điểm nhấn với câu giải thích rõ ràng) để đoạn văn có hơi thở tự nhiên.

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Thư mục `references/` (**3 tệp gốc giữ nguyên 100%**)
- Tệp gốc: [_meta.json](./_meta.json)
