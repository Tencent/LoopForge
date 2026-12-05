# Tạo tài liệu (doc-generation)

## Yêu cầu đầu vào

1. **Mã nguồn/Dự án** (bắt buộc): Mã nguồn hoặc mô tả dự án cần tạo tài liệu
2. **Loại tài liệu** (bắt buộc): Tài liệu hàm/README/Tài liệu API/Tài liệu kiến trúc
3. **Định dạng đầu ra** (tùy chọn): Markdown/HTML/reStructuredText, mặc định là Markdown
4. **Đối tượng đọc** (tùy chọn): Lập trình viên/Người dùng/Vận hành (Ops), mặc định là lập trình viên
5. **Ngôn ngữ** (tùy chọn): Tiếng Trung/Tiếng Anh, mặc định là tiếng Trung

## Quy trình thực hiện

### Bước 1: Kiểm tra tính nhất quán với Spec

Kiểm tra tính nhất quán với spec trước khi viết tài liệu:

- **Nếu có spec**: Đảm bảo mô tả trong tài liệu nhất quán với scenario trong spec
- **Nếu phát hiện không nhất quán**: Đánh dấu điểm sai lệch giữa tài liệu và spec, đề xuất cập nhật đồng bộ
- **Nếu không có spec**: Ghi chú trong tài liệu "Dựa trên triển khai hiện tại, đề xuất bổ sung spec"

```
✓ Spec一致性检查:
- 文档描述 vs Spec: [一致/不一致]
- 需要同步更新: [是/否]
```

### Bước 2: Phân tích nội dung

- Phân tích đối tượng đọc mục tiêu (lập trình viên/người dùng/người bảo trì)
- Xác định loại tài liệu và mức độ chi tiết
- Nhận diện các điểm thông tin then chốt

### Bước 3: Thiết kế cấu trúc

- Thiết kế đề cương và các chương mục tài liệu
- Xác định ví dụ minh họa và sơ đồ
- Lập kế hoạch tham chiếu chéo

### Bước 4: Viết nội dung

- Viết mô tả rõ ràng, súc tích
- Bổ sung ví dụ mã nguồn và ảnh chụp màn hình
- Bao gồm các kịch bản sử dụng và thực hành tốt nhất (best practices)
- **Tham chiếu Spec**: Trích dẫn scenario trong spec tại các mục liên quan làm căn cứ cho hành vi

### Bước 5: Trích dẫn nguồn và truy xuất nguồn gốc

Các kết luận then chốt, mô tả hành vi, trường giao diện (interface field), mục cấu hình và điều kiện giới hạn trong tài liệu phải truy xuất được nguồn gốc; nội dung không thể xác minh phải gắn nhãn "Chờ xác nhận", tuyệt đối không bịa đặt nguồn.

| Loại nguồn | Định dạng trích dẫn | Ngữ cảnh sử dụng |
| ------------- | ----------------------------------------- | ------------------------------------ |
| Mã nguồn cục bộ | `Nguồn: path/to/file.ext:line` | Hành vi hàm, tham số, giá trị mặc định, xử lý lỗi |
| Spec/Scenario | `Nguồn: spec.md / Scenario: xxx` | Hành vi nghiệp vụ, tiêu chí nghiệm thu, điều kiện biên |
| API/OpenAPI | `Nguồn: openapi.yaml#/paths/...` | Đường dẫn API, tham số yêu cầu, trường phản hồi, mã lỗi |
| Cấu hình/Môi trường | `Nguồn: .env.example / config/*.php` | Biến môi trường, tham số triển khai, cấu hình mặc định |
| Ca kiểm thử (Test case) | `Nguồn: tests/...` | Ví dụ đầu vào/đầu ra, kịch bản hồi quy, luồng ngoại lệ |
| Tài liệu chính thức | `Nguồn: URL tài liệu chính thức + ngày truy cập` | Mô tả hành vi của framework/API/dependency |
| Bộ nhớ dự án | `Nguồn: project_memory.md / Decision: xxx` | Quy ước sẵn có, quyết định lịch sử, chuẩn mực nhóm |

Khuyến nghị thêm mục “Nguồn tài liệu” ở cuối tài liệu:

```markdown
## 资料来源

- `src/OrderService.php:42-88`：订单状态流转逻辑
- `spec.md / Scenario: cancel-paid-order`：已支付订单取消规则
- `openapi.yaml#/paths/~1orders~1{id}/post`：接口请求和响应结构
```

### Bước 6: Kiểm tra chất lượng

- Kiểm tra tính chính xác và tính đầy đủ
- Xác minh ví dụ mã nguồn có thể chạy được
- Xác nhận tính nhất quán về định dạng
- **Đồng bộ Spec**: Xác nhận tài liệu không xung đột với spec

### Bước 7: Ghi vào bộ nhớ dự án

Sau khi tạo xong tài liệu, ghi lại các quyết định quan trọng vào bộ nhớ dự án (xem `project-memory-management.md`):

- Ghi lại lý do chọn cấu trúc tài liệu và mẫu (template)
- Ghi lại các quy ước chuẩn mực của tài liệu API
- Cập nhật chỉ mục tài liệu dự án để đảm bảo tính nhất quán cho các tài liệu về sau

## Định dạng đầu ra

### Ví dụ tài liệu hàm

````markdown
## [函数名]

**功能**：[一句话说明]

**签名**：

```[语言]
[函数签名]
```

**参数**：
| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| [参数] | [类型] | [是/否] | [说明] |

**返回值**：
| 类型 | 说明 |
|------|------|
| [类型] | [说明] |

**异常**：
| 异常 | 说明 |
|------|------|
| [异常] | [触发条件] |

**示例**：

```[语言]
[使用示例]
```
````

### Ví dụ README

````markdown
# [项目名]

[项目简介]

## 功能特性

- [特性1]
- [特性2]

## 安装

```bash
[安装命令]
```

## 使用

```[语言]
[使用示例]
```

## API文档

自动由代码注解/JSDoc/Python docstrings 提取生成。如项目接入 Swagger/OpenAPI，同时导出机器可读接口定义。

## 贡献

[贡献指南]
````

## Tiêu chuẩn chất lượng

- Tài liệu phải phản ánh chính xác chức năng của mã nguồn, không được bịa đặt chức năng không tồn tại
- Mô tả tham số phải bao gồm kiểu dữ liệu, tính bắt buộc và phạm vi giá trị
- Mã ví dụ phải chạy được trực tiếp, không được là mã giả (pseudocode)
- README phải bao gồm hướng dẫn cài đặt và sử dụng, không thể chỉ có danh sách tính năng
- Tài liệu API phải bao gồm mã lỗi và các tình huống ngoại lệ
- Không được bỏ sót thông tin then chốt (như các mục cấu hình bắt buộc, yêu cầu môi trường)
- Kết luận then chốt phải có nguồn; khi thiếu nguồn phải gắn nhãn "Chờ xác nhận" và nêu phương pháp xác minh tiếp theo

## Cơ chế lùi về khi thất bại (Fallback)

| Bước | Điều kiện thất bại | Mục tiêu lùi về | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Kiểm tra tính nhất quán với Spec | Không có spec hoặc spec mâu thuẫn nghiêm trọng với mã nguồn | Gắn nhãn "Suy ngược dựa trên triển khai hiện tại", bỏ qua kiểm tra tính nhất quán | Đề xuất thực hiện Phát triển hướng Spec (Spec-driven development) trước để bổ sung đầy đủ spec |
| Bước 2: Phân tích nội dung | Khối lượng mã nguồn lớn, các điểm thông tin then chốt vượt quá khả năng phân tích trong một lần | Phân tích theo từng đợt dựa trên mô-đun, mỗi đợt xuất tài liệu cục bộ | Đề xuất thu hẹp phạm vi tài liệu hoặc tạo theo từng chương mục |
| Bước 3: Thiết kế cấu trúc | Sự kết hợp giữa loại tài liệu và đối tượng đọc gây xung đột cấu trúc | Ưu tiên phục vụ đối tượng đọc chính, đối tượng phụ bổ sung bằng phụ lục | Xuất ra hai phương án cấu trúc để người dùng lựa chọn |
| Bước 4: Viết nội dung | Ví dụ mã nguồn không thể chạy trực tiếp | Gắn nhãn "Ví dụ chờ xác minh", cung cấp khung mã giả | Xuất ví dụ tối thiểu có thể chạy được + đánh dấu chờ bổ sung |
| Bước 5: Trích dẫn nguồn và truy xuất nguồn gốc | Không tìm thấy nguồn cho kết luận then chốt | Gắn nhãn "Chờ xác nhận", liệt kê bằng chứng mã nguồn/Spec/tài liệu cần bổ sung | Không viết kết luận đó như một sự thật đã được xác nhận |
| Bước 6: Kiểm tra chất lượng | Phát hiện tài liệu không nhất quán với chức năng của mã nguồn | Quay lại Bước 4 để chỉnh sửa nội dung | Đánh dấu danh sách điểm không nhất quán, đề xuất rà soát đồng bộ giữa mã nguồn và tài liệu |
| Bước 7: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất chỉ mục tài liệu ra tệp cục bộ | Gắn nhãn "Chỉ mục chưa được lưu đọng", nhắc người dùng lưu thủ công |

> Quy chuẩn số lần thử lại được thống nhất tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`; bảng này chỉ liệt kê các mục khác biệt (Mục tiêu lùi về / Lộ trình leo thang).

## Reference liên quan

- **frontend-design** (Thiết kế frontend) — Tham khảo `frontend-design` khi tạo tài liệu hệ thống thiết kế (design system), quy chuẩn thành phần (component), mô tả tương tác trang
- **code-review** (Rà soát mã nguồn) — Có thể dùng `code-review` trước khi tạo tài liệu để đảm bảo logic mã nguồn chính xác
- **api-design** (Thiết kế API) — Sau khi hoàn tất thiết kế API, có thể dùng `doc-generation` để tạo tài liệu giao diện (API)
- **code-generation** (Sinh mã nguồn) — Sau khi sinh mã nguồn, có thể dùng `doc-generation` để tạo tài liệu đi kèm
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại cấu trúc tài liệu, lý do chọn mẫu, quy ước chuẩn mực tài liệu API và cập nhật chỉ mục tài liệu
