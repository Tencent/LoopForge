# API, Backend và Dữ liệu

Đọc tiểu mục tương ứng khi liên quan đến hợp đồng API, lưu trữ bền vững, ghi đồng thời, hàng đợi hoặc callback bên thứ ba. Sử dụng giao thức và tầng dữ liệu hiện có của dự án; trước khi chọn phương án triển khai, hãy tìm ra bên gọi thực tế, logic kiểm tra quyền, ràng buộc lưu trữ và xử lý lỗi.

## Hợp đồng bám sát luồng dữ liệu

- Kiểm tra xuyên suốt từ đầu vào, kiểm định (validation), xử lý nghiệp vụ, ghi xuống cơ sở dữ liệu đến phản hồi. Thiếu trường và giá trị rỗng (null), đơn vị tiền tệ và độ chính xác, múi giờ, enum, phân trang và sắp xếp đều phải nhất quán ở cả hai đầu; khi sửa đổi hợp đồng, cần kiểm tra đồng thời các client cũ và tác vụ chạy nền.
- Sau khi xác thực danh tính vẫn phải xác minh quyền sở hữu đối tượng, phạm vi tenant và quyền thao tác; không được chỉ tin tưởng user ID do client gửi lên. Truy vấn phải sử dụng parameter binding, các trường động hoặc cột sắp xếp phải áp dụng ánh xạ có kiểm soát.
- Giữ lại ngữ nghĩa lỗi có thể phân định rõ ràng cho bên gọi. Phân trang sử dụng sắp xếp ổn định kèm khóa dự phòng duy nhất; đối với tập dữ liệu biến động liên tục, cần đánh giá ngữ nghĩa con trỏ (cursor), không được chỉ kiểm chứng mỗi trang đầu tiên.

## Xử lý đồng thời và Tác dụng phụ

Viết rõ các bất biến (invariant) trước, ví dụ số dư không âm, cùng một đơn hàng chỉ ghi sổ một lần, sau đó mới chọn cập nhật có điều kiện nguyên tử (atomic conditional update), khóa dòng (row lock) hoặc kiểm tra phiên bản; kiểm tra số dòng bị ảnh hưởng và xử lý xung đột. Kiểu "đọc trước rồi mới trừ" trong giao dịch thông thường vẫn có thể xảy ra tranh chấp (race condition), bản thân việc có giao dịch không chứng minh được tính đúng đắn; mức độ cô lập và hành vi cơ sở dữ liệu phải được đối chiếu theo phiên bản thực tế. [Giải thích về cô lập giao dịch](https://www.postgresql.org/docs/current/transaction-iso.html)

Khóa lũy đẳng (idempotency key) phải có chủ thể, phạm vi thao tác và thời hạn lưu giữ rõ ràng; dùng ràng buộc duy nhất để chặn các yêu cầu đến cùng lúc, đồng thời phải từ chối nếu cùng khóa nhưng khác tham số nghiệp vụ. Với thao tác trên một cơ sở dữ liệu đơn lẻ, đặt trạng thái khử trùng lặp, thay đổi nghiệp vụ và kết quả vào cùng một giao dịch; yêu cầu lặp lại sẽ trả về kết quả đã lưu hoặc trạng thái đang xử lý rõ ràng, không được chỉ dùng tập hợp trong bộ nhớ tiến trình (in-memory collection) để khử trùng lặp.

Việc trừ tiền bên ngoài, gửi tin nhắn và các thao tác tương tự không thể dựa vào giao dịch cục bộ để tự động hoàn tác. Tái sử dụng định danh lũy đẳng mà nhà cung cấp hỗ trợ, thiết kế tác vụ bền vững hoặc hộp thư đi giao dịch (transactional outbox), cơ chế thử lại và đối soát; quá thời gian (timeout) nghĩa là chưa rõ kết quả, phải truy vấn theo định danh cũ hoặc thử lại một cách an toàn trước, không được đổi mã đơn mới để làm lại. [Ví dụ về yêu cầu lũy đẳng](https://docs.stripe.com/api/idempotent_requests)

Callback thanh toán phải xác minh chữ ký theo giao thức của nhà cung cấp, đối chiếu mã đơn vị chấp nhận thanh toán (merchant), đơn hàng, số tiền, loại tiền tệ và các chuyển đổi trạng thái được phép; khử trùng lặp nghiệp vụ không được chỉ dựa vào event ID. Cần tính đến các trường hợp trùng lặp, sai thứ tự và "xử lý thành công nhưng mất phản hồi"; chỉ phản hồi thành công sau khi xác nhận sự kiện đã được lưu trữ hoặc xử lý đáng tin cậy. Trang báo thanh toán thành công phía client không được tự ý kích hoạt ghi sổ. [Giải thích về hành vi webhook](https://docs.stripe.com/webhooks)

## Kiểm tra các biên thực tế

Tùy theo phần thay đổi mà chọn các phản ví dụ như vượt quyền, đầu vào không hợp lệ, tranh chấp đồng thời, yêu cầu lặp lại, quá thời gian sau khi gửi lệnh, đồng thời đối chiếu cả phản hồi lẫn dữ liệu cuối cùng. Việc kiểm chứng giao dịch, ràng buộc và khóa phải sử dụng đúng loại cơ sở dữ liệu tương ứng, các bản thế thân trên bộ nhớ (in-memory double) không thể chứng minh các hành vi này. Với hàng đợi, kiểm tra giới hạn số lần thử lại, hướng xử lý khi thất bại và khả năng phục hồi sau khi khởi động lại; với tối ưu truy vấn, kiểm tra tham số thực tế và kế hoạch thực thi (execution plan), việc khớp chỉ mục (index hit) tự nó không đồng nghĩa với việc chạy nhanh hơn.
