# ReferenceError: Tham chiếu và khởi tạo

Biên tập lại từ tệp tri thức cùng tên ở thượng nguồn; trước tiên tuân thủ [Quy ước bằng chứng và nguồn](index.md).

| Manh mối | Ứng viên và xác nhận | Sửa lỗi tối thiểu | Kiểm tra lại |
| --- | --- | --- | --- |
| `missing @Provide property` / `Fail to resolve @Consume` | Trên chuỗi tổ tiên thực tế của component thiếu provider khớp; tên/bí danh, vị trí gắn hoặc thứ tự khởi tạo có thể không khớp | Đối chiếu SDK đó với phiên bản quản lý trạng thái hiện tại, sửa lại quan hệ giữa bên cung cấp đáng lẽ phải sở hữu dữ liệu và bên tiêu thụ | Vào trực tiếp, quay lại rồi vào lại, gắn theo điều kiện |
| `duplicate @Provide property` / `override not allowed` | Tên trùng lặp trên chuỗi tổ tiên thực tế xung đột với cấu hình decorator hiện tại | Sau khi xác nhận mục đích chia sẻ dữ liệu thì đổi bí danh hoặc xóa phần trùng lặp; không xóa trạng thái nghiệp vụ chỉ dựa theo mục từ | Nhiều thực thể và component lồng nhau, xác nhận đối tượng đồng bộ chính xác |
| `is not initialized` | Truy cập trước khi khởi tạo, phụ thuộc vòng hoặc luồng vòng đời không đầy đủ | Sửa thứ tự gán và sử dụng; phân biệt giữa "chưa sẵn sàng" và giá trị rỗng được nghiệp vụ cho phép | Khởi động lạnh, bất đồng bộ chậm, hủy và tạo lại |
| `<name> is not defined` | Vấn đề về phạm vi, nhập ký hiệu, phiên bản sản phẩm build hoặc nhánh điều kiện | Truy ngược theo stack ứng dụng để kiểm tra khai báo và sản phẩm build, không dùng biến toàn cục tùy ý để thay thế | Điểm vào ban đầu, các nhánh điều kiện liên quan |

Quy tắc của `@Provide` / `@Consume` không thể áp dụng trực tiếp cho các decorator quản lý trạng thái khác; khả năng ghi đè, bí danh và giá trị mặc định cần căn cứ theo SDK thực tế và khai báo trong mã nguồn. Bảo vệ giá trị rỗng chỉ là bản sửa lỗi hoàn chỉnh khi nghiệp vụ cho phép trạng thái đó và UI/bên gọi có thể xử lý đúng.

Manh mối về `super()` trong hàm tạo xem tại [Bảng tổng hợp](fault-mode-library.md).
