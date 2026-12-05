# UI khai báo build()

Vùng mô tả UI của `build()` không tương đương với thân hàm thông thường. Hãy đặt khai báo biến cục bộ, log, request và cập nhật trạng thái vào phương thức thành viên, sự kiện hoặc vòng đời phù hợp; các phép tính thuần túy trong tham số UI có thể gọi phương thức thông thường.

- Nút gốc của trang và nút gốc của component tùy chỉnh tuân thủ ràng buộc component của phiên bản mục tiêu; `@Entry` thường yêu cầu một container gốc duy nhất. ForEach/LazyForEach là điều khiển kết xuất, không được coi là container thực thể có kích thước.
- Chọn component theo điều kiện dùng `if/else`. **Có thể sử dụng biểu thức ba ngôi trong tham số khởi tạo hoặc giá trị thuộc tính**, ví dụ `Text(this.ready ? '完成' : '处理中')`; không mở rộng quy tắc “không thể dùng biểu thức ba ngôi thay thế câu lệnh component UI” thành cấm dùng biểu thức ba ngôi ở mọi vị trí.
- Trong luồng kết xuất, không ghi trực tiếp vào trạng thái và cũng không gọi phương thức có ghi trạng thái. `this.items.sort()` sửa đổi mảng tại chỗ; khi cần sắp xếp để hiển thị, hãy sử dụng dữ liệu dẫn xuất không làm thay đổi trạng thái nguồn.
- Chọn một trong hai mẫu `Button('确定')` hoặc `Button() { Text('确定') }`; không truyền đồng thời cả label và children.
- `@Builder` tạo ra đoạn UI, không trả về đối tượng component có thể nối chuỗi thuộc tính. Khi cần thuộc tính sự kiện/bố cục, hãy áp dụng lên component bên trong hoặc container bao ngoài.
- Vòng lặp lồng nhau dùng các tên có ngữ nghĩa như row/cell để dễ bảo trì; việc che khuất tên có hợp lệ hay không cần căn cứ vào phạm vi và chẩn đoán biên dịch, không coi việc đổi tên là cách sửa cho mọi lỗi lồng nhau.

[Bố cục](12-layout.md) · [Kết xuất](06-rendering.md)
