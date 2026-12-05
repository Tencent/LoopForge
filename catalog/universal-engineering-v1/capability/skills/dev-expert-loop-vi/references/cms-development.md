# Phát triển thứ cấp CMS (cms-development)

Hướng đến các kịch bản phát triển thứ cấp CMS trên nền PHP+MySQL, cung cấp hướng dẫn toàn chuỗi từ dò tìm môi trường, khắc phục tương thích, phát triển plugin đến tăng cường bảo mật. Bao phủ các CMS/framework phổ biến như EmpireCMS, WordPress, ThinkPHP, Laravel.

## Yêu cầu đầu vào

1. **Tác vụ phát triển** (bắt buộc): Chức năng phát triển thứ cấp cần triển khai hoặc mục tiêu sửa lỗi
2. **Loại và phiên bản CMS** (tùy chọn): Nếu không được cung cấp, nhận diện theo quy trình tự động dò tìm
3. **Phiên bản PHP** (tùy chọn): Nếu không được cung cấp, lựa chọn theo chiến lược mặc định
4. **Mã nguồn hiện có** (tùy chọn): Đoạn mã hiện có hoặc đường dẫn tệp liên quan đến việc chỉnh sửa

## Quy trình thực thi

### Bước 1: Tự động dò tìm CMS

Đối chiếu lần lượt từng mục, khớp là dừng:

| Tệp đặc trưng | CMS |
| - | - |
| `e/class/connect.php` | EmpireCMS |
| `wp-config.php` | WordPress |
| `thinkphp/base.php` hoặc `vendor/topthink` | ThinkPHP |
| `artisan` + `bootstrap/app.php` | Laravel |
| `system/core/CodeIgniter.php` | CodeIgniter |
| `data/config.php` + `simplewind/` | ThinkCMF |
| `index.php` + `data/conf/` | DedeCMS |
| `composer.json` chứa `slim/slim` | Slim |
| `composer.json` chứa `hyperf` | Hyperf |
| `composer.json` chứa `yii` | Yii |

**Trước khi xác nhận loại CMS, nghiêm cấm sinh bất kỳ mã đặc thù nào của framework.**

```
✓ CMS探测: [CMS名称] [版本号]
  特征文件: [匹配到的特征文件]
  表前缀: [数据库表前缀]
  配置文件: [配置文件路径]
```

### Bước 2: Xác nhận môi trường và phiên bản

#### Lựa chọn phiên bản PHP

| CMS | Phiên bản tối thiểu | Phiên bản khuyến nghị | Lưu ý |
| - | - | - | - |
| EmpireCMS 7.5 | 7.4 | 8.2 | Cần bản vá tương thích PHP 8 |
| WordPress 6.x | 7.4 | 8.2 | Một số plugin cũ có thể không tương thích 8.3+ |
| ThinkPHP 6 | 7.4 | 8.2 | |
| ThinkPHP 8 | 8.0 | 8.2 | |
| Laravel 9 | 8.0 | 8.1 | |
| Laravel 10 | 8.1 | 8.2 | |
| Laravel 11 | 8.2 | 8.3 | |
| CodeIgniter 4 | 7.4 | 8.2 | |
| DedeCMS v5.7 | 5.6 | 7.4 | Không hỗ trợ PHP 8 |
| Hyperf | 8.0 | 8.2 | Khuyến nghị theo phiên bản Swoole |

**Nguyên tắc chọn phiên bản**: Ưu tiên khớp yêu cầu của CMS → phiên bản do người dùng chỉ định → mặc định 8.2

#### Giao thức dò tìm tệp thực thi PHP

