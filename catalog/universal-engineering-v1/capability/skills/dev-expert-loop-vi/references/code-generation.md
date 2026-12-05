# Sinh mã nguồn (code-generation)

## Yêu cầu đầu vào

1. **Yêu cầu chức năng** (Bắt buộc): Mô tả tính năng cần triển khai
2. **Ngôn ngữ lập trình** (Bắt buộc): Ví dụ: Python, JavaScript, Go, Java
3. **Framework/Thư viện** (Tùy chọn): Ví dụ: React, Spring Boot, FastAPI
4. **Điều kiện ràng buộc** (Tùy chọn): Ví dụ: "Độ phức tạp thời gian O(n)", "Không sử dụng thư viện bên thứ ba"
5. **Ví dụ đầu vào/đầu ra** (Tùy chọn): Định dạng đầu vào và đầu ra kỳ vọng

## Quy trình thực thi

### Bước 0: Quyết định trước chuỗi TDD và rà soát (Tác vụ phức tạp)

Khi phân loại ý định ba mức xác định đây là "Tác vụ phức tạp" (đa tệp/liên module/lưu trữ dữ liệu bền vững/nhạy cảm về bảo mật), trước khi thực hiện kiểm tra Spec, hãy đưa ra quyết định theo chuỗi sau:

**Quy tắc quyết định**:

| Điều kiện | Hành động |
| ---------------------------------- | ---------------------------------------------------- |
| Tác vụ liên quan đến ≥ 2 module phối hợp | Tự động liên kết `test-generation` sau khi sinh mã (tối thiểu bao phủ luồng tích hợp) |
| Tác vụ liên quan đến lưu trữ dữ liệu bền vững/giao tiếp mạng/nhạy cảm về bảo mật | Tự động liên kết `code-review` sau khi sinh mã (rà soát chuyên sâu toàn diện) |
| Mã nguồn dự kiến vượt quá 200 dòng | Đồng thời liên kết cả hai mục trên |
| Đơn hàm/đơn tệp/tính toán thuần túy | Bỏ qua bước này, chuyển sang Bước 1 Kiểm tra Spec |

**Định dạng đầu ra**:

```
✓ Chuỗi TDD+rà soát: [Liên kết test-generation] / [Liên kết code-review] / [Liên kết đồng thời] / [Bỏ qua]
```

Quyết định này được xác định trước khi thực thi, không đợi đến Bước 6 mới đánh giá nhằm tránh bỏ sót chuỗi kiểm chứng.

### Bước 1: Kiểm tra Spec

Trước khi viết mã, kiểm tra xem đã có spec rõ ràng hay chưa:

- **Nếu có spec**: Trích xuất scenario trong spec làm căn cứ nghiệm thu mã nguồn, triển khai nghiêm ngặt theo Given/When/Then
- **Nếu không có spec**: Nhắc người dùng sử dụng `spec-driven-development` để thống nhất yêu cầu trước, hoặc tạo spec rút gọn

```
✓ Kiểm tra Spec: [Đã phát hiện/Chưa phát hiện] đặc tả yêu cầu
[Nếu phát hiện, liệt kê các scenario liên quan]
```

### Bước 2: Xác nhận môi trường trước khi viết mã

Trước khi sinh mã, xác nhận môi trường và các thành phần phụ thuộc:

- Xác nhận ngôn ngữ lập trình mục tiêu và phiên bản
- Xác nhận phiên bản thư viện phụ thuộc và framework
- Xác nhận ràng buộc môi trường vận hành (hệ điều hành, bộ nhớ, mạng, v.v.)

**Ví dụ**:

```
Xác nhận môi trường: Python 3.10+, không phụ thuộc bên thứ ba, chạy đơn tệp.
```

### Bước 3: Phân tích yêu cầu

