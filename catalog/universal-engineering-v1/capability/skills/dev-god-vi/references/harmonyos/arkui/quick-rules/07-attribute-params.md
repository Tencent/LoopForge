# Thuộc tính, tham số và API dễ nhầm lẫn

Xác nhận component, Options và callback dựa trên khai báo của SDK mục tiêu. Gợi ý `Did you mean` của trình biên dịch chỉ là manh mối, không được áp dụng ngay mà chưa đối chiếu ngữ nghĩa.

| Cách viết/cách hiểu dễ sai | Phân biệt chính xác |
|---|---|
| Button không hỗ trợ fontColor | `Button('文字').fontColor(...)` có thuộc tính tương ứng; style của children tùy chỉnh được thiết lập theo từng component con |
| `TimePicker({ useMilitaryTime: true })` | `useMilitaryTime` là thuộc tính nối chuỗi của component; Options của hộp thoại có trường tương ứng |
| `DatePicker(...).onDateAccept(...)` | Sự kiện của component tách biệt với callback xác nhận của DatePickerDialog; component thường dùng `onDateChange` |
| `MenuItem({ value, icon })` | Options của component thường dùng `content`, `startIcon`, `endIcon`; không nhầm lẫn với các loại menu khác |
| `Shape({ viewPort: ... })` | Hàm tạo Shape tách biệt với phương thức `.viewPort(...)` |
| `Tabs(controller)` | Kiểm tra trường `controller` trong Options |
| `.margin(10, 20)` | Giá trị đơn hoặc Options có các trường như top/right |
| `PersistentStorage.persistProps([{ key, default }])` | Trường tương ứng là `defaultValue` |
| Flex hoàn toàn không hỗ trợ space | Phiên bản mới cho phép `space` nhận `FlexSpaceOptions`, không phải số tùy ý |
| Stack không có phương thức alignContent | Khai báo API 24 có `.alignContent(Alignment)`; không thể mượn justifyContent của Row |
| ListItemGroup không có divider | Khai báo API 24 có `.divider(...)`; phân biệt phạm vi phân cách riêng của List và của nhóm |
| LengthMetrics.vp là bịa đặt | Có thể sử dụng khi SDK mục tiêu hỗ trợ factory này, cần import đúng cách |
| animation curve chỉ có thể dùng enum | Một số khai báo hỗ trợ `Curve \| string \| ICurve`; dùng định dạng hợp lệ, không cấm toàn bộ chuỗi |
| overlay chỉ có thể truyền Builder | Các overload được hỗ trợ bao gồm văn bản hoặc Builder cùng các dạng khác, không thể truyền trực tiếp biểu thức UI component đã thực thi |
| Mọi trường trong Badge style đều bắt buộc | `style` là đối tượng bắt buộc, nhưng các trường như badgeSize/badgeColor có thể có giá trị mặc định |

Không được tự ý thu hẹp kiểu tham số callback. Ví dụ TextPicker có thể trả về `string | string[]` và `number | number[]`; tiến độ phát của Video là đối tượng có trường time; callback trạng thái Popup có isVisible.

Thuộc tính component không dùng chung giữa mọi component: textOverflow Options của Text và tham số tương ứng của ô nhập liệu có thể khác nhau; enum trục phụ của Row/Column cũng khác nhau. Component bảo mật cũng có thể cung cấp tên thuộc tính mà component thông thường không có, như bgColor, nên không thể cấm tên đó trên toàn cục.

Tài nguyên và enum:
- Sử dụng tài nguyên app thực sự tồn tại trong dự án. Cả `app_icon` và `startIcon` đều không mặc nhiên có trong mọi dự án.
- Tài nguyên màu hệ thống giúp thích ứng theme, không nên chỉ vì một lần sai tên mà đổi toàn bộ sang mã hex cứng.
- Các kiểu đầu vào được Image hỗ trợ như Resource/URI/PixelMap cần chọn theo khai báo, không cấm toàn bộ nguồn ảnh dạng chuỗi.
- Bảng ký hiệu hệ thống và bảng enum là manh mối về tên; phiên bản API tối thiểu và chính tả vẫn phải tra cứu trong SDK mục tiêu.

[Component cơ bản](../quick-apis/02-basic-components.md) · [Enum](../quick-apis/16-enums.md) · [Tên tài nguyên](../quick-apis/17-resources.md)