**Nghiêm cấm hardcode đường dẫn PHP** (ví dụ `F:\BtSoft\php\` chỉ là môi trường cục bộ của người dùng hiện tại, không dùng được trên người dùng/nền tảng khác). Trước khi thực thi lint/chạy script, LLM bắt buộc phải dò tìm `PHP_BIN` theo chuỗi ưu tiên sau:

| Độ ưu tiên | Nguồn dò tìm | Kịch bản áp dụng | Ví dụ |
| - | - | - | - |
| 1 | Biến môi trường `PHP_BIN` | Người dùng chỉ định tường minh | `set PHP_BIN=F:\BtSoft\php\85\php.exe` |
| 2 | Biến môi trường `PHP_{VERSION}` (như `PHP_82`) | Chỉ định theo phiên bản khi có nhiều phiên bản cùng tồn tại | `set PHP_82=F:\BtSoft\php\82\php.exe` |
| 3 | Lệnh `php` trong PATH hệ thống | Môi trường đã thêm vào PATH | Dùng được `php -v` |
| 4 | Tự động quét vị trí cài đặt phổ biến | Cài đặt mặc định như Baota/XAMPP/Homebrew | Xem bảng dưới |
| 5 | Hỏi người dùng và ghi vào `PHP_BIN` | Khi các cách trên đều không khớp, bắt buộc hỏi | Ghi vào biến môi trường sau khi người dùng xác nhận |

**Giá trị mặc định các vị trí cài đặt phổ biến** (độ ưu tiên 4, quét theo nền tảng):

| Nền tảng | Đường dẫn quét | Đặc trưng dò tìm |
| - | - | - |
| Windows | `F:\BtSoft\php\{ver}\php.exe` / `D:\phpstudy\php\{ver}\php.exe` / `C:\xampp\php\php.exe` / `C:\Program Files\php\php.exe` | Thư mục tồn tại và `php.exe` có thể thực thi |
| macOS | `/opt/homebrew/bin/php@{ver}` / `/usr/local/bin/php@{ver}` / `/Applications/MAMP/bin/php/php{ver}/bin/php` | Tệp tồn tại và có thể thực thi |
| Linux | `/usr/bin/php{ver}` / `/usr/local/bin/php{ver}` / `/opt/php/{ver}/bin/php` | Tệp tồn tại và có thể thực thi |

**Xử lý khi nhiều phiên bản cùng tồn tại**:

- Khi quy tắc của người dùng khai báo nhiều phiên bản (như 7.4/8.0/8.1/8.2/8.3/8.4/8.5), xác định số phiên bản mục tiêu theo "Nguyên tắc chọn phiên bản"
- Dùng số phiên bản mục tiêu đối chiếu biến môi trường `PHP_{VERSION}` (ví dụ mục tiêu 8.2 → tra `PHP_82`)
- Khi không khớp được phiên bản chính xác, lùi về `PHP_BIN` hoặc `php` trong PATH
- Quá trình dò tìm bắt buộc xuất log: `[PHP-PROBE] 目标版本 8.2 → 优先级 X → 命中: {实际路径}`

### Bước 3: Quy chuẩn thao tác cơ sở dữ liệu

#### Engine lưu trữ

Mặc định **InnoDB** (hỗ trợ giao dịch, khóa dòng, khôi phục sau sự cố, đồng bộ với `mysql-database.md`); chỉ khi dự án lịch sử của CMS đó đã sử dụng MyISAM trên quy mô lớn và không có nhu cầu giao dịch mới chú thích tường minh là giữ lại MyISAM.

#### Độ ưu tiên tầng truy cập

1. Tầng truy cập dữ liệu chính thức của CMS (WP: `$wpdb` / TP: lớp `Db` / Laravel: Eloquent / ECMS: `$empire->query()`)
2. PDO Prepared Statements (phương án dự phòng cuối)
3. **Cấm** các hàm thuần `mysql_*` / `mysqli_*` (trừ trường hợp đã được nhân CMS đóng gói sẵn)

#### Lằn ranh đỏ an toàn truy vấn

| Kịch bản | Cấm | Bắt buộc |
| - | - | - |
| Ghép chuỗi điều kiện | `"WHERE id=$id"` | Prepared Statements |
| LIKE | `LIKE "%$kw%"` | `LIKE CONCAT('%', ?, '%')` |
| Mệnh đề IN | Ghép chuỗi thủ công `IN(1,2,3)` | Placeholder động `IN(?,?,?)` |
| Ghi hàng loạt | Vòng lặp INSERT từng bản ghi | Giao dịch + VALUES hàng loạt |
| Tập kết quả | Lấy toàn bộ không giới hạn | LIMIT/OFFSET hoặc con trỏ |

#### Ánh xạ kiểu dữ liệu

| Kiểu MySQL | Kiểu PHP | Giải thích |
| - | - | - |
| INT/BIGINT | `int` | |
| DECIMAL | `string` | Cấm float, phòng mất độ chính xác số tiền |
| DATETIME | `DateTimeImmutable` | Hoặc lớp thời gian gốc của CMS |
| JSON | `array` | Kiểu gốc của MySQL 5.7+ |
| NULL | `null` | Cấm thay thế bằng chuỗi rỗng |

#### Thiết lập phiên

```sql
SET NAMES utf8mb4;
SET time_zone = '+08:00';
SET SESSION sql_mode = 'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION';
```

#### Khác biệt cơ sở dữ liệu giữa các CMS

| CMS | Tiền tố bảng | Tệp cấu hình | Trường đặc biệt |
| - | - | - | - |
| EmpireCMS | `phome_` có thể tùy chỉnh | `e/config/config.php` | Bảng thông tin tách thành bảng chính + bảng phụ + bảng chỉ mục |
| WordPress | `wp_` có thể tùy chỉnh | `wp-config.php` | `wp_options` lưu dữ liệu đã serialize |
| ThinkPHP | Không có tiền tố mặc định | `config/database.php` | Tuân theo định nghĩa ORM |
| Laravel | Không có tiền tố mặc định | `.env` | Migration quản lý cấu trúc |
| DedeCMS | `dede_` | `data/common.inc.php` | Khóa chính `mediumint` kiểu cũ |

### Bước 4: Kiểm tra tương thích PHP 8.x

Thực hiện quét tương thích trên mã nguồn hiện có:

| Quy tắc | Mức độ nghiêm trọng | Cách khắc phục |
| - | - | - |
| Thêm dấu nháy cho khóa mảng | Nghiêm trọng | `$arr[key]` → `$arr['key']` |
| Tham số tùy chọn không được đứng trước tham số bắt buộc | Lỗi thời | Hoán đổi thứ tự tham số |
| `each()` | Đã bị loại bỏ | Chuyển sang dùng `foreach()` |
| `create_function()` | Đã bị loại bỏ | Hàm ẩn danh |
| `$HTTP_RAW_POST_DATA` | Đã bị loại bỏ | `php://input` |
| Ép kiểu `(real)` | Đã bị loại bỏ | `(float)` |
| `get_magic_quotes_gpc()` | Đã bị loại bỏ | Bọc bằng `function_exists()` |
| `strftime()` | Đã lỗi thời | `date()` hoặc `DateTime::format()` |
| `${var}` trong dấu nháy kép | Đã lỗi thời | `{$var}` |
| `#[` trong chú thích `#` | Xung đột thuộc tính | Chuyển sang dùng chú thích `//` |

**Lệnh xác minh tương thích** (đường dẫn được lấy động từ giao thức dò tìm PHP, bên dưới dùng `{PHP_BIN}` và `{PHP_BIN_LOW}` làm placeholder):

```bash
# 目标版本 lint
{PHP_BIN} -l file.php
# 低版本兼容检查（用 PHP_74 环境变量或探测到的 7.4 路径）
{PHP_BIN_LOW} -l file.php
```

### Bước 5: Kiểm tra lằn ranh đỏ bảo mật

| Lỗ hổng | Phòng vệ tối thiểu |
| - | - |
| SQL Injection | Giao diện nội bộ cũng bắt buộc phải bind tham số |
| XSS | Đầu ra bắt buộc dùng `htmlspecialchars(..., ENT_QUOTES, 'UTF-8')` hoặc hàm tương đương của CMS |
| CSRF | Thao tác thay đổi trạng thái bắt buộc phải xác thực Token |
| Tải tệp lên | Kiểm tra MIME + whitelist phần mở rộng + đổi tên + thư mục không cho phép thực thi |
| Giải tuần tự hóa | Cấm dùng `unserialize()` với dữ liệu không đáng tin cậy, chuyển sang dùng JSON |
| Mật khẩu | `password_hash()` / `password_verify()`, cấm MD5/SHA1 |
| Include | Cấm `include $user_input`, đường dẫn bắt buộc phải qua whitelist hoặc cố định |

### Bước 6: Phát triển plugin/module

#### Tiêu chuẩn phát triển

- **Một chức năng một tệp**: Mỗi chức năng độc lập một tệp PHP, rõ ràng rành mạch
- **Đặt tên**: `action_module_function.php`
- **Thư mục**: Chia thư mục con theo module chức năng
- **Điểm vào**: Một điểm vào duy nhất, không để lộ các tệp nội bộ
- **Phụ thuộc**: Gọi thông qua API chuẩn của CMS, không `include` trực tiếp xuyên plugin

#### Thư mục loại trừ chung cho IDE

Bộ nhớ đệm của CMS (`data/dbcache/`, `data/fc/`, `runtime/`, `e/tmp/`), thư viện phụ thuộc bên thứ ba (`vendor/`, `node_modules/`), tệp đính kèm tải lên (`uploads/`, `d/file/`), sao lưu/xuất dữ liệu (`backup/`, `sql_dump/`, `back/`), kiểm soát phiên bản (`.git/`, `.svn/`) nên được thêm vào danh sách loại trừ của IDE để tránh lập chỉ mục và theo dõi.

#### Kiến trúc AJAX lũy tiến chống treo

Các tác vụ dài ở trang quản trị CMS bắt buộc ưu tiên áp dụng kiến trúc `Init → Step → Poll`, cấm thực thi đồng bộ một yêu cầu duy nhất từ đầu đến cuối.

**Kịch bản bắt buộc áp dụng**:

- Nhập/xuất hàng loạt, cập nhật hàng loạt, xóa hàng loạt
- Tạo trang tĩnh, xây dựng lại chỉ mục, dọn bộ nhớ đệm, nén ảnh
- Thu thập nội dung, đồng bộ từ xa, kéo dữ liệu hàng loạt từ giao diện bên thứ ba
- Thời gian thực thi dự kiến vượt quá 3 giây, hoặc lượng dữ liệu xử lý vượt quá 100 bản ghi

**Trách nhiệm của các endpoint**:

| Endpoint | Trách nhiệm | Bắt buộc trả về |
| - | - | - |
| Init | Kiểm tra quyền/CSRF/tham số, tạo bản ghi tác vụ, tính tổng số lượng | `task_id`, `total`, `status=queued` |
| Step | Mỗi lần chỉ xử lý một lô dữ liệu nhỏ, cập nhật tiến độ và danh sách lỗi | `processed`, `total`, `percent`, `has_more` |
| Poll | Frontend thăm dò trạng thái tác vụ, không thực thi logic nghiệp vụ nặng | `status`, `percent`, `message`, `errors` |
| Cancel | Đánh dấu hủy tác vụ, không diệt tiến trình ngay lập tức | `status=cancelled`, Step đang thực thi sẽ thoát sau khi kiểm tra cờ hủy ở lô tiếp theo |

**Ràng buộc triển khai**:

- Mỗi Step bắt buộc phải giới hạn kích thước lô, ví dụ 20-100 bản ghi, để tránh PHP quá thời gian chờ
- Trạng thái tác vụ bắt buộc phải được lưu bền vững vào cơ sở dữ liệu, cache hoặc tệp tác vụ, không thể chỉ dựa vào bộ nhớ PHP
- Step bắt buộc phải gọi lặp lại được, dùng con trỏ/offset/last_id để bảo đảm tính lũy đẳng
- Thay đổi trạng thái bắt buộc phải kiểm tra trạng thái đăng nhập, quyền hạn và CSRF Token
- Lỗi bắt buộc phải được ghi vào danh sách lỗi của tác vụ, cho phép tiếp tục xử lý sau khi thất bại cục bộ
- Frontend bắt buộc phải hiển thị tiến độ, lô hiện tại, số lượng thất bại, nút thử lại/hủy
- Khi bắt đầu mỗi lô, Step bắt buộc phải kiểm tra cờ hủy; nếu đã hủy thì dừng xử lý và đánh dấu `status=cancelled`, không được phép tiếp tục thực thi các lô còn lại
- Phát hiện tác vụ treo: Poll phát hiện `status=running` và `updated_at` vượt quá ngưỡng (khuyến nghị 2× thời gian ước tính của một lô hoặc cố định như 30 phút) mà không cập nhật thì đánh dấu là `failed` (treo) hoặc cho phép client `resume` chạy lại các lô chưa hoàn thành; frontend dựa vào đó hiển thị "Tác vụ nghi bị gián đoạn, có thể thử lại"
- Khoảng cách giữa các lần Poll khuyến nghị 800-2000ms, dừng và thông báo sau 3 lần thất bại liên tiếp

**Ví dụ phản hồi tối thiểu**:

```json
{
  "task_id": "build_20260702_001",
  "status": "running",
  "processed": 120,
  "total": 500,
  "percent": 24,
  "has_more": true,
  "message": "正在处理第 120/500 条",
  "errors": []
}
```

### Bước 7: Phong cách mã nguồn và chất lượng

**Nguyên tắc cốt lõi**: Phong cách mã nguồn sinh ra khi phát triển thứ cấp/plugin bắt buộc phải nhất quán với **mã nguồn thực tế đã có** của dự án gốc, chứ không phải phong cách do Agent tự tưởng tượng hoặc phong cách trong ví dụ của kỹ năng.

**Bước bắt buộc (trước khi sinh/chỉnh sửa)**: Theo "Giao thức đánh hơi phong cách" trong `style-alignment.md`, lấy mẫu trước 1-2 tệp hiện có mang tính đại diện của dự án mục tiêu (ưu tiên cùng thư mục/cùng module), trích xuất các dấu hiệu như thụt lề, thẻ mở, vị trí dấu ngoặc, dấu nháy khóa mảng, cách đặt tên biến template (như `$navinfor`/`$empire`), cách viết trộn PHP/HTML, xuất ra khối "Đường cơ sở phong cách", căn chỉnh từng dòng rồi mới viết.

**Độ ưu tiên áp dụng phong cách** (khi xung đột với đường cơ sở phong cách thì lấy đường cơ sở làm chuẩn; chỉ lùi về bảng dưới khi dự án không có bất kỳ tệp nào để tham chiếu):
Quy chuẩn chính thức của CMS > `.editorconfig`/`phpcs.xml` > **Đường cơ sở phong cách (phong cách hiện có của dự án)** > Quy ước tích hợp ở bảng dưới (dự phòng cuối) > PSR-12

| Loại | Quy ước (giá trị mặc định dự phòng cuối) | Ví dụ |
| - | - | - |
| Tên lớp | PascalCase | `UserController` |
| Phương thức/Hàm | camelCase | `getUserById()` |
| Biến | camelCase | `$userId` |
| Hằng số | UPPER_SNAKE | `MAX_ATTEMPTS` |
| Tên trường/bảng | snake_case | `created_at` |
| Chú thích | Tiếng Trung | `// 校验登录态` |

#### Năm quy tắc tự kiểm tra

| # | Quy tắc | Tiêu chuẩn đánh giá |
| - | - | - |
| 1 | Đơn trách nhiệm | Mỗi hàm chỉ làm một việc, không vượt quá 40 dòng |
| 2 | Trả về sớm | Ngoại lệ return/throw trước, logic chính không bị lồng if quá 2 tầng |
| 3 | Không có số ma thuật | Số/chuỗi hardcode tách thành hằng số hoặc cấu hình |
| 4 | Đầu vào bên ngoài bắt buộc kiểm tra | `$_GET/$_POST` được kiểm tra kiểu và phạm vi trước khi sử dụng |
| 5 | Xử lý lỗi khép kín | Mỗi try có catch, mỗi catch có log hoặc thông báo, không nuốt ngoại lệ |

#### Danh sách cấm nợ kỹ thuật

| # | Mẫu | Cách làm đúng |
| - | - | - |
| 1 | `if($a = func())` gán giá trị làm điều kiện kiểm tra | Tách hai dòng: `$a = func(); if($a !== null)` |
| 2 | Hàm trả về hai kiểu `array\ | false` | Thống nhất kiểu trả về, rỗng dùng `[]`, ngoại lệ dùng throw |
| 3 | `global $var` bên trong hàm | Đổi sang truyền qua tham số hoặc Dependency Injection |
| 4 | `switch(true)` | Dùng `match` hoặc `if-elseif` để biểu đạt tường minh |
| 5 | Để lại khối mã đã chú thích hóa | Xóa trực tiếp, lịch sử Git có thể khôi phục |
| 6 | `if` theo ngay sau `else` không gộp | Dùng `elseif` hoặc return sớm để loại bỏ else |
| 7 | Hàm có hơn 5 tham số | Đóng gói thành đối tượng/mảng hoặc tách hàm con |
| 8 | Dùng `.=` nối chuỗi lớn trong vòng lặp | Đẩy vào mảng rồi cuối cùng dùng `implode()` |

### Bước 8: Danh sách kiểm tra bàn giao

| # | Hạng mục kiểm tra | Phương pháp |
| - | - | - |
| 1 | Thêm dấu nháy cho khóa mảng | `grep -Pn '\$[a-z_]+\s*\[[a-z_]' *.php` |
| 2 | Không ghép chuỗi SQL trần | Rà soát thủ công việc ghép trực tiếp $_GET/$\_POST |
| 3 | Đầu ra đã được escape | Kiểm tra sau echo/print có htmlspecialchars hay không |
| 4 | PHP Lint | `php -l file.php` |
| 5 | Đã làm sạch log lỗi | `> {PHP_ERROR_LOG}` (đường dẫn suy ra từ giao thức dò tìm PHP, thường là `{PHP_DIR}/logs/php_errors.log` hoặc `sys_temp_dir('php')/errors.log`) |
| 6 | Ranh giới giao dịch đúng đắn | Luồng thao tác ghi có try/catch + rollback |
| 7 | Tác vụ dài chống treo | Tác vụ hàng loạt áp dụng Init → Step → Poll, Step có kích thước lô và lưu bền vững tiến độ |
| 8 | Khóa phụ thuộc | Kiểm tra `composer.lock` có tồn tại và đã commit hay chưa; trong `composer.json` không có phiên bản thả nổi `latest`/`*`/`dev-main` |

**Khai báo loại bằng chứng xác minh** (đồng bộ với Step 4 của quy trình chính, bắt buộc với kịch bản CMS):

| Loại bằng chứng | Kịch bản áp dụng | Trường tối thiểu |
| - | - | - |
| Lệnh + Đầu ra | PHP lint, quét tương thích PHP8, kiểm tra grep (dấu nháy khóa mảng/SQL trần/escape đầu ra) | Văn bản lệnh + mã thoát + đoạn đầu ra trọng yếu |
| Phản hồi API | Kiểm thử liên thông giao diện tác vụ dài Init/Step/Poll (đồng bộ hàng loạt/nhập xuất/tạo trang tĩnh) | Status Code + Response Body + tham số yêu cầu |
| Báo cáo kiểm thử | Kiểm thử chức năng plugin, hồi quy tác vụ hàng loạt, xác minh rollback giao dịch | Số ca kiểm thử, số ca đạt, danh sách ca thất bại |
| Ảnh chụp màn hình + Các bước | Trang quản trị backend, render template CMS, trang H5 | Ảnh chụp màn hình + các bước thao tác + phiên bản trình duyệt/PHP |

Xác minh không khai báo loại bằng chứng được xem là chưa hoàn thành (xem SKILL.md Step 4).

### Bước 9: Ghi vào bộ nhớ dự án

Sau khi hoàn thành phát triển, ghi các quyết định trọng yếu vào bộ nhớ dự án (tham khảo `project-memory-management.md`):

- Ghi lại loại CMS, phiên bản và lý do lựa chọn phiên bản PHP (mô hình Decision Record)
- Ghi lại cấu trúc bảng cơ sở dữ liệu và quy ước tiền tố (mô hình Convention Capture)
- Ghi lại các biện pháp tăng cường bảo mật và vấn đề tương thích đã biết
- Ghi lại cấu trúc thư mục và quy ước đặt tên của plugin/module

## Ví dụ yêu cầu thực chiến

### Ví dụ 1: Chức năng quản trị backend

```text
帮我给 WordPress 后台加一个订单备注管理页。
环境：WordPress 6.x，PHP 8.2，MySQL 8.0。
功能：按订单号搜索备注；新增/编辑备注；记录操作人和时间。
安全：使用 $wpdb prepare；后台权限校验；状态变更加 nonce；输出转义。
验证：给出数据库表结构、后台菜单入口、手动测试步骤和 PHP lint 命令。
```

Ưu tiên nạp: `cms-development.md`, `mysql-database.md`, `code-generation.md`.

### Ví dụ 2: Xử lý hàng loạt EmpireCMS

```text
帮我给帝国CMS 7.5 做一个批量同步文章状态的后台工具。
环境：PHP 8.2，表前缀 phome_。
要求：先探测 CMS 和 PHP 版本；不能单请求跑完；必须 Init-Step-Poll；每批 100 条。
安全：后台登录态、权限、CSRF、输出转义；禁止直接改缓存文件。
验证：给出 Init/Step/Poll 响应示例、错误日志检查路径和清缓存说明。
```

Ưu tiên nạp: `cms-development.md`, `api-design.md`, `test-generation.md`.

## Định dạng đầu ra

```markdown
## CMS 二次开发交付说明

### 1. 环境信息

- **CMS**: [名称] [版本]
- **PHP**: [版本]
- **数据库**: [类型] [版本]
- **表前缀**: [前缀]
- **配置文件**: [路径]

### 2. 变更文件清单

| 文件 | 操作 | 说明 |
| ------ | -------------- | ---------- |
| [路径] | 新增/修改/删除 | [功能说明] |

### 3. 数据库变更

| 类型 | SQL | 说明 |
| ------- | --------- | ---------- |
| DDL/DDL | [SQL语句] | [变更说明] |

### 4. 安全检查

| 检查项 | 状态 | 说明 |
| ------------ | ----------- | ------ |
| SQL 注入防护 | 通过/未通过 | [说明] |
| XSS 防护 | 通过/未通过 | [说明] |
| CSRF 防护 | 通过/未通过 | [说明] |
| 文件上传安全 | 通过/未通过 | [说明] |

### 5. 兼容性检查

| 检查项 | PHP [版本] | 说明 |
| -------- | ----------- | ------ |
| 语法兼容 | 通过/未通过 | [说明] |

### 6. PHP Lint 结果

| 文件 | 状态 |
| -------- | --------- |
| [文件名] | 通过/失败 |

### 7. 已知限制与后续建议

- [限制1]
- [建议1]
```

## Tiêu chuẩn chất lượng

- Trước khi xác nhận loại CMS, nghiêm cấm sinh mã đặc thù của framework
- Tạo bảng bắt buộc dùng engine InnoDB, chỉ giữ lại MyISAM khi có ràng buộc lịch sử CMS rõ ràng
- Bắt buộc dùng tầng truy cập dữ liệu chính thức của CMS, cấm ghép chuỗi SQL thuần
- Trường số tiền DECIMAL cấm dùng float của PHP
- Đầu ra bắt buộc phải escape (phòng chống XSS)
- Thao tác thay đổi trạng thái bắt buộc phải xác thực CSRF Token
- Tính tương thích PHP 8.x bắt buộc phải vượt qua kiểm tra lint
- Plugin bắt buộc phải tuân thủ nguyên tắc một chức năng một tệp, một điểm vào duy nhất
- Phong cách mã nguồn bắt buộc phải tuân theo Quy chuẩn chính thức của CMS > PSR-12
- Cấm dùng `==`, thống nhất dùng `===`
## Cơ chế dự phòng khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu dự phòng | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Tự động dò tìm CMS | Không có tệp đặc trưng nào khớp | Liệt kê các loại CMS gần nhất, yêu cầu người dùng xác nhận | Xuất danh sách kiểm tra đặc trưng CMS để người dùng xác nhận thủ công |
| Bước 2: Xác nhận môi trường và phiên bản | Phiên bản PHP mục tiêu không tương thích với CMS | Hạ cấp xuống phiên bản ổn định tối thiểu được CMS khuyến nghị | Xuất ma trận tương thích phiên bản để người dùng quyết định |
| Bước 3: Quy chuẩn thao tác cơ sở dữ liệu | Thiếu tài liệu tầng truy cập dữ liệu của CMS | Hạ cấp xuống PDO prepared statement, ghi chú "Chưa sử dụng API gốc của CMS" | Xuất đề xuất thao tác cơ sở dữ liệu, khuyến nghị tra cứu tài liệu chính thức của CMS |
| Bước 4: Kiểm tra tương thích PHP 8.x | Số lượng vấn đề tương thích vượt quá khả năng sửa trong một lần | Phân cấp theo mức nghiêm trọng (fatal) / lỗi thời (deprecated), ưu tiên sửa các mục nghiêm trọng | Xuất danh sách vấn đề tương thích, khuyến nghị sửa theo từng đợt |
| Bước 5: Kiểm tra ranh giới đỏ bảo mật | Phát hiện lỗ hổng bảo mật | Sửa ngay lập tức, ghi chú phạm vi ảnh hưởng của bản sửa | Không khoan nhượng với vấn đề bảo mật, không phát hành mã nguồn chứa lỗ hổng đã biết |
| Bước 6: Phát triển plugin/module | Tài liệu cơ chế plugin của CMS không khả dụng | Phát triển theo mô hình điểm vào duy nhất (single-entry) dùng chung, ghi chú "Chưa tuân thủ quy chuẩn plugin của CMS" | Khuyến nghị tra cứu tài liệu phát triển plugin chính thức của CMS rồi bổ sung sau |
| Bước 7: Phong cách và chất lượng mã nguồn | Phong cách mã nguồn không nhất quán với nhân (core) của CMS | Ưu tiên khớp theo phong cách nhân CMS, ghi chú các điểm khác biệt về phong cách | Xuất danh sách khác biệt phong cách, khuyến nghị đồng nhất |
| Bước 8: Danh sách kiểm tra bàn giao | Kiểm tra Lint không đạt | Sửa lỗi cú pháp rồi kiểm tra lại | Xuất danh sách tệp không đạt, khuyến nghị sửa thủ công |
| Bước 9: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất cấu hình phát triển CMS ra tệp cục bộ | Ghi chú "Cấu hình phát triển chưa được lưu trữ hệ thống", nhắc người dùng lưu thủ công |


> Quy ước số lần thử lại thống nhất xem tại `delivery-assurance.md` mục "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các mục khác biệt (Mục tiêu dự phòng / Lộ trình leo thang).

## Reference liên quan

- **frontend-design** (Thiết kế giao diện người dùng) — Các trang mẫu CMS, trang quản trị backend, trang H5 cần tham khảo quy chuẩn về thị giác, tương tác, thiết kế đáp ứng (responsive) và xác minh trình duyệt trong `frontend-design.md`
- **code-generation** (Sinh mã nguồn) — Khi sinh mã nguồn CMS, tham khảo quy chuẩn về tầng truy cập dữ liệu và bảo mật của Skill này
- **bug-diagnosis** (Chẩn đoán Bug) — Khi chẩn đoán Bug CMS, tham khảo phần kiểm tra tương thích PHP 8.x và các mẫu lỗi phổ biến của Skill này
- **code-review** (Đánh giá mã nguồn) — Khi đánh giá mã nguồn CMS, tham khảo ranh giới đỏ bảo mật và các điều cấm về nợ kỹ thuật của Skill này
- **tech-selection** (Lựa chọn công nghệ) — Khi lựa chọn phiên bản CMS, tham khảo ma trận khuyến nghị phiên bản PHP của Skill này
- **mysql-database** (Cơ sở dữ liệu MySQL) — Cấu trúc bảng CMS, chỉ mục (index), SQL, giao dịch (transaction), truy vấn chậm và khôi phục di trú (migration rollback) tham khảo `mysql-database.md`
- **project-memory-management** (Quản lý bộ nhớ dự án) — Khi lưu trữ cấu hình phát triển và quy ước, tham khảo mẫu ghi chép của Skill này
