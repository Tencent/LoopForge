# Quản lý trạng thái, Builder và Di trú

Tuân theo mô hình V1/V2 hiện tại của component. Component V1 và V2 có thể kết hợp ở các ranh giới được hỗ trợ; không dùng lẫn các decorator trạng thái không tương thích trong cùng một struct. Không di trú toàn bộ dự án chỉ vì một lần sửa bug.

| Hệ thống | Decorator thường dùng / Ngữ nghĩa |
|---|---|
| V1 `@Component` | `@State` trạng thái cục bộ; `@Prop` bản sao một chiều; `@Link` hai chiều; `@ObjectLink` liên kết đối tượng có thể quan sát; `@Provide/@Consume` truyền xuyên tầng |
| V2 `@ComponentV2` | `@Local` khởi tạo nội bộ; `@Param` đầu vào một chiều từ bên ngoài; `@Event` callback; `@Provider/@Consumer` xuyên tầng; `@Monitor/@Computed` lắng nghe và dẫn xuất |
| Quan sát lớp | `@Observed` của V1 và `@ObservedV2/@Trace` của V2 là các cơ chế khác nhau, decorator cấp lớp không phải là decorator trạng thái gắn trực tiếp lên thành viên của component |

Lưu ý V1:
- `@State` có thể được component cha khởi tạo theo quy tắc, không đồng nghĩa với việc đồng bộ hai chiều liên tục với giá trị của cha; `@Prop` có thể có giá trị mặc định.
- `@Link` và `@ObjectLink` được khởi tạo từ bên ngoài, không gán giá trị ban đầu cục bộ; `@ObjectLink` không thể tự thay thế toàn bộ tham chiếu đầu vào. Nguồn trạng thái cha hợp lệ cho `@Link` và cú pháp ràng buộc `$`/`this.` cần đối chiếu với phiên bản hiện tại và ví dụ chính thức, không cấm toàn bộ cú pháp cũ một cách máy móc.
- Thay đổi ở tầng sâu của `@State` chưa chắc có thể quan sát được. Có thể chọn `@Observed/@ObjectLink`, thay thế bất biến đối tượng tầng trên, hoặc cập nhật dẫn xuất tường minh tùy theo ranh giới component; không chuyển mọi mảng thành `class extends Array`.
- Hỗ trợ null/undefined, Map/Set và union type thay đổi theo phiên bản API, không khẳng định đánh đồng rằng `@State` cấm mọi giá trị rỗng.
- Kết hợp `@Watch` với `@State` là hợp lệ; tránh việc callback ghi ngược lại trường mà chính nó đang lắng nghe một cách vô điều kiện gây vòng lặp.

Lưu ý V2:
- `@Local` do nội bộ khởi tạo; đầu vào từ bên ngoài dùng `@Param`. Việc gán lại cục bộ cho `@Param`, ngoại lệ của `@Once` và ngữ nghĩa thay đổi thuộc tính đối tượng cần đối chiếu theo phiên bản hiện tại; ưu tiên dùng sự kiện để cập nhật bên sở hữu, tránh sửa ngầm trạng thái của cha.
- `@Computed` theo dõi các phụ thuộc có thể quan sát được, không giới hạn ở “chỉ `@Trace`”.
- Hàm `connect` của AppStorageV2/PersistenceV2 dùng các overload gồm class constructor, key/factory; không phải `.connect(this, 'key', type)`, và cũng không chỉ gọi được bên trong component.
- Chỉ dùng cầu nối tương thích tương ứng cho các đối tượng cần duy trì khả năng quan sát xuyên hệ thống; giá trị nguyên thủy hoặc đầu vào không cần phản ứng (reactive) không bắt buộc gọi UIUtils. Với API tương thích, cần kiểm tra phiên bản tối thiểu và vấn đề proxy lặp lại.

Khi trạng thái không làm mới, kiểm tra tuần tự: UI có đọc phụ thuộc hay không → giá trị và tham chiếu có thay đổi hay không → thay đổi thực tế có nằm trong phạm vi quan sát hay không → chiều đồng bộ cha-con → key danh sách / thông báo dữ liệu có đúng hay không. Không dựa vào `setTimeout` để che giấu việc ghi trạng thái trong lúc render.

Builder:
- Hành vi cập nhật của tham số truyền theo giá trị thông thường và tham số truyền theo tham chiếu là khác nhau. Khi cần theo dõi tham chiếu, dùng đối tượng đơn tham số, `$$` hoặc binding API được hỗ trợ tùy theo phiên bản mục tiêu; kiểu dữ liệu dùng interface/class có tên.
- Không sửa đổi đầu vào trong khi render. Khi cần ghi ngược lại từ thao tác người dùng, truyền sự kiện hoặc setter phù hợp, không sao chép toàn bộ đối tượng đầu vào thành các trường thông thường không có tính phản ứng.
- Kiểu tham số của `wrapBuilder` là tuple, ví dụ `WrappedBuilder<[CardData]>`; kiểm tra tham số thực tế theo khai báo.
- Không thực thi Builder bên trong `@Watch` để ép làm mới; không bắt buộc mã nguồn Builder phải xuất hiện trước `build()`.

[Thẻ API trạng thái](../quick-apis/08-state-decorators.md) · [Render](06-rendering.md)
