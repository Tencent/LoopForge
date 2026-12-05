# Kiến trúc, Di trú và Hiệu năng

Đọc phần tương ứng khi liên quan đến ranh giới mô-đun, lựa chọn công nghệ, di trú tương thích hoặc mục tiêu hiệu năng. Trước tiên hãy xem hệ thống hiện tại vận hành ra sao, ai đang gọi và dữ liệu do ai quản lý, rồi mới quyết định có thay đổi cấu trúc hay không. Sửa lỗi cục bộ không nhất thiết phải kèm theo nâng cấp kiến trúc.

## Chỉ giải quyết các ràng buộc hiện tại

Xác định rõ giới hạn đến từ đâu: nút thắt cổ chai đo đạc thực tế, khó khăn bảo trì, môi trường triển khai hay quy tắc nghiệp vụ. Đối với các quyết định có sự đánh đổi thực chất, hãy so sánh phương án chỉnh sửa nhỏ dựa trên hiện trạng với một phương án thay thế hợp lý, nêu rõ lợi ích, chi phí bảo trì, cách thức lỗi xảy ra và điều kiện rút lui; nếu đã có một cách triển khai duy nhất rõ ràng thì không cần cố gom thêm lựa chọn.

Khi hiệu năng hoặc tính tương thích là ẩn số then chốt, hãy làm trước một thử nghiệm nhỏ có thể giải đáp câu hỏi đó. Thêm cache phải xác định rõ chiến lược hết hạn và dung lượng, thêm hàng đợi phải nêu rõ cách xử lý tồn đọng và trùng lặp, tách dịch vụ phải giải thích rõ tính nhất quán dữ liệu cũng như lợi ích thực tế của việc triển khai độc lập; việc giảm vài dòng mã không đủ để bù đắp chi phí vận hành dài hạn.

## Di trú bao phủ trạng thái cũ và các phiên bản hỗn hợp

- Liệt kê đầy đủ producer, consumer, dữ liệu hiện có, cache, tác vụ và client bên ngoài, theo dõi cả hai đầu đọc và ghi; không thể chỉ sửa đường dẫn gọi hiện tại. Khi tái cấu trúc, hãy giữ nguyên hành vi có thể quan sát được trước, rồi mới xử lý riêng các thay đổi nghiệp vụ.
- Khi nâng cấp cuốn chiếu, sắp xếp thứ tự tương thích: trước tiên cho phép định dạng cũ và mới cùng tồn tại, sau đó di trú theo từng đợt và chuyển đổi đọc ghi, cuối cùng mới gỡ bỏ đường dẫn cũ. Ghi song song cần có cơ chế bù trừ khi thất bại và đối soát, không thể mặc định cả hai bên sẽ luôn thành công cùng lúc.
- Việc điền bù dữ liệu áp dụng tiến độ có thể khôi phục và các lô lũy đẳng, điều chỉnh kích thước lô dựa trên thời gian chờ khóa, thông lượng và tải hệ thống; đánh giá hành vi khóa thực tế của DDL. Dùng tổng số lượng, các ràng buộc và phép tổng hợp nghiệp vụ để kiểm chứng phạm vi bao phủ, còn lấy mẫu dùng để bổ sung kiểm tra nội dung.
- Rollback mã nguồn không đồng nghĩa với rollback dữ liệu. Xác minh xem phiên bản cũ có đọc được dữ liệu mới hay không; với các chuyển đổi không thể đảo ngược, cần giữ lại cơ sở khôi phục hoặc đường dẫn sửa lỗi tiến tới. Trước khi xóa mã tương thích, hãy xác nhận các bên gọi cũ đã thực sự ngừng sử dụng.

## Kết luận hiệu năng đến từ các phép đo có thể so sánh

Trước tiên hãy ghi lại quy mô và phân bố đầu vào, phiên bản mã nguồn, môi trường chạy, mô hình đồng thời cùng trạng thái nóng/lạnh, rồi đo đường cơ sở trước khi chỉnh sửa. Tùy theo vấn đề của người dùng để chọn độ trễ phản hồi, thông lượng, bộ nhớ, mức tiêu thụ điện hoặc thời gian khởi động; sau khi định vị thời gian tiêu tốn ở CPU, cơ sở dữ liệu, mạng hay trạng thái chờ, mới sửa đường dẫn liên quan nhất.

Sử dụng cùng dữ liệu và điều kiện để so sánh trước và sau khi sửa, số lần lặp lại do mức độ nhiễu quyết định, giữ lại kết quả thô và phân bố. Với tải dịch vụ, cần xem đồng thời độ trễ đuôi, tỷ lệ lỗi và thông lượng; không báo cáo phân vị chính xác khi mẫu chưa đủ. Phân biệt giữa cấp phát trong runtime và bộ nhớ thường trú của tiến trình, không thể gọi thẳng một giá trị lấy mẫu nào đó là bộ nhớ đỉnh.

Sau khi tối ưu, rà soát lại tính đúng đắn, chi phí tài nguyên và ranh giới mục tiêu. Sự "tăng tốc" do làm ít việc hơn, thay đổi độ chính xác hoặc cache kết quả cũ phải tuân thủ hợp đồng ban đầu. Không ngoại suy công suất hệ thống khi chỉ có benchmark cấp hàm; khi chưa có dữ liệu trước chỉnh sửa thì chỉ báo cáo số đo hiện tại, cải thiện hiệu năng vẫn chỉ là giả thuyết chờ xác minh.
