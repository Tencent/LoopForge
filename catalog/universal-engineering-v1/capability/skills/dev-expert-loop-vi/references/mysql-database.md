# MySQL/MariaDB Database -- Mô hình dữ liệu, Bảo mật SQL và Tối ưu hóa hiệu năng

Dành cho các kịch bản thiết kế cơ sở dữ liệu MySQL, viết câu lệnh SQL, tối ưu hóa chỉ mục (index), chẩn đoán truy vấn chậm (slow query), di chuyển/hoàn tác (migration/rollback) và bảo mật dữ liệu trong các dự án PHP/CMS/Website. Mục tiêu là xác định rõ cấu trúc bảng, đường dẫn truy cập, ranh giới giao dịch (transaction boundary) và phương pháp xác thực trước khi viết mã, tránh việc vá lỗi cơ sở dữ liệu bằng các bản vá ở giai đoạn sau.

## Yêu cầu đầu vào

### Thông tin bắt buộc

1. **Bối cảnh nghiệp vụ**: Dữ liệu nào cần lưu trữ / truy vấn / thống kê / cập nhật
2. **Loại thao tác**: Tạo bảng / Sửa bảng / Truy vấn / Ghi / Thống kê / Tối ưu hóa truy vấn chậm / Di chuyển dữ liệu
3. **Quy mô dữ liệu**: Số dòng hiện tại, dự kiến tăng trưởng, khối lượng xử lý mỗi lần, tỷ lệ đọc/ghi
4. **Phiên bản cơ sở dữ liệu**: MySQL 5.7 / 8.0 / MariaDB, nếu không rõ thì ghi chú giả định
5. **Môi trường gọi**: PHP thuần / Tầng truy cập dữ liệu CMS / Laravel / ThinkPHP / WordPress / EmpireCMS

### Thông tin tùy chọn

- Cấu trúc bảng hiện tại: `SHOW CREATE TABLE`
- Câu lệnh SQL và tham số hiện tại
- Kết quả `EXPLAIN` / `EXPLAIN ANALYZE`
- Đoạn nhật ký truy vấn chậm (slow query log)
- Ràng buộc trực tuyến (online constraint): Có cho phép dừng hệ thống không, có phải bảng lớn không, có thể thêm chỉ mục không
- Yêu cầu giao dịch / tính nhất quán

## Quy trình thực thi

### Bước 1: Xác định loại tác vụ cơ sở dữ liệu

Xác định xem tác vụ hiện tại thuộc loại nào:

| Loại | Từ khóa kích hoạt | Hành động ưu tiên |
| - | - | - |
| Thiết kế cấu trúc bảng | Tạo bảng, trường, mô hình, Schema | Xuất ra DDL + Mô tả trường + Chỉ mục |
| Viết câu lệnh SQL | Truy vấn, lọc, phân trang, thống kê | Xuất ra SQL có tham số hóa + Tham số liên kết (binding) |
| Tối ưu hóa truy vấn chậm | Chậm, kẹt, quá hạn (timeout), EXPLAIN | Đọc kế hoạch thực thi trước, sau đó sửa SQL/chỉ mục |
| Di chuyển dữ liệu | ALTER, di chuyển, nhập, sửa dữ liệu | Xuất ra phương án sao lưu, chia lô, hoàn tác |
| Cơ sở dữ liệu CMS | Tiền tố bảng, bảng mô hình, bảng phụ, options | Gọi quy chuẩn phát triển thứ cấp CMS |

### Bước 2: Xác nhận phiên bản, bộ ký tự và thiết lập phiên (session)

Khuyến nghị mặc định:

```sql
SET NAMES utf8mb4;
SET time_zone = '+08:00';
SET SESSION sql_mode = 'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION';
```

Khi tạo cơ sở dữ liệu và bảng, bắt buộc ưu tiên sử dụng `utf8mb4`, quy tắc sắp xếp (collation) ưu tiên `utf8mb4_unicode_ci` hoặc quy tắc hiện có của dự án.

### Bước 3: Thiết kế cấu trúc bảng

#### Quy chuẩn cơ bản

