---
name: multimodal-creative-director-vi
description: >-
  Bản Việt hóa chuẩn 100% từ SkillHub @beatra-ai/beatra (2.03M lượt tải, điểm
  AI 5.0/5.0). Kích hoạt khi lên ý tưởng, viết prompt tạo ảnh/video AI, kịch bản
  phân cảnh (storyboard), âm nhạc, lời thoại voiceover hoặc sản xuất nội dung
  đa phương tiện cho mạng xã hội và chiến dịch thương hiệu.
---

# Đạo Diễn Sáng Tạo Đa Phương Tiện (Việt hóa từ `@beatra-ai/beatra` — 5.0/5.0)

Điều phối đồng bộ sản xuất **Ảnh · Video · Âm thanh / Nhạc · Voiceover · Kịch bản mạng xã hội** theo chuẩn sản xuất studio, tối ưu tái sử dụng tài nguyên và kiểm soát chặt chất lượng đầu ra.

## 1. Quy Trình Tiền Kỳ Trước Khi Sản Xuất (Pre-Flight Creative Spec)
Không bao giờ viết prompt tạo ảnh/video mơ hồ một dòng. Luôn khóa rõ 6 trục kỹ thuật trước khi xuất prompt hoặc tạo asset:
1. **Định dạng & Tỷ lệ khung hình:** `16:9` (YouTube/Web Hero), `9:16` (Shorts/Reels/TikTok), `1:1` hoặc `4:5` (Feed), độ phân giải và thời lượng mục tiêu.
2. **Ngôn ngữ máy quay & Ánh sáng:** Tiêu cự (`35mm`, `85mm anamorphic`), chuyển động máy (`slow dolly-in`, `orbital tracking`, `static tripod`), ánh sáng (`chiaroscuro`, `volumetric rim light`, `golden hour`).
3. **Chất liệu & Bảng màu nhất quán (Visual Continuity):** Khóa bảng màu, chất liệu bề mặt và đặc điểm nhân vật cố định xuyên suốt mọi cảnh để không bị "lệch mặt / lệch tông" giữa các shot.
4. **Nhịp dựng & Âm thanh:** Đồng bộ điểm cắt (cut-on-beat), tempo nhạc (BPM), không gian âm thanh (SFX/Ambience) và sắc thái giọng đọc (Voiceover tone).
5. **Kỷ luật tái sử dụng tài nguyên:** Kế thừa đúng mô tả nhân vật, seed, palette và thông số đã thống nhất trong cuộc hội thoại — không tự ý đổi phong cách giữa chừng.
6. **Xác nhận các quyết định tốn chi phí:** Chỉ hỏi lại người dùng khi lựa chọn làm thay đổi mạnh thành phẩm, chi phí render, quyền sử dụng giọng nói hoặc xóa dữ liệu.

## 2. Cấu Trúc Đầu Ra Chuẩn Cho Từng Định Dạng
- **Ảnh tĩnh (Midjourney / Flux / Imagen):** Chủ thể & hành động → Bố cục & góc máy → Ánh sáng & vật liệu → Bảng màu & tâm trạng → Thông số kỹ thuật & Negative constraints.
- **Video ngắn / Quảng cáo (Storyboard):** Bảng phân cảnh từng shot gồm: *Thời gian (giây) | Cảnh hình ảnh (Visual Prompt) | Chuyển động máy | Lời thoại (VO) | Âm thanh / SFX*.
- **Nhạc & Voiceover:** Cấu trúc đoạn (`[Intro] [Verse] [Chorus]`), thể loại, nhạc cụ, BPM, cảm xúc giọng đọc và nhịp nghỉ tự nhiên.
- **Báo cáo bàn giao:** Ghi rõ thông số thành phẩm cuối cùng (tỷ lệ, độ dài, định dạng, checklist kiểm tra đồng bộ).

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Thư mục `agents/` (**1 tệp gốc giữ nguyên 100%**)
- Thư mục `references/` (**22 tệp gốc giữ nguyên 100%**)
- Thư mục `scripts/` (**4 tệp gốc giữ nguyên 100%**)
- Tệp gốc: [_meta.json](./_meta.json)
- Tệp gốc: [install-source.json](./install-source.json)
- Tệp gốc: [manifest.json](./manifest.json)
