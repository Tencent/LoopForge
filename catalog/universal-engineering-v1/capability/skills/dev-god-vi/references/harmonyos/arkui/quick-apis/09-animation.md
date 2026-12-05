## 9. API Hoạt ảnh

> Nguồn: `hmos-arkui-develop-skill` bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng cơ sở tri thức](../index.md).


> **Chỉ mục thành phần**: `Hoạt ảnh thuộc tính`, `Đường cong hoạt ảnh`, `Hoạt ảnh chuyển cảnh`, `Hoạt ảnh khung hình`

### Hoạt ảnh thuộc tính

| API | Chữ ký | Mô tả tham số |
|-----|------|---------|
| **animateTo** | `animateTo(value: AnimateParam, event: () => void)` | Hoạt ảnh tường minh |

> **Ngữ nghĩa cốt lõi**: Bên trong closure `event` bắt buộc phải đặt **thay đổi trạng thái** (như `this.width = 200`), framework sẽ tự động chèn hoạt ảnh chuyển tiếp cho các thay đổi trạng thái bên trong closure. Nếu không đặt thay đổi trạng thái trong closure thì sẽ không có hiệu ứng hoạt ảnh.
>
> **Cách viết khuyến nghị**: `this.getUIContext()?.animateTo({ duration: 1000, curve: Curve.EaseOut }, () => { this.widthSize = 200 })`
>
> **Lưu ý**: animateTo toàn cục đã bị ngừng hỗ trợ từ API 18, khuyến nghị gọi qua `this.getUIContext().animateTo()`. Thời điểm kích hoạt hoạt ảnh cần đảm bảo node đã được gắn và vẫn còn hiệu lực; xác minh theo vòng đời và phiên bản mục tiêu.
| **animateToImmediately** | `uiContext.animateToImmediately(param: AnimateParam, processor)` | Phát ngay lập tức |
| **.animation** | `.animation(value: AnimateParam)` | Hoạt ảnh thuộc tính ngầm định (dạng chuỗi) |
| **keyframeAnimateTo** | `uiContext.keyframeAnimateTo(param: KeyframeAnimateParam, keyframes: Array<KeyframeState>)` | Hoạt ảnh khung hình chính |

> **Ràng buộc quan trọng**: `.animation()` bắt buộc phải đặt **sau thuộc tính được tạo hoạt ảnh**, vị trí trong chuỗi ảnh hưởng đến các thuộc tính đứng trước mà nó bao phủ. Cần kiểm tra phạm vi ảnh hưởng theo thứ tự chuỗi hiện tại, không mặc định rằng nó tác động lên mọi thuộc tính ở bất kỳ vị trí nào trong chuỗi.

**AnimateParam:**

| Tham số | Kiểu | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| duration | number | 1000 | Thời lượng (ms) |
| curve | Curve \| string \| ICurve | Ease | Enum hợp lệ, chuỗi đường cong hoặc đối tượng đường cong |
| delay | number | 0 | Độ trễ (ms) |
| iterations | number | 1 | Số lần lặp |
| playMode | PlayMode | Normal | Chế độ phát |
| tempo | number | 1.0 | Tốc độ |
| onFinish | () => void | — | Callback khi hoàn thành |

### Đường cong hoạt ảnh

> **Lưu ý:** `curves.springCurve` cần **4 tham số** `(velocity, mass, stiffness, damping)`, ví dụ `curves.springCurve(10, 1, 228, 30)`, không thể chỉ truyền 2 tham số. Không tồn tại `curves.easeInOut()`, với easing hãy dùng `curves.initCurve(Curve.EaseInOut)`.
>
> **Phân biệt namespace**: `curves.*` (như curves.springCurve) cần `import { curves } from '@kit.ArkUI'`; `Curve.*` (như Curve.EaseInOut) là enum toàn cục, không cần import.

