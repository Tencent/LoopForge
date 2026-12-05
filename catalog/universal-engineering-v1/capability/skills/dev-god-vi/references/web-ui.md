# Trang Web và Tương tác

Đọc tài liệu này khi liên quan đến trang, component hoặc hành vi trình duyệt; khi chỉ sửa nội dung văn bản, chỉ kiểm tra phần nội dung tương ứng và ảnh hưởng của nó đến bố cục. Tiếp tục sử dụng framework, định tuyến, component và hệ thống kiểu dáng hiện có của dự án. Khi tạo trang mới, hãy xác định thao tác người dùng cần hoàn thành trước rồi mới quyết định cấu trúc; không cố đổi tech stack hay làm lại các trang lân cận chỉ để phô diễn năng lực thiết kế.

## Bắt đầu từ trang thực tế

- Lần theo lối vào của người dùng để tìm route, trang, component, yêu cầu dữ liệu và nguồn trạng thái. Xem trang thực tế và phần triển khai hiện tại trước, phân biệt rõ "style chưa có hiệu lực", "dữ liệu chưa trả về" và "trạng thái cập nhật nhầm sang instance khác".
- Khi có ảnh chụp màn hình, bản thiết kế hoặc trang tham khảo, hãy ghi nhận sự khác biệt về bố cục, phân cấp cỡ chữ, khoảng cách, màu sắc, cắt ảnh và tương tác ở viewport tương đương và cùng trạng thái. Với các phần không xuất hiện trong bản tham khảo, hãy tuân theo quy chuẩn của dự án; không tự ý thêm chi tiết trang trí, bịa dữ liệu giả hay lời chứng thực khách hàng.
- Khi định vị phần tử, cần tính đến iframe, Shadow DOM, vùng chứa cuộn và lớp phủ; chờ trạng thái trang có thể quan sát được, không dùng cách chờ cố định lặp đi lặp lại để che giấu vấn đề tải trang.

## Triển khai đầy đủ các trạng thái

- Dựa theo tính năng lần này để kiểm tra phần hiển thị khi đang tải, kết quả trống, thành công, thất bại và không đủ quyền; giữ lại dữ liệu người dùng đã nhập và lối vào cho phép thử lại. Vô hiệu hóa nút gửi có thể cải thiện trải nghiệm, nhưng không thể thay thế tính bất biến (idempotency) ở phía máy chủ.
- Khi tìm kiếm nhanh, chuyển trang chi tiết hoặc rời khỏi trang, cần ngăn yêu cầu cũ ghi đè trạng thái mới; hủy yêu cầu hoặc kiểm tra quyền sở hữu của yêu cầu. Phân trang, lọc và điều hướng quay lại phải sử dụng nguồn trạng thái rõ ràng, tránh trạng thái của trang cũ lọt vào nội dung mới.
- Kiểm tra hợp lệ biểu mẫu cần bao phủ đồng thời thông báo phía client và lỗi từ phía server; sau khi đóng hộp thoại phải khôi phục tiêu điểm hợp lý, bàn phím có thể di chuyển tới các điều khiển thao tác, và lỗi không được chỉ truyền đạt bằng màu sắc.
- Kiểm thử bố cục bằng tiêu đề dài thực tế, trường trống, giá trị số lớn và trường hợp tải ảnh thất bại. Xác định chính xác phần tử bị tràn, không dùng ẩn thanh cuộn toàn cục để che giấu phần bị cắt; kiểm tra xem màn hình hẹp, chữ phóng to, bàn phím ảo và thanh cố định ở đáy có che khuất thao tác hay không.

## Kiểm chứng riêng biệt bằng hành vi và trực quan

Đi vào từ trang thực tế, thực hiện các thao tác bị ảnh hưởng, đối chiếu chuyển hướng, yêu cầu, kết quả và dữ liệu hiển thị lại sau khi lưu bền vững; khi liên quan đến làm mới trang, quay lại hoặc gửi nhiều lần, cần bao phủ các luồng tương ứng. Dữ liệu giả lập chỉ chứng minh được kịch bản giả lập tương ứng, không thể chứng minh việc tích hợp liên thông đã thành công.

Chụp ảnh màn hình sau khi trang đã ổn định, sử dụng cùng viewport, vị trí cuộn và trạng thái dữ liệu với bản tham khảo hoặc trang trước khi sửa; sửa các khác biệt về cấu trúc và nội dung trước, sau đó mới chỉnh các chi tiết như khoảng cách, màu sắc. DOM và cây bố cục có thể giải thích vị trí phần tử nhưng không thể thay thế quan sát trực quan; ảnh chụp màn hình cũng không thể chứng minh nút bấm hoạt động được.

Nếu chỉ có môi trường build, hãy hoàn thành các kiểm tra cục bộ có thể chạy được và ghi rõ phần tương tác trình duyệt cùng nghiệm thu trực quan là hạng mục chờ xác minh. Không cần phải tạo mới toàn bộ hệ thống thiết kế hay framework kiểm thử hồi quy trực quan chỉ vì một thay đổi nhỏ trên component sẵn có.
