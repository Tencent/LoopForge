## 1. Container bố cục

> Nguồn: `hmos-arkui-develop-skill` phiên bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng kho tri thức](../index.md).


> **Chỉ mục component**: `Row`, `Column`, `Flex`, `List`, `ListItem`, `ListItemGroup`, `Grid`, `GridRow`, `GridCol`, `WaterFlow`, `Scroll`, `Tabs`, `TabContent`, `Swiper`, `Stack`, `RelativeContainer`, `SideBarContainer`, `Panel`, `Refresh`, `Badge`, `Counter`, `AlphabetIndexer`, `Tra cứu nhanh container khác`

### Row

Container dạng hàng, sắp xếp các component con theo chiều ngang.

**Khởi tạo:** `Row(options?: RowOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| space | string \| number | Không | — | Khoảng cách ngang giữa các phần tử con |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .alignItems | `.alignItems(value: VerticalAlign)` | Center | Căn chỉnh theo chiều dọc |
| .justifyContent | `.justifyContent(value: FlexAlign)` | Start | Cách sắp xếp theo chiều ngang |
| .reverse | `.reverse(isReversed: boolean)` | false | Đảo ngược thứ tự các phần tử con |

---

### Column

Container dạng cột, sắp xếp các component con theo chiều dọc.

**Khởi tạo:** `Column(options?: ColumnOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| space | string \| number | Không | — | Khoảng cách dọc giữa các phần tử con (Resource chỉ được hỗ trợ trong ColumnOptionsV2) |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .alignItems | `.alignItems(value: HorizontalAlign)` | Center | Căn chỉnh theo chiều ngang |
| .justifyContent | `.justifyContent(value: FlexAlign)` | Start | Cách sắp xếp theo chiều dọc |
| .reverse | `.reverse(isReversed: boolean)` | false | Đảo ngược thứ tự các phần tử con |

---

### Flex

Container bố cục linh hoạt.

**Khởi tạo:** `Flex(value?: FlexOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| direction | FlexDirection | Không | Row | Hướng trục chính |
| wrap | FlexWrap | Không | NoWrap | Có xuống dòng hay không |
| justifyContent | FlexAlign | Không | Start | Căn chỉnh trên trục chính |
| alignItems | ItemAlign | Không | Start | Căn chỉnh trên trục chéo |
| alignContent | FlexAlign | Không | Start | Căn chỉnh nhiều dòng |
| space | FlexSpaceOptions | Không | — | API 12+, `{main: LengthMetrics, cross: LengthMetrics}`, cần import LengthMetrics từ `@kit.ArkUI` |

---

### List

Container danh sách, hỗ trợ tải lười (lazy loading) và cuộn.

**Khởi tạo:** `List(options?: ListOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| initialIndex | number | Không | 0 | Chỉ mục của mục hiển thị ban đầu |
| space | number \| string | Không | 0 | Khoảng cách giữa các mục danh sách |
| scroller | Scroller | Không | — | Bộ điều khiển cuộn |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .listDirection | `.listDirection(value: Axis)` | Vertical | Hướng danh sách |
| .divider | `.divider(value: ListDividerOptions \| null)` | — | Đường phân cách `{strokeWidth, color, startMargin, endMargin}` |
| .scrollBar | `.scrollBar(value: BarState)` | Auto | Trạng thái thanh cuộn |
| .cachedCount | `.cachedCount(value: number)` | 0 | Số lượng mục tải trước |
| .lanes | `.lanes(value: number \| LengthConstrain, gutter?: Dimension)` | 1 | Số cột, LengthConstrain={minLength,maxLength} |
| .edgeEffect | `.edgeEffect(value: EdgeEffect, options?)` | Spring | Hiệu ứng biên |
| .chainAnimation | `.chainAnimation(value: boolean)` | false | API 12+ hoạt ảnh liên kết |
| .multiSelectable | `.multiSelectable(value: boolean)` | false | Chọn nhiều bằng chuột |
| .sticky | `.sticky(value: StickyStyle)` | None | Chế độ ghim đầu (sticky) |
| .nestedScroll | `.nestedScroll(value: NestedScrollOptions)` | - | API 10+ cuộn lồng nhau. `NestedScrollOptions = { scrollForward, scrollBackward }`, mặc định `{SELF_ONLY, SELF_ONLY}`, xem các chế độ bên dưới |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onScrollIndex | `.onScrollIndex(event: (start: number, end: number, center: number) => void)` | Thay đổi chỉ mục vùng hiển thị (API 19+ có tham số center) |
| .onScroll | `.onScroll(event: (scrollOffset: number, scrollState: ScrollState) => void)` | Sự kiện cuộn danh sách (deprecated since 12, khuyến nghị dùng onDidScroll). Enum ScrollState: Idle / Scroll / Fling |
| .onReachStart | `.onReachStart(event: () => void)` | Đạt tới vị trí bắt đầu |
| .onReachEnd | `.onReachEnd(event: () => void)` | Đạt tới vị trí kết thúc |

> **Enum NestedScrollMode (API 10+)**: `SELF_ONLY`(0, mặc định, chỉ tự cuộn không liên kết với cha) / `SELF_FIRST`(1, tự cuộn đến biên trước rồi mới cuộn cha) / `PARENT_FIRST`(2, cha cuộn đến biên trước rồi mới tự cuộn) / `PARALLEL`(3, cha và con cuộn đồng thời). `scrollForward`=hướng về phía cuối, `scrollBackward`=hướng về phía đầu.

---

### ListItem

Component mục danh sách, làm component con của List.

**Khởi tạo:** `ListItem(options?: ListItemOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| swipeAction | SwipeActionOptions | Không | — | Cấu hình thao tác vuốt |
| style | ListItemStyle | Không | NONE | API 10+ enum kiểu thẻ (NONE / CARD) |

**SwipeActionOptions:**

| Tham số | Kiểu | Bắt buộc | Mô tả |
|---------|------|----------|-------|
| start | CustomBuilder \| SwipeActionItem | Không | Component lộ ra bên trái khi vuốt sang phải |
| end | CustomBuilder \| SwipeActionItem | Không | Component lộ ra bên phải khi vuốt sang trái |
| edgeEffect | SwipeEdgeEffect | Không | Spring (có thể vuốt tiếp) / None (dừng khi chạm biên) |
| onOffsetChange | (offset: number) => void | Không | API 11+ callback thay đổi độ lệch vuốt |

**SwipeActionItem (API 10+):**

| Tham số | Kiểu | Bắt buộc | Mô tả |
|---------|------|----------|-------|
| builder | CustomBuilder | Có | Nội dung component trượt ra |
| actionAreaDistance | Length | Không | Ngưỡng xóa khi vuốt khoảng cách dài, mặc định 56vp |
| onAction | () => void | Không | Kích hoạt khi thả tay sau khi đi vào vùng xóa |
| onEnterActionArea | () => void | Không | Kích hoạt khi đi vào vùng xóa |
| onExitActionArea | () => void | Không | Kích hoạt khi rời khỏi vùng xóa |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .swipeAction | `.swipeAction(value: SwipeActionOptions)` | — | Vuốt để xóa/thao tác |

---

### ListItemGroup

Nhóm mục danh sách.

**Khởi tạo:** `ListItemGroup(options?: ListItemGroupOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| header | CustomBuilder | Không | — | Phần đầu nhóm |
| footer | CustomBuilder | Không | — | Phần cuối nhóm |
| space | number \| string | Không | 0 | Khoảng cách giữa các mục danh sách |

> **Lưu ý: Tham số khởi tạo ListItemGroupOptions không có thuộc tính `divider`.** Đường phân cách được thiết lập thông qua phương thức thuộc tính `.divider()` của ListItemGroup, chữ ký giống với `.divider()` của List (`ListDividerOptions | null`).

---

### Grid

Container dạng lưới.

**Khởi tạo:** `Grid(scroller?: Scroller, layoutOptions?: GridLayoutOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| scroller | Scroller | Không | — | Bộ điều khiển cuộn |
| layoutOptions | GridLayoutOptions | Không | — | Tùy chọn bố cục |

**GridLayoutOptions:**

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| regularSize | [number, number] | Không | [1, 1] | Kích thước chiếm chỗ của mục thông thường |
| irregularIndexes | number[] | Không | — | Chỉ mục các mục bất quy tắc |
| onGetIrregularSizeByIndex | (index) => [number, number] | Không | — | Lấy kích thước của mục bất quy tắc |
| onGetRectByIndex | (index) => [number, number, number, number] | Không | — | API 11+ |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .columnsTemplate | `.columnsTemplate(value: string)` | — | Mẫu cột, ví dụ '1fr 1fr 2fr' |
| .rowsTemplate | `.rowsTemplate(value: string)` | — | Mẫu hàng |
| .columnsGap | `.columnsGap(value: Length)` | 0 | Khoảng cách giữa các cột |
| .rowsGap | `.rowsGap(value: Length)` | 0 | Khoảng cách giữa các hàng |
| .scrollBar | `.scrollBar(value: BarState)` | Auto | Thanh cuộn |
| .cachedCount | `.cachedCount(value: number)` | 0 | Số lượng mục đệm (cache) |
| .editMode | `.editMode(value: boolean)` | false | Chế độ chỉnh sửa |
| .edgeEffect | `.edgeEffect(value: EdgeEffect, options?)` | None | Hiệu ứng biên |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onScrollIndex | `.onScrollIndex(event: (first: number, last: number) => void)` | Thay đổi chỉ mục vùng hiển thị |
| .onItemDragStart | `.onItemDragStart(event: (event: ItemDragInfo, itemIndex: number) => CustomBuilder)` | Bắt đầu kéo, trả về bản xem trước kéo tùy chỉnh |
| .onItemDrop | `.onItemDrop(event: (event, itemIndex) => void)` | Thả khi kéo |

---

### GridRow

Container hàng lưới đáp ứng (responsive).

**Khởi tạo:** `GridRow(option?: GridRowOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| columns | number \| GridRowColumnOption | Không | 12 | Số cột |
| gutter | Length \| GutterOption | Không | 0 | Khoảng cách, GutterOption: `{ x?: Length \| GridRowSizeOption, y?: Length \| GridRowSizeOption }` (x=khoảng cách ngang, y=khoảng cách dọc, hỗ trợ điểm ngắt đáp ứng) |
| breakpoints | BreakPoints | Không | {value:["320vp","600vp","840vp"]} | Điểm ngắt (breakpoints) |
| direction | GridRowDirection | Không | Row | Hướng sắp xếp |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .alignItems | `.alignItems(value: ItemAlign)` | Start | Cách căn chỉnh |
| .onBreakpointChange | `.onBreakpointChange(callback: (breakpoints) => void)` | — | Callback khi điểm ngắt thay đổi |

---

### GridCol

Container cột lưới đáp ứng (responsive), làm component con của GridRow.

**Khởi tạo:** `GridCol(option?: GridColOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| span | number \| GridColColumnOption | Không | 1 | Số cột chiếm dụng |
| offset | number \| GridColColumnOption | Không | 0 | Số cột dịch chuyển |
| order | number \| GridColColumnOption | Không | 0 | Thứ tự sắp xếp |

---

### WaterFlow

Container bố cục thác nước (waterfall).

**Khởi tạo:** `WaterFlow(options?: WaterFlowOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| footer | CustomBuilder | Không | — | Component phần cuối |
| scroller | Scroller | Không | — | Bộ điều khiển cuộn |
| sections | WaterFlowSections | Không | — | API 12+ cấu hình phân vùng |
| layoutMode | WaterFlowLayoutMode | Không | — | Chế độ bố cục |

> **Lưu ý: Không tồn tại WaterFlowController.** WaterFlow không nhận tham số controller, đừng cố import hoặc tạo WaterFlowController.

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .columnsTemplate | `.columnsTemplate(value: string)` | — | Mẫu cột |
| .rowsTemplate | `.rowsTemplate(value: string)` | — | Mẫu hàng |
| .columnsGap | `.columnsGap(value: Length)` | 0 | Khoảng cách giữa các cột |
| .rowsGap | `.rowsGap(value: Length)` | 0 | Khoảng cách giữa các hàng |
| .layoutMode | `.layoutMode(value: WaterFlowLayoutMode)` | — | Chế độ bố cục |
| .cachedCount | `.cachedCount(value: number)` | 0 | Số lượng đệm (cache) |

---

### Scroll

Container cuộn.

**Khởi tạo:** `Scroll(scroller?: Scroller)`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .scrollable | `.scrollable(value: ScrollDirection)` | Vertical | Hướng cuộn |
| .scrollBar | `.scrollBar(value: BarState)` | Auto | Thanh cuộn |
| .scrollBarColor | `.scrollBarColor(value: ResourceColor)` | — | Màu thanh cuộn |
| .scrollBarWidth | `.scrollBarWidth(value: number)` | 4vp | Độ rộng thanh cuộn |
| .edgeEffect | `.edgeEffect(value: EdgeEffect, options?)` | Spring | Hiệu ứng biên |
| .scrollSnap | `.scrollSnap(value: ScrollSnapOptions)` | — | API 10+ căn khớp (snapping). `ScrollSnapOptions = { snapAlign: ScrollSnapAlign, snapPagination?: Dimension \| Array<Dimension>, enableSnapToStart?: boolean, enableSnapToEnd?: boolean }` |
| .nestedScroll | `.nestedScroll(value: NestedScrollOptions)` | - | API 10+ cuộn lồng nhau, chế độ giống List. Lưu ý: khi Scroll đồng thời thiết lập `enablePaging`/`scrollSnap` và ưu tiên component cha (PARENT_FIRST) thì cuộn lồng nhau sẽ không có hiệu lực |
| .enablePaging | `.enablePaging(value: boolean)` | false | API 11+ cuộn phân trang |
| .friction | `.friction(value: number \| Resource)` | — | API 10+ hệ số ma sát |
| .enableScrollInteraction | `.enableScrollInteraction(value: boolean)` | true | Có phản hồi cuộn hay không |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onScroll | `.onScroll(event: (xOffset: number, yOffset: number) => void)` | Sự kiện cuộn (deprecated since 12, khuyến nghị dùng onWillScroll/onDidScroll) |
| .onScrollEdge | `.onScrollEdge(event: (side: Edge) => void)` | Đạt tới biên |
| .onScrollStop | `.onScrollStop(event: () => void)` | Dừng cuộn |

---

### Tabs

Container thẻ tab.

**Khởi tạo:** `Tabs(options?: TabsOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|---------|------|----------|----------|-------|
| barPosition | BarPosition | Không | Start | Vị trí thanh tab |
| index | number | Không | 0 | Chỉ mục tab ban đầu |
| controller | TabsController | Không | — | Bộ điều khiển tab |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|-------------|--------|----------|-------|
| .vertical | `.vertical(value: boolean)` | false | Có đặt theo chiều dọc hay không |
| .scrollable | `.scrollable(value: boolean)` | true | Có thể vuốt hay không |
| .barMode | `.barMode(value: BarMode, options?)` | Fixed | Chế độ thanh tab |
| .barWidth | `.barWidth(value: Length)` | — | Độ rộng thanh tab |
| .barHeight | `.barHeight(value: Length)` | — | Chiều cao thanh tab |
| .animationDuration | `.animationDuration(value: number)` | 400 | Thời lượng hoạt ảnh chuyển đổi |
| .divider | `.divider(value: DividerStyle \| null)` | — | Đường phân cách |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onChange | `.onChange(event: (index: number) => void)` | Chuyển đổi tab |
| .onTabBarClick | `.onTabBarClick(event: (index: number) => void)` | Nhấn vào thanh tab |

---
### TabContent

Nội dung trang tab, đóng vai trò là thành phần con của Tabs.

**Hàm tạo:** `TabContent()`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .tabBar | `.tabBar(value: ResourceStr \| CustomBuilder \| SubTabBarStyle \| BottomTabBarStyle)` | — | Nội dung thanh tab |

---

### Swiper

Container băng chuyền.

**Hàm tạo:** `Swiper(controller?: SwiperController)` — SwiperController là kiểu toàn cục, không cần import

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .index | `.index(value: number)` | 0 | Chỉ mục ban đầu |
| .autoPlay | `.autoPlay(value: boolean)` | false | Tự động phát |
| .interval | `.interval(value: number)` | 3000 | Khoảng thời gian tự động phát (ms) |
| .indicator | `.indicator(value: DotIndicator \| DigitIndicator \| boolean)` | true | Chỉ báo |
| .loop | `.loop(value: boolean)` | true | Có lặp vòng hay không |
| .vertical | `.vertical(value: boolean)` | false | Có theo chiều dọc hay không |
| .itemSpace | `.itemSpace(value: Length)` | 0 | Khoảng cách giữa các mục |
| .displayMode | `.displayMode(value: SwiperDisplayMode)` | Stretch | Chế độ hiển thị |
| .displayCount | `.displayCount(value: number \| SwiperAutoFill)` | 1 | Số lượng hiển thị |
| .effectMode | `.effectMode(value: EdgeEffect)` | Spring | Hiệu ứng biên |
| .nestedScroll | `.nestedScroll(value: SwiperNestedScrollMode)` | — | Cuộn lồng nhau API 11+ |
| .disableSwipe | `.disableSwipe(value: boolean)` | false | Vô hiệu hóa vuốt |

> **Hàm tạo DotIndicator**: `new DotIndicator().itemWidth(n).itemHeight(n).selectedItemWidth(n).selectedItemHeight(n).color(color).selectedColor(color).maxDisplayCount(n)`
> **Hàm tạo DigitIndicator**: `new DigitIndicator().fontColor(color).selectedFontColor(color).digitFont({size, weight}).selectedDigitFont({size, weight})`

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onChange | `.onChange(event: (index: number) => void)` | Chuyển trang |
| .onAnimationStart | `.onAnimationStart(event: (index, targetIndex) => void)` | Bắt đầu hiệu ứng chuyển trang |
| .onAnimationEnd | `.onAnimationEnd(event: (index) => void)` | Kết thúc hiệu ứng chuyển trang |

---

### Stack

Container xếp chồng.

**Hàm tạo:** `Stack(options?: StackOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| alignContent | Alignment | Không | Center | Cách căn chỉnh thành phần con |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .alignContent | `.alignContent(value: Alignment)` | Center | Cách căn chỉnh thành phần con |

---

### RelativeContainer

Container bố cục tương đối.

**Hàm tạo:** `RelativeContainer()`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .guideLine | `.guideLine(value: Array<GuideLineStyle>)` | — | Đường dẫn hướng API 12+ |
| .barrier | `.barrier(value: Array<BarrierStyle>)` | — | Rào chắn API 12+ |

### Cách dùng cốt lõi RelativeContainer

Thành phần con được định vị thông qua `.alignRules()`; điểm neo được tham chiếu bởi các nút khác cần có `.id()` có thể phân giải được và kiểm tra phạm vi điểm neo bên trong container.

```typescript
RelativeContainer() {
  Text('child1')
    .alignRules({
      top: { anchor: '__container__', align: VerticalAlign.Top },
      left: { anchor: '__container__', align: HorizontalAlign.Start }
    })
    .id('child1')

  Text('child2')
    .alignRules({
      top: { anchor: 'child1', align: VerticalAlign.Bottom },
      left: { anchor: '__container__', align: HorizontalAlign.Start }
    })
    .id('child2')
}
```

- `anchor: '__container__'` biểu thị lấy container làm điểm neo
- `anchor: 'childId'` biểu thị lấy thành phần con có id chỉ định làm điểm neo
- Giá trị align: phương ngang dùng `HorizontalAlign.Start/Center/End`, phương dọc dùng `VerticalAlign.Top/Center/Bottom`
- Các hướng tùy chọn: top, bottom, left, right, middle (ngang), center (dọc)
- Độ lệch bias: `bias: { horizontal: 0.3, vertical: 0.5 }` (dịch chuyển giữa hai điểm neo, 0 = sát điểm neo bắt đầu, 1 = sát điểm neo kết thúc)
- Ý nghĩa đặc biệt của margin: biểu thị khoảng cách tới điểm neo ở hướng đó

---

### SideBarContainer

Container thanh bên.

**Hàm tạo:** `SideBarContainer(type?: SideBarContainerType)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| type | SideBarContainerType | Không | Embed | Loại thanh bên |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .showSideBar | `.showSideBar(value: boolean)` | true | Hiển thị thanh bên |
| .controlButton | `.controlButton(value: ButtonStyle)` | — | Kiểu nút điều khiển, ButtonStyle: `{ left?: number, top?: number, width?: number, height?: number, icons?: { shown: ResourceStr, hidden: ResourceStr, switching?: ResourceStr } }` |
| .sideBarWidth | `.sideBarWidth(value: Length)` | 240vp | Chiều rộng thanh bên |
| .minSideBarWidth | `.minSideBarWidth(value: Length)` | — | Chiều rộng tối thiểu |
| .maxSideBarWidth | `.maxSideBarWidth(value: Length)` | 280vp | Chiều rộng tối đa |
| .showControlButton | `.showControlButton(value: boolean)` | true | Hiển thị nút điều khiển |
| .autoHide | `.autoHide(value: boolean)` | true | Tự động ẩn |
| .sideBarPosition | `.sideBarPosition(value: SideBarPosition)` | Start | Vị trí thanh bên |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onChange | `.onChange(event: (value: boolean) => void)` | Thay đổi trạng thái ẩn/hiện thanh bên |

---

### Panel

Bảng bật lên.

**Hàm tạo:** `Panel(show: boolean)`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .type | `.type(value: PanelType)` | Foldable | Loại bảng |
| .mode | `.mode(value: PanelMode)` | Mini | Chế độ bảng |
| .dragBar | `.dragBar(value: boolean)` | true | Thanh kéo |
| .fullHeight | `.fullHeight(value: number \| string)` | — | Chiều cao toàn màn hình |
| .halfHeight | `.halfHeight(value: number \| string)` | — | Chiều cao nửa màn hình |
| .miniHeight | `.miniHeight(value: number \| string)` | 48vp | Chiều cao thu nhỏ |
| .show | `.show(value: boolean)` | — | Điều khiển ẩn/hiện |
| .backgroundMask | `.backgroundMask(value: ResourceColor)` | — | Lớp phủ nền |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onChange | `.onChange(event: (width, height, mode) => void)` | Thay đổi trạng thái bảng |
| .onHeightChange | `.onHeightChange(event: (value: number) => void)` | Thay đổi chiều cao |

---

### Refresh

Container kéo xuống để làm mới.

**Hàm tạo:** `Refresh(value: RefreshOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| refreshing | boolean | Có | — | Trạng thái làm mới, hỗ trợ liên kết $$ |
| builder | CustomBuilder | Không | — | Thành phần làm mới tùy chỉnh API 10+ |
| refreshingContent | ComponentContent | Không | — | Nội dung làm mới API 12+ |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .refreshOffset | `.refreshOffset(value: number)` | 64vp | Độ lệch kích hoạt làm mới API 12+ |
| .pullToRefresh | `.pullToRefresh(value: boolean)` | true | Có kéo xuống để kích hoạt hay không API 12+ |
| .pullDownRatio | `.pullDownRatio(value: number)` | — | Tỷ lệ kéo xuống API 12+ |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onStateChange | `.onStateChange(event: (state: RefreshStatus) => void)` | Thay đổi trạng thái làm mới |
| .onRefreshing | `.onRefreshing(event: () => void)` | Kích hoạt làm mới |
| .onOffsetChange | `.onOffsetChange(event: (offset: number) => void)` | Thay đổi độ lệch |

---

### Badge

Thành phần huy hiệu đánh dấu.

> `style` là đối tượng bắt buộc, nhưng trong BadgeStyle của API 24 thì badgeSize/badgeColor là các trường tùy chọn. Chọn nạp chồng hàm tạo tương ứng theo count dạng số hoặc value dạng chữ.

**Hàm tạo (dạng số):** `Badge(value: BadgeParamWithNumber)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| count | number | Có | — | Số đếm |
| maxCount | number | Không | 99 | Số đếm tối đa |
| position | BadgePosition \| Position | Không | RightTop | Vị trí |
| style | BadgeStyle | Có | — | Kiểu dáng |

**Hàm tạo (dạng chữ):** `Badge(value: BadgeParamWithString)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| value | ResourceStr | Có | — | Văn bản hiển thị |
| position | BadgePosition \| Position | Không | RightTop | Vị trí |
| style | BadgeStyle | Có | — | Kiểu dáng |

**BadgeStyle:**

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| color | ResourceColor | Không | White | Màu chữ |
| fontSize | number \| string | Không | 10 | Cỡ chữ |
| badgeSize | number \| string | Không | 16 | Kích thước huy hiệu |
| badgeColor | ResourceColor | Không | #FA2A2D | Màu huy hiệu |
| fontWeight | FontWeight \| number \| string | Không | FontWeight.Medium | Độ đậm chữ |
| borderColor | ResourceColor | Không | — | Màu viền |
| borderWidth | Length | Không | 1 | Độ rộng viền |

---

### Counter

Bộ đếm đơn giản.

**Hàm tạo:** `Counter()`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .enableInc | `.enableInc(value: boolean)` | true | Cho phép tăng |
| .enableDec | `.enableDec(value: boolean)` | true | Cho phép giảm |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onInc | `.onInc(event: () => void)` | Callback khi tăng |
| .onDec | `.onDec(event: () => void)` | Callback khi giảm |

---

### AlphabetIndexer

Bộ chỉ mục chữ cái.

**Hàm tạo:** `AlphabetIndexer(options: AlphabetIndexerOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|---------|------|----------|-----------------|-------|
| arrayValue | Array\<string\> | Có | — | Mảng chỉ mục |
| selected | number | Có | — | Chỉ mục đang chọn, hỗ trợ $$ |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|-------------|--------|-----------------|-------|
| .color | `.color(value: ResourceColor)` | — | Màu chữ |
| .selectedColor | `.selectedColor(value: ResourceColor)` | — | Màu khi được chọn |
| .popupColor | `.popupColor(value: ResourceColor)` | — | Màu cửa sổ bật lên |
| .usingPopup | `.usingPopup(value: boolean)` | false | Có sử dụng cửa sổ bật lên hay không |
| .selectedFont | `.selectedFont(value: Font)` | — | Phông chữ khi được chọn |
| .popupFont | `.popupFont(value: Font)` | — | Phông chữ cửa sổ bật lên |
| .font | `.font(value: Font)` | — | Phông chữ |
| .itemSize | `.itemSize(value: number \| string)` | 24vp | Kích thước mục chỉ mục |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|---------|--------|-------|
| .onSelect | `.onSelect(event: (index: number) => void)` | Khi được chọn |
| .onRequestPopupData | `.onRequestPopupData(event: (index) => Array\<string\>)` | Yêu cầu dữ liệu cửa sổ bật lên |

---

### Tra cứu nhanh các container khác

| Thành phần | Chữ ký hàm tạo | Thuộc tính/sự kiện cốt lõi |
|-----------|----------------|---------------------------|
| **Hyperlink** | `Hyperlink(address: string\|Resource, content?: string\|Resource)` | `.color(ResourceColor)` |
| **FolderStack** | `FolderStack(options?: {upperItems?: string[]})` | `.alignContent()` `.enableAnimation()` `.autoHalfFold()` `.onFoldStateChange()` |
| **NodeContainer** | `NodeContainer(controller: NodeController)` | — |

---