| Đường cong | Chữ ký | Mô tả |
|------|------|------|
| **Đường cong cài sẵn** | `Curve.Linear/Ease/EaseIn/EaseOut/EaseInOut/FastOutSlowIn/...` | 13 loại cài sẵn |
| **Bezier** | `curves.cubicBezierCurve(x1,y1,x2,y2)` | Bezier bậc ba |
| **Lò xo** | `curves.springCurve(velocity,mass,stiffness,damping)` | **Bắt buộc 4 tham số**, cần `import { curves } from '@kit.ArkUI'` |
| **Chuyển động lò xo** | `curves.springMotion(response?,dampingFraction?,velocity?)` | Chuyển động vật lý lò xo |
| **Lò xo phản hồi** | `curves.responsiveSpringMotion(response?,dampingFraction?,velocity?)` | Phản hồi |
| **Lò xo nội suy** | `curves.interpolatingSpring(velocity,mass,stiffness,damping)` | Lò xo nội suy |
| **Tùy chỉnh** | `curves.customCurve(interpolate: (t) => number)` | Tùy chỉnh |
| **Khởi tạo đường cong** | `curves.initCurve(Curve.EaseInOut)` | Lấy instance đường cong cài sẵn |

### Hoạt ảnh chuyển cảnh

| API | Chữ ký | Mô tả |
|-----|------|------|
| **.transition** | `.transition(value: TransitionEffect \| TransitionOptions)` | Chuyển tiếp xuất hiện/biến mất |
| **TransitionEffect** | `OPACITY / SLIDE / IDENTITY` cùng các factory `opacity/translate/scale/rotate/move/asymmetric` | Có thể kết hợp |

### Cách dùng kết hợp TransitionEffect

Kết hợp dạng chuỗi nhiều hiệu ứng chuyển cảnh qua `.combine()`, chỉ định tham số hoạt ảnh qua `.animation()`:

```typescript
// 组合多个效果
TransitionEffect.OPACITY
  .combine(TransitionEffect.scale({ x: 0, y: 0 }))
  .combine(TransitionEffect.rotate({ angle: 90 }))
  .animation({ duration: 300, curve: Curve.Friction })

// 非对称转场（出现和消失不同效果）
TransitionEffect.asymmetric(
  TransitionEffect.scale({ x: 0, y: 0 }),  // 出现效果
  TransitionEffect.rotate({ angle: 90 })    // 消失效果
)

// 从边缘滑入
TransitionEffect.move(TransitionEdge.END)  // TransitionEdge: TOP/BOTTOM/START/END
```

Hiệu ứng khả dụng: OPACITY, SLIDE, scale({x,y}), rotate({angle}), opacity(value), translate({x,y}), move(TransitionEdge), asymmetric(appear, disappear)
Phương thức kết hợp: gọi chuỗi `.combine(otherEffect)`
Tham số hoạt ảnh: `.animation({ duration, curve, delay })` có thể gắn vào bất kỳ hiệu ứng nào

| **.sharedTransition** | `.sharedTransition(id, options?)` | Chuyển cảnh phần tử dùng chung |
| **.geometryTransition** | `.geometryTransition(id, options?)` | Chuyển cảnh hình học |
| **PageTransition** | `PageTransitionEnter / PageTransitionExit` | Chuyển cảnh trang |

### Cách dùng PageTransition cho trang Router hiện có

Đối chiếu cảnh báo ngừng hỗ trợ theo phiên bản mục tiêu; không ép buộc di chuyển kiến trúc điều hướng trang chỉ vì ví dụ này.

```typescript
// 页面入场
PageTransitionEnter({ duration: 500, curve: Curve.EaseOut })
  .slide(SlideEffect.Right)

// 页面出场
PageTransitionExit({ duration: 500, curve: Curve.EaseIn })
  .slide(SlideEffect.Left)
```

Enum SlideEffect: Left / Right / Up / Down

### Hoạt ảnh khung hình

| API | Chữ ký | Mô tả |
|-----|------|------|
| **Animator** | `animator.create({duration, easing, delay, fill, direction, iterations, begin, end})` | Tạo hoạt ảnh |
| **AnimatorResult** | `.play()` `.pause()` `.cancel()` `.reverse()` `.finish()` | Phương thức điều khiển |

---
