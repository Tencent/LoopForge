# Thiết kế API

## Yêu cầu đầu vào

1. **Yêu cầu nghiệp vụ** (bắt buộc): Kịch bản nghiệp vụ và chức năng cần thiết kế
2. **Mô hình dữ liệu** (bắt buộc): Các thực thể và trường cốt lõi
3. **Loại giao diện** (tùy chọn): RESTful hoặc GraphQL, mặc định RESTful
4. **Giao diện hiện có** (tùy chọn): Nếu đã có một phần giao diện cần tương thích
5. **Yêu cầu đặc biệt** (tùy chọn): Ví dụ "cần hỗ trợ thao tác hàng loạt", "cần callback Webhook"

## Quy trình thực hiện

### Bước 1: Kiểm tra kịch bản Spec

Trước khi thiết kế, kiểm tra xem đã có spec rõ ràng chưa:

- **Nếu có spec**: Trích xuất Requirement và Scenario trong spec làm căn cứ thiết kế giao diện, đảm bảo mỗi Requirement tương ứng với ít nhất một endpoint, mỗi Scenario ánh xạ thành phản hồi thành công/lỗi của giao diện
- **Nếu không có spec**: Nhắc người dùng sử dụng `spec-driven-development` trước để thống nhất yêu cầu, hoặc tạo spec gọn nhẹ dựa trên yêu cầu nghiệp vụ

```
✓ Kiểm tra kịch bản Spec: [Đã phát hiện/Chưa phát hiện] đặc tả yêu cầu
[Nếu phát hiện, liệt kê ánh xạ Requirement → Endpoint]
```

### Bước 2: Phân tích yêu cầu

- Xác định kịch bản sử dụng và người dùng của API
- Xác định ranh giới chức năng của API
- Làm rõ mô hình dữ liệu đầu vào và đầu ra

### Bước 3: Áp dụng nguyên tắc thiết kế

- Áp dụng nguyên tắc thiết kế RESTful hoặc GraphQL
- Thiết kế cấu trúc URL và phương thức HTTP
- Định nghĩa định dạng yêu cầu/phản hồi

### Bước 4: Thiết kế chi tiết

- Thiết kế đặc tả chi tiết cho từng endpoint
- Định nghĩa chiến lược xử lý lỗi
- Thiết kế cơ chế xác thực và phân quyền
- Nếu giao diện liên quan đến tác vụ dài/xử lý theo lô/nhập xuất/tác vụ sinh dữ liệu, bắt buộc phải áp dụng kiến trúc AJAX tiệm tiến chống treo `Init → Step → Poll`

### Bước 5: Định nghĩa đặc tả API

```markdown
## API Spec: [Tên API]

### ADDED Requirements

#### Requirement: [Tên endpoint]

The system SHALL provide an endpoint to [mô tả chức năng].

##### Scenario: Yêu cầu thành công

- GIVEN [điều kiện tiên quyết]
- WHEN gửi yêu cầu `[METHOD] [đường dẫn]`
- THEN trả về [mã trạng thái] và [nội dung phản hồi]

##### Scenario: Xử lý lỗi

- GIVEN [điều kiện tiên quyết gây lỗi]
- WHEN gửi yêu cầu `[METHOD] [đường dẫn]`
- THEN trả về [mã trạng thái lỗi] và [nội dung phản hồi lỗi]

### Design

- **Cấu trúc URL**: [mô tả cấu trúc]
- **Phương thức xác thực**: [cơ chế xác thực]
- **Chiến lược phiên bản**: [quản lý phiên bản]

### File Changes

- `[tệp định nghĩa API]` (new/modified)

```

#### Xác minh đặc tả (bắt buộc)

Sau khi định nghĩa đặc tả API xong, bắt buộc phải hoàn thành các bước xác minh sau mới được chuyển sang tạo tài liệu:

- [ ] **Tính nhất quán của contract**: Mỗi Requirement có ít nhất một Scenario bao phủ, Given/When/Then của Scenario đầy đủ
- [ ] **Mã lỗi đầy đủ**: Mỗi endpoint định nghĩa mã trạng thái thành công và mã lỗi cho ít nhất một loại kịch bản lỗi
- [ ] **Xác thực/Phân quyền**: Các endpoint cần xác thực quyền đã ghi rõ phương thức xác thực và quyền hạn cần thiết
- [ ] **Phân trang/Giới hạn tốc độ**: Các endpoint danh sách đã định nghĩa tham số phân trang và chiến lược giới hạn tốc độ
- [ ] **Tính lũy đẳng**: Các thao tác ghi đã ghi rõ có lũy đẳng hay không, các thao tác không lũy đẳng đã định nghĩa chiến lược thử lại
- [ ] **Quy ước đặt tên**: Đường dẫn, trường dữ liệu, mã lỗi tuân thủ quy ước đặt tên thống nhất (như snake_case / camelCase)
- [ ] **Contract tác vụ dài**: Các thao tác tốn thời gian áp dụng mô hình Init-Step-Poll, đã định nghĩa ID tác vụ, endpoint truy vấn tiến độ, endpoint hủy và chiến lược timeout

