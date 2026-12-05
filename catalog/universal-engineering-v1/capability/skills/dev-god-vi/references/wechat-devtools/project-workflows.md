# Dự án WeChat, biên dịch và xem trước

Được tổng hợp dựa trên quy trình làm việc và schema công cụ của gói chính thức `wechatide-skill 0.3.11`. Khi cần gọi công cụ, hãy kiểm tra trước tính tương thích, danh tính và cách gọi theo [Điểm vào](index.md) và [Chuẩn bị môi trường](environment.md); việc chỉnh sửa mã nguồn thuần túy không phụ thuộc vào IDE. Tên client và đường dẫn tuyệt đối trong các ví dụ dưới đây cần được thay bằng giá trị của môi trường hiện tại, tham số lấy theo `--help` của phiên bản đã cài đặt. Thông tin xác thực chỉ đi qua kênh bảo mật cục bộ trong phần chuẩn bị môi trường, không đưa vào ví dụ lệnh hay ngữ cảnh mô hình.

## Tạo, nhập và mở cửa sổ là các bước khác nhau

| Mục đích | Cách thực hiện và kết quả |
| --- | --- |
| Tạo dự án từ đầu | Tạo mã nguồn và cấu hình; bước này chưa nhập vào IDE hay mở trình mô phỏng |
| Xem danh sách dự án IDE | `project_list`; `scope` có thể nhận `miniprogram`, `other`, `all`, danh sách chính mặc định cũng có thể bao gồm Mini Game |
| Nhập thư mục đã có | `project_import --project`; chỉ đăng ký vào danh sách dự án, `alreadyImported: true` cũng biểu thị thành công |
| Mở dự án | `open_project_window --project`; mặc định `liteMode` chỉ có trình mô phỏng; khi cần trình soạn thảo/trình gỡ lỗi thì dùng `--window-mode fullMode` |
| Đóng cửa sổ dự án | `close_project_window --project`; vẫn giữ mục trong danh sách; không phải thoát toàn bộ IDE |
| Gỡ mục khỏi danh sách | `project_remove --project`; không xóa mã nguồn trên đĩa, nhưng có thể đóng cửa sổ dự án đó; thực hiện theo phạm vi yêu cầu của người dùng |
| Nhập đoạn mã chia sẻ | `import_minicode --link` tải xuống và đăng ký; kiểm tra cấu hình, script phụ thuộc cùng các thao tác mạng/tệp trong thư mục trả về rồi mới mở cửa sổ thực thi |
| Chia sẻ đoạn mã | `share_minicode --project` sẽ chia sẻ mã ra bên ngoài; chỉ thực hiện khi đích chia sẻ đã được cấp quyền |

`--project` là đường dẫn tuyệt đối của dự án cục bộ chứa `project.config.json`, không phải tệp trang hay thư mục cha chọn tùy tiện. Dự án Taro/uni-app trước tiên phải tuân thủ [Quy tắc mã nguồn và sản phẩm Mini Program](../miniprogram.md), trỏ IDE vào dự án đích WeChat thực tế, không được sửa các tệp sinh ra mà sau đó sẽ bị framework ghi đè.

Khi tạo Mini Program thuần, cấu hình `compileType: miniprogram`, chuẩn bị danh sách trang trong `app.json`, tệp ứng dụng và các tệp trang đích; Mini Game sử dụng `compileType: game`, `game.json` và `game.js`. Thư mục, điểm vào và mẫu lấy theo dự án của người dùng. Việc hợp nhất cấu hình và ghi đè riêng tư xem tại [Cấu hình dự án](project-config.md).

Có thể hoàn thành trước các công việc mã nguồn cục bộ không cần tài khoản. Lần đầu gọi công cụ IDE yêu cầu danh tính dự án, sử dụng AppID mà người dùng đã cung cấp hoặc đã xác nhận; nếu thiếu thì dùng `get_user_appids --type miniprogram` để tra cứu, giá trị lọc tra cứu cho Mini Game là `minigame`, không phải `game` trong cấu hình. Nếu danh sách có nhiều ứng viên thì không được tự ý đổi sang danh tính dự án khác. Với CloudBase còn cần xác định rõ môi trường, xem [CloudBase](cloudbase.md).

