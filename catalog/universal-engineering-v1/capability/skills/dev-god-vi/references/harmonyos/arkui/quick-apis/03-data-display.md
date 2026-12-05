## 3. Thành phần hiển thị dữ liệu

> Nguồn: `hmos-arkui-develop-skill` phiên bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng vào kho tri thức](../index.md).


> **Chỉ mục thành phần**: `Gauge`, `DataPanel`, `QRCode`, `Tra cứu nhanh CalendarPicker / TextClock / TextTimer`

### Gauge

Thành phần đồng hồ đo.

**Khởi tạo:** `Gauge(options: GaugeOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| value | number | Có | — | Giá trị hiện tại |
| min | number | Không | 0 | Giá trị nhỏ nhất |
| max | number | Không | 100 | Giá trị lớn nhất |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .value | `.value(value: number)` | — | Giá trị hiện tại |
| .startAngle | `.startAngle(value: number)` | 0 | Góc bắt đầu |
| .endAngle | `.endAngle(value: number)` | 360 | Góc kết thúc |
| .colors | `.colors(value: Array)` | — | Phân đoạn màu |
| .strokeWidth | `.strokeWidth(value: Length)` | 4vp | Độ rộng nét |
| .description | `.description(value: CustomBuilder)` | — | Vùng mô tả |
| .trackShadow | `.trackShadow(value: ShadowOptions)` | — | Đổ bóng rãnh |
| .indicator | `.indicator(value: GaugeIndicatorOptions)` | — | Bộ chỉ thị |

---

### DataPanel

Bảng dữ liệu.

**Khởi tạo:** `DataPanel(options: DataPanelOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| values | number[] | Có | — | Giá trị dữ liệu (tối đa 9 mục) |
| max | number | Không | 100 | Giá trị lớn nhất |
| type | DataPanelType | Không | Circle | Loại (Line/Circle) |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .closeEffect | `.closeEffect(value: boolean)` | false | Tắt hiệu ứng động |
| .valueColors | `.valueColors(value: Array\<ResourceColor \| LinearGradient\>)` | — | Màu dữ liệu |
| .trackBackgroundColor | `.trackBackgroundColor(value: ResourceColor)` | — | Màu nền rãnh |
| .strokeWidth | `.strokeWidth(value: Length)` | 24vp | Độ rộng nét |
| .trackShadow | `.trackShadow(value: ShadowOptions)` | — | Đổ bóng rãnh |

---

### QRCode

Thành phần mã QR.

**Khởi tạo:** `QRCode(value: string)`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .color | `.color(value: ResourceColor)` | Black | Màu mã QR |
| .backgroundColor | `.backgroundColor(value: ResourceColor)` | White | Màu nền |
| .contentOpacity | `.contentOpacity(value: number)` | 1.0 | Độ mờ đục nội dung |

---

### Tra cứu nhanh CalendarPicker / TextClock / TextTimer

| Thành phần | Chữ ký khởi tạo | Thuộc tính cốt lõi | Sự kiện cốt lõi |
|------|---------|---------|---------|
| **CalendarPicker** | `CalendarPicker(options?: CalendarPickerOptions)` | `.selectedDate(Date)` `.edgeAlign(CalendarAlign)` `.startDate(Date)` `.endDate(Date)` | `.onDateChange(callback)` |
| **TextClock** | `TextClock(options?: {timeZoneOffset?, is24Hour?})` | `.format(string)` | `.onDateChange(callback)` |
| **TextTimer** | `TextTimer(options?: {isCountDown?, count?, controller?})` | `.format(string)` `.fontColor()` `.fontSize()` | `.onTimer(callback)` |

---
