# URIError: Ranh giới mã hóa

Biên soạn lại từ tệp tri thức cùng tên ở thượng nguồn; trước tiên hãy tuân theo [Quy ước về bằng chứng và nguồn](index.md).

`DecodeURI: invalid character` trước hết cho thấy đầu vào giải mã có thể không hợp lệ, **không có nghĩa là địa chỉ không thể truy cập**. Hãy xác nhận xem đang gọi `decodeURI`, `decodeURIComponent` hay API URL/URI của nền tảng; giao ước của từng API không thể thay thế lẫn nhau.

1. **Bằng chứng**: Lấy đoạn đầu vào lỗi đã khử dữ liệu nhạy cảm cùng ngăn xếp lời gọi, truy vết xem bên nào đã mã hóa, đã giải mã bao nhiêu lần, kiểm tra chuỗi phần trăm và bộ mã ký tự.
2. **Nguyên nhân khả dĩ**: Escape không đầy đủ/không hợp lệ, UTF-8 không hợp lệ, giải mã lặp lại, hoặc nhầm lẫn ranh giới mã hóa giữa toàn bộ địa chỉ với một tham số đơn lẻ. Trường hợp không thể kết nối mạng cần kiểm tra thêm bằng chứng mạng riêng.
3. **Sửa lỗi tối thiểu**: Thống nhất giao ước mã hóa ở bên tạo/bên tiêu thụ phụ trách ranh giới đó; với đầu vào không đáng tin cậy, bắt lỗi phân tích cú pháp rõ ràng và trả về trạng thái từ chối hoặc khôi phục, không tùy tiện xóa `%` hay thử giải mã lặp đi lặp lại.
4. **Kiểm tra lại**: Ký tự tiếng Trung, ký tự dành riêng, mã hóa phần trăm hợp lệ, dấu `%` đơn lẻ, byte không hợp lệ và đầu vào đã giải mã; xác nhận nội dung và đích chuyển hướng không bị thay đổi âm thầm.

Quy tắc ngoại lệ của `decodeURI` / `decodeURIComponent` đối với escape không hợp lệ hoặc UTF-8 xem tại [Giải mã URI trong ECMAScript](https://tc39.es/ecma262/multipage/global-object.html#sec-decodeuri-encodeduri). Lỗi ở giao diện khởi tạo URI/URL của nền tảng xem tiếp tại [BusinessError](businesserror_patterns.md) và đối chiếu theo tài liệu SDK hiện hành.
