## 13. Kiểm soát kết xuất

> Nguồn: `hmos-arkui-develop-skill` phiên bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng kho tri thức](../index.md).

| Cú pháp | Tóm tắt điểm vào | Lưu ý |
|---|---|---|
| if/else | Kết xuất nhánh UI có điều kiện | Không sửa đổi trạng thái bên trong điều kiện |
| ForEach | `ForEach(arr, itemGenerator, keyGenerator?)` | key là tùy chọn; dữ liệu động nên dùng key nghiệp vụ ổn định và duy nhất |
| LazyForEach | `LazyForEach(dataSource, itemGenerator, keyGenerator?)` | IDataSource và thông báo thay đổi, cần khớp với container |
| Repeat | `Repeat<T>(arr)` | Kiểm tra phiên bản để biết phạm vi hỗ trợ của chế độ thường/ảo và hệ thống trạng thái |

Các phương thức thường dùng của RepeatAttribute ở API 24: each, key, virtualScroll, template, templateId. Thuộc tính options của virtualScroll có thể chứa `totalCount`; thuộc tính options của template có thể chứa `cachedCount`. Không viết các trường của options thành chuỗi gọi `.totalCount()` hoặc `.cachedCount()` không tồn tại. Thuộc tính cachedCount của chính container cuộn là một interface khác.

[Quy tắc kết xuất](../quick-rules/06-rendering.md) · [Quy tắc bố cục](../quick-rules/12-layout.md)