Nếu mục nào không thể xác minh, bắt buộc phải đánh dấu "Mục chưa xác minh" khi tạo tài liệu, tuyệt đối không được bỏ qua.

### Bước 6: Tạo tài liệu

- Tạo đặc tả OpenAPI/Swagger
- Viết ví dụ sử dụng
- Cung cấp ví dụ mã SDK

### Bước 7: Ghi vào bộ nhớ dự án

Sau khi thiết kế API xong, ghi lại các quyết định và quy chuẩn then chốt vào bộ nhớ dự án (xem `project-memory-management.md`):
- Ghi lại các quyết định thiết kế API (ví dụ: lý do chọn RESTful so với GraphQL)
- Ghi lại quy ước đặt tên giao diện và chiến lược phiên bản
- Ghi lại căn cứ lựa chọn phương án xác thực/phân quyền

## Ví dụ yêu cầu thực tế

### Ví dụ 1: Giao diện truy vấn phân trang

```text
Hãy giúp tôi thiết kế một API danh sách đơn hàng.
Tài nguyên: orders.
Điều kiện truy vấn: page, page_size, status, keyword, created_start, created_end.
Phân quyền: Chỉ vận hành quản trị (back-office) mới có quyền truy cập; người dùng thông thường không thể truy cập.
Yêu cầu: Phân trang tối đa 100; phản hồi lỗi phải có code/message; keyword hỗ trợ mã đơn hàng và số điện thoại.
Xác minh: Đưa ra ví dụ phản hồi cho yêu cầu hợp lệ, page_size không hợp lệ, truy cập không có quyền.
```

Ưu tiên nạp: `mysql-database.md`, `test-generation.md` (tệp này đã được nạp).

### Ví dụ 2: Giao diện xuất dữ liệu tác vụ dài

```text
Hãy giúp tôi thiết kế một API xuất đơn hàng, lượng dữ liệu có thể vượt quá 100.000 bản ghi.
Yêu cầu: Không được xuất đồng bộ trong một yêu cầu đơn lẻ, bắt buộc dùng Init-Step-Poll; hỗ trợ tiến độ, nguyên nhân thất bại, hủy và thử lại.
Phân quyền: Chỉ quản trị viên mới được phép xuất; tệp xuất hết hạn sau 24 giờ.
Frontend: Cần các trường polling và câu thông báo lỗi.
Xác minh: Đưa ra ví dụ yêu cầu/phản hồi cho Init, Step, Poll, Cancel.
```

Ưu tiên nạp: `frontend-design.md`, `test-generation.md` (tệp này đã được nạp).

## Định dạng đầu ra

````

## Tài liệu thiết kế API

### Định nghĩa tài nguyên

| Tài nguyên | Mô tả | Trường cốt lõi |
| -------- | ------ | ---------- |
| [Tên tài nguyên] | [Mô tả] | [Danh sách trường] |

### Danh sách giao diện

#### [Tên giao diện]

**URL**: `[METHOD] /path`
**Mô tả**: [Mô tả chức năng]

**Tham số yêu cầu**:
| Trường | Kiểu | Bắt buộc | Mô tả |
|------|------|------|------|
| [Trường] | [Kiểu] | [Có/Không] | [Mô tả] |

**Định dạng phản hồi**:

```json
{
  "code": 0,
  "data": { ... },
  "message": "success"
}
```

**Mã lỗi**:
| Mã lỗi | Mô tả |
|--------|------|
| [CODE] | [Mô tả] |

### Quy chuẩn chung

- **Phương thức xác thực**: [Bearer Token / API Key / OAuth2]
- **Kiểm soát phiên bản**: [Đường dẫn URL / Header / Tham số]
- **Phương thức phân trang**: [Phân trang theo số trang / Phân trang theo con trỏ]
- **Định dạng dữ liệu**: [snake_case / camelCase]

### Quy chuẩn giao diện tác vụ dài (nếu áp dụng)

| Endpoint | Phương thức | Mô tả |
|------|------|------|
| `/tasks/{type}/init` | POST | Tạo tác vụ, trả về `task_id`, `total`, trạng thái ban đầu `queued` |
| `/tasks/{task_id}/step` | POST | Thực thi một lô xử lý, trả về tiến độ và `has_more` |
| `/tasks/{task_id}/poll` | GET | Truy vấn trạng thái tác vụ, tiến độ, lỗi và kết quả |
| `/tasks/{task_id}/cancel` | POST | Đánh dấu hủy tác vụ, trả về `status=cancelled`; Step đang chạy sẽ thoát nhẹ nhàng sau khi phát hiện cờ hủy ở lô tiếp theo |

