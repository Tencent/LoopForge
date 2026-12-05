## 16. Tra cứu nhanh các kiểu Enum

> Nguồn: phiên bản mới `hmos-arkui-develop-skill`; xem phạm vi tích hợp và phiên bản tại [Cổng vào cơ sở tri thức](../index.md).

Bảng này giữ lại các tên thường dùng và lược bỏ các giá trị số chưa được đối chiếu từng mục. Cột API là thông tin phân loại phiên bản từ tài liệu tham chiếu gốc, không đảm bảo mọi thành viên trên từng dòng đều tồn tại ở phiên bản đó; với các thành viên enum bổ sung mới, hãy tra cứu trong khai báo mục tiêu.


> **Chỉ mục thành phần**: `Bố cục`, `Thành phần`, `Cử chỉ`, `Hoạt ảnh`, `Hiệu ứng`

### Bố cục

| Enum | Giá trị | API |
|------|---------|-----|
| Alignment | TopStart, Top, TopEnd, Start, Center, End, BottomStart, Bottom, BottomEnd | 7 |
| FlexAlign | Start, Center, End, SpaceBetween, SpaceAround, SpaceEvenly | 7 |
| FlexDirection | Row, RowReverse, Column, ColumnReverse | 7 |
| FlexWrap | NoWrap, Wrap, WrapReverse | 7 |
| ItemAlign | Auto, Start, Center, End, Stretch, Baseline | 7 |
| VerticalAlign | Top, Center, Bottom | 7 |
| HorizontalAlign | Start, Center, End | 7 |
| Axis | Vertical, Horizontal | 7 |
| Direction | Ltr, Rtl, Auto | 7 |
| ScrollDirection | Vertical, Horizontal, None, FREE | 7 |
| EdgeEffect | Spring, Fade, None | 7 |
| BarState | Off, Auto, On | 7 |

### Thành phần

| Enum | Giá trị | API |
|------|---------|-----|
| ButtonType | Capsule, Circle, Normal, ROUNDED_RECTANGLE | 7/15 |
| ImageFit | Contain, Cover, Auto, Fill, ScaleDown, None | 7 |
| **ImageRenderMode** | **Original, Template** | 7 |
| InputType | Normal, Number, PhoneNumber, Email, Password, NUMBER_PASSWORD, USER_NAME, NEW_PASSWORD, NUMBER_DECIMAL, URL | 7 |
| SliderStyle | OutSet, InSet | 7 |
| ToggleType | Checkbox, Switch, Button | 7 |
| ProgressType | Linear, Ring, Eclipse, ScaleRing, Capsule | 7 |
| **DataPanelType** | **Circle, Line** | 7 |
| TextAlign | Start, Center, End, Justify | 7 |
| TextOverflow | None, Clip, Ellipsis, Marquee | 7 |
| FontWeight | Lighter, Normal, Regular, Medium, Bold, Bolder | 7 |
| FontStyle | Normal, Italic | 7 |
| TextDecorationType | None, Underline, Overline, LineThrough | 7 |
| LineCapStyle | Butt, Round, Square | 7 |
| Visibility | Visible, Hidden, None | 7 |
| CopyOptions | None, InApp, LocalDevice, CrossDevice | 9 |
| EnterKeyType | Go, Search, Send, Next, Done, PREVIOUS, NEW_LINE | 7 |
| PanelType | Minibar, Foldable, Temporary | 7 |
| BarMode | Scrollable, Fixed | 7 |
| BarPosition | Start, End | 7 |
| NavigationMode | Stack, Split, Auto | 9 |
| EllipsisMode | HEAD, CENTER, TAIL | 11 |
| WordBreak | NORMAL, BREAK_ALL, BREAK_WORD | 11 |

> **Lưu ý các tên enum dễ nhầm lẫn:**
> - Tên thuộc tính là `.renderMode()`, enum là `ImageRenderMode` (không phải ImageRenderingMode)
> - DataPanelType là `Circle/Line` (không phải Close/Ring)
> - `Sticky.Normal` (không phải StickyStyle.Normal, enum StickyStyle không tồn tại)
> - `TextInputStyle` không có giá trị `Normal`, không sử dụng `.style(TextInputStyle.Normal)`
> - Hướng dưới-phải của `GradientDirection` ở API 24 là `RightBottom`, dưới-trái là `LeftBottom`; không nhầm lẫn với BottomRight/BottomLeft của Placement

### Cử chỉ

| Enum | Giá trị | API |
|------|---------|-----|
| GestureMode | Sequence, Parallel, Exclusive | 7 |
| PanDirection | All, Horizontal, Vertical, Left, Right, Up, Down | 7 |
| SwipeDirection | All, Horizontal, Vertical | 7 |
| TouchType | Down, Up, Move, Cancel | 7 |

### Hoạt ảnh

| Enum | Giá trị | API |
|------|---------|-----|
| AnimationStatus | Initial, Running, Paused, Stopped | 7 |
| PlayMode | Normal, Reverse, Alternate, AlternateReverse | 7 |
| FillMode | None, Forwards, Backwards, Both | 7 |
| Curve | Linear, Ease, EaseIn, EaseOut, EaseInOut, FastOutSlowIn, LinearOutSlowIn, FastOutLinearIn, ExtremeDeceleration, Sharp, Rhythm, Smooth, Friction | 7 |

### Hiệu ứng

| Enum | Giá trị | API |
|------|---------|-----|
| BlurStyle | Thin, Regular, Thick, BACKGROUND_THIN, BACKGROUND_REGULAR, BACKGROUND_THICK | 9 |
| ImageRepeat | NoRepeat, X, Y, XY | 7 |
| HoverEffect | Auto, Scale, Highlight, None | 8 |
| HitTestMode | Default, Block, Transparent, None | 9 |
| RenderFit | TOP_LEFT, TOP, TOP_RIGHT, LEFT, CENTER, RIGHT, BOTTOM_LEFT, BOTTOM, BOTTOM_RIGHT | 10 |
| BorderStyle | Dotted, Dashed, Solid | 7 |
| SafeAreaType | SYSTEM, CUTOUT, KEYBOARD | 10 |
| KeyboardAvoidMode | OFFSET, RESIZE, RESIZE_ONLY | 11 |