- Hiểu rõ yêu cầu chức năng và ngữ cảnh nghiệp vụ
- Nhận diện thuật toán cốt lõi hoặc mẫu thiết kế
- Làm rõ các điều kiện ràng buộc (hiệu năng, khả năng tương thích, phụ thuộc)
- Nêu rõ các giả định: Nếu yêu cầu còn mơ hồ, liệt kê các cách hiểu khác nhau và chọn phương án đơn giản nhất
- **Ràng buộc Karpathy**: Nhận diện và loại bỏ các tính năng vượt quá yêu cầu; nếu có phương án đơn giản hơn, ưu tiên chọn phương án đơn giản
- **Nạp quy chuẩn dự án + Bắt buộc dò tìm phong cách mã**: Nạp các quy chuẩn lập trình liên quan từ bộ nhớ dự án (quy ước đặt tên, mẫu xử lý lỗi, v.v.); đồng thời trước khi sinh/sửa mã, tuân theo giao thức `style-alignment.md` để **đọc trước các tệp đại diện hiện có của dự án mục tiêu**, trích xuất các dấu hiệu phong cách như thụt lề/thẻ mở/vị trí dấu ngoặc/dấu nháy khóa mảng/cách đặt tên biến template, tạo khối "Đường cơ sở phong cách" và căn chỉnh từng dòng mã được sinh ra — **nghiêm cấm Agent tự suy diễn áp đặt phong cách** (bắt buộc đối với các kịch bản phát triển tùy biến thứ cấp/phát triển plugin/chỉnh sửa tệp hiện có; áp dụng tương tự khi sửa tệp hiện có ở mức nhẹ)

### Bước 4: Phương án thiết kế

- Xác định giao diện của hàm/lớp/module
- Thiết kế cấu trúc dữ liệu
- Hoạch định chiến lược xử lý lỗi
- **Ràng buộc Karpathy**: Thiết kế tối giản, không trừu tượng hóa trước cho những khả năng "có thể xảy ra trong tương lai"

### Bước 5: Triển khai mã nguồn (Simplicity First)

Sinh mã nguồn bao gồm các yếu tố sau:

- Chữ ký hàm/lớp rõ ràng
- Xác thực đầu vào và kiểm tra tham số
- Triển khai logic cốt lõi (giải quyết vấn đề với lượng mã ít nhất)
- Xử lý lỗi (chỉ xử lý các kịch bản có khả năng xảy ra)
- Xử lý điều kiện biên (giá trị rỗng, vượt giới hạn, quá thời gian chờ)
- **Ưu tiên sự tinh gọn** (Nguyên tắc Karpathy): Chọn cách triển khai đơn giản nhất

**Ràng buộc Karpathy**:

- Không thêm tính năng vượt quá yêu cầu
- Không trừu tượng hóa cho đoạn mã chỉ dùng một lần
- Không thêm "tính linh hoạt" hay "khả năng cấu hình" khi không được yêu cầu
- Không viết xử lý lỗi cho những kịch bản bất khả thi
- Nếu 200 dòng có thể giải quyết gọn trong 50 dòng, hãy viết lại

### Bước 5.5: Quyết định NFR (Yêu cầu phi chức năng)

Khi sinh mã, phải đưa ra **quyết định tường minh** đối với các yêu cầu phi chức năng (NFR), đánh giá từng khía cạnh sau (cấm bỏ trống):