```bash
wechatide -c '<clientName>' project_import --project '/absolute/path/to/project'
wechatide -c '<clientName>' open_project_window --project '/absolute/path/to/project' --window-mode fullMode
```

Đừng nhập thêm hoặc mở cửa sổ chỉ để xem trước; công cụ xem trước thường có thể xử lý trực tiếp đường dẫn dự án. Không mở lặp lại cửa sổ đã có.

## Biên dịch và làm mới: phán đoán theo kết quả trả về thực tế

| Mục tiêu | Công cụ và tham số chính | Chứng minh được gì |
| --- | --- | --- |
| Biên dịch và vào trang Mini Program chỉ định | `simulator_open_page`: `project`, `page`, tùy chọn `query`, `scene` dạng số | Đã kích hoạt biên dịch/mở trang; vẫn cần đọc lỗi, trang hiện tại hoặc ảnh chụp màn hình để xác nhận kết quả |
| Biên dịch lại/làm mới trình mô phỏng | `simulator_refresh`: `project` | Chỉ chứng minh việc làm mới đã được kích hoạt, công cụ không trả về kết quả biên dịch |
| Phân tích biên dịch template/style đơn tệp | `compile_wxml` / `compile_wxss`: `project`, `filePath` | Tóm tắt biên dịch của tệp tương ứng, không đại diện cho build toàn gói, chạy trang hay đạt trên thiết bị thật |
| Build sản phẩm npm | `build_npm`: `project`, tùy chọn `compile-type` | Tạo hoặc thay đổi sản phẩm build npm cục bộ; không phải kiểm tra đơn thuần, cũng không phải cài đặt gói phụ thuộc npm |

`filePath` tính tương đối theo `miniprogramRoot` hoặc `pluginRoot`, ví dụ `pages/index/index.wxml`, không phải tương đối theo thư mục làm việc tùy ý. `compileType` của công cụ đơn tệp chỉ hỗ trợ `miniprogram` / `plugin`. Tên trường của `build_npm` là `compile-type`, giá trị liệt kê của bản snapshot này cũng chỉ có `miniprogram` / `plugin`: không tự bịa `--compile-type game` dựa theo ngữ cảnh mô tả. Mini Game được xác minh thông qua `simulator_refresh`; nếu cần build npm cho nó, hãy xác nhận trước cách hỗ trợ thực tế của phiên bản đang cài đặt.

```bash
wechatide -c '<clientName>' simulator_open_page --project '/absolute/path/to/project' --page pages/index/index --query 'id=1&type=detail'
wechatide -c '<clientName>' simulator_refresh --project '/absolute/path/to/project'
wechatide -c '<clientName>' build_npm --project '/absolute/path/to/project' --compile-type miniprogram
```

`build_npm` chỉ thực hiện khi phần phụ thuộc của dự án hoặc mục tiêu của người dùng yêu cầu. Nếu sau khi làm mới vẫn bất thường, chuyển sang [Tự động hóa và chẩn đoán](automation-debugging.md) để thu thập bằng chứng, không làm mới lặp đi lặp lại liên tục để thay thế cho việc khoanh vùng nguyên nhân.

## Xem trước trên điện thoại, mã QR và tải lên

| Mục tiêu | Công cụ | Tham số và giới hạn |
| --- | --- | --- |
| Đẩy bản xem trước tới WeChat của nhà phát triển | `auto_preview` | Bắt buộc `project`; tùy chọn `page-path`, `query`, `scene` dạng chuỗi; không có tham số đầu ra cho mã QR/tệp thông tin |
| Quét mã xem trước | `create_preview_qrcode` | Bắt buộc `project`; `qr-format` là `window` hoặc `image`; khi cần tệp ảnh có thể chỉ định `qr-output`; cũng hỗ trợ trang vào/tham số/ngữ cảnh |
| Tải mã lên | `upload` | Bắt buộc `project`, `upload-version`; tùy chọn `desc`; việc người dùng yêu cầu xem trước không đồng nghĩa với cấp quyền tải lên |

