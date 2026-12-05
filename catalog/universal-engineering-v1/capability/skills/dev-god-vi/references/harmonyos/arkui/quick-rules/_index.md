# Chỉ mục quy tắc mã hóa ArkUI

Các quy tắc này được đọc theo từng tác vụ, không yêu cầu quét toàn bộ bảng sau mỗi lần chỉnh sửa. Các giới hạn cú pháp áp dụng cho chế độ biên dịch ArkTS tương ứng; việc đánh giá di chuyển cần xem xét phiên bản dự án và chẩn đoán thực tế.

| Tệp | Khi nào cần đọc |
|---|---|
| [00-arkts-syntax](00-arkts-syntax.md) | Chuyển đổi TS sang ArkTS, kiểu đối tượng, an toàn null, lỗi cấp ngôn ngữ |
| [01-import](01-import.md) | Nhập API, Kit, thành phần toàn cục, không tìm thấy ký hiệu |
| [02-uicontext](02-uicontext.md) | Đa cửa sổ, callback bất đồng bộ, ngữ cảnh UI và giao diện toàn cục |
| [03-component](03-component.md) | struct, xung đột đặt tên, vòng đời, thành phần tùy chỉnh |
| [04-build](04-build.md) | Mô tả UI khai báo, nút gốc, sửa đổi trạng thái khi kết xuất |
| [05-state](05-state.md) | V1/V2, trạng thái không làm mới, Builder, giao tiếp liên thành phần |
| [06-rendering](06-rendering.md) | ForEach, LazyForEach, Repeat, key ổn định |
| [07-attribute-params](07-attribute-params.md) | Trường khởi tạo, kiểu callback, API dễ nhầm lẫn |
| [08-navigation](08-navigation.md) | Router/Navigation, bảng định tuyến, tham số, ngăn xếp quay lại |
| [09-dialog](09-dialog.md) | AlertDialog, ActionSheet, Sheet, bộ điều khiển |
| [10-style](10-style.md) | Extend, Styles, stateStyles, hoạt ảnh, giao diện chủ đề |
| [11-extension](11-extension.md) | Modifier, nút, cử chỉ, kéo thả |
| [12-layout](12-layout.md) | Thành phần con của vùng chứa, cuộn lồng nhau, đo lường |
| [13-performance](13-performance.md) | Chi phí cập nhật, tái sử dụng, rò rỉ, khả năng hiển thị |
| [14-deprecated](14-deprecated.md) | Di chuyển phiên bản và cảnh báo ngừng hỗ trợ |

Xác nhận phiên bản mục tiêu trước khi thay đổi; kiểm tra chẩn đoán biên dịch tương ứng và luồng người dùng sau khi thay đổi. Các quy tắc này không phải là danh sách kiểm tra di chuyển toàn dự án một lần.