| Khía cạnh NFR | Nội dung bắt buộc phải trả lời | Xử lý mặc định |
| --------- | -------------------------------------- | ---------------------------------------------- |
| Đồng thời/Tranh chấp | Có tồn tại trạng thái khả biến dùng chung không? Có khả năng ghi đồng thời không? | Nếu không có trạng thái dùng chung thì ghi chú "Không tranh chấp"; nếu có thì đưa ra phương án khóa/nguyên tử/lũy đẳng |
| Lũy đẳng | Việc gọi lặp lại thao tác ghi có gây ra tác dụng phụ không? | Nếu không lũy đẳng thì phải định nghĩa khóa lũy đẳng hoặc ràng buộc duy nhất |
| Thử lại/Quá hạn | Lời gọi bên ngoài có giới hạn thời gian chờ tối đa không? Khi thất bại có thử lại không? | Bắt buộc đặt giới hạn thời gian chờ tối đa; việc thử lại phải đảm bảo tính lũy đẳng và có chiến lược lùi thời gian |
| Giáng cấp | Hành vi khi thành phần phụ thuộc không khả dụng là gì? | Luồng giáng cấp phải rõ ràng (dự phòng bằng cache/giá trị mặc định/thông báo thất bại) |
| Dung lượng/Quy mô | Khi lượng dữ liệu tăng lên N thì hệ thống có còn vận hành đúng và ổn định không? | Danh sách phải phân trang/dùng con trỏ, cấm truy xuất không giới hạn |
| Khả năng quan sát | Các luồng chính đã có nhật ký/chỉ số/truy vết chưa? | Các quyết định then chốt và lỗi bắt buộc phải ghi log, cấm nuốt ngoại lệ trong im lặng |
| Bảo mật | Dữ liệu đầu vào bên ngoài có được kiểm tra hợp lệ không? Đầu ra có được thoát ký tự không? | Tuân thủ danh sách lằn ranh đỏ bảo mật trong `execution-safety.md` |

**Quy tắc đánh giá**:

- Chạm ngưỡng phức tạp (nhiều phương án ứng viên/liên module/tác động cao) → Thực hiện `architecture-decision` để xuất bản ghi quyết định trước, sau đó mới viết mã
- Mục nào ghi chú "Không cần xử lý" phải nêu rõ lý do, cấm bỏ trống
- Bổ sung mục "Thiết kế yêu cầu phi chức năng" vào định dạng đầu ra (xem bên dưới)

### Bước 6: Rà soát mã nguồn

**Quy tắc điều hướng rà soát**:

- **Rà soát tinh gọn nội tuyến** (bước này): Áp dụng cho trường hợp sinh mã đơn hàm/đơn tệp, ranh giới chức năng rõ ràng, không có phụ thuộc bên ngoài; thực hiện bốn hạng mục kiểm tra cơ bản sau.
- **Rà soát chuyên sâu toàn diện** (theo quy trình đầy đủ trong `code-review.md`): Áp dụng khi có sự phối hợp đa tệp/đa module, liên quan đến lưu trữ dữ liệu bền vững/giao tiếp mạng/thao tác nhạy cảm về bảo mật, hoặc mã nguồn vượt quá 200 dòng; kích hoạt quy trình rà soát đầy đủ 8 bước (Tính nhất quán với Spec → Quy chuẩn dự án → Hiểu mã nguồn → Rà soát đa chiều → Khía cạnh Karpathy → Phân cấp vấn đề → Đề xuất sửa lỗi → Ghi vào bộ nhớ dự án).

**Các hạng mục rà soát nội tuyến**:

- Kiểm tra logic mã nguồn có chính xác không
- Xác nhận xem có cách triển khai nào tốt hơn không
- Kiểm chứng việc xử lý các điều kiện biên
- **Chỉnh sửa chính xác** (Nguyên tắc Karpathy): Chỉ sửa phần cần thiết, không đưa vào các thay đổi không liên quan

**Định dạng bằng chứng (Bắt buộc, đồng bộ với Step 4 của luồng chính)**:

| Loại rà soát | Loại bằng chứng | Trường thông tin tối thiểu |
| ------------ | --------- | ---------------------------------------------- |
| Rà soát tinh gọn nội tuyến | Lệnh + Đầu ra | Lệnh lint + mã thoát + danh sách vấn đề |
| Rà soát chuyên sâu toàn diện | Lệnh + Đầu ra | Báo cáo rà soát + danh sách phân cấp vấn đề (Chặn luồng/Nghiêm trọng/Trung bình/Đề xuất) |
| Kiểm chứng điều kiện biên | Báo cáo kiểm thử | Số lượng ca kiểm thử, số ca đạt, danh sách ca thất bại |

