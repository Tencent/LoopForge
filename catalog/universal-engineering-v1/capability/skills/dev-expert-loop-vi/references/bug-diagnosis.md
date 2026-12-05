# Chẩn đoán Bug (bug-diagnosis)

## Yêu cầu đầu vào

1. **Thông tin lỗi** (bắt buộc): nhật ký lỗi (log), stack trace ngoại lệ hoặc ảnh chụp màn hình báo lỗi
2. **Mã nguồn liên quan** (bắt buộc): đoạn mã xảy ra lỗi
3. **Môi trường chạy** (tùy chọn): hệ điều hành, phiên bản ngôn ngữ, phiên bản thư viện phụ thuộc
4. **Các bước tái hiện** (tùy chọn): cách kích hoạt lỗi này

### Ví dụ đầu ra

````
## Báo cáo chẩn đoán Bug

**Loại lỗi**: Runtime (màn hình trắng 500)
**Thông tin lỗi**: Uncaught TypeError: Cannot access offset of type bool
**Vị trí xảy ra**: e/class/functions.php / GetFcache / dòng 204 (ví dụ kịch bản CMS)

## Phân tích nguyên nhân gốc rễ
**Mô tả vấn đề**: Sau khi unserialize cache nhưng không kiểm tra kiểu dữ liệu, truy cập trực tiếp bằng chỉ số mảng.
**Phân tích chi tiết**: `unserialize` thất bại trả về `false` (bool); khi định dạng cache cũ không phải là mảng, truy cập trực tiếp `$cache['key']` trên PHP 8.1+ sẽ kích hoạt TypeError.
**Mã nguồn liên quan**:
```php
$cache = unserialize($str);
return $cache['key'];   // unserialize 失败返 false(bool) 时当下标访问报 TypeError
```

## Phương án sửa lỗi
```php
$cache = unserialize($str);
if (!is_array($cache)) return '';
return $cache['key'] ?? '';
```

## Phương pháp xác minh
1. Kiểm tra cú pháp `php -l` đạt
2. Dùng cache định dạng cũ để kích hoạt luồng này, xác nhận không còn màn hình trắng

## Biện pháp phòng ngừa
- Kết quả sau khi unserialize phải kiểm tra is_array trước khi truy cập chỉ số
````

## Quy trình thực thi

### Bước 1: Kiểm tra kịch bản Spec

Trước khi chẩn đoán, kiểm tra scenario trong spec liên quan:

- **Nếu có spec**: xác nhận bug có liên quan đến scenario trong spec hay không, kiểm tra Given/When/Then của scenario đã được triển khai đúng chưa
- **spec và phần triển khai không nhất quán**: có thể là bug do hiểu sai spec
- **Không có spec**: sau khi chẩn đoán, đề xuất bổ sung spec để phòng tránh các bug tương tự

```
✓ Kiểm tra kịch bản Spec:
- Scenario liên quan: [tên scenario]
- Hành vi kỳ vọng: [định nghĩa trong spec]
- Hành vi thực tế: [hành vi quan sát được]
- Phân tích sai lệch: [spec vs triển khai]
```

### Bước 2: Kiểm tra vấn đề đã biết

Kiểm tra các vấn đề đã biết trong bộ nhớ dự án:

- Tìm kiếm bản ghi bug tương tự trong bộ nhớ dự án
- Kiểm tra xem có workaround đã biết hay không
- **Phát hiện vấn đề mới**: sau khi hoàn tất chẩn đoán, nhắc nhở ghi lại vào bộ nhớ dự án

### Bước 3: Phân tích lỗi

- Nhận diện loại lỗi (lỗi cú pháp, lỗi runtime, lỗi logic, lỗi môi trường)
- Trích xuất thông tin then chốt (mã lỗi, thông báo lỗi, vị trí xảy ra)
- Phân tích stack trace (chuỗi lời gọi hàm, vị trí thực thi cuối cùng)

### Bước 4: Phân tích nguyên nhân gốc rễ

| Loại lỗi | Nguyên nhân gốc rễ phổ biến | Phương pháp phân tích |
| -------------- | ------------------------------ | ---------------------- |
| **Lỗi cú pháp** | Lỗi chính tả, dấu ngoặc không khớp, lỗi thụt lề | Định vị đến đúng số dòng và ký tự cụ thể |
| **Lỗi runtime** | Con trỏ null, tràn chỉ số mảng, lỗi kiểu dữ liệu | Kiểm tra trạng thái biến và luồng dữ liệu |
| **Lỗi logic** | Sai điều kiện rẽ nhánh, khiếm khuyết thuật toán | Truy vết đường đi thực thi và kết quả trung gian |
| **Lỗi môi trường** | Thiếu thư viện phụ thuộc, phiên bản không tương thích, sai cấu hình | Kiểm tra thông tin môi trường và thư viện phụ thuộc |
| **Lỗi đồng thời (concurrency)** | Race condition, deadlock, tranh chấp tài nguyên | Phân tích tương tác giữa các thread/coroutine |

