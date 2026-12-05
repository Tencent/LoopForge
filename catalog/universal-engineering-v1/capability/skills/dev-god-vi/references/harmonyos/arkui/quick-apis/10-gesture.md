## 10. Cử chỉ và Sự kiện

> Nguồn: `hmos-arkui-develop-skill` bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng vào kho tri thức](../index.md).


> **Chỉ mục thành phần**: `Cử chỉ cơ bản`, `Cử chỉ tổ hợp`, `Liên kết cử chỉ`, `Sự kiện chung`, `Sự kiện kéo thả`

### Cử chỉ cơ bản

| Cử chỉ | Chữ ký hàm tạo | Tham số |
|------|---------|------|
| **TapGesture** | `TapGesture(options?)` | `count?:1` `fingers?:1` |
| **LongPressGesture** | `LongPressGesture(options?)` | `fingers?:1` `repeat?:true` `duration?:500` |
| **PanGesture** | `PanGesture(options?)` | `fingers?:1` `distance?:5vp` `direction?:All` |
| **PinchGesture** | `PinchGesture(options?)` | `fingers?:2` `distance?:3vp` |
| **RotationGesture** | `RotationGesture(options?)` | `fingers?:2` `angle?:1deg` |
| **SwipeGesture** | `SwipeGesture(options?)` | `fingers?:1` `direction?:All` `speed?:100` |

### Cử chỉ tổ hợp

| Loại | Chữ ký | Mô tả |
|------|------|------|
| **GestureGroup** | `GestureGroup(mode: GestureMode, ...gestures)` | Sequence/Parallel/Exclusive |

### Liên kết cử chỉ

| Phương thức | Mô tả |
|------|------|
| `.gesture(gesture, mask?)` | Liên kết cử chỉ (ưu tiên thành phần con) |
| `.priorityGesture(gesture, mask?)` | Ưu tiên hơn thành phần con |
| `.parallelGesture(gesture, mask?)` | Song song với thành phần con |

### Sự kiện chung

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onClick | `.onClick((event: ClickEvent) => void)` | Nhấp, ClickEvent: {x,y,timestamp,target,source} |
| .onTouch | `.onTouch((event: TouchEvent) => void)` | Chạm, TouchEvent: {touches,changedTouches,type} |
| .onHover | `.onHover((isHover, event) => void)` | Di chuột qua |
| .onMouse | `.onMouse((event: MouseEvent) => void)` | Sự kiện chuột |
| .onKeyEvent | `.onKeyEvent((event: KeyEvent) => void)` | Sự kiện phím |
| .onFocus | `.onFocus(() => void)` | Nhận tiêu điểm |
| .onBlur | `.onBlur(() => void)` | Mất tiêu điểm |
| .onAppear | `.onAppear(() => void)` | Gắn (mount) |
| .onDisappear | `.onDisappear(() => void)` | Gỡ (unmount) |
| .onAreaChange | `.onAreaChange((oldValue, newValue) => void)` | Thay đổi vùng |
| .onSizeChange | `.onSizeChange((oldValue, newValue) => void)` | Thay đổi kích thước |
| .onVisibleAreaChange | `.onVisibleAreaChange(ratios, callback)` | Thay đổi vùng hiển thị hình học, xem callback và nạp chồng trong SDK mục tiêu |

### Sự kiện kéo thả

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onDragStart | `.onDragStart((event) => CustomBuilder \| DragItemInfo)` | Bắt đầu kéo |
| .onDragEnter | `.onDragEnter((event) => void)` | Kéo vào |
| .onDragMove | `.onDragMove((event) => void)` | Di chuyển |
| .onDragLeave | `.onDragLeave((event) => void)` | Rời khỏi |
| .onDrop | `.onDrop((event) => void)` | Thả |
| .onDragEnd | `.onDragEnd((event) => void)` | Kết thúc |

---