Các bước kiểm chứng không khai báo loại bằng chứng sẽ bị coi là chưa hoàn thành.

### Bước 7: Giải thích bổ sung (Goal-Driven)

- Ví dụ sử dụng
- Phân tích độ phức tạp
- Lưu ý
- **Tiêu chí thành công**: Giải thích cách kiểm chứng đoạn mã này hoạt động chính xác

### Bước 8: Ghi vào bộ nhớ dự án

Sau khi hoàn tất sinh mã, ghi lại các quyết định then chốt và quy chuẩn mới phát hiện vào bộ nhớ dự án (tham khảo `project-memory-management.md`):

- Ghi lại các lựa chọn kỹ thuật then chốt trong quá trình triển khai (mẫu Decision Record): như lựa chọn thuật toán, lựa chọn thư viện phụ thuộc, chiến lược xử lý lỗi
- Ghi lại các quy chuẩn lập trình mới phát hiện (mẫu Convention Capture): như quy ước đặt tên, tổ chức thư mục, phân chia module
- Nếu quá trình sinh mã làm lộ ra sự mơ hồ trong yêu cầu, phản hồi lại vào spec hoặc cập nhật quy chuẩn để tránh lặp lại ở lần sau

## Task Summary: Sinh mã nguồn

```
**Trạng thái hoàn thành**: [Hoàn thành/Hoàn thành một phần]
**Tệp đã tạo**: [Danh sách tệp]
**Quyết định then chốt**: [Các lựa chọn kỹ thuật đã đưa ra khi triển khai]
**Giải trình sai lệch**: [Khác biệt so với yêu cầu ban đầu và nguyên nhân]
**Đề xuất kiểm chứng**: [Cách kiểm chứng đoạn mã này]
```

## Định dạng đầu ra

````markdown
# [Tên tính năng]

## Triển khai mã nguồn

```[ngôn ngữ]
[Mã nguồn hoàn chỉnh có thể chạy được, bao gồm các khai báo import / package cần thiết]
```

## Ví dụ sử dụng

```[ngôn ngữ]
// Ví dụ đầu vào (dưới đây lấy JavaScript làm ví dụ)
const result = functionName(input);
console.log(result);
// Ví dụ đầu ra
// { "key": "value" }
```

## Phân tích độ phức tạp

- **Độ phức tạp thời gian**: [O(X)], [Một câu giải thích thao tác thắt cổ chai]
- **Độ phức tạp không gian**: [O(X)], [Một câu giải thích nguồn gốc bộ nhớ phụ trợ]

## Giải thích thiết kế

[Tại sao chọn cách triển khai này thay vì các phương án thay thế. Nếu có trade-off cần nêu rõ.]

## Thiết kế yêu cầu phi chức năng

| Khía cạnh | Quyết định | Lý do |
| --------- | --------------------------- | ------------------------------- |
| Đồng thời/Tranh chấp | [Không tranh chấp / Khóa / Nguyên tử / Lũy đẳng] | [Một câu] |
| Lũy đẳng | [Có / Không] | [Khóa lũy đẳng/ràng buộc duy nhất hoặc giải thích lý do không cần] |
| Thử lại/Quá hạn | [Giá trị tối đa + chiến lược backoff] | [Giải thích phụ thuộc bên ngoài] |
| Giáng cấp | [Luồng giáng cấp] | [Điều kiện kích hoạt] |
| Dung lượng/Quy mô | [Phân trang/Con trỏ/Streaming] | [Quy mô ước tính] |
| Khả năng quan sát | [Log/Metric/Trace] | [Luồng chính] |

## Xử lý điều kiện biên

