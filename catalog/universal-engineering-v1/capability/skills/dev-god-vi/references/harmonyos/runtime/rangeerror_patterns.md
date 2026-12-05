# RangeError: Độ dài và độ sâu lời gọi

Biên soạn lại từ tài liệu tri thức cùng tên ở upstream; trước tiên tuân theo [Quy ước bằng chứng và nguồn gốc](index.md).

| Manh mối | Ứng viên và xác nhận | Bản vá tối thiểu | Kiểm chứng lại |
| --- | --- | --- | --- |
| `Invalid array length` | Kết quả tính toán độ dài mảng không hợp lệ hoặc vượt quá ràng buộc runtime thực tế; kiểm tra số âm, số thập phân, giá trị không hữu hạn và đầu vào quá lớn | Sửa nguồn gốc và phép tính độ dài, từ chối hoặc chia lô xử lý các yêu cầu quá lớn tại ranh giới nghiệp vụ; không chỉ cắt bớt để che giấu lỗi | Giá trị 0, biên, số âm/giá trị không hợp lệ và đầu vào lớn |
| `Stack overflow` | Đệ quy không có điều kiện dừng, các bộ lắng nghe/cập nhật kích hoạt lẫn nhau, duyệt đối tượng có chu trình hoặc độ sâu dữ liệu hợp lệ quá lớn | Kiểm tra các stack frame lặp lại và vòng lặp kích hoạt khép kín; bổ sung điều kiện dừng/khử chu trình đúng hoặc chuyển sang lặp tường minh, sửa quan hệ tái nhập | Điều kiện kích hoạt ban đầu, độ sâu tối đa dự kiến, sự kiện lặp lại |

Đọc vượt biên mảng thông thường không tất yếu ném ra RangeError, không thể cứ thấy RangeError là tùy tiện clamp chỉ số. Sau khi chuyển đệ quy sang vòng lặp vẫn cần xác minh kết quả, thời gian và bộ nhớ; stack không tràn không đồng nghĩa với thuật toán đúng.
