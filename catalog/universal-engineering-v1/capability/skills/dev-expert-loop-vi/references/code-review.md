# Rà soát mã nguồn (code-review)

## Yêu cầu đầu vào

1. **Đoạn mã nguồn** (bắt buộc): Mã nguồn cần rà soát
2. **Ngôn ngữ lập trình** (bắt buộc): Ngôn ngữ mà mã nguồn sử dụng
3. **Mô tả ngữ cảnh** (tùy chọn): Chức năng của đoạn mã này, module chứa nó
4. **Trọng tâm rà soát** (tùy chọn): Ví dụ "tập trung vào bảo mật", "kiểm tra rò rỉ bộ nhớ"

### Ví dụ đầu ra

````
## Báo cáo rà soát mã nguồn

**Tệp rà soát**: e/admin/ecmsmod.php (ví dụ ngữ cảnh CMS, không phải quy ước chung)
**Ngôn ngữ lập trình**: PHP
**Số dòng mã**: 412 dòng
**Tổng số vấn đề**: 3 vấn đề (Chí mạng 0 / Nghiêm trọng 1 / Cảnh báo 1 / Đề xuất 1)

## Vấn đề nghiêm trọng (Khuyến nghị sửa)

### Vấn đề 1: Thiếu kiểm tra ehash dẫn đến rủi ro CSRF
**Vị trí**: Hàm DoEditMod / dòng 88-102
**Mã gốc**:
```php
if($_POST['enews']=='EditMod'){ ... }   // 未校验 hCheckEcmsRHash()
```
**Mô tả vấn đề**: Thao tác ghi ở trang quản trị chưa kiểm tra rhash, có thể bị giả mạo yêu cầu liên trang (CSRF) kích hoạt sửa đổi ngoài ý muốn.
**Ảnh hưởng**: Kẻ tấn công có thể tạo trang dụ quản trị viên nhấp vào, âm thầm sửa đổi cấu hình mô hình.
**Đề xuất sửa**:
```php
hCheckEcmsRHash();
if($_POST['enews']=='EditMod'){ ... }
```

## Cảnh báo và Đề xuất
- Dòng 130 `fetch1()` chưa có bảo vệ giá trị false, đề xuất `?: []`.

## Tổng kết rà soát
- **Điểm tổng thể**: 82/100
- **Ưu tiên sửa**: Vấn đề 1 (bắt buộc phải sửa trước khi phát hành)
````

## Quy trình thực hiện

### Bước 1: Kiểm tra tính nhất quán với Spec

Trước khi rà soát, kiểm tra xem mã nguồn có tuân thủ spec hay không:

- **Nếu có spec**: Kiểm tra từng mục xem các scenario trong spec có được hiện thực chính xác không
- **Phát hiện không nhất quán**: Đánh dấu sai lệch giữa spec và phần hiện thực, đề xuất chỉnh sửa spec hoặc mã nguồn
- **Không có spec**: Nhắc nhở khuyến nghị sử dụng `spec-driven-development` để bổ sung spec sau khi rà soát

```
✓ Kiểm tra tính nhất quán với Spec:
- Scenario 1: [Đạt/Không đạt] — [Giải thích]
- Scenario 2: [Đạt/Không đạt] — [Giải thích]
```

### Bước 2: Kiểm tra quy chuẩn dự án

Kiểm tra xem mã nguồn có tuân thủ các quy chuẩn trong bộ nhớ dự án hay không:

- Quy ước đặt tên (snake_case / camelCase / PascalCase)
- Mẫu xử lý lỗi (ngoại lệ vs mã trả về)
- Các quy chuẩn phong cách như sắp xếp import, tổ chức tệp
- **Phát hiện quy chuẩn mới**: Nhắc nhở ghi chép vào bộ nhớ dự án

### Bước 3: Đọc hiểu mã nguồn

- Nhận diện ngôn ngữ lập trình và framework
- Hiểu chức năng và logic của mã nguồn
- Nhận diện ngữ cảnh của mã nguồn (hàm, lớp, module)

### Bước 4: Rà soát đa chiều

| Chiều đánh giá | Nội dung kiểm tra | Trọng số |
| ---------------- | --------------------------------------- | ---- |
| **Rủi ro Bug** | Con trỏ null, tràn chỉ số mảng, tài nguyên chưa giải phóng, vấn đề đồng thời | 30% |
| **Bảo mật** | SQL injection, XSS, hardcode thông tin nhạy cảm, vượt quyền | 25% |
| **Hiệu năng** | Độ phức tạp thời gian, rò rỉ bộ nhớ, truy vấn N+1, IO trong vòng lặp | 20% |
| **Khả năng bảo trì** | Quy chuẩn đặt tên, độ dài hàm, độ phức tạp cyclomatic, mã trùng lặp | 15% |
| **Best practices** | Tận dụng tính năng ngôn ngữ, design pattern, xử lý lỗi | 10% |
| **Chiều Karpathy** | Ưu tiên đơn giản, sửa đổi chuẩn xác, tư duy trước khi lập trình | Bổ sung |

