# Di trú phiên bản và cảnh báo lỗi thời

“Có giao diện thay thế”, “không được khuyến nghị chính thức”, “được đánh dấu deprecated từ một API nào đó”, “SDK hiện tại không còn hỗ trợ” là các trạng thái khác nhau. Hãy xác nhận khai báo và phiên bản của ký hiệu cụ thể, không vô hiệu hóa hàng loạt cả nhóm giao diện.

| Cách dùng hiện có | Hướng đánh giá |
|---|---|
| Import `@ohos.*` | Nếu phiên bản mục tiêu và dự án hỗ trợ Kit, mã mới có thể chọn `@kit.*` tương ứng; lệnh import cũ không tự động mất hiệu lực |
| UI API toàn cục | Kịch bản đa thực thể/bất đồng bộ ưu tiên điểm vào thực thể UIContext; đối chiếu phiên bản tối thiểu của API thay thế |
| Router / pageTransition | Kiến trúc trang mới có thể đánh giá Navigation; trang hiện có tiếp tục bảo trì hoặc điều chỉnh theo kế hoạch di trú rõ ràng |
| CustomDialogController | Yêu cầu mới có thể đánh giá khả năng hộp thoại tùy chỉnh của PromptAction; không thay thế toàn bộ bộ điều khiển hiện có khi chưa kiểm chứng |
| Khởi tạo static V1 | Tránh phụ thuộc vào khối mã tĩnh của component không được thực thi, chỉ cần di dời vị trí khởi tạo, không bắt buộc chuyển sang V2 |
| Các enum lỗi thời như Swiper | Tra cứu @deprecated/@useinstead trong khai báo và sự khác biệt bố cục thực tế trước khi thay thế |

Quá trình di trú cần kiểm chứng ngưỡng tương thích API tối thiểu, đồng bộ trạng thái, ngăn xếp quay lại, vòng đời đóng và tương tác của trang gốc. Đối với các tác vụ không yêu cầu di trú, áp dụng sửa đổi cục bộ cần thiết để hoàn thành yêu cầu.

[Import](01-import.md) · [Ngữ cảnh](02-uicontext.md) · [Điều hướng](08-navigation.md)
