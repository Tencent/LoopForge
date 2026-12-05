# Node, mở rộng và tương tác

- Khả năng tái sử dụng, hỗ trợ component tùy chỉnh và gọi lồng nhau của Modifier phải tuân theo quy ước interface thực tế; không chia sẻ đối tượng có trạng thái ràng buộc qua nhiều component khi chưa xác nhận.
- FrameNode phân biệt giữa node tùy chỉnh có thể sửa đổi và proxy chỉ đọc do framework trả về. Xác nhận quyền sở hữu và vòng đời trước khi chỉnh sửa; không ép gán thuộc tính hoặc sửa cây con trên node hệ thống chỉ đọc.
- Một node chỉ có một node cha hiện tại; khi gắn lại, phải gỡ bỏ quan hệ cũ trước. Loại node mà NodeContainer tiếp nhận cần được xác nhận theo interface.
- Việc AttributeUpdater và thuộc tính trạng thái cùng cập nhật một giá trị sẽ tạo ra nhiều bên ghi; cần xác định rõ bên nào sở hữu trạng thái.
- Callback sự kiện dùng arrow function để giữ đúng this mong muốn; TouchEvent, ClickEvent và GestureEvent không thể tùy tiện thay thế lẫn nhau.
- Độ ưu tiên cử chỉ, nhóm song song/loại trừ lẫn nhau, nhấn giữ và kéo thả cần được nghiệm thu trong tương tác thực tế; không chỉ kiểm tra thao tác nhấn rồi kết luận kéo thả hoạt động.
- Việc dọn dẹp trạng thái kéo thả hoặc cử chỉ phải bao phủ cả trường hợp hủy và kết thúc, không được chỉ phụ thuộc vào một luồng duy nhất là onDragLeave.

[API mở rộng](../quick-apis/14-extension.md) · [Cử chỉ](../quick-apis/10-gesture.md)