**Chế độ rà soát nhanh đoạn mã nhỏ**:

Khi người dùng chỉ cung cấp một hàm đơn lẻ, đoạn mã ngắn hoặc yêu cầu rõ "xem nhanh", trước tiên hoàn thành rà soát nhẹ theo bốn góc phần tư dưới đây; sau khi phát hiện vấn đề rủi ro cao mới triển khai báo cáo phân cấp đầy đủ:

| Góc phần tư nhanh | Trọng tâm kiểm tra | Yêu cầu đầu ra |
| ---------------- | -------------------------------------------- | -------------------------------- |
| Quy chuẩn mã nguồn và khả năng đọc | Đặt tên, thụt lề, độ dài hàm, độ sâu lồng nhau, tính hiệu lực của chú thích | Chỉ chỉ ra các vấn đề cụ thể ảnh hưởng đến việc đọc hiểu hoặc bảo trì |
| Bug tiềm ẩn | Điều kiện biên, xử lý giá trị null, chỉ số mảng, giải phóng tài nguyên, đồng thời | Phải nêu rõ điều kiện kích hoạt và hậu quả có thể xảy ra |
| Phân tích hiệu năng | Độ phức tạp thuật toán, tính toán lặp lại, IO/SQL/yêu cầu mạng trong vòng lặp | Lượng hóa nếu có thể, nếu không thể lượng hóa phải ghi rõ lý do |
| Cân nhắc bảo mật | Injection, XSS, thông tin nhạy cảm, kiểm tra quyền, rủi ro deserialization | Nếu trúng phải nâng ngay lên mức ứng viên nghiêm trọng hoặc chí mạng |

Chế độ nhanh không được phép hạ thấp tiêu chuẩn rà soát; chỉ thu gọn dung lượng đầu ra, không lược bỏ đánh giá về Bug, bảo mật và hiệu năng.

### Bước 5: Rà soát theo chiều Karpathy

Bên cạnh rà soát thông thường, thực hiện rà soát chuyên sâu theo triết lý lập trình Karpathy:

**Ưu tiên đơn giản (Simplicity First)**:

- [ ] Có chứa tính năng vượt quá yêu cầu không?
- [ ] Có tồn tại lớp trừu tượng chỉ dùng một lần (dùng Strategy pattern cho tính toán đơn giản) không?
- [ ] Có thể hiện thực bằng ít mã nguồn hơn không (200 dòng có thể rút gọn thành 50 dòng không)?
- [ ] Có chứa tính năng suy đoán (như cache, validation, thông báo không được yêu cầu) không?

**Sửa đổi chuẩn xác (Surgical Changes)** (đối với mã nguồn được sửa đổi):

- [ ] Có chỉ sửa đúng phần mã nguồn cần thiết không?
- [ ] Có "tiện tay" cải thiện mã nguồn, chú thích hoặc định dạng liền kề không?
- [ ] Có giữ nguyên phong cách mã nguồn ban đầu không?
- [ ] Mỗi dòng sửa đổi có truy vết được về yêu cầu không?

**Tư duy trước khi lập trình (Think Before Coding)**:

- [ ] Trong mã nguồn có giả định ngầm chưa được nêu rõ không?
- [ ] Có "magic value" hardcode mà không giải thích lý do không?
- [ ] Thiết kế hàm/lớp có tính đến nhiều kịch bản sử dụng không?

Các vấn đề thuộc chiều Karpathy không đưa vào phân cấp severity, mà gắn nhãn riêng là **「Đề xuất Karpathy」**.

### Bước 6: Phân cấp vấn đề

| Cấp độ | Mô tả | Bắt buộc sửa |
| ---------------------- | ---------------------------------- | -------- |
| **Chí mạng (Critical)** | Sẽ gây sập hệ thống, mất dữ liệu, lỗ hổng bảo mật | Có |
| **Nghiêm trọng (Major)** | Bug rõ ràng, suy giảm hiệu năng nghiêm trọng, nguy cơ bảo mật | Có |
| **Cảnh báo (Warning)** | Rủi ro tiềm ẩn, code smell, không tuân thủ quy chuẩn | Khuyến nghị |
| **Đề xuất (Suggestion)** | Điểm có thể tối ưu, vấn đề phong cách, best practices | Tùy chọn |

### Bước 7: Tạo đề xuất sửa lỗi

Đối với mỗi vấn đề:

- Chỉ rõ vị trí mã nguồn cụ thể (số dòng/tên hàm)
- Giải thích nguyên nhân và tác động của vấn đề
- Cung cấp ví dụ mã nguồn sau khi sửa
- Nêu rõ lợi ích sau khi sửa

**Thứ tự ưu tiên sửa của đề xuất Karpathy**:

- Thiết kế quá mức → Đơn giản hóa trước rồi mới rà soát
- Tiện tay tái cấu trúc → Hoàn tác các sửa đổi không liên quan
- Giả định ẩn → Thêm kiểm tra tham số hoặc tài liệu

### Bước 7.5: Danh mục kiểm tra cấp kiến trúc (vượt trên phạm vi một diff đơn lẻ)

Đạt rà soát cấp đơn tệp ≠ kiến trúc an toàn. Khi đối tượng rà soát liên quan đến thay đổi xuyên module, bổ sung 5 hạng mục sau:

| Hạng mục kiểm tra | Tiêu chí đánh giá | Hành động khi phát hiện |
| - | - | - |
| Hướng phụ thuộc | Có xuất hiện phụ thuộc ngược hoặc vòng lặp (tầng trên bị tầng dưới tham chiếu) không | Cấp chặn, trả về `architecture-decision` |
| Bán kính thay đổi | Một thay đổi quy tắc nghiệp vụ có cần sửa đồng bộ ≥ 3 module không | Đánh dấu vấn đề kiến trúc, chuyển `software-project` rà soát ranh giới module |
| Quyền sở hữu dữ liệu | Cùng một thực thể có bị nhiều module ghi trực tiếp không | Cấp chặn, xác định rõ module sở hữu duy nhất |
| Tính đối xứng hợp đồng | Đầu vào/đầu ra của thêm / xóa / sửa / xem có dùng chung cùng một nguồn không | Nhắc tách hợp đồng dùng chung, tránh mỗi nơi viết một bộ |
| Rò rỉ ranh giới | Có truy cập trực tiếp vào phần hiện thực nội bộ xuyên module (vượt qua interface / phương thức private) không | Đánh dấu là lỗi kiến trúc |

- Phân công: Bước 3.5 của `software-project.md` là rà soát ranh giới **giai đoạn thiết kế**, danh mục này là rà soát lại ở **giai đoạn kiểm tra/rà soát**, hai bước không thay thế lẫn nhau.
- Phối hợp với `domain-driven-design.md`: Khi quy tắc nghiệp vụ phức tạp, xác định ranh giới ngữ nghĩa (bounded context) trước rồi mới đến ranh giới kỹ thuật.

### Bước 8: Ghi chép vào bộ nhớ dự án

Sau khi rà soát xong, đúc kết các vấn đề và quy chuẩn phát hiện được vào bộ nhớ dự án (tham khảo `project-memory-management.md`):

- Ghi chép các mẫu code smell lặp đi lặp lại (mẫu Convention Capture): chắt lọc thành quy chuẩn lập trình của nhóm để tránh tái diễn
- Ghi chép các mẫu sửa lỗi bảo mật/hiệu năng (mẫu Decision Record): hình thành danh mục kiểm tra có thể tái sử dụng
- Nếu trong quá trình rà soát phát hiện sai lệch giữa spec và phần hiện thực, phản hồi về spec để cập nhật đồng bộ
- Cập nhật danh sách vấn đề đã biết, đánh dấu các module rủi ro cao để tập trung chú ý trong các lần rà soát tiếp theo

## Ví dụ yêu cầu thực chiến

### Ví dụ 1: Rà soát nhanh đoạn mã nhỏ

```text
Hãy giúp tôi rà soát nhanh đoạn mã PHP này.
Trọng tâm: SQL injection, XSS, tương thích PHP 8.2, có Bug logic rõ ràng nào không.
Phạm vi: Chỉ xem hàm tôi dán vào, không mở rộng sang tệp khác.
Đầu ra: Phân cấp theo Chặn luồng / Nghiêm trọng / Trung bình / Đề xuất; nếu không có vấn đề rõ ràng, hãy ghi rõ "Không phát hiện vấn đề chặn luồng".
Xác minh: Nêu rõ có cần chạy php -l hay kiểm thử đơn vị không.
```

Ưu tiên nạp: `code-review.md`; nếu xuất hiện truy cập cơ sở dữ liệu, phối hợp thêm `mysql-database.md`.

### Ví dụ 2: Rà soát trước khi hợp nhất tính năng

```text
Hãy giúp tôi rà soát các thay đổi của tính năng xuất đơn hàng này.
Phạm vi: Controller, Service, tác vụ xuất dữ liệu, API polling ở frontend.
Trọng tâm: Phân quyền, CSRF, Init-Step-Poll, chống gửi trùng lặp, khôi phục khi quá thời gian, thông báo lỗi.
Yêu cầu: Liệt kê các vấn đề chặn luồng trước, sau đó liệt kê các mục có thể tối ưu; không tái cấu trúc trực tiếp, trừ khi ảnh hưởng đến tính khả dụng của luồng chính.
```

Ưu tiên nạp: `code-review.md`, `api-design.md`, `test-generation.md`.

