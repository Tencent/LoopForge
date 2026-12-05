## 4. Bộ chọn

> Nguồn: phiên bản mới `hmos-arkui-develop-skill`; xem tích hợp và phạm vi phiên bản tại [Cổng kho tri thức](../index.md).

Các trường hàm tạo và thuộc tính nối chuỗi được tách riêng; dưới đây là tóm tắt các điểm vào thường dùng đã đối chiếu theo API 24.

### DatePicker

Các Options thường dùng của `DatePicker(options?: DatePickerOptions)` là start/end/selected (Date). Âm lịch dùng `.lunar(boolean)`; component dùng `.onDateChange(callback)`. `onDateAccept` là trường callback xác nhận của DatePickerDialog, không phải phương thức nối chuỗi của component cùng tên.

### TimePicker

Các trường thường dùng của `TimePicker(options?: TimePickerOptions)` là selected (Date) và format. Chế độ 24 giờ của component dùng `.useMilitaryTime(boolean)`, còn TimePickerDialogOptions có thể chứa trường cùng tên.

### TextPicker

`TextPicker(options?: TextPickerOptions)` cần chọn kiểu range theo dữ liệu thực tế. range có thể là danh sách chuỗi, danh sách nhiều cột, tài nguyên hoặc mảng nội dung tương ứng; selected có thể là number hoặc number[], kiểu của value cũng thay đổi theo chế độ chọn. Trong callback `.onChange`, không được tự ý thu hẹp kiểu hợp (union type) thành giá trị đơn.

### PatternLock

`PatternLock(controller?: PatternLockController)` truyền trực tiếp controller. sideLength, circleRadius, regularColor, selectedColor, activeColor, pathColor và các thuộc tính tương tự là thuộc tính của component, không thể coi như trường hàm tạo PatternLockOptions vốn không tồn tại. Xử lý mẫu hình theo kết quả number[] của `.onPatternComplete`.

Giá trị mặc định cụ thể, tính tùy chọn của callback và các nạp chồng (overload) mới lấy theo SDK mục tiêu.
