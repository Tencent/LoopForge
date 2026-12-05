# Hộp thoại, Menu và Sheet

Ưu tiên sử dụng điểm vào hộp thoại gắn với thực thể UI hiện tại; đối chiếu phiên bản API, loại cửa sổ và vòng đời đóng. Giữ nguyên cách dùng CustomDialogController hợp lệ của dự án, không coi nó là lỗi biên dịch chỉ vì "khuyến nghị API mới".

- Các trường nút của AlertDialog là `value`, action và các trường khác, không phải text; điền primaryButton/secondaryButton và mảng buttons tương ứng theo từng overload cụ thể.
- Danh sách mục của ActionSheet là sheets, tiêu đề mục là title; không sao chép máy móc buttons của AlertDialog.
- Chiều cao của Sheet sử dụng height/detents. SheetSize trong API 24 có MEDIUM, LARGE, FIT_CONTENT, không chỉ có hai giá trị enum; không có enum HALF dùng chung.
- `$$this.isShow` là cách thuận tiện để đồng bộ trạng thái đóng khi được hỗ trợ, **không phải mọi overload của bindSheet đều chỉ chấp nhận $$**. Khi quản lý thủ công, cần xử lý đúng việc ghi ngược trạng thái sau khi framework đóng, tránh tình trạng UI đã đóng nhưng model vẫn là true.
- Sau khi khai báo onWillDismiss để chặn thao tác đóng, hãy dựa vào lý do để quyết định cho phép và gọi dismiss cần thiết, không chặn vô điều kiện việc đóng bằng nút quay lại/lớp phủ nền/vuốt xuống.
- Với nhiều hộp thoại, cần kiểm chứng thứ tự xếp chồng, tiêu điểm (focus), phím quay lại và việc giải phóng tài nguyên sau khi đóng; không để các đăng ký (subscription)/bộ đếm thời gian (timer) còn sót lại trên nội dung đã đóng.
- Cách khởi tạo, update, dispose/close cho hộp thoại Builder tùy chỉnh hoặc ComponentContent phải tuân theo tài liệu của phiên bản tương ứng, không trộn lẫn hai mô hình sở hữu.

[API Hộp thoại](../quick-apis/11-dialog-menu.md) · [UIContext](02-uicontext.md)