```bash
wechatide -c '<clientName>' auto_preview --project '/absolute/path/to/project' --page-path pages/index/index --query 'id=1&type=detail'
wechatide -c '<clientName>' create_preview_qrcode --project '/absolute/path/to/project' --qr-format window
wechatide -c '<clientName>' upload --project '/absolute/path/to/project' --upload-version 1.0.0 --desc '验证后的版本说明'
```

Xem trước thành công chỉ cho biết việc đẩy bản xem trước hoặc tạo gói xem trước đã thành công. Mã QR sẵn sàng không có nghĩa điện thoại đã quét mã; điện thoại vào được trang chủ cũng không có nghĩa luồng nghiệp vụ mục tiêu đã đạt. Khi cần nghiệm thu trên thiết bị thật, ghi lại thiết bị, môi trường WeChat, tham số đầu vào và kết quả tương tác thực tế, áp dụng theo [Bằng chứng bàn giao Mini Program](../miniprogram.md).

Bản snapshot chính thức gắn nhãn `upload` là “Phát hành bản trải nghiệm”, khi tổng hợp cần phân biệt theo kết quả thực tế: **tải lên bản phát triển, thiết lập bản trải nghiệm, gửi xét duyệt và phát hành chính thức là các trạng thái khác nhau**. Khi công cụ này trả về tải lên thành công, không viết thêm các trạng thái tiếp theo mà nó chưa chứng minh. Khi cần các bước phát hành khác, tra cứu riêng khả năng chính thức hiện hành và tiếp tục trong phạm vi đã được cấp quyền.

Mọi `pending + taskId` đều theo dõi tác vụ gốc theo [Xử lý bất đồng bộ dùng chung](index.md); khi chưa kết thúc không được gửi lại lệnh xem trước/tải lên để thay thế cho việc truy vấn. Sau khi bị từ chối hoặc hủy bỏ thì dừng thao tác đó. Khi quá thời gian chờ hãy kiểm tra trước trạng thái tác vụ đã biết, lỗi quyền hoặc tài khoản hãy xử lý điều kiện danh tính trước, không thể dựa vào việc gửi liên tiếp để khôi phục.

## Lỗi gọi dự án

Công cụ chính thức đã kiểm tra đường dẫn dự án và danh tính, khi đã có đường dẫn rõ ràng thường gọi trực tiếp rồi sửa theo lỗi trả về; không biến mục này thành quy trình bổ sung kiểu “lần nào cũng kiểm tra trước toàn bộ dự án”. Việc tạo dự án, phân tích mã nguồn hoặc sửa cấu hình vẫn có thể đọc các tệp liên quan như bình thường.

| Lỗi | Xử lý đích danh |
| --- | --- |
| `PROJECT_PATH_NOT_FOUND` | Đối chiếu xem đường dẫn tuyệt đối có tồn tại không, có trỏ nhầm vào thư mục cha của mã nguồn không; trong quy trình tạo mới hãy tạo thư mục đích và mã nguồn trước |
| `PROJECT_CONFIG_JSON_ERROR` | Chỉ kiểm tra lỗi thiếu, lỗi đọc hoặc lỗi JSON của cấu hình đích; hợp nhất để sửa, giữ nguyên các trường không liên quan; khi chọn nhầm thư mục rõ ràng thì không tạo bù cấu hình cho thư mục lớn không liên quan |
| `APPID_ERROR` | Đối chiếu AppID hợp lệ và quyền của tài khoản hiện tại; không tự chọn phương án thay thế khi người dùng đã cung cấp danh tính; sửa xong thử lại một lần, không lặp vòng khi điều kiện danh tính chưa thay đổi |

Chỉ thử lại khi nguyên nhân thất bại đã thay đổi và không còn tác vụ gốc nào chưa hoàn thành. Báo cáo mã lỗi cùng ngữ cảnh cần thiết, làm sạch thông tin nhạy cảm trong nhật ký trước; không kết xuất phản hồi thô có thể chứa thông tin xác thực.
