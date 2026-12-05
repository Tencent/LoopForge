# Tải lên

Hãy sử dụng lệnh chuyên dụng đi kèm bất cứ khi nào đầu vào hình ảnh, video hoặc âm thanh chỉ tồn tại trên máy cục bộ, hoặc khi một giá trị nội tuyến được hỗ trợ sẽ vượt quá giới hạn kích thước đã công bố. Công cụ từ xa không thể đọc đường dẫn cục bộ.

```text
python3 scripts/mcp_client.py upload <path> --mime-type <type>
```

Cung cấp một tệp thông thường với đúng loại MIME và độ dài byte chính xác. Lệnh này sẽ lấy và xác thực một quyền cấp phát (grant) `beatra.assets.upload` dùng một lần, từ chối chuyển hướng, thực hiện đúng yêu cầu HTTP PUT với các header được trả về và các byte nguyên vẹn, xác thực phần thân phản hồi của HTTP PUT, rồi in ra tham chiếu artifact kết quả. Lệnh không gửi thông tin xác thực Beatra tới máy chủ tải lên.

Truyền ID artifact hoặc đối tượng phương tiện được trả về vào công cụ tạo sinh đã chọn. Tuyệt đối không truyền đường dẫn hệ thống tệp, không thay thế lệnh đi kèm bằng HTTP trên máy cục bộ, và không gọi thủ công công cụ cấp phát thô để tái tạo lại luồng PUT của nó. Kết quả cấp phát không phải là artifact: artifact chỉ tồn tại sau khi lệnh hoàn tất quá trình tải lên và xác thực phản hồi.

Mức trần tải lên chung là 100 MB. Một mô hình được chọn có thể công bố giới hạn thấp hơn về kích thước, thời lượng, loại MIME hoặc vai trò phương tiện thông qua `beatra.models.list`; hãy tuân thủ thẻ giao diện hiện hành đó. Yêu cầu chạy lại lệnh chuyên dụng là cách khôi phục an toàn khi quyền cấp phát hết hạn. Không bao giờ tái sử dụng quyền cấp phát cho một tệp khác, thay đổi các header được trả về, hoặc chỉnh sửa các byte của tệp.

Việc tải lên hình ảnh, video và âm thanh thông thường không yêu cầu chứng thực quyền chung. Tuy nhiên, một mẫu giọng nói dự định dùng cho `beatra.voices.clone` thì khác: hãy lấy xác nhận rõ ràng rằng người dùng sở hữu giọng nói đó hoặc có sự cho phép của chủ sở hữu trước khi tải lên và trước khi đặt `consent_attested: true`. Việc lưu một ảnh chân dung làm avatar người dẫn có thể tái sử dụng thông qua `beatra.avatars.save` cũng tương tự, đòi hỏi sự đồng thuận rõ ràng của người dùng và chấp thuận sử dụng chân dung (`consent_attested: true`, `consent_subject`: `"self"` hoặc `"authorized_other"`).
