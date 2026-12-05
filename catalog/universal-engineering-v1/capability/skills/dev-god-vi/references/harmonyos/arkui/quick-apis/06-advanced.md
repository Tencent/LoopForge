## 6. Thành phần nâng cao/tổ hợp

> Nguồn: phiên bản mới `hmos-arkui-develop-skill`; xem tích hợp và phạm vi phiên bản tại [Cổng kho tri thức](../index.md).

Đây là bảng tra cứu năng lực và tệp khai báo. Phần lớn options chỉ mang tính minh họa, không thể khởi tạo đối tượng theo các trường rút gọn trong bảng; với thành phần nâng cao, cần tra cứu thêm phần export của Kit phiên bản đích, V1/V2 cũng như hỗ trợ thiết bị.

| Thành phần | Chữ ký hàm tạo | Phân loại | Mô tả cốt lõi |
|------|---------|------|---------|
| **XComponent** | `XComponent({id, type: XComponentType, libraryname?, controller?})` | Kết xuất | Hỗ trợ kết xuất EGL/OpenGLES, type: surface/texture/component |
| **RichEditor** | `RichEditor(options: RichEditorOptions)` | Chỉnh sửa | Trình soạn thảo văn bản đa dạng thức, hỗ trợ kết hợp văn bản và hình ảnh, menu tùy chỉnh |
| **RichText** | `RichText(content: string)` | Hiển thị | Hiển thị văn bản đa dạng thức, hỗ trợ tập con HTML |
| **TreeView** | `TreeView(...)` (tra cứu khai báo TreeView) | Dạng cây | Danh sách dạng cây |
| **Chip** | `Chip(options: ChipOptions)` | Thẻ nhãn | Nhãn, biểu tượng và tính năng đóng cần điền theo các trường hiện hành của ChipOptions |
| **ChipGroup** | `ChipGroup(options)` | Nhóm thẻ nhãn | Quản lý nhiều Chip |
| **ComposeListItem** | `ComposeListItem(options)` | Mục danh sách | Mục danh sách tổ hợp |
| **ComposeTitleBar** | `ComposeTitleBar(options)` | Thanh tiêu đề | Thanh tiêu đề chính |
| **EditableTitleBar** | `EditableTitleBar(options)` | Thanh tiêu đề | Thanh tiêu đề có thể chỉnh sửa |
| **SelectTitleBar** | `SelectTitleBar(options)` | Thanh tiêu đề | Thanh tiêu đề dạng chọn |
| **TabTitleBar** | `TabTitleBar(options)` | Thanh tiêu đề | Thanh tiêu đề dạng Tab |
| **ToolBar / ToolBarV2** | `ToolBar(options)` / `ToolBarV2(options)` | Thanh công cụ | Thanh công cụ phía dưới |
| **SubHeader / SubHeaderV2** | `SubHeader(options)` | Tiêu đề phụ | Tiêu đề nhóm |
| **Filter** | `Filter(options)` | Bộ lọc | Lọc |
| **SwipeRefresher** | `SwipeRefresher(options)` | Làm mới | Kéo xuống để làm mới |
| **SegmentButton / V2** | `SegmentButton(options)` | Nút phân đoạn | — |
| **ProgressButton / V2** | `ProgressButton(options)` | Nút tiến trình | — |
| **DownloadFileButton** | `DownloadFileButton(options)` | Nút tải xuống | — |
| **ArcButton** | `ArcButton(options)` | Nút tròn | Trên đồng hồ |
| **ArcSlider** | `ArcSlider(options)` | Thanh trượt tròn | Trên đồng hồ |
| **SplitLayout** | `SplitLayout(options)` | Bố cục chia cột | — |
| **FoldSplitContainer** | `FoldSplitContainer(options)` | Vùng chứa chia cột gập | — |
| **MultiNavigation** | `MultiNavigation(options)` | Điều hướng đa cấp | — |
| **GridObjectSortComponent** | `GridObjectSortComponent(options)` | Sắp xếp | Sắp xếp dạng lưới |
| **ExceptionPrompt** | `ExceptionPrompt(options)` | Nhắc nhở | Thông báo ngoại lệ |
| **FullScreenLaunchComponent** | `FullScreenLaunchComponent(options)` | Khởi chạy toàn màn hình | — |

---
