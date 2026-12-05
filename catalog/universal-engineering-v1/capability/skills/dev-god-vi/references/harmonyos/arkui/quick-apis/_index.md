# Chỉ mục tra cứu nhanh tham số ArkUI API

> Mỗi phân loại là một tệp độc lập, đọc theo nhu cầu. Mỗi thành phần được trình bày dưới dạng thẻ. Bảng hàm tạo và thuộc tính sẽ lược bỏ các nạp chồng (overload); khi thêm lời gọi mới cần đối chiếu kiểu thực tế và phiên bản API tối thiểu của SDK mục tiêu; không thể coi tóm tắt định vị là khai báo đầy đủ.

## Cách tra cứu (tránh đọc toàn bộ tệp lớn)

**Tra cứu API thành phần cụ thể** (Row / List / Text / Navigation và các thành phần tương tự):
- **Tệp lớn** (01-layout 24KB / 02-basic 28KB): Tra tệp chứa thành phần trong phần "Chỉ mục thành phần", sau đó chạy `rg -n -A 45 "^### 组件名" <文件>` để lấy thẻ (thẻ dài 30–50 dòng). Chỉ đọc đến tiêu đề tiếp theo, tránh tải các thẻ không liên quan vào ngữ cảnh.
- **Tệp nhỏ** (<5KB, như 03/04/05/07/11/12): Chỉ cần Read trực tiếp toàn bộ tệp phân loại, tiết kiệm hơn so với đi qua chỉ mục.
- **Đã biết tệp chứa thành phần**: Chạy trực tiếp `rg -n -A 45 "^### 组件名" <文件>` để lấy thẻ, có thể bỏ qua chỉ mục này.

**Tra cứu chủ đề / kiểu liệt kê / tên tài nguyên** (hoạt ảnh / cử chỉ / bộ trang trí / kiểu liệt kê / sys.symbol):
- Các tệp 08/09/10/14/16 khá nhỏ (<5KB), trực tiếp Read hoặc Grep theo từ khóa chủ đề
- 17-resources (bảng tên sys.symbol / sys.color 50KB): dùng `rg -n "图标名或颜色名" 17-resources.md` để định vị, không đọc toàn bộ tệp

## Tệp phân loại

| Tệp | Phân loại | Kích thước |
|------|------|------|
| [01-layout.md](01-layout.md) | 1. Container bố cục | 24KB |
| [02-basic-components.md](02-basic-components.md) | 2. Thành phần cơ bản | 28KB |
| [03-data-display.md](03-data-display.md) | 3. Thành phần hiển thị dữ liệu | 3KB |
| [04-selectors.md](04-selectors.md) | 4. Thành phần bộ chọn | 2KB |
| [05-media.md](05-media.md) | 5. Thành phần đa phương tiện và vẽ đồ họa | 3KB |
| [06-advanced.md](06-advanced.md) | 6. Thành phần nâng cao/tổ hợp | 2KB |
| [07-security.md](07-security.md) | 7. Thành phần bảo mật | <1KB |
| [08-state-decorators.md](08-state-decorators.md) | 8. Bộ trang trí quản lý trạng thái | 5KB |
| [09-animation.md](09-animation.md) | 9. API hoạt ảnh | 5KB |
| [10-gesture.md](10-gesture.md) | 10. Cử chỉ và sự kiện | 3KB |
| [11-dialog-menu.md](11-dialog-menu.md) | 11. Hộp thoại/Menu/Modal | 5KB |
| [12-navigation.md](12-navigation.md) | 12. Điều hướng và định tuyến | 3KB |
| [13-rendering.md](13-rendering.md) | 13. Kiểm soát kết xuất | <1KB |
| [14-extension.md](14-extension.md) | 14. Mở rộng tùy chỉnh | 1KB |
| [15-theme-style.md](15-theme-style.md) | 15. Chủ đề và kiểu dáng | <1KB |
| [16-enums.md](16-enums.md) | 16. Tra cứu nhanh kiểu liệt kê | 4KB |
| [17-resources.md](17-resources.md) | 17. Tên tài nguyên hệ thống (sys.symbol / sys.color) | Tra cứu theo tên |
| [18-error-code.md](18-error-code.md) | 18. Chẩn đoán lỗi và định vị quy tắc | Tệp nhỏ |

## Chỉ mục thành phần (định vị tệp chứa thẻ theo tên thành phần)

> Dùng `rg -n -A 45 "^### 组件名" <文件>` để lấy thẻ.

**01-layout.md** — Container bố cục
Row / Column / Flex / Stack / List / ListItem / ListItemGroup / Grid / GridRow / GridCol / WaterFlow / Scroll / Tabs / TabContent / Swiper / RelativeContainer (bao gồm cách dùng cốt lõi) / SideBarContainer / Panel / Refresh / Badge / Counter / AlphabetIndexer

**02-basic-components.md** — Thành phần cơ bản
Text / Span / ImageSpan / SymbolSpan·SymbolGlyph / TextInput / TextArea / Button / Image / Slider / Toggle / Radio / Checkbox / CheckboxGroup / Progress / Rating / LoadingProgress / Search / Select

**03-data-display.md** — Hiển thị dữ liệu
Gauge / DataPanel / QRCode / CalendarPicker·TextClock·TextTimer

**04-selectors.md** — Bộ chọn
DatePicker / TimePicker / TextPicker / PatternLock

**05-media.md** — Đa phương tiện và vẽ đồ họa
Video / Canvas·Shape

**07-security.md** — Bảo mật
SaveButton / PasteButton

**11-dialog-menu.md** — Hộp thoại/Menu/Modal
API hộp thoại / CustomDialogController / Menu / Popup / Modal

**12-navigation.md** — Điều hướng và định tuyến
Navigation / NavPathStack / NavDestination / Router

## Tệp theo chủ đề (tra cứu theo từ khóa chủ đề, không có thẻ thành phần đơn lẻ)

| Tệp | Chủ đề |
|------|------|
| 08-state-decorators.md | Bộ trang trí V1/V2, API trạng thái toàn cục |
| 09-animation.md | Hoạt ảnh thuộc tính / Đường cong hoạt ảnh / Hoạt ảnh chuyển tiếp / TransitionEffect / PageTransition / Hoạt ảnh khung hình |
| 10-gesture.md | Cử chỉ cơ bản / Cử chỉ tổ hợp / Gắn kết cử chỉ / Sự kiện chung / Sự kiện kéo thả |
| 14-extension.md | Nhóm Modifier / Nút tùy chỉnh |
| 16-enums.md | Kiểu liệt kê bố cục / thành phần / cử chỉ / hoạt ảnh / hiệu ứng |
| 17-resources.md | Các loại biểu tượng sys.symbol / 128 màu sys.color (định vị theo tên bằng Grep) |
