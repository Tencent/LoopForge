# SyntaxError: Phân tích lúc runtime

Biên soạn lại từ tệp kiến thức cùng tên ở upstream; trước tiên hãy tuân thủ [Quy ước về bằng chứng và nguồn](index.md). Lỗi cú pháp từ trình biên dịch phải đi theo quy trình lỗi biên dịch; trang này xử lý lỗi phân tích lúc runtime trong log.

`Unexpected Text in JSON` / `Invalid Token` có thể đến từ việc phân tích JSON, hoặc cũng có thể từ bộ phân tích khác; trước hết hãy dùng call stack để xác nhận API và nguồn đầu vào.

1. **Bằng chứng**: Kiểm tra trạng thái phản hồi, Content-Type, cách đọc/giải mã, độ dài và đoạn trích cục bộ đã ẩn thông tin nhạy cảm, xác nhận xem có nhận phải trang lỗi HTML, giá trị rỗng, nội dung bị cắt cụt hoặc phân tích lặp lại hay không. Không xuất toàn bộ phản hồi nghiệp vụ hay token.
2. **Nguyên nhân ứng viên**: Sai định dạng ở upstream, đọc chưa trọn vẹn, sai encoding, giao thức không khớp với kỳ vọng của bên gọi. Phân tích thành công cũng không đồng nghĩa các trường của đối tượng thỏa mãn hợp đồng nghiệp vụ.
3. **Sửa tối thiểu**: Sửa lỗi tạo/lấy dữ liệu; bắt lỗi tại ranh giới phân tích và tạo ra trạng thái lỗi rõ ràng, sau khi phân tích thành công mới kiểm tra cấu trúc. Không dùng `eval`, regex để "vá JSON" hay giá trị mặc định là đối tượng rỗng để nuốt lỗi giao thức.
4. **Kiểm chứng lại**: Đầu vào hợp lệ, phản hồi rỗng, không phải JSON, bị cắt cụt/ký tự không hợp lệ, và JSON hợp lệ nhưng cấu trúc không khớp; xác nhận hành vi xử lý thất bại thực tế của trang và bên gọi.
