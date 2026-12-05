## 5. Thành phần đa phương tiện và vẽ đồ họa

> Nguồn: phiên bản mới `hmos-arkui-develop-skill`; xem phạm vi phiên bản và tích hợp tại [Cổng kho tri thức](../index.md).

### Video

Thành phần phát video.

**Hàm tạo:** `Video(value: VideoOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| src | string \| Resource | Có | — | Nguồn video |
| currentProgressRate | number \| PlaybackSpeed | Không | 1 | Tốc độ phát |
| previewUri | string \| Resource \| PixelMap | Không | — | Ảnh xem trước |
| controller | VideoController | Không | — | Bộ điều khiển |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .muted | `.muted(value: boolean)` | false | Tắt tiếng |
| .autoPlay | `.autoPlay(value: boolean)` | false | Tự động phát |
| .controls | `.controls(value: boolean)` | true | Hiển thị thanh điều khiển |
| .loop | `.loop(value: boolean)` | false | Phát lặp lại |
| .objectFit | `.objectFit(value: ImageFit)` | Cover | Chế độ lấp đầy |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onStart | `.onStart(event: () => void)` | Bắt đầu phát |
| .onPause | `.onPause(event: () => void)` | Tạm dừng |
| .onFinish | `.onFinish(event: () => void)` | Phát xong |
| .onError | `.onError(event: () => void)` | Lỗi |
| .onPrepared | `.onPrepared(callback: Callback<PreparedInfo>)` | Chuẩn bị xong, PreparedInfo có thuộc tính `.duration` (giây) |
| .onSeeking | `.onSeeking(callback: Callback<PlaybackInfo>)` | Kéo thanh tiến trình, PlaybackInfo có thuộc tính `.time` (giây) |
| .onUpdate | `.onUpdate(callback: Callback<PlaybackInfo>)` | Cập nhật tiến trình phát, PlaybackInfo có thuộc tính `.time` (giây) |

> Lưu ý: Tham số callback của onUpdate/onPrepared là **đối tượng**, không phải number. Không tồn tại onTimeUpdate.
> Tên kiểu callback và tính tùy chọn tuân theo khai báo onUpdate của SDK mục tiêu, không ghép kiểu từ các ví dụ của những phiên bản khác nhau.

---

### Tra cứu nhanh vẽ Canvas / Shape

| Thành phần/Giao diện | Chữ ký hàm tạo | Phương thức/Thuộc tính cốt lõi |
|-----------|---------|-------------|
| **Canvas** | `Canvas(context?: CanvasRenderingContext2D)` | Sử dụng theo dạng thành phần con, context cung cấp liên kết 2D |
| **CanvasRenderingContext2D** | `new CanvasRenderingContext2D(settings?)` | `fillRect/strokeRect/clearRect/drawImage/fillText/strokeText/arc/beginPath/closePath/moveTo/lineTo/bezierCurveTo/quadraticCurveTo/rotate/scale/translate/save/restore/clip/createLinearGradient/createRadialGradient` |
| **OffscreenCanvas** | `new OffscreenCanvas(width, height)` | Kết xuất ngoài màn hình (offscreen rendering) |
| **Path2D** | `new Path2D()` | `addPath/arc/arcTo/bezierCurveTo/ellipse/lineTo/moveTo/quadraticCurveTo/rect` |
| **Shape** | `Shape()` / `Shape(pixelMap)` | `.viewPort(...)` `.fill()` `.stroke()` `.strokeWidth()` `.strokeDashArray()` `.strokeLineCap()` `.antiAlias()` |
| **Rect** | `Rect(options?)` | `.width()` `.height()` `.radiusWidth()` `.radiusHeight()` `.fill()` `.stroke()` |
| **Circle** | `Circle(options?)` | `.width()` `.height()` `.fill()` `.stroke()` |
| **Ellipse** | `Ellipse(options?)` | `.width()` `.height()` `.fill()` `.stroke()` |
| **Line** | `Line(options?)` | `.startPoint()` `.endPoint()` `.fill()` `.stroke()` `.strokeWidth()` |
| **Polyline** | `Polyline(options?)` | `.points(Array\<Point\>)` `.fill()` `.stroke()` |
| **Polygon** | `Polygon(options?)` | `.points(Array\<Point\>)` `.fill()` `.stroke()` |
| **Path** | `Path(options?)` | `.commands(string)` `.fill()` `.stroke()` |

---
