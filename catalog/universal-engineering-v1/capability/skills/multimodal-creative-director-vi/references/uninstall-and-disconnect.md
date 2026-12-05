# Gỡ cài đặt và ngắt kết nối

Sử dụng quy trình này khi người dùng yêu cầu gỡ bỏ, gỡ cài đặt hoặc xóa gói này, hoặc ngắt kết nối hoàn toàn thiết bị này khỏi Beatra.

## Quy tắc duy nhất

Kết nối thiết bị (`~/.beatra`) được dùng chung bởi mọi kỹ năng Beatra đã cài đặt. Nó chỉ được phép thu hồi khi không còn kỹ năng Beatra nào khác trên thiết bị này — và `scripts/uninstall.py` là thành phần duy nhất có thể quyết định điều đó. Tuyệt đối không tự ý xóa `~/.beatra` hoặc bất kỳ tệp nào bên trong nó, và tuyệt đối không bỏ qua tập lệnh này, ngay cả khi người dùng yêu cầu gỡ bỏ hoàn toàn: nếu một kỹ năng đã cài đặt khác vẫn đang sử dụng kết nối, kết nối đó phải được giữ lại sau lần gỡ cài đặt này.

## Các bước thực hiện

1. Chạy tập lệnh quyết định đi kèm trước tiên, khi các tệp của gói vẫn còn tồn tại:

   ```
   python3 scripts/uninstall.py
   ```

   `--dry-run` in ra cùng một quyết định JSON mà không thay đổi bất cứ thứ gì hoặc liên hệ với máy chủ. Tuyệt đối không hành động dựa trên báo cáo chạy thử — hãy chạy lại mà không có cờ này để thực sự gỡ cài đặt.

2. Đọc quyết định JSON mà tập lệnh in ra:

   - `"decision": "keep_connection"` — một kỹ năng đã cài đặt khác vẫn đang sử dụng kết nối dùng chung (`remaining_skills` liệt kê danh sách các kỹ năng đó), hoặc danh mục kiểm kê không thể chứng minh đây là kỹ năng cuối cùng. Thông tin xác thực và `~/.beatra` được giữ nguyên không thay đổi. Hãy thông báo cho người dùng biết những kỹ năng nào đang giữ kết nối hoạt động.
   - `"decision": "disconnected"` — đây là kỹ năng Beatra cuối cùng. Tập lệnh đã xóa trạng thái kết nối cục bộ. `"revoked": true` có nghĩa là máy chủ đã xác nhận việc thu hồi; `"revoked": false` có nghĩa là không thể xác nhận từ đây (không thể kết nối tới máy chủ, hoặc token không còn được nhận diện nữa) — quyền ủy quyền khi đó sẽ tự động hết hạn sau 15 ngày không hoạt động, và người dùng có thể thu hồi ngay lập tức trong Beatra Console tại mục Agents.
   - `"decision": "revoke_retry"` — đã kết nối được tới máy chủ nhưng vừa bị từ chối (ví dụ do giới hạn tần suất). Không có gì bị thay đổi. Hãy chạy lại tập lệnh sau ít phút, hoặc nhờ người dùng thu hồi thiết bị trong Beatra Console rồi chạy lại tập lệnh để hoàn tất việc xóa trạng thái cục bộ.

3. Sau khi có quyết định `keep_connection` hoặc `disconnected`, kết thúc bằng cách chỉ xóa thư mục gói mà tập lệnh nêu tên trong `delete_next`. Không xóa bất kỳ thứ gì khác. (Sau quyết định `keep_connection`, danh mục kiểm kê sẽ tự nhận biết thư mục đã bị xóa — không cần thực hiện thêm bước ghi chép nào.)

## Ngắt kết nối toàn bộ

Không có hành động "ngắt kết nối tất cả" riêng biệt. Hãy gỡ cài đặt từng kỹ năng Beatra đã cài đặt bằng tập lệnh đi kèm riêng của nó; lần gỡ cuối cùng sẽ tự động thu hồi quyền ủy quyền và dọn sạch `~/.beatra`. Người dùng cũng luôn có thể thu hồi thiết bị từ Beatra Console — thao tác đó sẽ vô hiệu hóa thông tin xác thực ngay lập tức ở phía máy chủ, bất kể còn gì trên đĩa.