#### Quy tắc kiểm chứng chéo suy luận

Trong phân tích nguyên nhân gốc rễ, suy luận của AI chỉ được xem là giả thuyết ứng viên, không được bàn giao trực tiếp làm kết luận. Mỗi nguyên nhân gốc rễ ứng viên phải khớp ít nhất một loại bằng chứng xác minh:

| Loại bằng chứng | Tình huống áp dụng | Cách thức xác minh |
| ---------- | ------------------------- | ----------------------------------------------------- |
| Nhật ký / Stack trace | Báo lỗi, ngoại lệ, sự cố trên production | Đối chiếu thời gian lỗi, chuỗi lời gọi, tệp và số dòng, cùng mã lỗi |
| Kiểm thử tái hiện | Khiếm khuyết chức năng có thể kích hoạt ổn định | Tạo đầu vào tối thiểu, tái hiện thất bại trước, rồi xác minh vượt qua sau khi sửa |
| Đường dẫn mã nguồn | Lỗi logic, bất thường luồng dữ liệu | Truy vết từ điểm đầu vào đến nhánh phát sinh lỗi, giải thích sự thay đổi trạng thái biến |
| Môi trường / Phiên bản | Khác biệt về thư viện phụ thuộc, runtime, cấu hình | So sánh phiên bản ngôn ngữ, phiên bản thư viện, mục cấu hình và khác biệt nền tảng |
| Nguồn chính thống bên ngoài | Hành vi framework / API / cơ sở dữ liệu chưa chắc chắn | Trích dẫn tài liệu chính thức, ghi chú phát hành (release notes) hoặc quy chuẩn đã xác minh trong dự án |
| Bằng chứng thực thi | Hiệu năng, đồng thời, rò rỉ tài nguyên | Xác minh bằng benchmark, profile, EXPLAIN, nhật ký thread/heap/GC |

Nếu thiếu bằng chứng, bắt buộc phải xuất ra "Nguyên nhân có khả năng nhất" và "Hành động cần xác minh", tuyệt đối không được ghi là nguyên nhân gốc rễ đã xác nhận. Nếu nhiều nguyên nhân gốc rễ ứng viên đều khớp với triệu chứng, hãy sắp xếp theo mức độ khả thi và đưa ra các bước loại trừ tối thiểu.

### Cổng phán định nguyên nhân gốc rễ (Phán định trước, sửa sau)

Trước khi đưa ra phương án sửa lỗi, bắt buộc phải trả lời trước: **Đây là nguyên nhân gốc rễ (root cause) hay chỉ là vá triệu chứng (symptom patch)?** Nghiêm cấm sửa mã trực tiếp khi chưa phân biệt rõ.

Tín hiệu phán định (loại bỏ toàn bộ các đường dẫn kích hoạt cùng loại vs chỉ chặn triệu chứng hiện tại), nhận diện bản vá tạm, chuỗi truy vấn bắt buộc và mô hình ngữ nghĩa hướng đồ thị / máy trạng thái: **tiêu chí xem tại `root-cause-debugging.md` mục "Bước 6: Chỉ sửa nguyên nhân gốc rễ" và "Bước 4: Truy ngược"**.

Khi rơi vào trường hợp "chỉ vá triệu chứng", phải gắn nhãn riêng "Rủi ro bản vá tạm" trong báo cáo, đồng thời đưa ra hành động rà soát tối thiểu đối với nguyên nhân gốc rễ ở thượng nguồn.

### Bước 5: Định vị vấn đề

- Chỉ rõ vị trí mã nguồn cụ thể (tệp, hàm, số dòng)
- Giải thích trạng thái của biến tại thời điểm xảy ra lỗi
- Truy vết luồng dữ liệu để tìm ra nguồn gốc vấn đề

### Bước 6: Đưa ra bản sửa lỗi (Surgical Changes)

- Đưa ra mã nguồn sau khi sửa
- Giải thích nguyên lý sửa lỗi
- **Ràng buộc Karpathy**: chỉ chỉnh sửa phần mã cần thiết để sửa Bug, không sửa mã lân cận, phong cách viết hay chú thích
- Cung cấp phương pháp xác minh bản sửa lỗi

### Bước 7: Định nghĩa tiêu chí thành công (Goal-Driven Execution)

