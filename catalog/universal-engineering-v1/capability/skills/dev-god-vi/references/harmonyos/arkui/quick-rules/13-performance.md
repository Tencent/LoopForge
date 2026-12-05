# Hiệu năng và khả năng hiển thị

Trước tiên hãy tìm chi phí cụ thể trên thiết bị đích rồi mới chọn phương án tối ưu; không dựa trực tiếp vào thẻ để khẳng định phần trăm cải thiện hiệu năng.

- Không gửi yêu cầu hoặc thay đổi trạng thái trong đường dẫn build; thu hẹp phạm vi phụ thuộc trạng thái và tính toán lặp lại.
- Với danh sách dài, đánh giá LazyForEach/Repeat và cơ chế tái sử dụng theo lượng dữ liệu thực tế, chọn Reusable API phù hợp với hệ thống component và SDK. Khi tái sử dụng, đặt lại trạng thái nghiệp vụ và xác minh hình ảnh/trạng thái được chọn không bị lẫn giữa các mục.
- Hủy các yêu cầu đã hết hiệu lực, hủy đăng ký, giải phóng animator và node; hành động giải phóng phải nhất quán với vòng đời của chủ sở hữu tài nguyên.
- V1 Track, V2 Trace, đóng băng và lắng nghe vùng hiển thị đều có phạm vi áp dụng riêng, không gắn đồng loạt decorator cho mọi component.
- onVisibleAreaChange phản ánh vùng hiển thị hình học, không đồng nghĩa với việc người dùng chắc chắn nhìn thấy nội dung; sự che khuất, trạng thái cửa sổ, tiêu điểm và trạng thái kết xuất là các bằng chứng khác nhau.
- Theo dõi thời gian thực thi, hiện tượng giật lag, bộ nhớ hoặc số lần kết xuất lại của cùng một tác vụ trước và sau khi thay đổi, tránh dùng việc build thành công để thay thế cho kiểm chứng hiệu năng.

[Kết xuất](06-rendering.md) · [Trạng thái](05-state.md)
