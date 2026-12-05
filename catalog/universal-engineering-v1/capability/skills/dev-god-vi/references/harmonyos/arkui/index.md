# Kho tri thức tra cứu theo nhu cầu ArkTS / ArkUI

Nguồn từ bộ thẻ API và quy tắc mã hóa của `hmos-arkui-develop-skill` phiên bản mới do người dùng cung cấp; lần này đã hiệu chỉnh một phần xung đột theo tính tương thích của dự án và khai báo kiểu API 24 cục bộ. Đây là tài liệu tham khảo của dev-god, không phải một điểm vào Skill độc lập khác và cũng không yêu cầu thêm CLI.

Trước tiên hãy xác nhận `compileSdkVersion`, `compatibleSdkVersion`, phiên bản ArkTS, mô hình Stage/FA, cách quản lý trạng thái và cách điều hướng của dự án. **Giữ nguyên kiến trúc mà dự án đang sử dụng và còn tương thích**; sửa một trang không yêu cầu phải chuyển đổi toàn bộ dự án sang V2, Navigation hoặc `@kit`.

- Tra cứu tham số hàm tạo, thuộc tính component, sự kiện, enum, tên tài nguyên: xem [Chỉ mục API](quick-apis/_index.md) trước, sau đó đọc thẻ liên quan theo tên component.
- Viết trạng thái, danh sách, điều hướng, hộp thoại hoặc xử lý lỗi biên dịch: xem [Chỉ mục quy tắc](quick-rules/_index.md), chỉ đọc chủ đề phù hợp.
- Thẻ API chỉ là manh mối định vị, là bản tóm tắt có lược bỏ các nạp chồng (overload); không phải tệp `.d.ts` đầy đủ để sao chép nguyên văn. Chữ ký chính xác, phiên bản khả dụng và năng lực thiết bị của các lời gọi mới thêm phải được đối chiếu với **khai báo SDK của dự án đích và tài liệu chính thức của phiên bản tương ứng**. Các khai báo như `unknown` trong mã nguồn `.d.ts` không có nghĩa là tệp `.ets` của ứng dụng có thể sao chép nguyên kiểu này.
- Đợt hiệu chỉnh này bao phủ các xung đột thực chất đã phát hiện, chưa biên dịch kiểm chứng từng thẻ và từng tên tài nguyên một. Ưu tiên tái sử dụng các lời gọi đã vượt qua kiểm tra trong dự án hiện tại, và nghiệm thu bằng bằng chứng build/chạy liên quan đến lần sửa đổi này.

| Tác vụ hiện tại | API | Quy tắc |
|---|---|---|
| Chuyển TS sang ArkTS, lỗi kiểu hoặc lỗi import | Tra API theo thông báo lỗi | [Cú pháp](quick-rules/00-arkts-syntax.md), [Import](quick-rules/01-import.md) |
| Text / Button / Image / điều khiển nhập liệu | [Component cơ bản](quick-apis/02-basic-components.md) | [Tham số thuộc tính](quick-rules/07-attribute-params.md), [Ngữ cảnh UI](quick-rules/02-uicontext.md) |
| List / Grid / Scroll / Tabs | [Bố cục](quick-apis/01-layout.md), [Kết xuất](quick-apis/13-rendering.md) | [Bố cục](quick-rules/12-layout.md), [Kết xuất](quick-rules/06-rendering.md) |
| Cập nhật trạng thái, Builder, giao tiếp cha-con | [API trạng thái](quick-apis/08-state-decorators.md) | [Trạng thái và dùng lẫn](quick-rules/05-state.md) |
| Điều hướng trang, quay lại, tham số định tuyến | [Điều hướng](quick-apis/12-navigation.md) | [Quy tắc điều hướng](quick-rules/08-navigation.md) |
| Hộp thoại, Sheet, menu | [Hộp thoại](quick-apis/11-dialog-menu.md) | [Quy tắc hộp thoại](quick-rules/09-dialog.md) |
| Hoạt ảnh, kiểu dáng, cử chỉ | [Hoạt ảnh](quick-apis/09-animation.md), [Cử chỉ](quick-apis/10-gesture.md) | [Kiểu dáng](quick-rules/10-style.md), [Mở rộng](quick-rules/11-extension.md) |
| Giật lag, tái sử dụng danh sách, khả năng hiển thị | Tra API theo component | [Hiệu năng](quick-rules/13-performance.md) |

Tài liệu tham khảo gốc không ghi chú giấy phép độc lập hay tên tác giả; giữ nguyên tên Skill và manh mối nguồn gốc của tài liệu, không tuyên bố các tài liệu này áp dụng giấy phép MIT hoặc giấy phép khác. Bản chụp gốc (snapshot) và bảng ánh xạ nguồn theo từng tệp được lưu giữ trong hồ sơ bảo trì của workspace.