## Định dạng đầu ra

````
## Báo cáo rà soát mã nguồn

**Tệp rà soát**: [Tên tệp]
**Ngôn ngữ lập trình**: [Ngôn ngữ]
**Số dòng mã**: [X dòng]
**Tổng số vấn đề**: [X] vấn đề (Chí mạng [X] / Nghiêm trọng [X] / Cảnh báo [X] / Đề xuất [X])

## Vấn đề chí mạng (Bắt buộc sửa)

### Vấn đề 1: [Tiêu đề vấn đề]
**Vị trí**: [Tên hàm/phạm vi số dòng]
**Mã gốc**:
```[Đoạn mã nguồn]```
**Mô tả vấn đề**: [Giải thích cụ thể]
**Ảnh hưởng**: [Có thể dẫn đến hậu quả gì]
**Đề xuất sửa**:
```[Mã nguồn sau khi sửa]```

## Vấn đề nghiêm trọng (Khuyến nghị sửa)

### Vấn đề N: [Tiêu đề vấn đề]
...

## Cảnh báo và Đề xuất

...

## Tổng kết rà soát

- **Điểm tổng thể**: [X]/100
- **Rủi ro chính**: [Tóm tắt trong một câu]
- **Ưu tiên sửa**: [Top 3 vấn đề]
- **Đánh giá tích cực**: [Điểm sáng trong mã nguồn]
````

**Quy chuẩn đầu ra khi không có vấn đề rõ ràng**:

Nếu sau khi hoàn tất rà soát không phát hiện vấn đề hợp lệ nào, tuyệt đối không được gượng ép tạo đề xuất, mà phải xuất rõ ràng:

```
## Báo cáo rà soát mã nguồn

**Kết luận rà soát**: Không phát hiện vấn đề rõ ràng
**Các chiều đã bao phủ**: Khả năng đọc / Rủi ro Bug / Hiệu năng / Bảo mật / Quy chuẩn dự án
**Rủi ro tồn dư**: [Giải thích nếu thiếu môi trường chạy, ngữ cảnh phụ thuộc, kết quả kiểm thử hoặc quy tắc nghiệp vụ; nếu không có thì ghi "Không"]
**Xác minh đề xuất**: [Các bước kiểm thử, lint, phân tích tĩnh hoặc nghiệm thu thủ công tùy chọn]
```

## Tiêu chuẩn chất lượng

- Mỗi vấn đề phải chỉ rõ vị trí mã nguồn cụ thể, không được chỉ nói "đoạn mã này"
- Đề xuất sửa phải là mã nguồn có thể chạy được, không được là mã giả hoặc mô tả suông
- Vấn đề chí mạng phải nêu rõ hậu quả cụ thể có thể gây ra (ví dụ "Có thể dẫn đến SQL injection, kẻ tấn công có thể lấy toàn bộ dữ liệu bảng")
- Không được báo sai (đánh dấu mã nguồn đúng thành vấn đề), khi chưa chắc chắn phải gắn nhãn "Nghi ngờ"
- Rà soát bảo mật phải bao phủ các rủi ro liên quan đến OWASP Top 10
- Rà soát hiệu năng phải lượng hóa được tác động
- Khi liên quan đến MySQL/SQL, bắt buộc phải kiểm tra parameter binding, chiến lược chỉ mục, bằng chứng EXPLAIN, ranh giới giao dịch, rủi ro DDL và phương án rollback
- **Cổng kiểm chứng bác bỏ**: Trước khi bàn giao kết luận, phải dựng phản ví dụ để thử bác bỏ (tiêu chí xem tại mục 「Tiêu chuẩn chất lượng」 trong `bug-diagnosis.md`)

### Danh mục kiểm tra phản mẫu hiệu năng

Khi người dùng yêu cầu tối ưu mã nguồn, tối ưu hiệu năng, tối ưu kiến trúc, điều tra API chậm hoặc khi rà soát phát hiện điểm nghi ngờ về hiệu năng, bổ sung các kiểm tra sau:

| Phản mẫu | Tín hiệu rà soát | Đánh giá rủi ro | Hướng khắc phục |
| ----------------- | -------------------------------------------------------------- | ---------------------------------------------------------- | -------------------------------------------------- |
| Truy vấn N+1 | Trong thân vòng lặp xuất hiện truy vấn cơ sở dữ liệu, ORM `find/select/where`, yêu cầu API bên ngoài | Khi lượng dữ liệu tăng, số lần gọi phình to tuyến tính; trường hợp nặng có thể gây timeout hoặc cạn kiệt connection pool | Truy vấn hàng loạt, tải trước, JOIN, tổng hợp, truy vấn một lần rồi nhóm trong bộ nhớ |
| I/O đồng bộ gây chặn | Trong API đồng thời cao xuất hiện đọc/ghi tệp đồng bộ, gọi mạng đồng bộ, tác vụ CPU dài | Luồng xử lý yêu cầu bị chặn, thông lượng giảm, độ trễ đuôi tăng cao | Bất đồng bộ hóa, tác vụ nền, hàng đợi, xử lý luồng, connection pool |
| Cache không giới hạn / Rò rỉ bộ nhớ | Map/dict/Object/tập hợp static toàn cục liên tục ghi vào nhưng thiếu TTL, giới hạn dung lượng, cơ chế dọn dẹp | Sau thời gian dài vận hành bộ nhớ tăng liên tục, có khả năng gây OOM | TTL, giới hạn dung lượng tối đa, LRU, dọn dẹp theo vòng đời, weak reference hoặc managed cache |
| Kéo dữ liệu không giới hạn trên | API danh sách không phân trang, `.all()` / `findAll()` / `SELECT *` kéo toàn bộ dữ liệu | Dưới lượng dữ liệu lớn, áp lực bộ nhớ, mạng và cơ sở dữ liệu mất kiểm soát | Bắt buộc phân trang, con trỏ, giới hạn page size tối đa, chỉ lấy trường theo nhu cầu |
| Mất hiệu lực chỉ mục | `DATE(column)`, `LIKE '%xxx'`, ép kiểu ngầm định, bọc hàm quanh cột đánh chỉ mục | Truy vấn thoái hóa thành quét toàn bảng hoặc quét phạm vi lớn | Viết lại điều kiện truy vấn, điều chỉnh chỉ mục, cung cấp bằng chứng EXPLAIN |

Vấn đề hiệu năng chỉ được phép kết luận khi có bằng chứng; khi quét tĩnh trúng mẫu nhưng thiếu benchmark, profile, EXPLAIN hoặc log, bắt buộc phải gắn nhãn "Nghi ngờ" và đưa ra hành động xác minh tối thiểu.

### Danh mục kiểm tra phản mẫu tác vụ dài

Khi người dùng yêu cầu hiện thực hoặc rà soát tác vụ dài (nhập/xuất hàng loạt, tạo trang tĩnh, dựng lại chỉ mục, thu thập đồng bộ, dọn cache, xử lý >3 giây hoặc >100 bản ghi), bổ sung các kiểm tra sau:

| Phản mẫu | Tín hiệu rà soát | Đánh giá rủi ro | Hướng khắc phục |
| ------------------ | ------------------------------------------------------ | ---------------------------------------------- | --------------------------------------------------------------- |
| Chạy đồng bộ tác vụ dài trong một yêu cầu đơn | Thao tác hàng loạt thực thi đồng bộ trong một yêu cầu HTTP duy nhất, không chia lô, không trả về tiến độ | PHP quá thời gian/cạn kiệt bộ nhớ, người dùng không biết tiến độ, không thể hủy | Chuyển sang `Init → Step → Poll`: Init tạo tác vụ, Step xử lý theo lô, Poll kiểm tra trạng thái |
| Step không lũy đẳng | Thử lại Step sẽ xử lý trùng lặp cùng một lô dữ liệu | Trùng lặp dữ liệu, rối loạn trạng thái | Dùng `last_id`/cursor/offset để bảo đảm mỗi lô là duy nhất, gọi lại nhiều lần cho kết quả nhất quán |
| Tiến độ chỉ lưu trong bộ nhớ | Tiến độ tác vụ lưu trong biến PHP/session thay vì DB/cache/tệp tác vụ | Khi khởi động lại tiến trình hoặc chạy đa thực thể sẽ mất tiến độ, Poll mãi ở trạng thái `running` | Lưu bền vững tiến độ vào cơ sở dữ liệu/cache/tệp tác vụ, không được chỉ dựa vào bộ nhớ PHP |
| Không có điểm hủy | Frontend có nút hủy nhưng backend không có endpoint cancel hoặc bỏ qua cờ hủy | Người dùng không thể dừng tác vụ sai, lãng phí tài nguyên | Cung cấp endpoint cancel, Step kiểm tra cờ hủy rồi thoát nhẹ nhàng |
| Không có bảo vệ timeout / zombie | Không kiểm tra ngưỡng `updated_at`, tác vụ `running` bị treo không có phương án dự phòng | Tác vụ zombie mãi ở `running`, frontend polling lặp vô tận | Poll kiểm tra `running` vượt ngưỡng → đánh dấu `failed` (zombie) hoặc cho phép `resume` |
| Không an toàn đồng thời | Nhiều Step chạy đồng thời hoặc nhiều người dùng thao tác cùng một tác vụ mà không có khóa | Tranh chấp dữ liệu, ghi đè dữ liệu | Khóa cấp tác vụ hoặc chạy Step tuần tự |

Vấn đề tác vụ dài chỉ được phép kết luận khi có bằng chứng hiện thực; khi quét tĩnh trúng mẫu nhưng thiếu hợp đồng API, bằng chứng lưu bền vững tiến độ hoặc phần hiện thực hủy tác vụ, bắt buộc phải gắn nhãn "Nghi ngờ" và đưa ra hành động xác minh tối thiểu.