| Mục | Quy tắc |
| - | - |
| Công cụ lưu trữ (Engine) | Mặc định InnoDB; chỉ giữ lại MyISAM khi có ràng buộc lịch sử CMS rõ ràng |
| Khóa chính | `BIGINT UNSIGNED AUTO_INCREMENT` |
| Bộ ký tự | Bảng và trường đồng nhất `utf8mb4` |
| Trường thời gian | `created_at` / `updated_at` sử dụng `DATETIME(3)` |
| Xóa mềm (Soft delete) | Thêm `deleted_at` và tạo chỉ mục khi cần khôi phục / kiểm toán |
| Số tiền | Sử dụng `DECIMAL`, phía PHP xử lý dưới dạng string |
| JSON | MySQL 5.7+ có thể dùng JSON; phiên bản cũ dùng TEXT + kiểm tra JSON |

#### Lựa chọn kiểu dữ liệu cho trường

| Bối cảnh | Kiểu dữ liệu |
| - | - |
| Khóa chính / Khóa ngoại | `BIGINT UNSIGNED` |
| Trạng thái / Enum | `TINYINT UNSIGNED` |
| Số tiền | `DECIMAL(12,2)` hoặc điều chỉnh theo độ chính xác nghiệp vụ |
| Văn bản ngắn | `VARCHAR(N)` |
| Văn bản dài | `TEXT` / `MEDIUMTEXT` |
| Kiểu Boolean | `TINYINT(1)` |
| Chuỗi băm cố định | `CHAR(32)` / `CHAR(64)` |

### Bước 4: Thiết kế chỉ mục (Index)

Phải thiết kế chỉ mục dựa trên đường dẫn truy cập trước, nghiêm cấm việc thêm chỉ mục chỉ vì "trông có vẻ sẽ dùng đến".

#### Cây quyết định chiến lược chỉ mục

1. **Liệt kê đường dẫn truy cập trước**: Liệt kê riêng các mệnh đề WHERE, JOIN, ORDER BY, GROUP BY, phân trang, ràng buộc duy nhất (unique).
2. **Xem xét phân bố dữ liệu**: Độ duyết (cardinality) của trường, tỷ lệ trùng lặp, tỷ lệ NULL, phạm vi dữ liệu nóng/lạnh.
3. **Xác định loại chỉ mục**: Khóa chính, chỉ mục duy nhất, chỉ mục thông thường, chỉ mục kết hợp (composite), chỉ mục tiền tố, chỉ mục toàn văn (fulltext).
4. **Xác minh bằng EXPLAIN cuối cùng**: Xác nhận xem `key`, `type`, `rows`, `Extra` có đúng như kỳ vọng không.

#### Quy tắc cơ bản

| Quy tắc | Yêu cầu |
| - | - |
| Đặt tên | Chỉ mục thông thường `idx_TênBảng_Trường`, chỉ mục duy nhất `uk_TênBảng_Trường` |
| Chỉ mục kết hợp | Tuân thủ tiền tố bên trái nhất (leftmost prefix), trường so khớp chính xác ở trước, trường phạm vi/sắp xếp ở sau |
| Số lượng | Không quá 5 cái đối với bảng nghiệp vụ thông thường, không quá 8 cái đối với bảng lớn |
| Tiền tố VARCHAR | Lưu ý giới hạn 191 ký tự đối với độ dài chỉ mục dưới utf8mb4 |
| Nghiêm cấm | Tạo riêng chỉ mục cho trường có độ phân biệt thấp, lạm dụng chỉ mục cho trường cập nhật thường xuyên |

#### Thứ tự trường trong chỉ mục kết hợp

Thứ tự khuyến nghị:

```text
Trường lọc đẳng thức → Trường có độ phân biệt cao → Trường phạm vi → Trường sắp xếp → Trường trả về bao phủ (covering)
```

Ví dụ:

```sql
WHERE tenant_id = ?
  AND status = ?
  AND created_at >= ?
ORDER BY created_at DESC
LIMIT 20
```

Chỉ mục khuyến nghị:

```sql
KEY idx_orders_tenant_status_created (tenant_id, status, created_at)
```

Lưu ý:

- Các trường nằm sau trường phạm vi thường không thể tiếp tục được sử dụng để lọc hiệu quả.
- Hướng của `ORDER BY` phải tương thích với thứ tự chỉ mục; MySQL 8.0 hỗ trợ chỉ mục giảm dần (descending index).
- Bảng đa đối tượng (multi-tenant) ưu tiên đặt `tenant_id` ở phía bên trái của chỉ mục kết hợp.

#### Chiến lược kịch bản truy vấn

| Bối cảnh | Chiến lược chỉ mục | Điều kỵ |
| - | - | - |
| Truy vấn chính xác | Khóa duy nhất hoặc chỉ mục thông thường có độ phân biệt cao | Tạo riêng chỉ mục cho trường trạng thái có độ phân biệt thấp |
| Phân trang danh sách | Chỉ mục kết hợp giữa trường lọc + trường sắp xếp | Phân trang sâu với offset lớn (`OFFSET` lớn) |
| Phân trang sâu | Sử dụng lật trang bằng con trỏ / `last_id` | `LIMIT 100000,20` |
| JOIN | Kiểu dữ liệu hai bên trường liên kết phải nhất quán, tạo chỉ mục cho trường liên kết của bảng con | Kiểu dữ liệu / bộ ký tự không nhất quán |
| ORDER BY | Đưa trường sắp xếp vào chỉ mục kết hợp | Phụ thuộc vào filesort để xử lý tập kết quả lớn |
| GROUP BY | Tạo chỉ mục cho trường nhóm hoặc thu hẹp tập dữ liệu trước | Thống kê phân nhóm toàn bảng |
| Tiền tố LIKE | `LIKE 'abc%'` có thể sử dụng chỉ mục | Kỳ vọng `LIKE '%abc%'` khớp với chỉ mục thông thường |
| Tìm kiếm toàn văn | FULLTEXT hoặc công cụ tìm kiếm | Lạm dụng LIKE trên trường TEXT lớn |
| Ràng buộc duy nhất | Dùng chỉ mục duy nhất để đảm bảo tính duy nhất trong nghiệp vụ | Chỉ phán đoán tính duy nhất ở tầng mã nguồn |

#### Chiến lược chỉ mục bao phủ (Covering Index)

Các trang danh sách tần suất cao có thể sử dụng chỉ mục bao phủ để giảm số lần truy vấn lại bảng (table lookup / 回表):

```sql
KEY idx_article_cat_status_time_id (cat_id, status, publish_time, id)
```

Áp dụng khi:

- Trang danh sách chỉ trả về một số ít trường.
- Tần suất truy vấn cao, số dòng trả về ít.
- Chi phí truy vấn lại bảng là đáng kể.

Hạn chế:

- Không nhét các trường lớn, TEXT, VARCHAR dài vào chỉ mục chỉ để lấy tính bao phủ.
- Chỉ mục bao phủ làm tăng chi phí ghi, bắt buộc phải giải thích rõ lợi ích mang lại.

#### Quản lý chỉ mục dư thừa

Phải kiểm tra các chỉ mục hiện có để tránh trùng lặp:

| Chỉ mục hiện có | Chỉ mục mới | Phán đoán |
| - | - | - |
| `(a,b)` | `(a)` | Thường là dư thừa |
| `(a,b)` | `(a,b,c)` | Có thể gộp được, cần xem xét truy vấn |
| `(a)` | `(b,a)` | Không tương đương |
| `uk_email(email)` | `idx_email(email)` | Dư thừa |

Trước khi xóa chỉ mục, bắt buộc phải:

1. Liệt kê các câu lệnh SQL phụ thuộc.
2. Xác nhận không có ngữ nghĩa ràng buộc duy nhất.
3. Đối chiếu bằng EXPLAIN trong môi trường thử nghiệm.
4. Trình bày câu lệnh SQL hoàn tác (rollback).

#### Đánh giá chi phí ghi dữ liệu

Thêm chỉ mục không phải là tối ưu hóa miễn phí, bắt buộc phải đánh giá:

- Thao tác INSERT/UPDATE/DELETE có bị chậm đi không.
- Chỉ mục có làm phình to dung lượng ổ đĩa không.
- Các trường cập nhật thường xuyên có dẫn đến chia tách trang (page split) không.
- Thêm chỉ mục cho bảng lớn có cần DDL trực tuyến (online DDL) không.

#### Chiến lược chỉ mục phổ biến trong CMS

| Bối cảnh CMS | Chiến lược khuyến nghị |
| - | - |
| Danh sách nội dung chuyên mục | Chỉ mục kết hợp `classid/status/newstime` hoặc các trường tương đương trong dự án |
| Tìm kiếm hậu kỳ (backend) | Không ảo tưởng dùng chỉ mục thông thường cho trường từ khóa dạng `%kw%`, chuyển sang chỉ mục toàn văn hoặc dịch vụ tìm kiếm |
| Danh sách đơn hàng / biểu mẫu | Chỉ mục kết hợp `site_id/status/created_at` |
| Xóa mềm | `deleted_at` tham gia vào chỉ mục kết hợp của các truy vấn thường dùng |
| Đa trang / Đa đối tượng | Đặt `site_id` / `tenant_id` ở phía bên trái của chỉ mục kết hợp |

#### Tiêu chuẩn nghiệm thu EXPLAIN

| Trường | Mục tiêu |
| - | - |
| `type` | Đạt tối thiểu `range`, truy vấn điểm tần suất cao phải là `ref` / `const` |
| `key` | Khớp đúng chỉ mục kỳ vọng |
| `rows` | Số dòng quét cùng bậc độ lớn với số lượng kết quả nghiệp vụ |
| `Extra` | Truy vấn tần suất cao cần tránh tình trạng lớn `Using temporary` / `Using filesort` |

Nếu không đáp ứng được, bắt buộc phải nêu rõ nguyên nhân và phương án thay thế.

### Bước 5: Bảo mật SQL và liên kết tham số (Parameter Binding)

Tất cả đầu vào từ bên ngoài bắt buộc phải được liên kết tham số, các giao diện nội bộ cũng không ngoại lệ.

| Bối cảnh | Nghiêm cấm | Bắt buộc |
| - | - | - |
| WHERE | `"id=$id"` | `WHERE id = ?` |
| LIKE | `LIKE "%$kw%"` | `LIKE CONCAT('%', ?, '%')` |
| IN | Tự ghép `IN(1,2,3)` | Trợ giúp vị trí động `IN(?,?,?)` |
| ORDER BY | Trực tiếp ghép đầu vào của người dùng | Ánh xạ trường theo danh sách trắng (whitelist) |
| LIMIT | Trực tiếp ghép chuỗi | Ép kiểu int sau đó giới hạn giá trị tối đa |

### Bổ sung bước 5: Thiết luật sắt về xác thực xây dựng SQL động (Kịch bản SQL động / Trình xây dựng SQL)

Bất cứ mã nguồn nào trong dự án **ghép nối/xây dựng SQL động** (ghép mệnh đề WHERE, sắp xếp động, vị trí giữ chỗ hàng loạt, đầu ra của trình tạo, bộ xây dựng truy vấn ORM), bước này sẽ được thực thi theo bốn điều trong "Thiết luật sắt về xác thực xây dựng SQL động" ở cuối tài liệu này (nguồn đơn, chi tiết cụ thể không lặp lại ở đây): ① `php -l` ≠ SQL chính xác; ② Phải chạy thực tế chuỗi được tạo ra để lấy chứng cứ (chọn 1 trong 3: kiểm thử đơn vị / toàn trang / CLI); ③ Giảm độ lồng nhau của cấu trúc (lồng >2 lớp bắt buộc phải tách); ④ Kiểm tra đối chiếu các thay đổi đối xứng / đồng cấu.

### Bước 6: Giao dịch, khóa và xử lý theo lô (Batch)

