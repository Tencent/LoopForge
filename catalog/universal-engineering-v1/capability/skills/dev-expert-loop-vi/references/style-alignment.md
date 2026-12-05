# Căn chỉnh phong cách (Style Alignment / Giao thức dò tìm phong cách)

## Tình huống áp dụng

**Bắt buộc kích hoạt** khi phát triển thứ cấp (mở rộng trên codebase có sẵn), phát triển plugin, hoặc thêm mới/chỉnh sửa tệp template/chức năng trong **codebase hiện có**.
Chỉ bỏ qua khi dự án đích thực sự trống, không có bất kỳ tệp nào để tham chiếu (quay về quy ước dự phòng và ghi chú rõ).

## Nguyên tắc cốt lõi

Phong cách mã nguồn được tạo ra phải nhất quán với **mã nguồn thực tế đã có của dự án đích**, chứ không phải phong cách mặc định của bản thân Agent, cũng không phải phong cách ví dụ tích hợp sẵn trong skill này.

- Nhất quán với nguyên tắc "dựa trên mã thực tế, không dựa vào trí nhớ": phong cách cũng phải lấy từ tệp thực tế, không dựa vào suy đoán.
- Quy ước phong cách tích hợp sẵn trong skill này (bảng đặt tên ở bước 7 của cms-development, Nguyên tắc 3 của Karpathy "Khớp với phong cách hiện có") chỉ đóng vai trò "phương án dự phòng khi dự án không có tham chiếu", không phải lựa chọn ưu tiên.
- Đây chính là biện pháp xử lý tận gốc tình trạng "khi viết plugin phát triển thứ cấp, Agent tự do sáng tác kiểu mẫu template theo trí tưởng tượng": biến "khớp với phong cách hiện có" từ một câu tuyên bố thành **quy trình bắt buộc gồm 3 bước: lấy mẫu + trích xuất + căn chỉnh**.

## Các bước thực hiện (Bắt buộc trước khi tạo/chỉnh sửa)

### 1. Lấy mẫu các tệp đại diện

Lấy 1-2 tệp **đã tồn tại** theo từng loại đích, ưu tiên lấy tệp **thuộc cùng thư mục/module đích** (phong cách sát nhất):

- Template/Frontend: một template viết lẫn `.php` / `.html` đã có
- Quản trị (Backend)/Plugin: một tệp chức năng hoặc trang quản trị đã có
- Đoạn biểu mẫu (Form snippet): một đoạn `fhtml` / biểu mẫu / danh sách đã có
- Cấu hình/Lớp (Class): một tệp `config.php` / định nghĩa lớp đã có (xem cách đặt tên lớp, hàm và phong cách chú thích)
- Nếu thư mục gốc dự án có `.editorconfig` / `phpcs.xml` / `.prettierrc` / `eslintrc`, **ưu tiên đọc trước** để làm chuẩn đối chiếu chính thức (cao hơn việc dò tìm thủ công)

### 2. Trích xuất dấu hiệu phong cách (Ghi nhận từng mục)

| Dấu hiệu | Ví dụ giá trị |
| - | - |
| Thụt lề | tab / 2 dấu cách / 4 dấu cách |
| Thẻ mở | `<?php` / `<?` |
| Vị trí dấu ngoặc nhọn | K&R (`{` cùng dòng) / Allman (`{` xuống dòng) |
| Dấu nháy khóa mảng | Có dấu nháy `$a['x']` / Không dấu nháy `$a[x]` |
| Thói quen dấu nháy | Ưu tiên nháy đơn / Ưu tiên nháy kép |
| Phần đầu chú thích | Có hay không khối chú thích đầu tệp, kiểu định dạng |
| Đặt tên biến template | Quy ước của dự án như `$navinfor` / `$empire` / `$public_r` |
| Viết lẫn PHP/HTML | Cách căn chỉnh thụt lề, cách để dòng trống giữa các khối |
| Đặt tên hàm/lớp | camelCase / PascalCase / dấu gạch dưới |
| So sánh bằng tuyệt đối | Thống nhất `===` / Dùng lẫn `==` |
| Dòng trống/ngắt dòng | Dòng trống giữa các khối, thói quen ngắt dòng khi gọi chuỗi (chaining) |

### 3. Xuất khối "Chuẩn phong cách" (Bắt buộc xuất ra trước khi sinh mã)

```
## 风格基线（取自 <文件1>, <文件2>）
- 缩进: 4 空格
- 开标签: <?php
- 括号: K&R
- 数组键: 加引号
- 引号: 单引号优先
- 模板变量: 沿用 $navinfor/$empire 约定
- 全等: 统一 ===
- 混编: PHP 块与 HTML 同级缩进对齐
```

Mỗi dòng mã được tạo ra đều phải căn chỉnh theo chuẩn đối chiếu này. Nếu một mục nào đó của chuẩn đối chiếu xung đột với **lằn ranh đỏ bảo mật / tương thích PHP8** (ví dụ khóa mảng không có dấu nháy vi phạm tương thích PHP8), lấy lằn ranh đỏ bảo mật làm chuẩn và ghi chú rõ nguyên nhân sai lệch.

### 4. Phương án dự phòng

Chỉ khi dự án đích thực sự trống, không có bất kỳ tệp nào để tham chiếu mới quay về quy ước đặt tên tích hợp sẵn ở bước 7 của cms-development, đồng thời ghi chú rõ "Không có phong cách dự án gốc để tham chiếu, đã dùng quy ước mặc định của skill".

## Kết nối với quy trình hiện có

- Tại bước 3 "Phân tích yêu cầu → Tải quy chuẩn dự án" trong `code-generation.md`, bắt buộc gọi giao thức này.
- Bước 7 "Phong cách và chất lượng mã nguồn" trong `cms-development.md` lấy "dò tìm tệp đại diện của dự án gốc trước → sau đó áp dụng" làm chuẩn, bảng đặt tên tích hợp sẵn là phương án dự phòng.
- Nguyên tắc 3 trong `karpathy-coding-guidelines.md` "Khớp với phong cách hiện có, ngay cả khi bản thân bạn sẽ làm theo cách khác" được giao thức này cung cấp phương pháp trích xuất cụ thể.

## Xử lý dự phòng khi thất bại

| Tình huống | Hành động |
| - | - |
| Đọc tệp mẫu thất bại / không tồn tại | Ghi chú, quay về quy ước dự phòng, không chặn quá trình sinh mã |
| Nhiều mẫu có phong cách xung đột | Ưu tiên lấy mẫu cùng module với thư mục đích; nếu vẫn xung đột thì lấy theo đa số, ghi chú sự khác biệt của thiểu số |
| Dự án trống, không có tham chiếu | Dùng quy ước dự phòng và ghi chú "Không có phong cách dự án gốc để tham chiếu" |
