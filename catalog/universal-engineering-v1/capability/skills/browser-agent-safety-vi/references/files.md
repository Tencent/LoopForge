# Tải lên và tải xuống

```sh
bsk upload @e3 --file ./report.pdf --session <id>
bsk download @e3 --out ./report.pdf --session <id>
```

Việc tải lên sẽ tiết lộ tệp cho trang web; việc tải xuống tiếp nhận các byte do trang web kiểm soát.
Hãy dùng đường dẫn cục bộ của agent, không dùng đường dẫn trung gian nội bộ của trình duyệt.

- Tải lên mặc định (`--mode input`) chấp nhận ref `@eN` đã quan sát được của
  nút/nhãn tải lên hiển thị trên trang (được ưu tiên — nhấp vào phần tử kích hoạt và chặn bắt
  bộ chọn `input[type=file]` ẩn như các widget Layui/Upload, kể cả
  bên trong iframe) hoặc một `--selector` / ref trỏ trực tiếp tới `input[type=file]`
  (gán tệp mà không cần nhấp, ngay cả khi `display: none`).
- Nếu `reason=file_input_not_activated` và `effect_state=none`, hãy quan sát lại. Chỉ
  thử `--mode drop` một lần duy nhất trên một mục tiêu đính kèm rõ ràng như vùng thả tệp hoặc
  khung soạn thảo, tuyệt đối không dùng trên khoảng trắng hoặc vùng chứa mơ hồ. Nếu không được, hãy làm theo
  [quy tắc trợ giúp từ con người](help-and-recovery.md). Không có cơ chế dự phòng tự động giữa các phương thức.
- Tuyệt đối không thử lại hoặc chuyển chế độ tải lên khi `effect_state=unknown` hoặc `committed`.
  Thao tác thả tệp thành công chỉ chứng minh đã gửi sự kiện đi, chứ không chứng minh trang web đã tiếp nhận; hãy quan sát tệp đính kèm.
- Thao tác tải xuống mặc định từ chối ghi đè; chỉ thêm `--overwrite` khi có chủ đích thay thế
  tệp. Tra cứu phần trợ giúp của từng lệnh để xem các cờ khác.
- Đối với xung đột thư mục tải xuống với các tiện ích mở rộng khác, hãy xem
  [các bước xử lý của con người và khôi phục](help-and-recovery.md).

Không hỗ trợ tải lên/tải xuống từ xa. Trong MCP, hãy gọi `bsk_interact` với `action: "upload"` hoặc `"download"` (`out`, `overwrite`).
