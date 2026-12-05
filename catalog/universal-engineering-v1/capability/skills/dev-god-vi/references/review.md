# Đánh giá mã nguồn

Trước tiên cần xác định đối tượng đánh giá: một diff, commit, module, sự cố vận hành hoặc thiết kế tổng thể. Với bối cảnh ngoài phạm vi, chỉ đọc vừa đủ để đánh giá tác động; không mở rộng phạm vi đánh giá chỉ để thể hiện khối lượng công việc.

## Truy vết rủi ro thực tế

- Xuất phát từ các thay đổi và các bên gọi bị ảnh hưởng, tìm những vấn đề có thể mô tả rõ điều kiện kích hoạt và hậu quả. Ưu tiên lỗi hỏng dữ liệu, vượt quyền, sai kết quả, tranh chấp trạng thái, rò rỉ tài nguyên, tính tương thích và suy giảm hiệu năng rõ rệt.
- Kiểm tra quyền hạn và quyền sở hữu theo từng yêu cầu, không chỉ dựa vào việc ẩn trên UI hay một điểm đầu vào nào đó đã xác thực. Kiểm tra đường dẫn phải so sánh đúng ranh giới thực sự, không dùng tiền tố chuỗi để đánh đồng với quan hệ chứa trong thư mục.
- Đọc đầy đủ các nhánh liên quan, kiểm tra giá trị rỗng, giá trị 0, ngoại lệ, hủy bỏ, thử lại, kết quả bất đồng bộ cũ, định dạng cũ/mới và xử lý đồng thời. Kết hợp với các bài kiểm thử hiện có để tìm ra trước những hành vi chưa được bao phủ.
- Ưu tiên luồng giá trị thực tế hơn tên hàm và chú thích. Cảnh báo quét tĩnh chỉ là manh mối; khi thiếu nguồn dữ liệu và ngữ cảnh gọi hàm thì không thể kết luận ngay là lỗ hổng.

Khi đánh giá ở chế độ chỉ đọc, có thể chạy các bước tái hiện hoặc kiểm tra cô lập không sửa mã nguồn và không gây tác dụng phụ ra bên ngoài; nếu cần tạo vật liệu xác minh thì đặt vào thư mục tạm, cuối cùng giữ nguyên mã nguồn mục tiêu và các thay đổi ban đầu. Nếu được yêu cầu rõ ràng là “đánh giá và sửa lỗi” thì tiếp tục sửa trong phạm vi mục tiêu và xác minh lại.

## Cách trình bày phát hiện

Mỗi mục cần nêu rõ: vị trí, điều kiện kích hoạt, hành vi sai lệch, tác động thực tế, bằng chứng hỗ trợ. Đính kèm kịch bản tái hiện tối thiểu khi cần; nếu là suy đoán phải ghi rõ đang thiếu bằng chứng nào. Mức độ chặn được quyết định theo tác động và khả năng kích hoạt, không nâng thành vấn đề nghiêm trọng chỉ vì “trông không chuẩn”.

Đề xuất khắc phục ưu tiên thay đổi nguyên nhân gốc rễ, đồng thời nêu rõ phạm vi tương thích cần thiết. Phong cách, đặt tên và sở thích trừu tượng hóa chỉ đề cập khi người dùng yêu cầu hoặc khi gây ra vấn đề cụ thể; không cố ghép cho đủ số lượng cố định, không liệt kê toàn bộ cảnh báo lint thành các phát hiện độc lập.

Khi không có phát hiện nào, cần nêu rõ phạm vi đã kiểm tra và những điểm mù còn lại; “chưa phát hiện vấn đề rõ ràng” không đồng nghĩa với việc chứng minh toàn bộ đều an toàn hoặc không có khiếm khuyết.
