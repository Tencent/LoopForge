## 12. Điều hướng và định tuyến

> Nguồn: Phiên bản mới `hmos-arkui-develop-skill`; xem tích hợp và phạm vi phiên bản tại [Cổng kho tri thức](../index.md).


> **Chỉ mục thành phần**: `Navigation`, `Thao tác NavPathStack`, `NavDestination`, `Router`

### Navigation

**Hàm tạo:** `Navigation()` / `Navigation(pathStack: NavPathStack)` (còn có các nạp chồng khác tùy theo phiên bản)

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .navDestination | `.navDestination(builder: (name: string, param: unknown) => void)` | — | Ánh xạ đích định tuyến |
| .title | `.title(value: ResourceStr \| CustomBuilder \| NavigationCommonTitle \| NavigationCustomTitle, options?: NavigationTitleOptions)` | — | Tiêu đề |
| .subTitle | `.subTitle(value: string)` | — | Tiêu đề phụ (API 8, đã ngừng hỗ trợ, dùng .title thay thế) |
| .mode | `.mode(NavigationMode)` | Auto | Stack/Split/Auto |
| .hideNavBar | `.hideNavBar(value: boolean)` | false | Ẩn trang điều hướng (thanh tiêu đề + vùng nội dung + thanh công cụ). Nếu trong ngăn xếp có NavDestination thì hiển thị trang trên đỉnh ngăn xếp, ngược lại hiển thị trống; từ API 11+ có hiệu lực trên cả chế độ một cột/hai cột/tự thích ứng, sẽ mất khả năng chia cột tự thích ứng; các API liên quan đến toàn màn hình như fullScreenOverlay cần tra cứu riêng ngữ nghĩa hiện tại và phiên bản tối thiểu, chỉ ẩn tiêu đề thì dùng `.hideTitleBar(true)` |
| .hideTitleBar | `.hideTitleBar(value: boolean)` | false | Ẩn thanh tiêu đề |
| .hideToolBar | `.hideToolBar(value: boolean)` | false | Ẩn thanh công cụ |
| .toolBar | `.toolBar(value: object \| CustomBuilder)` | — | Thanh công cụ (giao diện cũ) |
| .toolbarConfiguration | `.toolbarConfiguration(value: Array\<ToolbarItem\> \| CustomBuilder, options?)` | — | Thanh công cụ (API 10+) |
| .navBarWidth | `.navBarWidth(value: Length)` | 240vp | Chiều rộng thanh điều hướng (chỉ chế độ Split) |
| .navBarPosition | `.navBarPosition(value: NavBarPosition)` | Start | Vị trí thanh điều hướng |

### Thao tác NavPathStack

| Phương thức | Chữ ký | Mô tả |
|------|------|------|
| pushPath | `pushPath(info: NavPathInfo, animated?: boolean)` | Đẩy trang vào ngăn xếp (không trả về mã lỗi) |
| pushPathByName | `pushPathByName(name: string, param: unknown, animated?: boolean)` | Đẩy vào ngăn xếp theo tên (không trả về mã lỗi) |
| pushDestination | `pushDestination(info: NavPathInfo, options?: NavigationOptions): Promise<void>` | Đẩy trang vào ngăn xếp, lỗi được trả về mã lỗi qua Promise reject (**Khuyến nghị**) |
| pushDestinationByName | `pushDestinationByName(name: string, param: Object, animated?: boolean): Promise<void>` | Đẩy vào ngăn xếp theo tên, lỗi được trả về qua reject (**Khuyến nghị**) |
| pop | `pop(animated?: boolean): NavPathInfo \| undefined` | Lấy ra khỏi ngăn xếp, trả về NavPathInfo |
| pop | `pop(result: Object, animated?: boolean): NavPathInfo \| undefined` | Lấy ra khỏi ngăn xếp và truyền trả kết quả |
| replacePath | `replacePath(info: NavPathInfo, animated?: boolean)` | Thay thế |
| clear | `clear(animated?: boolean)` | Xóa sạch |
| size | `size(): number` | Kích thước ngăn xếp (là phương thức, không phải thuộc tính) |
| getParent | `getParent(): NavPathStack \| null` | Lấy ngăn xếp cha, không có cha trả về null |

### NavDestination

**Hàm tạo:** `NavDestination()`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .title | `.title(value: string \| CustomBuilder \| NavDestinationCommonTitle \| NavDestinationCustomTitle \| Resource, options?)` | — | Tiêu đề |
| .hideTitleBar | `.hideTitleBar(boolean)` | false | Ẩn thanh tiêu đề |
| .hideBackButton | `.hideBackButton(boolean)` | false | Ẩn nút quay lại |
| .backgroundColor | `.backgroundColor(ResourceColor)` | — | Màu nền |

**Sự kiện:** `.onReady((context: NavDestinationContext) => void)` `.onWillShow()` `.onShown()` `.onHidden()` `.onWillHide()` `.onBackPressed()`

### Router

| Phương thức | Chữ ký | Mô tả |
|------|------|------|
| pushUrl | `router.pushUrl({url, params?})` | Đẩy trang vào ngăn xếp |
| replaceUrl | `router.replaceUrl({url, params?})` | Thay thế trang hiện tại |
| back | `router.back(url?)` | Quay lại |
| clear | `router.clear()` | Xóa sạch ngăn xếp |
| getLength | `router.getLength(): number` | Kích thước ngăn xếp |
| getState | `router.getState(): RouterState` | Trạng thái hiện tại |

---
### Cách dùng điển hình

#### Cách lấy ngăn xếp điều hướng NavPathStack

| Cách thức | Cách viết | Mô tả |
|------|------|------|
| `queryNavigationInfo` (12+, khuyến nghị) | `let info = this.queryNavigationInfo(); if (info !== undefined) { this.pathStack = info.pathStack }` | Phương thức của thành phần tùy chỉnh, có thể không có kết quả khi chưa được gắn (mount) hoặc không nằm trong ngữ cảnh điều hướng tương ứng; kiểm tra rỗng và xác nhận thời điểm gọi |
| `onReady` (khuyến nghị) | `NavDestination().onReady((ctx: NavDestinationContext) => { this.navPathStack = ctx.pathStack; const p = ctx.pathInfo.param as DetailParams })` | Callback vòng đời của NavDestination, vừa lấy ngăn xếp vừa có thể lấy tham số của trang hiện tại |
| Chia sẻ toàn cục qua AppStorage | Host `AppStorage.setOrCreate` / Trang `AppStorage.get` | Không khuyến nghị |
| `@Provide`/`@Consume` | Truyền xuyên cấp theo nhu cầu trong cấu trúc V1 hiện có | Quyền sở hữu ngăn xếp và mối quan hệ trạng thái phải rõ ràng |

#### Lắng nghe trạng thái định tuyến toàn cục

`uiObserver.on('navDestinationUpdate', (info: NavDestinationInfo) => ...)` lắng nghe thay đổi trạng thái hiển thị/ẩn của NavDestination (lấy observer qua `this.getUIContext().getUIObserver()`, xem @ohos.arkui.observer).