### Danh mục kiểm tra chỉ mục MySQL

| Hạng mục kiểm tra | Tiêu chuẩn đánh giá |
| ------------ | -------------------------------------------------- |
| Đường đi truy vấn | Chỉ mục phải tương ứng với đường đi WHERE/JOIN/ORDER BY/GROUP BY/phân trang |
| Thứ tự chỉ mục kết hợp | Phải giải thích rõ thứ tự trường so sánh bằng, độ phân biệt, phạm vi, sắp xếp và trường phủ |
| EXPLAIN | Truy vấn tần suất cao/truy vấn chậm bắt buộc phải cung cấp bằng chứng `key/type/rows/Extra` |
| Chỉ mục phủ | Chỉ cho phép phủ danh sách các trường nhỏ tần suất cao, cấm nhét trường lớn vào |
| Chỉ mục dư thừa | Kiểm tra trùng lặp giữa `(a)` và `(a,b)`, giữa chỉ mục duy nhất và chỉ mục thường |
| Chi phí ghi | Khi thêm chỉ mục mới bắt buộc phải đánh giá chi phí INSERT/UPDATE/DELETE |
| Xóa chỉ mục | Phải có SQL phụ thuộc, giải thích rủi ro và SQL rollback |

## Danh mục kiểm tra bảo mật CMS

Khi đối tượng rà soát là mã nguồn CMS PHP+MySQL, ngoài phần 「Rà soát đa chiều」, bổ sung các kiểm tra chuyên biệt sau:

| Hạng mục kiểm tra | Phương pháp kiểm tra | Tiêu chuẩn đánh giá |
| ---------------------- | ----------------------------------------------------------------- | ---------------------------------------- |
| SQL injection (ngữ cảnh CMS) | Kiểm tra có dùng tầng truy cập dữ liệu chính thức của CMS không, có tồn tại `$_GET/$_POST` nối chuỗi trực tiếp vào SQL không | Bắt buộc dùng parameter binding hoặc API của CMS |
| XSS (template CMS) | Kiểm tra đầu ra template có escape mặc định không, PHP xuất trực tiếp có dùng `htmlspecialchars` không | Mọi đầu vào từ người dùng trước khi xuất ra đều phải escape |
| CSRF | Kiểm tra biểu mẫu gửi đi và thao tác thay đổi trạng thái có xác thực Token không | POST/PUT/DELETE bắt buộc phải xác thực CSRF Token |
| Tải tệp lên | Kiểm tra có đủ kiểm tra MIME + danh sách trắng phần mở rộng + đổi tên tệp + thư mục không cho phép thực thi không | Thiếu một trong bốn hạng mục đều không đạt |
| Deserialization | Kiểm tra có gọi `unserialize()` đối với dữ liệu không đáng tin cậy không | Nghiêm cấm, chuyển sang dùng JSON |
| Lưu trữ mật khẩu | Kiểm tra mật khẩu có dùng `password_hash()`/`password_verify()` không | Nghiêm cấm MD5/SHA1 |
| Include injection | Kiểm tra có `include $user_input` không | Đường dẫn bắt buộc phải thuộc danh sách trắng hoặc cố định |
| Dấu nháy khóa mảng | Kiểm tra truy cập `$arr[key]` không có dấu nháy | Bắt buộc thêm dấu nháy `$arr['key']`, lỗi chí mạng trên PHP 8 |
| So sánh kiểu | Kiểm tra có dùng `==` thay vì `===` không | Thống nhất dùng `===` |

Xem chi tiết tại chương ranh giới đỏ bảo mật trong `cms-development.md`.

## Danh mục kiểm tra chuyên biệt Java

Khi đối tượng rà soát là mã nguồn Java/Spring, ngoài phần 「Rà soát đa chiều」, bổ sung các kiểm tra chuyên biệt sau:

| Hạng mục kiểm tra | Phương pháp kiểm tra | Tiêu chuẩn đánh giá |
| ----------- | ---------------------------------------------------------------- | ------------------------------------------------------- |
| Tính đúng đắn | Kiểm tra điều kiện biên, giá trị null, truy cập collection, cách dùng Optional, nhánh ngoại lệ | Không được phụ thuộc vào giả định ngầm định khác null, nhánh ngoại lệ phải giải thích được |
| Bảo mật | Kiểm tra nối chuỗi SQL, XSS, deserialization, thông tin nhạy cảm, annotation phân quyền | MyBatis cấm dùng `${}` để nối đầu vào từ bên ngoài, API bắt buộc phải có ranh giới phân quyền |
| Hiệu năng | Kiểm tra truy vấn N+1, IO/SQL trong vòng lặp, khởi tạo đối tượng trùng lặp, thiếu phân trang | Đường đi tần suất cao phải nêu rõ độ phức tạp và tác động theo lượng dữ liệu |
| Tính bền vững | Kiểm tra xử lý ngoại lệ, ngữ cảnh log, ranh giới giao dịch, connection pool/timeout | Cấm khối catch rỗng; ranh giới giao dịch phải được thể hiện rõ ràng ở tầng phương thức nghiệp vụ |
| An toàn đồng thời | Kiểm tra trạng thái biến đổi dùng chung, cấu hình thread pool, độ mịn của khóa, CompletableFuture Executor | Trạng thái dùng chung phải có chiến lược thread-safe, thread pool không được dùng cấu hình mặc định ngầm ẩn |
| Phân tầng Spring | Kiểm tra trách nhiệm của Controller/Service/Repository/DTO/Entity | Controller không viết chi tiết nghiệp vụ, Entity không dùng trực tiếp làm phản hồi API dài hạn |
| Rủi ro JVM | Kiểm tra đối tượng lớn, cache không giới hạn, rò rỉ thread, áp lực GC và việc đóng tài nguyên | Đánh giá hiệu năng bắt buộc phải có bằng chứng về thời gian chạy, GC, thread, heap hoặc connection pool |

Xem chi tiết tại các chương phân tích mã nguồn, cấu trúc Spring Boot, đồng thời và JVM trong `java-development.md`.

### Danh mục kiểm tra tính đúng đắn thuật toán

Khi người dùng yêu cầu rà soát duyệt đồ thị, phát hiện chu trình, đệ quy, máy trạng thái, sắp xếp topo, phân giải phụ thuộc hoặc phát hiện mã nguồn đệ quy/DFS, ngoài phần 「Rà soát đa chiều」, bổ sung các kiểm tra chuyên biệt sau:

| Hạng mục kiểm tra | Phương pháp kiểm tra | Tiêu chuẩn đánh giá |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Bất biến (invariant) | Kiểm tra xem có **khai báo tường minh** bộ ba 「mệnh đề bất biến + độ đo kết thúc + quan hệ bảo toàn」 hay không (phương pháp suy diễn xem mục phương pháp ba bước suy diễn bất biến trong `karpathy-coding-guidelines.md`), đồng thời phần hiện thực có thể khẳng định chúng không | Thuật toán cốt lõi phải đưa ra đủ bộ ba và vượt qua tự kiểm tra (có thể quyết định/đúng ban đầu/bảo toàn quy nạp/tính đầy đủ), không được chỉ dựa vào "chạy thông luồng" hoặc "có viết một bất biến" |
| Xác định cạnh ngược DFS | Kiểm tra việc nhận diện cạnh ngược có dựa trên "đang trong ngăn xếp đệ quy" thay vì "đã thăm" không, tránh nhận nhầm cạnh chéo/cạnh xuôi thành chu trình | Cạnh ngược chỉ được tính là chu trình khi khép kín ngay trong đường đi DFS hiện tại |
| Tách rời ngữ nghĩa hướng | Kiểm tra hướng duyệt (down/up/both) và tính có hướng của cạnh có bị mã hóa gắn chặt vào nhau không | Hướng duyệt phải độc lập với tính có hướng của cạnh, kết quả duyệt theo chiều ngược lại phải nhất quán |
| Bao phủ biên cấu trúc | Kiểm tra kiểm thử có bao phủ đồ thị 0/1 đỉnh, tự khép kín, chu trình hai chiều, chu trình ba đỉnh, DAG hình thoi, cạnh song song không | Xem danh mục ca kiểm thử biên thuật toán trong `test-generation.md` |
| Phát hiện mã chết | Kiểm tra xem có hàm/nhánh không bao giờ được gọi, điều kiện hằng đúng/hằng sai, mã không thể chạm tới không | Đánh dấu mã chết, yêu cầu xóa bỏ hoặc giải thích lý do giữ lại |

Dạng lỗi lọt lưới điển hình của nhóm đồ thị và đệ quy là "chạy thông luồng nhưng kết quả sai"; quá trình rà soát phải khẳng định kết quả cụ thể (số lượng chu trình, thành viên chu trình, có đánh dấu hay không, có trùng lặp hay không), không được chỉ lấy "chạy được" để kết luận là đúng.

## Reference liên quan

