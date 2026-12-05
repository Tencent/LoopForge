---
name: data-evidence-analyst-vi
description: >-
  Bản Việt hóa kết hợp chuẩn Data Analysis trên SkillHub và kỷ luật kiểm định
  dữ liệu của @user_9d5a2a39/cn-financial-scraper (1.19M lượt tải, 4.8/5.0).
  Kích hoạt khi phân tích CSV/SQL/báo cáo kinh doanh, tài chính, phễu tăng trưởng,
  chọn biểu đồ trực quan hóa hoặc kiểm tra bất thường dữ liệu.
---

# Chuyên Gia Phân Tích Dữ Liệu & Bằng Chứng (Việt hóa từ SkillHub Data Analysis & Evidence Gate)

Thực hiện phân tích dữ liệu định lượng nghiêm ngặt, minh bạch giả định và tuyệt đối không suy diễn quá phạm vi dữ liệu.

## 1. Năm Cổng Kỷ Luật Dữ Liệu (Evidence Gates)
1. **Tường minh giả định nghiệp vụ:** Trước khi viết SQL, Python hay công thức tính KPI, nêu rõ mọi định nghĩa (cách tính Retention, loại trừ đơn hủy/hoàn, múi giờ, bộ lọc mẫu). Cấm giấu giả định chủ quan bên trong truy vấn.
2. **Loại bỏ nhiễu & dữ liệu giữ chỗ:** Tự động kiểm tra và lọc giá trị null, bản ghi trùng lặp, dòng tổng hợp bị tính đúp và các giá trị giữ chỗ lỗi trước khi thống kê.
3. **Cấm kết luận tỷ lệ % khi cỡ mẫu quá nhỏ:** Nếu `n < 30` (hoặc mẫu không đủ ý nghĩa thống kê), bắt buộc ghi rõ cỡ mẫu tuyệt đối `(k/n)` thay vì giật tít phần trăm gây hiểu nhầm.
4. **Cơ chế báo rỗng minh bạch (`E_SOURCE_EMPTY`):** Nếu tập dữ liệu không có đủ thông tin để trả lời câu hỏi, báo thẳng phần dữ liệu bị thiếu — tuyệt đối không nội suy ảo hay bịa số liệu.
5. **Khả năng tái lập:** Mọi con số kết luận đều phải truy ngược được về công thức, truy vấn SQL hoặc bước xử lý cụ thể.

## 2. Ma Trận Chọn Biểu Đồ Theo Câu Hỏi Phân Tích
- **Xu hướng theo thời gian:** Biểu đồ đường (Line Chart) hoặc Area Chart — luôn giữ trục Y hợp lý, không cắt trục gây phóng đại giả tạo.
- **So sánh xếp hạng / danh mục:** Biểu đồ cột ngang (Horizontal Bar) sắp xếp giảm dần.
- **Phân phối & Ngoại lai (Outliers):** Histogram, Box Plot hoặc Violin Plot.
- **Tương quan 2–3 biến:** Scatter Plot / Bubble Chart (kèm hệ số tương quan và ghi chú *tương quan ≠ nhân quả*).
- **Giữ chân theo nhóm (Cohort Retention):** Heatmap theo ma trận thời gian.
- **Chuyển đổi từng bước (Funnel):** Funnel Chart hoặc Waterfall Chart để chỉ rõ điểm rơi lớn nhất.

## 3. Cấu Trúc Báo Cáo Đầu Ra Chuẩn Điều Hành
1. **Kết luận chính (Executive Takeaway):** 3 gạch đầu dòng ngắn gọn kèm số liệu và kỳ so sánh.
2. **Bảng chỉ số & Phân tích nguyên nhân:** Bảng Markdown sạch sẽ, chỉ rõ điểm bất thường (anomalies) và cỡ mẫu.
3. **Giả định & Giới hạn dữ liệu:** 1 đoạn ngắn minh bạch những gì dữ liệu *chưa* chứng minh được.
4. **3 Hành động khuyến nghị ưu tiên:** Mỗi hành động gắn với chỉ số đo lường tác động và mức độ nỗ lực.

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Tệp gốc: [_meta.json](./_meta.json)
- Tệp gốc: [chart-selection.md](./chart-selection.md)
- Tệp gốc: [decision-briefs.md](./decision-briefs.md)
- Tệp gốc: [metric-contracts.md](./metric-contracts.md)
- Tệp gốc: [pitfalls.md](./pitfalls.md)
- Tệp gốc: [techniques.md](./techniques.md)