| Điều kiện biên | Cách xử lý |
| ----------------- | ----------------------------- |
| Đầu vào rỗng | [Trả về rỗng/Ném ngoại lệ/Giá trị mặc định] |
| Đầu vào quá lớn (n > ?) | [Phân trang/Streaming/Giáng cấp] |
| Kiểu tham số không hợp lệ | [Ném IllegalArgumentException] |
| Đồng thời/Tái nhập | [Khóa/Phi trạng thái/Lũy đẳng] |

## Thành phần phụ thuộc

- [Tên thư viện bên thứ ba] v[X.Y.Z]: [Mô tả mục đích sử dụng]
- **Yêu cầu tệp khóa**: Dự án bắt buộc cài đặt phụ thuộc dựa trên tệp khóa `composer.lock` / `package-lock.json` / `pnpm-lock.yaml`, nghiêm cấm dùng phiên bản trôi nổi `latest` / `*` / `dev-main`; khi thêm phụ thuộc mới phải đồng bộ cập nhật tệp khóa

## Lưu ý

1. [Lưu ý 1: Ví dụ giới hạn môi trường cụ thể]
2. [Lưu ý 2: Ví dụ hạn chế đã biết]
3. [Lưu ý 3: Ví dụ hướng tối ưu hóa tiếp theo]
````

## Ví dụ yêu cầu thực chiến

Các ví dụ dưới đây dùng để hướng dẫn người dùng trình bày rõ yêu cầu, tránh việc chỉ nói một câu "viết giúp tôi một tính năng" dẫn đến phải hỏi lại nhiều lần.

### Ví dụ 1: API danh sách trang quản trị

```text
Hãy giúp tôi triển khai một API danh sách đơn hàng.
Ngôn ngữ/Framework: PHP 8.2, Laravel 10.
Đầu vào: page, page_size, status, keyword.
Đầu ra: Danh sách đơn hàng, tổng số lượng, thông tin phân trang.
Ràng buộc: page_size tối đa 100; keyword tìm kiếm theo mã đơn hàng và số điện thoại; mọi đầu vào bên ngoài bắt buộc phải xác thực; không được ghép chuỗi SQL.
Kiểm chứng: Cung cấp Feature Test, bao phủ phân trang thông thường, page_size không hợp lệ, tìm kiếm mờ theo keyword.
```

Khi sinh mã nên ưu tiên nạp: `laravel-development.md`, `mysql-database.md`, `test-generation.md`.

### Ví dụ 2: Tác vụ hàng loạt trên CMS

```text
Hãy giúp tôi làm một tính năng làm mới hàng loạt bộ nhớ đệm bài viết cho trang quản trị EmpireCMS.
Môi trường: EmpireCMS 7.5, PHP 8.2.
Yêu cầu: Không thể chạy xong trong một request đơn lẻ, bắt buộc dùng cơ chế Init-Step-Poll; mỗi lô 50 bản ghi; giao diện hiển thị tiến độ, số lượng thất bại và nút thử lại.
Bảo mật: Kiểm tra quyền quản trị, kiểm tra CSRF, thoát ký tự đầu ra.
Kiểm chứng: Cung cấp ví dụ phản hồi của Init, Step, Poll và các bước kiểm thử thủ công.
```

Khi sinh mã nên ưu tiên nạp: `cms-development.md`, `api-design.md`, `frontend-design.md`; khi bước vào thiết kế kiểm chứng mới chuyển sang `test-generation.md`, tránh nạp quá 3 reference cùng lúc.

### Ví dụ 3: Script tiện ích nhỏ

```text
Hãy giúp tôi viết một script Python quét tất cả các tệp .md trong thư mục, thống kê số lượng tiêu đề và số lượng liên kết hỏng.
Ràng buộc: Python 3.10+, chỉ đọc tệp, không chỉnh sửa; bỏ qua node_modules, vendor, .git.
Đầu ra: In dưới dạng bảng gồm tên tệp, số tiêu đề, số liên kết hỏng; mã thoát 0 biểu thị không có liên kết hỏng, 1 biểu thị có liên kết hỏng.
Kiểm chứng: Cung cấp thư mục mẫu tối thiểu và lệnh chạy.
```

