# Cú pháp và kiểu dữ liệu ArkTS

Chủ yếu nhắm đến các ràng buộc ArkTS 1.x phổ biến trong các dự án ArkUI `.ets` hiện có. Các chế độ ArkTS mới hơn có thể khác; hãy lấy chẩn đoán của trình biên dịch hiện tại và tài liệu di trú chính thức làm chuẩn, không thể coi bảng này là lệnh cấm cú pháp cho mọi phiên bản.

| Chẩn đoán/Tình huống thường gặp | Cách xử lý |
|---|---|
| `arkts-no-any-unknown` | Định nghĩa kiểu cụ thể hoặc kiểu hợp nhất có thể phân biệt (discriminated union) cho dữ liệu nghiệp vụ; không dùng `as unknown as T` để lách kiểm tra |
| `arkts-no-untyped-obj-literals` | Cung cấp interface/class có tên hoặc ngữ cảnh Record phù hợp cho đối tượng; đối số truyền vào lời gọi hàm đã xác định được kiểu từ ngữ cảnh có thể sử dụng object literal hợp lệ |
| `arkts-no-obj-literals-as-types` | Tách kiểu đối tượng nội tuyến thành interface/class có tên |
| `arkts-no-destruct-*` | Đối với cú pháp destructuring hiện chưa được hỗ trợ, hãy chuyển sang truy cập trường tường minh hoặc dùng biến tạm |
| `arkts-no-structural-typing` | Sử dụng kiểu tuân thủ quan hệ khai báo, extends/implements; không dựa vào sự trùng khớp hình dạng ngẫu nhiên của các kiểu không tương thích |
| `arkts-no-decl-merging` | Kiểm tra khai báo trùng lặp trong cùng phạm vi, ô nhiễm toàn cục của script, trùng tên khi import; cùng tên trong các mô-đun độc lập không tự động gây xung đột |
| `arkts-no-func-expressions` / `arkts-no-nested-funcs` | Dùng arrow function làm callback, hoặc tách thành phương thức của lớp/hàm cấp mô-đun |
| `arkts-no-ctor-prop-decls` | Khai báo trường trong thân lớp, gán giá trị tường minh trong hàm tạo |
| `arkts-no-props-by-index` / `arkts-no-indexed-signatures` | Trường cố định dùng truy cập bằng dấu chấm; từ điển dùng Record/Map được phiên bản đích hỗ trợ |
| `arkts-no-spread` | Phân biệt spread đối tượng và spread mảng, không thể cấm đồng loạt `...` |
| `arkts-no-inferred-generic-params` | Bổ sung tham số kiểu tại các lời gọi thực sự không thể suy luận; không yêu cầu mọi lời gọi generic có thể suy luận được đều phải viết kiểu tường minh |
| `arkts-no-implicit-return-types` | Bổ sung kiểu trả về cho các hàm yêu cầu khai báo tường minh; xử lý riêng các cú pháp đặc biệt của trình biên dịch UI |

Các biểu thức tham số như `Text(this.ready ? '完成' : '处理中')`, template string, arrow function, `as`, spread mảng và các cú pháp tương tự không thể bị viết lại một cách máy móc chỉ vì những lệnh cấm mơ hồ. `as` chỉ hỗ trợ kiểu tĩnh, không thực hiện kiểm tra lúc chạy.

```ets
interface TaskRaw { id?: number; title?: string }
// 从网络/JSON来的数据还要检查字段实际类型和业务范围。
// 仅 `JSON.parse(text) as TaskRaw` 或使用 ?? 默认值不构成验证。
```

- Kiểm tra rỗng đối với `Map.get`, `find`, tham số tùy chọn và kết quả bất đồng bộ; không gán mặc định dữ liệu cốt lõi bị thiếu thành 0 hoặc chuỗi rỗng để che giấu lỗi.
- Không tự động đổi toàn bộ `null` thành `undefined`; duy trì hợp đồng giao diện.
- Có thể giữ nguyên suy luận kiểu khi ngữ cảnh callback suy luận chính xác; khai báo kiểu tường minh tại giao diện công khai hoặc nơi suy luận chưa đủ.
- Việc viết lại ngữ nghĩa mảng/đối tượng phải giữ nguyên hành vi. `obj.k !== undefined` không tương đương với việc kiểm tra thuộc tính tồn tại; trước khi bỏ import có tác dụng phụ, hãy xác nhận tác dụng phụ khởi tạo đã được điểm vào tường minh đảm nhận.
- Sử dụng export/import đúng cách cho các kiểu liên mô-đun; không chuyển toàn bộ các lớp và interface thành toàn cục.

[Cổng tra cứu mã lỗi](../quick-apis/18-error-code.md) · [Đặt tên component](03-component.md) · [Cú pháp build](04-build.md)