- Giao dịch nhiều bảng bắt buộc phải sử dụng giao dịch tường minh: `begin → write → commit`, khi có ngoại lệ bắt buộc phải rollback
- Khi số dòng bị ảnh hưởng trong một giao dịch vượt quá 10000, bắt buộc phải chia thành các lô nhỏ
- Nhập/xuất/sửa dữ liệu hàng loạt bắt buộc phải sử dụng kiến trúc tiến triển chống kẹt `Init → Step → Poll`
- Các kịch bản trừ kho/số dư có concurrency cao bắt buộc phải giải thích rõ chiến lược khóa: khóa hàng (row lock), khóa lạc quan (optimistic locking) hoặc ràng buộc duy nhất
- Nghiêm cấm các lệnh UPDATE / DELETE không có mệnh đề WHERE

### Bước 7: Chẩn đoán truy vấn chậm

Truy vấn chậm bắt buộc phải lấy được bằng chứng trước:

1. Câu lệnh SQL gốc
2. Mẫu tham số
3. Số dòng của bảng
4. Kết quả `EXPLAIN`
5. Chỉ mục liên quan

Trọng tâm chẩn đoán:

| Trường EXPLAIN | Tín hiệu rủi ro |
| - | - |
| type | Cần cảnh giác với `ALL` / `index` |
| rows | Số dòng quét lớn hơn nhiều so với số dòng trả về |
| key | Không khớp được chỉ mục kỳ vọng |
| Extra | `Using filesort` / `Using temporary` |

Thứ tự tối ưu hóa: Sửa điều kiện truy vấn → Điều chỉnh chỉ mục → Sửa phương thức phân trang/thống kê → Tách bảng/bộ nhớ đệm (cache). Tuyệt đối không được dùng cache trước để che đậy vấn đề SQL.

### Bước 8: Di chuyển, sao lưu và hoàn tác (Migration, Backup & Rollback)

Thao tác DDL / sửa dữ liệu bắt buộc phải xuất ra:

- Xác thực bằng lệnh SELECT trước khi thực thi
- Phương án sao lưu
- Câu lệnh SQL thực thi
- Dự tính số dòng bị ảnh hưởng
- Câu lệnh SQL hoàn tác hoặc phương án khôi phục
- Cửa sổ thực thi và cảnh báo rủi ro

Thao tác ALTER trên bảng lớn bắt buộc phải nhắc nhở sử dụng DDL trực tuyến hoặc `pt-online-schema-change`, nghiêm cấm thực thi trực tiếp vào giờ cao điểm kinh doanh.

### Bước 9: Ghi nhận vào bộ nhớ dự án

Lưu đọng lại các nội dung sau:

- Quy ước cấu trúc bảng và trường
- Lý do thiết kế chỉ mục
- SQL quan trọng và phương pháp liên kết tham số
- Ranh giới giao dịch và chiến lược hoàn tác
- Kết luận chẩn đoán truy vấn chậm
- Tiền tố bảng CMS và quy tắc bảng đặc biệt

## Định dạng đầu ra

```markdown
# Phương án cơ sở dữ liệu MySQL

## 1. Phân tích bối cảnh
- Loại: [Tạo bảng / Truy vấn / Tối ưu hóa / Di chuyển / Sửa chữa]
- Quy mô dữ liệu: [Hiện tại / Dự kiến]
- Phiên bản MySQL: [Phiên bản hoặc giả định]

## 2. Phương án cấu trúc bảng / SQL
[DDL hoặc SQL có tham số hóa]

## 3. Thiết kế chỉ mục
| Đường dẫn truy cập | Chỉ mục khuyến nghị | Lý do thứ tự trường | Truy vấn bao phủ | Chi phí ghi |
|--------------------|---------------------|---------------------|------------------|-------------|

## 3.1 Quản lý chỉ mục
- Chỉ mục dư thừa:
- Gợi ý xóa / gộp:
- SQL hoàn tác:

## 4. Bảo mật và giao dịch
- Liên kết tham số:
- Ranh giới giao dịch:
- Chiến lược khóa:

## 5. Xác thực hiệu năng
- EXPLAIN:
- Số dòng quét dự kiến:
- Rủi ro:

## 6. Di chuyển / Hoàn tác
- Sao lưu:
- Thực thi:
- Hoàn tác:

## 7. Bằng chứng xác thực
- SQL kiểm thử:
- Kết quả kỳ vọng:
- Số dòng bị ảnh hưởng:
```