Khi sinh mã nên ưu tiên nạp: `code-generation.md`, nếu liên quan đến hiệu năng thì phối hợp thêm `performance-benchmark.md`.

## Tiêu chuẩn chất lượng

- Mã nguồn được sinh ra bắt buộc phải chạy trực tiếp được, không được là mã giả
- Bắt buộc phải xử lý các điều kiện biên phổ biến (đầu vào rỗng, vượt giới hạn, sai kiểu dữ liệu)
- Bắt buộc phải có xử lý lỗi, không được giả định đầu vào luôn hợp lệ
- Đặt tên biến và hàm bắt buộc phải tuân thủ thông lệ của ngôn ngữ (ví dụ: Python dùng snake_case, JS dùng camelCase)
- Các ý đồ không hiển nhiên trong logic phức tạp phải có chú thích giải thích (theo chuẩn "Chú thích tối giản" trong `execution-safety.md`: chỉ viết why, không lặp lại what)
- Không được sinh mã chứa lỗ hổng bảo mật (như ghép chuỗi SQL, dùng eval thực thi đầu vào từ người dùng)
- **Lằn ranh đỏ Karpathy**: Không được thiết kế quá mức như tạo lớp trừu tượng, interface, đối tượng cấu hình cho một yêu cầu đơn lẻ
- Khi liên quan đến MySQL/SQL/cấu trúc bảng/chỉ mục/giao dịch, bắt buộc phải tham khảo `mysql-database.md` trước khi sinh mã

## Lưu ý khi phát triển tùy biến thứ cấp CMS

Khi mục tiêu là phát triển tùy biến thứ cấp cho CMS dùng PHP+MySQL, cần tuân thủ bổ sung:

1. **Tầng truy cập dữ liệu**: Bắt buộc dùng API chính thức của CMS (WP: `$wpdb` / TP: `Db` / Laravel: Eloquent / ECMS: `$empire->query()`), nghiêm cấm dùng `mysqli_*` thuần
2. **Bảo mật SQL**: Điều kiện truy vấn bắt buộc phải gắn tham số, LIKE dùng `CONCAT('%', ?, '%')`, nghiêm cấm ghép trực tiếp `$_GET/$_POST`
3. **Thoát ký tự đầu ra**: Dùng `htmlspecialchars(..., ENT_QUOTES, 'UTF-8')` hoặc hàm tương đương của CMS, đầu ra của template engine mặc định phải thoát ký tự
4. **Trường số tiền**: DECIMAL → kiểu `string` trong PHP, nghiêm cấm dùng `float` để tránh mất độ chính xác
5. **Tiêu chuẩn plugin**: Mỗi tính năng một tệp, đặt tên theo `action_module_function.php`, một điểm vào duy nhất
6. **Tính tương thích PHP**: Khóa mảng phải đặt trong dấu nháy `$arr['key']`, nghiêm cấm dùng `each()`/`create_function()`/`mysql_*`, dùng `===` thay cho `==`

Xem chi tiết tại `cms-development.md`.

## Reference liên quan

