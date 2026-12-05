# Bảng Chấm Điểm Hậu Kiểm UI/UX (`audit-scorecard.md`)

Đánh giá nhanh sau mỗi đợt build (mục tiêu ≥ 9/10 tiêu chí đạt):
1. **First-Viewport Clarity:** Hiểu sản phẩm và thấy CTA chính trong 2 giây.
2. **Typography Distinction:** Phân biệt rõ Display / Body / Monospace.
3. **WCAG Contrast:** Văn bản chính đạt ≥ 4.5:1 trên nền kính & nền shader động.
4. **Zero Horizontal Scroll:** Không tràn ngang ở `375px`, `768px`, `1280px`, `1440px`.
5. **Keyboard Accessibility:** Đóng modal bằng `Escape`, hỗ trợ phím tắt `Ctrl+K`.
6. **Zero Dead Controls:** Mọi nút, lọc, tìm kiếm, copy, export đều chạy thật.
7. **Persistence:** Tải lại trang (`F5`) không mất dữ liệu đã lưu / tạo mới.
8. **WebGL Hygiene:** Resize mượt, chuyển cảnh không giật, không lỗi console.
9. **Bundle Split:** Tách chunk thư viện nặng (`three`, `framer-motion`), build 0 cảnh báo.
10. **Clean Diff:** Không `TODO`, không `console.log` thừa, strict TypeScript 0 lỗi.