## Tiêu chuẩn chất lượng

- Bất kỳ câu lệnh SQL nào liên quan đến đầu vào từ bên ngoài đều bắt buộc phải liên kết tham số
- Bất kỳ lệnh UPDATE / DELETE nào cũng bắt buộc phải có mệnh đề WHERE, và giải thích lệnh SELECT trước khi thực thi
- Tạo bảng bắt buộc phải nêu rõ bộ ký tự, công cụ lưu trữ (engine), khóa chính, trường thời gian, chỉ mục cần thiết
- Chỉ mục bắt buộc phải tương ứng với đường dẫn truy cập cụ thể, không được thêm vào vô căn cứ
- Chỉ mục kết hợp bắt buộc phải giải thích lý do sắp xếp thứ tự trường: đẳng thức, độ phân biệt, phạm vi, sắp xếp, bao phủ
- Truy vấn tần suất cao bắt buộc phải cung cấp xác thực EXPLAIN, giải thích rõ `key/type/rows/Extra`
- Thêm chỉ mục mới phải đánh giá chi phí ghi, chi phí đĩa và chỉ mục dư thừa
- Xóa/gộp chỉ mục phải cung cấp các câu lệnh SQL phụ thuộc, rủi ro và SQL hoàn tác
- Trường số tiền nghiêm cấm dùng kiểu float
- Truy vấn chậm bắt buộc phải dựa trên `EXPLAIN` hoặc giải thích rõ việc thiếu kế hoạch thực thi
- DDL / sửa chữa dữ liệu bắt buộc phải có mô tả sao lưu và hoàn tác
- Tác vụ khối lượng lớn bắt buộc phải áp dụng mô hình `Init → Step → Poll`
- Bối cảnh CMS bắt buộc phải giải thích tiền tố bảng và tầng truy cập dữ liệu chính thức

## Thiết luật sắt về xác thực xây dựng SQL động (Chuỗi ghép SQL / Trình xây dựng SQL)

> Kích hoạt: Viết/sửa bất kỳ mã nguồn nào **tạo ra SQL thông qua ghép chuỗi hoặc trình xây dựng** (bao gồm trình xây dựng danh sách/phân trang, truy vấn ngẫu nhiên `FLOOR(...*RAND())`, ghép IN/WHERE, cấu trúc câu lệnh mysqli nguyên thủy).
> Bổ sung cho "Liên kết tham số": Liên kết tham số quản lý "tính bảo mật" (chống tiêm nhiễm), thiết luật sắt này quản lý "**liệu SQL được tạo ra rốt cuộc có chạy được hay không**".

**Thiết luật 1: `php -l` ≠ SQL chính xác**. `php -l` và các tính năng lint của hooks **chỉ kiểm tra cú pháp PHP**, hoàn toàn **vô cảm đối với nội dung SQL nằm bên trong chuỗi ký tự** — thừa một dấu `)`, thiếu một dấu nháy, tên bảng/tên cột viết sai, dưới góc nhìn của PHP thì đó đều là chuỗi hợp pháp, lint 100% thông qua. Lỗi cú pháp SQL **chỉ được tung ra khi MySQL thực thi**, CMS thường sẽ bắt lấy và chuyển thành trang chung (như "Thao tác cơ sở dữ liệu thất bại" để ẩn với người truy cập, chi tiết chỉ ghi vào nhật ký lỗi PHP — **không thực thi = không bao giờ phát hiện được**).

**Thiết luật 2: Xác thực bắt buộc phải chạy thực tế chuỗi được tạo ra (Bước bắt buộc)**. Sau khi sửa xong mã nguồn xây dựng SQL, chọn một trong ba bước dưới đây (khuyến nghị ① hoặc ③, độ bao phủ đầy đủ nhất), và phải xuất ra chứng cứ:

1. **Kiểm thử đơn vị trình xây dựng**: Dùng `php -r` hoặc kịch bản tạm thời (khu vực tạm của dự án, định vị theo quy ước dự án), gọi hàm xây dựng / logic ghép nối đó, truyền vào các tham số đầu vào đại diện (chuyên mục đơn / `classid IN(...)` / tập kết quả rỗng / id biên), chạy lệnh `EXPLAIN` cho mỗi chuỗi SQL xuất ra, xác thực (a) không có ngoại lệ SQL; (b) kế hoạch thực thi đúng như kỳ vọng (ví dụ: truy vấn ngẫu nhiên MIN/MAX đi theo `Select tables optimized away` / `range`, **không phải** `type=index,key=PRIMARY,rows=toàn_bảng`).
2. **Kiểm thử thực tế toàn trang**: Mở trang bị ảnh hưởng bằng Playwright/curl, xác nhận không phải là "Thao tác cơ sở dữ liệu thất bại" và danh sách/phân trang được kết xuất bình thường.
3. **Chạy trực tiếp qua CLI**: Dán chuỗi SQL cuối cùng vào `php -r` + `mysqli` để `query()` trực tiếp, xác thực số dòng trả về > 0 và không có ngoại lệ.

Chứng cứ bắt buộc phải đưa vào GATE-CHECK / E2E (kèm theo đầu ra nguyên thủy của `EXPLAIN` hoặc văn bản hiển thị trên trang, nghiêm cấm chỉ viết chữ "Đạt"). Các trang hậu kỳ do cookie động theo trạng thái đăng nhập không thể kiểm thử HTTP trực tiếp → đi theo hướng ① hoặc ③.

**Thiết luật 3: Giảm độ lồng nhau của cấu trúc, khiến lỗi viết nhầm dấu ngoặc không thể xảy ra (Chữa tận gốc)**:

- Lưu các truy vấn con vào biến trước: `$minSub='(SELECT MIN(...) FROM ...)'; $maxSub='(SELECT MAX(...) FROM ...)';` — bản thân biến là **một khối `(...)` hoàn chỉnh khép kín**, biểu thức bên ngoài chỉ bao bọc một lớp.
- Khi cùng một truy vấn con được **tái sử dụng ở nhiều nơi**, chỉ tính toán một lần (vừa khử lồng vừa tiết kiệm thời gian thực thi).
- Ưu tiên các biên độ phức tạp bằng **bảng dẫn xuất phân tầng (derived table)**: tính toán trước các cột biên ở tầng trong, tầng ngoài tham chiếu vào, tránh lồng ba tầng ngoặc trong cùng một danh sách SELECT.
- Nghiêm cấm viết trần trụi `(((` lồng ba cấp trong một chuỗi; vượt quá hai lớp ngoặc bắt buộc phải tách biến / bảng dẫn xuất.
- **Ví dụ phản diện tiêu biểu**: `FLOOR(((SELECT MAX...) - (SELECT MIN...) + 1)) * RAND() + (SELECT MIN...))` — dấu ngoặc phải của `FLOOR(` bị đóng sớm, cuối câu thừa một dấu `)`, MySQL báo lỗi `near ') r WHERE'`, nhưng `php -l` hoàn toàn thông qua.

**Thiết luật 4: Các thay đổi SQL đối xứng / đồng cấu bắt buộc phải được kiểm tra đối chiếu theo cặp**. Việc xây dựng SQL ngẫu nhiên / phân trang / IN... nếu đồng thời sửa setter/getter hoặc truy vấn cha con, thì phải dựa trên hợp đồng ghép đôi để kiểm tra đối chiếu xác thực hai đầu cùng nguồn (ví dụ: các cột mà `start_id`/`end_id` tham chiếu thống nhất với `rid`, tên cột bảng dẫn xuất bên trong = tên tham chiếu bên ngoài), nghiêm cấm việc chỉ lấy mẫu một nơi rồi kết luận là đạt.

**Móc nối kết thúc**: Thiết luật sắt này là mục bắt buộc phải kiểm tra của giai đoạn 4, SELF-AUDIT — trước khi bàn giao phải chứng minh "SQL được tạo ra đã được chạy thực tế để xác thực", nếu không SELF-AUDIT sẽ bị phán quyết là không đạt.

## Cơ chế quay lui khi thất bại