- **karpathy-coding-guidelines** (Quy chuẩn lập trình Karpathy) — Sau khi sinh mã có thể dùng `karpathy-coding-guidelines` để kiểm tra xem có phù hợp với triết lý lập trình không
- **frontend-design** (Thiết kế giao diện) — Trước khi sinh trang/component hãy dùng `frontend-design` để xác định kiến trúc thông tin, quy chuẩn trực quan, trạng thái tương tác và chiến lược đáp ứng
- **code-review** (Rà soát mã nguồn) — Sau khi sinh mã có thể dùng `code-review` để kiểm tra chất lượng mã
- **test-generation** (Sinh ca kiểm thử) — Sau khi sinh mã có thể dùng `test-generation` để tạo bộ kiểm thử đi kèm
- **doc-generation** (Sinh tài liệu) — Sau khi sinh mã có thể dùng `doc-generation` để tạo tài liệu hàm
- **cms-development** (Phát triển tùy biến thứ cấp CMS) — Với kịch bản CMS dùng PHP+MySQL, tham khảo tầng truy cập dữ liệu và quy chuẩn bảo mật trong `cms-development.md`
- **mysql-database** (Cơ sở dữ liệu MySQL) — Khi liên quan đến cấu trúc bảng, SQL, chỉ mục, giao dịch, truy vấn chậm và di trú dữ liệu, tham khảo `mysql-database.md`
- **architecture-decision** (Quyết định kiến trúc) — Khi chạm ngưỡng phức tạp trước khi sinh mã (nhiều phương án ứng viên/liên module/tác động cao), thực hiện quy trình quyết định kiến trúc trước để xuất bản ghi quyết định
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại các lựa chọn kỹ thuật then chốt trong quá trình triển khai và các quy chuẩn lập trình mới phát hiện

## Cơ chế lùi bước khi thất bại


> Quy chuẩn số lần thử lại xem thống nhất tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các điểm khác biệt (Mục tiêu lùi bước / Lộ trình nâng cấp xử lý).

| Bước | Điều kiện thất bại | Mục tiêu lùi bước | Lộ trình nâng cấp khi không thể phục hồi |
| ------------------------------------ | ---------------------------------- | -------------------------------------- | -------------------------------------------------- |
| Bước 1: Kiểm tra Spec | Không có spec/tệp/ngữ cảnh người dùng liên quan | Khởi chạy trực tiếp dựa trên mô tả của người dùng, ghi chú "Không có spec đối chiếu" | Nhắc người dùng đi qua quy trình Phát triển hướng Spec để thống nhất yêu cầu trước, hoặc tự mô tả thủ công yêu cầu |
| Bước 2: Xác nhận môi trường trước khi viết mã | Không thể xác nhận ngôn ngữ/phiên bản mục tiêu | Sử dụng thiết lập mặc định của môi trường hiện tại, ghi chú giả định | Nhắc người dùng chỉ định rõ ngôn ngữ và phiên bản |
| Bước 3: Phân tích yêu cầu | Yêu cầu tồn tại sự mơ hồ không thể dung hòa | Liệt kê các điểm mơ hồ, yêu cầu người dùng làm rõ | Chọn phương án đơn giản nhất và ghi chú "Giả định" để người dùng hiệu chỉnh sau |
| Bước 4: Phương án thiết kế | Xung đột ràng buộc thiết kế (hiệu năng và sự tinh gọn không thể vẹn cả đôi) | Ưu tiên phương án tinh gọn, ghi chú sự đánh đổi về hiệu năng | Cung cấp hai phương án để người dùng lựa chọn |
| Bước 5: Triển khai mã nguồn (Simplicity First) | Thư viện phụ thuộc không khả dụng hoặc phiên bản không tương thích | Hạ cấp xuống triển khai bằng thư viện chuẩn hoặc ghi chú hướng dẫn tương thích | Xuất khung mã giả + đánh dấu vị trí cần thay thế, bàn giao cho con người triển khai |
| Bước 6: Rà soát mã nguồn | Rà soát nội tuyến phát hiện khiếm khuyết logic | Quay lại Bước 4 thiết kế lại phương án | Kích hoạt quy trình rà soát đầy đủ trong `code-review.md` |
| Bước 7: Giải thích bổ sung (Goal-Driven) | Tiêu chí thành công không thể định lượng hoặc phương pháp kiểm chứng bất khả thi | Cung cấp đề xuất kiểm chứng định tính, ghi chú "Chờ định lượng" | Xuất bộ khung kiểm chứng, đề nghị người dùng bổ sung điều kiện nghiệm thu cụ thể |
| Bước 8: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất Decision Record ra tệp cục bộ | Ghi chú "Quyết định chưa được lưu lắng", nhắc người dùng lưu thủ công |