**Phản hồi Step bắt buộc phải bao gồm**: `task_id`, `status`, `processed`, `total`, `percent`, `has_more`, `message`, `errors`

````

## Tiêu chuẩn chất lượng

- URL bắt buộc phải dùng danh từ số nhiều, không được dùng động từ (như /users thay vì /getUsers)
- Phương thức HTTP phải đúng ngữ nghĩa (GET không gây tác dụng phụ, POST tạo mới, PUT cập nhật lũy đẳng, DELETE xóa)
- Phản hồi lỗi bắt buộc phải bao gồm mã lỗi máy đọc được và thông báo người đọc được
- Giao diện phân trang bắt buộc phải nêu rõ kích thước trang tối đa và kích thước trang mặc định
- Thao tác nhạy cảm (xóa, sửa hàng loạt) bắt buộc phải yêu cầu xác nhận lần hai hoặc quyền hạn đặc biệt
- Không được thiết kế giao diện trả về danh sách quá lớn (bắt buộc phải phân trang hoặc truyền luồng)
- Giao diện tác vụ dài/xử lý theo lô bắt buộc phải áp dụng `Init → Step → Poll`, không được thiết kế thực thi đồng bộ gây nghẽn trong một yêu cầu đơn lẻ
- Giao diện Step bắt buộc phải lũy đẳng, có thể thử lại và giới hạn số lượng xử lý trong một lô

## Cơ chế dự phòng khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu dự phòng | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Kiểm tra kịch bản Spec | Không có spec và yêu cầu nghiệp vụ mơ hồ | Tạo bản nháp spec gọn nhẹ dựa trên yêu cầu nghiệp vụ | Đánh dấu "Yêu cầu chưa thống nhất", đề xuất đi theo phát triển hướng Spec trước |
| Bước 2: Phân tích yêu cầu | Kịch bản nghiệp vụ liên quan đến nhiều miền, ranh giới không rõ ràng | Tách thành nhiều API con để thiết kế riêng | Xuất đề xuất tách + tiếp tục với phương án mặc định (ghi rõ giả định); sự mơ hồ có thể đảo ngược không gây chặn |
| Bước 3: Áp dụng nguyên tắc thiết kế | Cả RESTful và GraphQL đều không hoàn toàn phù hợp | Chọn phong cách chính + ngoại lệ cục bộ, ghi rõ lý do ngoại lệ | Xuất bảng so sánh hai phương án để người dùng quyết định |
| Bước 4: Thiết kế chi tiết | Cơ chế xác thực/phân quyền xung đột với hệ thống hiện có | Hạ cấp xuống xác thực tối giản (Bearer Token), đánh dấu chờ thống nhất | Xuất ma trận lựa chọn phương án xác thực, chuyển giao cho quyết định kiến trúc |
| Bước 5: Định nghĩa đặc tả API | Số lượng endpoint quá nhiều khiến một lần xuất vượt giới hạn | Xuất theo từng lô dựa trên miền tài nguyên, mỗi lô 3-5 endpoint | Đề xuất tách thành nhiều phiên bản API để thiết kế lặp |
| Bước 6: Tạo tài liệu | Tạo đặc tả OpenAPI thất bại | Hạ cấp xuống tài liệu dạng bảng Markdown, đánh dấu "Chưa tạo spec máy đọc được" | Xuất mẫu tài liệu viết tay, đề xuất bổ sung thủ công |
| Bước 7: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất Decision Record ra tệp cục bộ | Đánh dấu "Chưa lưu trữ bộ nhớ", nhắc người dùng lưu thủ công |


> Số lần thử lại thống nhất xem tại `delivery-assurance.md` mục "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các điểm khác biệt (Mục tiêu dự phòng / Lộ trình leo thang).

## Các reference liên quan

- **tech-selection** (Lựa chọn công nghệ) — Trước khi thiết kế có thể dùng `tech-selection` để xác định phương án kỹ thuật API (REST/GraphQL/gRPC)
- **code-generation** (Sinh mã nguồn) — Sau khi thiết kế có thể dùng `code-generation` để sinh mã giao diện API
- **test-generation** (Sinh ca kiểm thử) — Sau khi thiết kế có thể dùng `test-generation` để sinh kiểm thử API
- **doc-generation** (Tạo tài liệu) — Sau khi thiết kế có thể dùng `doc-generation` để tạo tài liệu API
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại các quyết định thiết kế API, quy ước đặt tên giao diện và chiến lược phiên bản
