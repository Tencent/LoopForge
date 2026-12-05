# Kiểu dáng, Chủ đề và Hoạt ảnh

- `@Extend` định nghĩa phần mở rộng kiểu dáng component, `@Styles` trích xuất kiểu dáng dùng chung; tham số, cách export và vị trí đặt của chúng tuân theo quy tắc của trình biên dịch UI. Không áp dụng máy móc quy tắc kiểu trả về tường minh của hàm thông thường vào cú pháp mở rộng.
- Kiểu dáng đa thái sử dụng phương thức thuộc tính `.stateStyles(...)`, không tồn tại cú pháp decorator `@StateStyles` dùng chung.
- Phạm vi hỗ trợ của stateStyles phụ thuộc vào trạng thái component; không thể dùng trực tiếp thuộc tính riêng của component thông thường làm thuộc tính kiểu dáng dùng chung.
- Chế độ tối và thu phóng phông chữ sử dụng hệ thống tài nguyên/chủ đề, tránh gán cứng màu sắc và kích thước. Cấu hình môi trường mà node tùy chỉnh nắm giữ phải được cập nhật theo API.
- Closure của animateTo mô tả các thay đổi trạng thái có thể tạo hoạt ảnh; `.animation()` đặt sau thuộc tính cần tác động, phạm vi tác dụng được xác định theo thứ tự chuỗi gọi. Không thể khẳng định nó chắc chắn ảnh hưởng đến mọi thuộc tính trong chuỗi.
- `curves.*` là factory tạo đường cong, `Curve.*` là enum. springMotion và các hàm tương tự không gắn trên Curve.
- Ưu tiên kích hoạt hoạt ảnh khi component đã được mount và trạng thái còn hiệu lực; hoạt ảnh biến mất cần được kiểm chứng kết hợp với việc hủy node. Callback kết thúc hoạt ảnh không được đóng vai trò là điều kiện duy nhất để lưu dữ liệu xuống đĩa hoặc hoàn tất nghiệp vụ.
- Làm mờ, hoạt ảnh kích thước bố cục và vẽ ngoài màn hình có thể làm tăng chi phí hiệu năng. Khi chọn phương án thay thế phải giữ nguyên ngữ nghĩa thị giác và bố cục, đồng thời đánh giá dựa trên bằng chứng từ thiết bị đích, không bắt buộc chuyển toàn bộ hoạt ảnh kích thước sang scale.
- Giải phóng kịp thời Animator, node và các subscription; tham số lò xo, hỗ trợ keyframe và hành vi onFinish cần tra cứu riêng theo API đích.

[API Hoạt ảnh](../quick-apis/09-animation.md) · [Chủ đề](../quick-apis/15-theme-style.md)
