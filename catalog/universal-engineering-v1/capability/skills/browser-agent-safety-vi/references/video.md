# Ghi video

Chỉ sử dụng video khi người dùng yêu cầu ghi hình trực quan hoặc bằng chứng tái hiện.
Tạo một phiên làm việc (không điều hướng ban đầu) hoặc mượn tab được yêu cầu,
sau đó bắt đầu ghi trước khi điều hướng hoặc thực hiện tác vụ. Đợi
`recording.state=recording`; báo cáo lỗi khởi tạo trước khi tiếp tục mà không có video.
Người dùng không cần nhấn Start trong tiện ích mở rộng. Tính năng này ghi một tab tác vụ
được cấp quyền dưới định dạng MP4/H.264, không có âm thanh. Nó tách biệt
với `bsk record`, vốn ghi lại các hành động ngữ nghĩa. Không chạy cả hai trong cùng một phiên.

```sh
bsk video start --session <session_id> --tab-id <tab_id> --duration 60s --quality standard --json
# Continue the task; start returns after the first encoded frame.
bsk video status --recording <recording_id> --json
# Wait for navigation and the expected final page state before stopping.
bsk video stop --recording <recording_id> --json
bsk video save --recording <recording_id> --out <explicit-path.mp4> --json
```

Giữ lại `recording_id` từ lệnh start. Chọn một tab do tác vụ tạo ra hoặc tab được mượn. Việc bỏ qua
`--tab-id` sẽ xác định tab đang hoạt động của tác vụ một lần duy nhất; các lần chuyển tab sau đó không làm thay đổi
luồng ghi. Điều hướng, tải lại trang và điều hướng lịch sử trong tab đó vẫn tiếp tục
được ghi hình. Giới hạn mặc định: 60 giây; phạm vi chấp nhận: 1 giây đến 10 phút.
`--max-duration` là bí danh cho `--duration`.
`standard`: tối đa 1280 pixel / 15 fps; `clear`: tối đa 1920 pixel / 30 fps.
Mỗi trình duyệt chỉ có thể ghi một video tại một thời điểm. Lệnh start sẽ báo lỗi rõ ràng nếu H.264 không khả dụng.

Giữ lại kết quả đã dừng để xem trước trong mục Features → Video recording → Recent
recordings. Việc bắt đầu và giữ lại một bản ghi không yêu cầu chọn đường dẫn.
Xác nhận vị trí lưu đích với người dùng trước khi xuất trừ khi họ đã chỉ định sẵn.
Không có đường dẫn đầu ra ngầm định. `stop --out <path>` kết hợp thao tác dừng
và lưu; cần có `--overwrite` để thay thế tệp hiện có. CLI ghi tệp
trên máy tính của chính nó, có thể khác với máy tính chạy trình duyệt. Nút Save As trong trình xem trước
của tiện ích mở rộng sẽ ghi tệp trên máy tính chạy trình duyệt.

Trước khi dừng, hãy đợi quá trình điều hướng ổn định và trạng thái trang cuối cùng mong đợi
xuất hiện (ví dụ: phần tử kết quả của trang), sau đó quan sát để xác nhận kết quả.
Một hành động trả về không nhất thiết có nghĩa là trang đang cập nhật bất đồng bộ đã
sẵn sàng. Việc dừng khi điều hướng chưa hoàn tất sẽ giữ lại kết quả một phần ngay cả khi
hành động của tác vụ đã thành công. Không đợi vô thời hạn: nếu trang không thể ổn định,
hãy dừng lại và báo cáo bản ghi chưa hoàn chỉnh.
Dừng video trước khi dừng tác vụ khi cần một kết quả hoàn chỉnh.
Dừng video vẫn giữ tác vụ ở trạng thái hoạt động. Giới hạn thời lượng và dung lượng sẽ tự động dừng quá trình ghi;
các lệnh `stop` gọi sau đó đều an toàn. Video bị chạm giới hạn có thể bỏ sót các thao tác tác vụ sau đó;
hãy báo cáo giới hạn đó thay vì khẳng định đã ghi lại toàn bộ tác vụ. Lệnh status và stop vẫn khả dụng trong khi một hành động
trên trang đang chờ xử lý. Tệp kết quả đã dừng không yêu cầu tác vụ gốc phải tồn tại.

Việc hủy tác vụ, đóng tab đang ghi, mất kết nối và lỗi ghi hình sẽ giữ lại
kết quả một phần có thể phát được khi có thể. Các trang lỗi mạng hoặc trình xem PDF cũng có thể
kết thúc ở trạng thái một phần nếu không thể tiếp tục ghi sạch sẽ. Điều hướng chưa hoàn tất có
thời gian dự phòng 60 giây; giới hạn thời lượng đã chọn của bản ghi có thể dừng nó sớm hơn.
Luôn kiểm tra `state`, `completeness`, `stop_reason` và `error`.
Video một phần đã lưu vẫn là bản ghi không hoàn chỉnh: lệnh stop/save sẽ in ra
kết quả và thoát với mã trạng thái 1. Không khẳng định thành công chỉ vì tệp đã tồn tại.

```sh
bsk video list --browser <instance_id> --json
bsk video save --browser <instance_id> --recording <recording_id> --out <path.mp4>
bsk video discard --recording <recording_id>
```

Sử dụng `list` để khôi phục phản hồi start bị mất hoặc tìm một bản ghi đã được bắt đầu trong
tiện ích mở rộng. Chỉ bỏ qua `--recording` khi có chính xác một tệp kết quả khớp. Các video
đã lưu trữ thuộc về kết nối trình duyệt ban đầu; hãy kết nối lại đúng trình duyệt đó
để truy xuất chúng. Chúng hết hạn sau 24 giờ. Dung lượng lưu trữ của trình duyệt có giới hạn; hãy lưu
và hủy bỏ tường minh các video cũ hơn khi đầy. Không bao giờ xóa bằng chứng chưa được lưu
chỉ để bắt đầu một lượt ghi mới. Sự cố sập hệ thống có thể làm mất phân đoạn cuối cùng chưa hoàn tất.

Tiện ích mở rộng cung cấp tính năng xem trước, tải xuống và xóa trong mục Features → Video
recording. Lớp phủ điều khiển của chính nó được lược bỏ khỏi video. Trong lúc hiển thị giao diện xác nhận của tiện ích mở rộng hoặc
hỗ trợ từ con người, bản ghi sẽ hiển thị màn hình chờ trung tính cho đến khi lớp phủ đóng lại.

Trong MCP, hãy sử dụng `bsk_video` (`start`, `status`, `stop`, `save`, `list`, `discard`). Đối với việc ghi hành động Trace v3 trong MCP, hãy sử dụng `bsk_record` (`start`, `stop`, `export`, `inspect`, `status`).