Dựa trên nguyên nhân gốc rễ và phương án sửa lỗi đã xác định, định nghĩa rõ ràng tiêu chí "sửa lỗi thành công":

- **Kiểm thử tái hiện**: viết một đoạn kiểm thử / các bước có thể kích hoạt Bug một cách ổn định
- **Tiêu chí thành công**: trạng thái cần đạt được sau khi sửa
- **Phương pháp xác minh**: cách thức xác nhận bản sửa lỗi có hiệu lực

**Ví dụ**:

```
Tiêu chí thành công: Khi email người dùng là chuỗi rỗng, validate_user() ném ra ValueError thay vì bị crash.
Kiểm thử tái hiện: Gọi validate_user({'email': ''}) → Phải ném ra ValueError.
Phương pháp xác minh: Chạy kiểm thử tái hiện → Đạt (Pass).
```

### Bước 8: Ghi nhận vào bộ nhớ dự án

Sau khi sửa lỗi xong, ghi lại các quyết định then chốt và thay đổi vào bộ nhớ dự án (xem `project-memory-management.md`):

- Ghi nhận nguyên nhân gốc rễ của Bug và phương án sửa lỗi (mô hình Decision Record)
- Ghi nhận các biện pháp phòng ngừa và quy chuẩn lập trình mới bổ sung (mô hình Convention Capture)
- Cập nhật danh sách vấn đề đã biết để ngăn ngừa các Bug tương tự tái phát

## Ví dụ yêu cầu thực chiến

### Ví dụ 1: PHP/CMS màn hình trắng hoặc lỗi 500

```text
Giúp tôi chẩn đoán lỗi 500 trang quản trị CMS này.
Môi trường: EmpireCMS 7.5, PHP 8.2, MySQL 5.7.
Hiện tượng: Truy cập /e/admin bị màn hình trắng, trang người dùng bình thường.
Thông tin lỗi: Dán 30 dòng mới nhất trong php_errors.log.
Thay đổi gần đây: Vừa sửa plugin quản trị action_xxx.php.
Yêu cầu: Phán định các nguyên nhân khả dĩ trước, không sửa trực tiếp tệp cache; đưa ra kịch bản tái hiện tối thiểu và lệnh xác minh bản sửa lỗi.
```

Ưu tiên nạp: `bug-diagnosis.md`, `cms-development.md`, `code-review.md`.

### Ví dụ 2: API thỉnh thoảng bị timeout

```text
Giúp tôi định vị nguyên nhân API danh sách đơn hàng thỉnh thoảng bị timeout.
Môi trường: Laravel 10, PHP 8.2, MySQL 8.0.
Hiện tượng: Khi keyword rỗng thì bình thường, tìm kiếm kèm số điện thoại thỉnh thoảng vượt quá 5 giây.
Bằng chứng hiện có: Dán câu lệnh SQL truy vấn chậm, tham số API, số dòng của bảng, kết quả EXPLAIN.
Yêu cầu: Phân biệt rõ nguyên nhân gốc rễ đã xác nhận và giả thuyết cần xác minh; không thêm index trực tiếp, hãy giải thích trước tác động của index và phương án rollback.
```

Ưu tiên nạp: `bug-diagnosis.md`, `mysql-database.md`, `performance-benchmark.md`.

## Định dạng đầu ra

````
## Báo cáo chẩn đoán Bug

**Loại lỗi**: [Cú pháp/Runtime/Logic/Môi trường/Đồng thời]
**Thông tin lỗi**: [Thông báo lỗi cốt lõi]
**Vị trí xảy ra**: [Tệp/Hàm/Số dòng]

## Phân tích nguyên nhân gốc rễ

**Mô tả vấn đề**: [Giải thích trong một câu]
**Phân tích chi tiết**: [Quá trình suy luận từng bước]
**Mã nguồn liên quan**:
```[Mã nguồn gây lỗi]```

## Phương án sửa lỗi

```[Mã nguồn sau khi sửa]```

**Giải thích bản sửa lỗi**: [Vì sao lại sửa như vậy]

## Phương pháp xác minh

1. [Bước 1]
2. [Bước 2]

## Biện pháp phòng ngừa

- [Đề xuất 1]
- [Đề xuất 2]
````

## Tiêu chuẩn chất lượng