- **code-generation** (Sinh mã nguồn) — Khi rà soát mã nguồn tạo ra từ `code-generation`, tập trung xác minh xem phần sinh ra có đi chệch khỏi ràng buộc Spec và quy chuẩn lập trình hay không
- **karpathy-coding-guidelines** (Quy chuẩn lập trình Karpathy) — Dùng `karpathy-coding-guidelines` để đánh giá chuyên sâu xem mã nguồn có phù hợp với triết lý lập trình hay không
- **frontend-design** (Thiết kế frontend) — Khi rà soát trang frontend, tham khảo trạng thái tương tác, responsive, khả năng truy cập và danh mục xác minh trình duyệt trong `frontend-design`
- **bug-diagnosis** (Chẩn đoán Bug) — Các Bug cụ thể phát hiện trong quá trình rà soát có thể dùng `bug-diagnosis` để phân tích sâu nguyên nhân gốc rễ
- **refactoring** (Đề xuất tái cấu trúc) — Các code smell phát hiện khi rà soát có thể dùng `refactoring` để lấy phương án tái cấu trúc chi tiết
- **test-generation** (Sinh ca kiểm thử) — Sau khi sửa lỗi, có thể dùng `test-generation` để bổ sung kiểm thử hồi quy
- **cms-development** (Phát triển thứ cấp CMS) — Với ngữ cảnh CMS PHP+MySQL, tham khảo các kiểm tra tương thích và ranh giới đỏ bảo mật trong `cms-development.md`
- **java-development** (Tham khảo chuyên biệt Java) — Với ngữ cảnh Java/Spring, tham khảo các kiểm tra phân tầng cấu trúc, xử lý ngoại lệ, đồng thời và JVM trong `java-development.md`
- **mysql-database** (Cơ sở dữ liệu MySQL) — Khi rà soát SQL injection, truy vấn chậm, lạm dụng chỉ mục, ranh giới giao dịch và rủi ro migration, tham khảo `mysql-database.md`
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi chép các code smell lặp đi lặp lại, mẫu sửa lỗi bảo mật/hiệu năng và danh sách vấn đề đã biết
## Cơ chế dự phòng khi thất bại


> Quy chuẩn số lần thử lại được thống nhất tại `delivery-assurance.md` mục "Chuẩn thử lại khi thất bại", bảng này chỉ liệt kê các điểm khác biệt (Mục tiêu dự phòng / Lộ trình leo thang).

| Bước | Điều kiện thất bại | Mục tiêu dự phòng | Lộ trình leo thang khi không thể khôi phục |
| ------------------------ | -------------------------------- | ---------------------------------------------- | -------------------------------------------------------- |
| Bước 1: Kiểm tra tính nhất quán với Spec | Tài liệu Spec không khả dụng hoặc không liên quan | Bỏ qua kiểm tra tính nhất quán, suy ngược hành vi kỳ vọng từ mã nguồn | Gắn nhãn "Không có Spec đối chiếu", chỉ rà soát tính nhất quán nội bộ và các quy chuẩn chung |
| Bước 2: Kiểm tra quy chuẩn dự án | Thiếu tài liệu quy chuẩn dự án hoặc tệp mã nguồn không đọc được | Bỏ qua bước nạp quy chuẩn, phân tích trực tiếp cấu trúc mã nguồn, gắn nhãn "Thiếu quy chuẩn" | Rà soát dựa trên các thực hành tốt nhất (best practices) phổ biến, đề xuất bổ sung quy chuẩn dự án |
| Bước 3: Đọc hiểu mã nguồn | Khối lượng mã nguồn quá lớn vượt quá khả năng phân tích | Rà soát theo từng đợt, xuất kết quả từng tệp, cuối cùng tổng hợp lại | Thông báo cho người dùng kết quả từng đợt, đề xuất thu hẹp phạm vi rà soát |
| Bước 4: Rà soát đa chiều | Một chiều rà soát nào đó thiếu đủ ngữ cảnh | Gắn nhãn "Chờ xác minh", bỏ qua chiều đó | Xuất kết quả rà soát của các chiều đã bao phủ, mục thiếu gắn nhãn "Đề xuất bổ sung rồi rà soát lại" |
| Bước 5: Rà soát theo chiều Karpathy | Đánh giá tính tinh gọn mang tính chủ quan, gây tranh luận | Gắn nhãn "Đề xuất đánh giá", kèm theo quan điểm hai chiều (ủng hộ và phản biện) | Giao cho người dùng/nhóm thảo luận và quyết định |
| Bước 6: Phân cấp vấn đề | Ranh giới mức độ nghiêm trọng mờ nhạt (khó phân định Trung bình/Cao) | Mặc định nâng lên một cấp (chiến lược thận trọng), gắn nhãn "Nghi vấn" | Toàn bộ các mục nghi vấn được đánh dấu thống nhất là "Cần xác nhận" |
| Bước 7: Tạo đề xuất khắc phục | Phương án khắc phục có thể phát sinh vấn đề mới | Ghi chú cảnh báo rủi ro, đề xuất phạm vi kiểm thử hồi quy | Xuất đề xuất khắc phục + yêu cầu độ phủ kiểm thử đơn vị, để lập trình viên tự triển khai |
| Bước 8: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất báo cáo rà soát và quy chuẩn đúc kết ra tệp cục bộ | Gắn nhãn "Kết quả rà soát chưa được lưu trữ", nhắc người dùng lưu thủ công |
