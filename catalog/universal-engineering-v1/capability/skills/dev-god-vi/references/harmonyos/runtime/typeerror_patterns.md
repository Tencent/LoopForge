# TypeError: Giá trị, Lời gọi và Ranh giới Đối tượng

Biên soạn lại từ tệp tri thức cùng tên ở thượng nguồn; hãy tuân thủ [Quy ước về bằng chứng và nguồn](index.md) trước.

| Manh mối | Giả thuyết và xác nhận | Khắc phục tối thiểu | Kiểm tra lại |
| --- | --- | --- | --- |
| `Cannot read property` / `null or undefined` | Đối tượng nhận thuộc tính không đúng như kỳ vọng; kiểm tra dữ liệu API, trạng thái khởi tạo, callback bất đồng bộ và truy cập sau khi hủy | Sửa nguồn giá trị/thứ tự thời gian trạng thái; dùng trạng thái rỗng tường minh cho giá trị rỗng hợp lệ, giữ nguyên lỗi khi thiếu dữ liệu bắt buộc | Tải ban đầu, phản hồi rỗng, thoát nhanh, yêu cầu chậm |
| `is not callable` | Giá trị không phải hàm, cách import sai, instance không khớp hoặc mất ràng buộc callback | Đối chiếu giá trị hàm và đối tượng nhận tại điểm gọi lỗi, sửa lại hợp đồng | Luồng gọi trực tiếp và luồng callback |
| `Receiver is not a JSObject` | Kiểu của đối tượng nhận không khớp; có thể liên quan đến ranh giới Native, không thể chỉ kết luận dựa vào chuỗi thông báo | Kiểm tra call stack ứng dụng/hỗn hợp và tham số tại ranh giới, không ép kiểu mù quáng | Đối tượng hợp lệ, đầu vào sai, callback sau khi giải phóng |
| `Prototype on non ECMA Object` | Vấn đề về kiểu đối tượng hoặc N-API handle/env/thread/vòng đời | Kiểm tra scope, reference và thread sở hữu theo lời gọi Native thực tế và tài liệu SDK | Callback bất đồng bộ, thu hồi đối tượng, luồng gỡ module |
| `convert ... to a Primitive` | Hook chuyển đổi, giá trị trả về hoặc đối tượng thực tế không đúng hợp đồng | Kiểm tra thao tác kích hoạt chuyển đổi, sửa kiểu áp dụng/logic chuyển đổi; không tùy tiện thêm phương thức động | Phép toán gốc và đầu vào biên |
| `circular structure` / `stack contains value` | Đồ thị đối tượng tuần tự hóa có thể chứa chu trình; phải xác nhận thực tế đang đi qua luồng stringify/sao chép | Ưu tiên khởi tạo tường minh DTO cần thiết; chỉ áp dụng chiến lược khử chu trình có giải thích rõ ràng khi nghiệp vụ cho phép loại bỏ tham chiếu | Có chu trình, tham chiếu dùng chung nhưng không có chu trình, dữ liệu bình thường; kiểm tra tính toàn vẹn của các trường |

Không thể coi cách làm gặp đối tượng trùng lặp trong `WeakSet` là bỏ qua như một bản vá dùng chung: tham chiếu dùng chung không nhất thiết là chu trình, việc làm mất trường dữ liệu có thể phá hỏng ngữ nghĩa nghiệp vụ. Không dùng `catch` rỗng, lạm dụng optional chaining khắp nơi hoặc ép kiểu không liên quan để che giấu trạng thái bất hợp lệ.