- Phân tích nguyên nhân gốc rễ bắt buộc phải dựa trên bằng chứng mã nguồn và nhật ký (log), không được phỏng đoán
- Mã nguồn sửa lỗi phải chạy được và giải quyết được vấn đề ban đầu
- Bắt buộc phải cung cấp phương pháp xác minh để người dùng xác nhận bản sửa lỗi có hiệu lực
- Đối với nguyên nhân gốc rễ chưa chắc chắn, gắn nhãn "Nguyên nhân có khả năng nhất" và liệt kê các khả năng khác
- Các lỗi liên quan đến môi trường bắt buộc phải nêu rõ yêu cầu môi trường cụ thể hoặc giới hạn phiên bản
- Không được đề xuất người dùng "thử khởi động lại" hoặc "cài đặt lại" làm phương án đầu tiên
- **Lằn ranh đỏ Karpathy**: trước khi sửa bắt buộc phải viết kiểm thử tái hiện trước, sau khi sửa phải xác minh kiểm thử đạt
- **Lằn ranh đỏ Karpathy**: chỉ chỉnh sửa phần mã cần thiết để sửa Bug, không sửa mã lân cận, phong cách viết hay chú thích
- **Cổng phản chứng (Falsification Gate)**: trước khi bàn giao bất kỳ kết luận nào, hãy dựng một phản ví dụ để thử bác bỏ nó; chỉ khi không dựng được phản ví dụ mới được phép bàn giao. Chạy thông ≠ Đúng. Phát hiện chu trình viết sai ba lần, nguyên nhân gốc rễ không phải vì thiếu checklist, mà vì mỗi lần viết xong không có ai phản biện công kích nó; cổng này ép chuyển từ "chạy thông là giao" thành "phản chứng xong mới giao"

## Các mẫu Bug phổ biến trên CMS

Khi đối tượng chẩn đoán là PHP+MySQL CMS, ưu tiên rà soát các mẫu sau:

| Loại Bug | Biểu hiện điển hình | Nguyên nhân gốc rễ phổ biến | Hướng khắc phục |
| ------------ | ------------------------------------------------- | --------------------------------------- | ---------------------------------------------------------- |
| Tương thích phiên bản PHP | `Fatal error: Uncaught TypeError` / `Deprecated:` | Mã nguồn phiên bản cũ chạy trên PHP phiên bản cao | Xem bảng kiểm tra tương thích PHP 8.x tại `cms-development.md` |
| Cache CMS mất hiệu lực | Đã sửa mã nguồn nhưng trang không thay đổi | Cache template/dữ liệu của CMS chưa được dọn sạch | Xóa `runtime/` `e/tmp/` `data/dbcache/` rồi thử lại |
| Lỗi engine template | Thẻ không được phân giải hoặc xuất ra thẻ thô | Lỗi cú pháp template hoặc khác biệt phiên bản engine | Kiểm tra đóng thẻ template và cú pháp tương ứng với phiên bản CMS |
| Tiền tố bảng cơ sở dữ liệu | `Table 'xxx_tablename' doesn't exist` | Cấu hình tiền tố bảng không khớp với thực tế | Kiểm tra thiết lập tiền tố bảng trong tệp cấu hình CMS |
| Truy vấn chậm MySQL | Trang bị giật lag / SQL timeout / CPU tăng vọt | Thiếu index, quét toàn bộ bảng (full table scan), bảng tạm sắp xếp | Thu thập SQL, tham số, số dòng của bảng và EXPLAIN, tham khảo `mysql-database.md` |
| Deadlock MySQL | `Deadlock found when trying to get lock` | Thứ tự transaction không nhất quán hoặc phạm vi khóa quá lớn | Rút ngắn transaction, thống nhất thứ tự cập nhật, kiểm tra mức độ trúng index |
| Dữ liệu tuần tự hóa (serialized) | `unserialize(): Error at offset` | Dữ liệu tuần tự hóa như `wp_options` của WordPress bị hỏng | Dùng `maybe_unserialize()` hoặc sửa lại độ dài chuỗi tuần tự hóa |
| Định tuyến URL tĩnh giả (rewrite) | Lỗi 404 hoặc quy tắc định tuyến không có hiệu lực | Thiếu quy tắc `.htaccess` / Nginx rewrite | Kiểm tra quy tắc rewrite và cấu hình định tuyến của CMS |
| Mã hóa ký tự tệp (encoding) | Lỗi font chữ tiếng Trung / `headers already sent` | Trộn lẫn mã hóa UTF-8 BOM / GBK | Thống nhất dùng UTF-8 không BOM, đọc ghi tệp bằng chế độ nhị phân |

Xem chi tiết tại `cms-development.md`.

## Reference liên quan