| Bước | Bối cảnh thất bại | Chiến lược quay lui | Xử lý cuối cùng |
| - | - | - | - |
| Bước 1: Xác định loại tác vụ cơ sở dữ liệu | Nhu cầu không rõ ràng | Hỏi người dùng theo bốn loại: tạo bảng / truy vấn / tối ưu hóa / di chuyển | Xuất ra giả định và đánh dấu chờ xác nhận |
| Bước 2: Xác nhận phiên bản, bộ ký tự và thiết lập phiên | Không rõ phiên bản MySQL | Mặc định MySQL 8.0, tương thích cách viết 5.7 | Đánh dấu giả định phiên bản |
| Bước 3: Thiết kế cấu trúc bảng | Thiếu ý nghĩa trường | Xuất ra tập trường tối thiểu và liệt kê các trường chờ xác nhận | Không tạo DDL có tính phá hoại |
| Bước 4: Thiết kế chỉ mục | Thiếu đường dẫn truy cập | Chỉ cung cấp khóa chính / chỉ mục duy nhất cần thiết | Nhắc nhở bổ sung điều kiện truy vấn |
| Bước 5: Bảo mật SQL và liên kết tham số | Không rõ tầng truy cập framework | Sử dụng ví dụ chuẩn bị PDO | Đánh dấu cần thay thế bằng API ORM/CMS của dự án |
| Bước 6: Giao dịch, khóa và xử lý theo lô | Yêu cầu tính nhất quán chưa rõ | Thiết kế theo phương án giao dịch bảo thủ | Đánh dấu rủi ro concurrency |
| Bước 7: Chẩn đoán truy vấn chậm | Thiếu EXPLAIN | Xuất ra lệnh cần thu thập và giả định ban đầu trước | Không tuyên bố đã hoàn thành tối ưu hóa |
| Bước 8: Di chuyển, sao lưu và hoàn tác | Không có điều kiện sao lưu | Ngăn chặn các thao tác có tính phá hoại | Yêu cầu sao lưu trước |
| Bước 9: Ghi nhận vào bộ nhớ dự án | Bộ nhớ dự án không khả dụng | Xuất ra danh sách ghi nhận cục bộ | Đánh dấu chưa được lưu đọng |


> Khẩu kính số lần thử lại thống nhất xem phần "Độ bền giao hàng" (delivery-assurance.md) trong mục "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các mục khác biệt (mục tiêu quay lui / đường dẫn nâng cấp).

## Tài liệu tham khảo liên quan

- **cms-development** (Phát triển thứ cấp CMS) - Kịch bản PHP+MySQL CMS bắt buộc phải liên kết tiền tố bảng CMS, tầng truy cập dữ liệu chính thức và quy tắc cache
- **code-generation** (Sinh mã nguồn) - Khi sinh mã PHP/backend phải tuân thủ tính bảo mật SQL, giao dịch và ánh xạ kiểu dữ liệu của kỹ năng này
- **code-review** (Đánh giá mã nguồn) - Kiểm tra tình trạng tiêm nhiễm SQL (SQL injection), truy vấn chậm, ranh giới giao dịch, rủi ro DDL và lạm dụng chỉ mục
- **bug-diagnosis** (Chẩn đoán lỗi) - Ưu tiên gọi kỹ năng này khi gặp lỗi cơ sở dữ liệu, bế tắc (deadlock), truy vấn chậm, bảng không tồn tại, vấn đề bộ ký tự
- **tech-selection** (Lựa chọn công nghệ) - Lựa chọn phiên bản cơ sở dữ liệu, công cụ lưu trữ, bộ nhớ đệm và phương án tìm kiếm
- **website-project** (Tổng điều hành dự án website) - Mô hình dữ liệu, bảng nội dung, gửi biểu mẫu, thống kê và di chuyển trực tuyến trong các dự án xây dựng website
- **task-decomposition-and-execution** (Phân tách và thực thi nhiệm vụ) - Thay đổi cơ sở dữ liệu quy mô lớn được phân tách theo Wave và xác thực từng bước
- **project-memory-management** (Quản lý bộ nhớ dự án) - Lưu đọng cấu trúc bảng, chỉ mục, quy ước SQL và lịch sử di chuyển
