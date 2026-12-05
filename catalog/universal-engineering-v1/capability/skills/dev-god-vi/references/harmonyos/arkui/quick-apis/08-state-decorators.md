## 8. Điểm vào API quản lý trạng thái

> Nguồn: phiên bản mới `hmos-arkui-develop-skill`; xem tích hợp và phạm vi phiên bản tại [Điểm vào kho tri thức](../index.md).

Trước tiên hãy xác nhận hướng đồng bộ theo [Quy tắc trạng thái](../quick-rules/05-state.md), giữ nguyên V1/V2 mà dự án đang dùng.

### V1

| API | Tác dụng |
|---|---|
| @State / @Prop / @Link | Trạng thái cục bộ, bản sao một chiều, đồng bộ hai chiều |
| @Observed / @ObjectLink | Quan sát lớp và liên kết đối tượng |
| @Provide / @Consume | Truyền xuyên tầng component |
| @Watch | Callback thay đổi gắn trên trạng thái được quan sát |
| AppStorage / LocalStorage | Trạng thái cấp ứng dụng hoặc phạm vi chỉ định; kiểm tra chữ ký thực tế của setOrCreate/get/set/has và các phương thức tương tự |
| @StorageLink / @StorageProp | Thiết lập quan hệ hai chiều hoặc một chiều với AppStorage |
| @LocalStorageLink / @LocalStorageProp | Thiết lập quan hệ với LocalStorage chỉ định |
| PersistentStorage | Lưu trữ bền vững các khóa đã chọn, kiểm tra kiểu giá trị mặc định, xử lý lỗi và dọn dẹp |

### V2

| API | Tác dụng |
|---|---|
| @Local / @Param / @Event | Trạng thái cục bộ, đầu vào từ bên ngoài, cập nhật qua callback |
| @Provider / @Consumer | Truyền xuyên tầng |
| @ObservedV2 / @Trace | Quan sát thuộc tính lớp |
| @Once / @Monitor / @Computed | Nhận một lần, lắng nghe, giá trị dẫn xuất |
| AppStorageV2 / PersistenceV2 | Kết nối trạng thái dựa trên kiểu và factory; gọi theo từng overload connect tương ứng |
| UIUtils | Các năng lực như makeObserved, cầu nối tương thích phải tra cứu từng mục theo phiên bản mục tiêu |

Dạng phổ biến của AppStorageV2.connect ở API 24 là `connect<T>(type, keyOrDefaultCreator?, defaultCreator?)`, kết quả có thể là undefined; không phải `connect(this, 'key', type)`. PersistenceV2 cần đối chiếu riêng về tuần tự hóa lưu trữ bền vững và ràng buộc hàm tạo, không thể suy đoán chữ ký đầy đủ chỉ vì trùng tên. API lưu trữ V2 không bị giới hạn chỉ dùng bên trong phương thức của component.

### Tái sử dụng UI và kiểu dáng

Phạm vi và cơ chế cập nhật phụ thuộc của Builder/LocalBuilder/BuilderParam khác nhau; đối chiếu theo cách dùng cụ thể. [Quy tắc tham số Builder](../quick-rules/05-state.md) và [Quy tắc kiểu dáng](../quick-rules/10-style.md) được xử lý tách biệt.

Kiểu dáng đa trạng thái là phương thức thuộc tính `.stateStyles(...)`, không viết `@StateStyles`. Các API mới hơn như SyncMonitor, ReusableV2, Binding cần có hỗ trợ phiên bản tương ứng, không thể chỉ vì “V2 khả dụng từ API 12” mà mặc định toàn bộ các API về sau đều tồn tại ở API 12.