- **karpathy-coding-guidelines** (Quy chuẩn lập trình Karpathy) — trước khi sửa có thể dùng `karpathy-coding-guidelines` để xác nhận chiến lược sửa lỗi tuân thủ nguyên tắc chỉnh sửa chính xác
- **code-review** (Đánh giá mã nguồn) — sau khi sửa có thể dùng `code-review` để kiểm tra xem có phát sinh vấn đề mới không
- **test-generation** (Tạo ca kiểm thử) — sau khi sửa có thể dùng `test-generation` để tạo kiểm thử hồi quy
- **code-generation** (Sinh mã nguồn) — với các bản sửa lỗi phức tạp có thể dùng `code-generation` để tạo triển khai thay thế
- **cms-development** (Phát triển mở rộng CMS) — kịch bản PHP+MySQL CMS tham khảo phần kiểm tra tương thích và các mẫu Bug phổ biến trong `cms-development.md`
- **mysql-database** (Cơ sở dữ liệu MySQL) — lỗi cơ sở dữ liệu, truy vấn chậm, deadlock, vấn đề cấu trúc bảng và index tham khảo `mysql-database.md`
- **project-memory-management** (Quản lý bộ nhớ dự án) — ghi nhận nguyên nhân gốc rễ của Bug, phương án sửa lỗi và biện pháp phòng ngừa

## Cơ chế dự phòng khi thất bại


> Quy chuẩn số lần thử lại xem thống nhất tại `delivery-assurance.md` mục "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các hạng mục khác biệt (mục tiêu dự phòng / lộ trình leo thang).

| Bước | Điều kiện thất bại | Mục tiêu dự phòng | Lộ trình leo thang khi không thể khôi phục |
| --------------------------------------------- | --------------------------------------- | ---------------------------------------- | ------------------------------------------------- |
| Bước 1: Kiểm tra kịch bản Spec | Không có spec hoặc spec không nhất quán với phần triển khai | Chẩn đoán dựa trên mã nguồn và thông tin lỗi, gắn nhãn "Không có spec đối chiếu" | Sau khi chẩn đoán, đề xuất đi theo hướng Phát triển hướng Spec (Spec-driven) để bổ sung spec phòng ngừa bug tương tự |
| Bước 2: Kiểm tra vấn đề đã biết | Bộ nhớ dự án không khả dụng hoặc không có bản ghi liên quan | Bỏ qua bước kiểm tra vấn đề đã biết, gắn nhãn "Chưa nạp bộ nhớ" | Chẩn đoán độc lập dựa trên thông tin hiện có, sau khi hoàn tất chẩn đoán thì nhắc ghi nhận thủ công |
| Bước 3: Phân tích lỗi | Thông tin lỗi không đầy đủ, không thể phân loại | Khớp với phân loại lỗi gần nhất dựa trên thông tin sẵn có | Thông báo tập thông tin tối thiểu cần thiết (thông báo lỗi + thao tác kích hoạt), chờ bổ sung |
| Bước 4: Phân tích nguyên nhân gốc rễ | Nhiều nguyên nhân gốc rễ khả dĩ đều khớp triệu chứng, không thể xác định duy nhất | Liệt kê các nguyên nhân gốc rễ ứng viên, sắp xếp theo mức độ khả thi | Xuất ra ma trận chẩn đoán (Nguyên nhân ứng viên × Phương pháp xác minh) để người dùng loại trừ từng mục |
| Bước 5: Định vị vấn đề | Liên quan đến thư viện bên thứ ba / dịch vụ ngoài, không thể kiểm tra mã nguồn | Đánh dấu ranh giới bên thứ ba, định vị điểm gần nhất có thể kiểm soát trong chuỗi lời gọi | Đưa ra phương án workaround, đề xuất gửi issue cho bên thứ ba |
| Bước 6: Đưa ra bản sửa lỗi (Surgical Changes) | Phương án sửa lỗi đòi hỏi tái cấu trúc quy mô lớn (vượt quá phạm vi sửa Bug) | Đưa ra bản sửa lỗi tối thiểu + đề xuất tái cấu trúc để lập kế hoạch sau | Tách thành sửa Bug (ngay lập tức) và tối ưu kiến trúc (tác vụ riêng biệt) |
| Bước 7: Định nghĩa tiêu chí thành công (Goal-Driven Execution) | Bản sửa lỗi liên quan đến liên kết nhiều hệ thống, một lần xác minh đơn lẻ chưa đủ | Định nghĩa tiêu chí xác minh phân tầng (Unit → Integration → End-to-End) | Đưa ra checklist kiểm thử hồi quy, đề xuất phát hành từng phần (canary/grayscale) để xác minh |
| Bước 8: Ghi nhận vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất Decision Record ra tệp cục bộ | Gắn nhãn "Bộ nhớ chưa được lưu trữ", nhắc người dùng lưu thủ công |
