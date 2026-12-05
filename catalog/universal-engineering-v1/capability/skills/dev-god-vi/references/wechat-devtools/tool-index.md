# Chỉ mục công cụ WeChat (Giao thức nguồn 0.3.11)

Chỉ định vị công cụ theo tác vụ hiện tại, sau đó đọc `inputSchema` của `id` tương ứng trong [tools.yaml](tools.yaml) và trợ giúp của phiên bản đang cài đặt; không nạp toàn bộ registry mỗi lần. Khi CLI khả dụng, dùng `wechatide <toolName> -h` để đối chiếu.

Tổng cộng có 49 định nghĩa gốc, gồm 47 công cụ hiện hành và 2 công cụ đã ngừng hỗ trợ. Danh sách này không đồng nghĩa với việc máy cục bộ đã có sẵn các công cụ đó. Các tham số dưới đây sử dụng tên trường gốc trong schema; dạng dấu gạch nối của CLI và các tùy chọn tệp JSON phức tạp lấy theo trợ giúp của từng công cụ, đồng thời vẫn phải xem mô tả tương ứng cho các tham số bắt buộc theo điều kiện của action.

Xem quy tắc gọi, cô lập thông tin xác thực và tác vụ bất đồng bộ tại [Điểm vào tổng](index.md). Registry gốc gọi tắt upload là “phát hành bản trải nghiệm”, mô-đun này căn cứ theo kết quả tải lên thực tế, không suy diễn thành đã thiết lập bản trải nghiệm, đã qua xét duyệt hay đã phát hành chính thức.

| ID công cụ | Công dụng | Trường bắt buộc/cố định được schema đánh dấu |
| --- | --- | --- |
| `check_wechatide_status` | Đọc trạng thái WeChat DevTools | Không có; vẫn kiểm tra tham số điều kiện |
| `close_project_window` | Đóng cửa sổ dự án | `project` |
| `open_project_window` | Mở cửa sổ dự án | `project` |
| `quit` | Thoát công cụ | Không có; vẫn kiểm tra tham số điều kiện |
| `login` | Kích hoạt đăng nhập bằng quét mã QR | Không có; vẫn kiểm tra tham số điều kiện |
| `polling_task_result` | Truy vấn kết quả tác vụ bất đồng bộ | `taskId` |
| `project_import` | Nhập dự án vào danh sách | `project` |
| `share_minicode` | Chia sẻ đoạn mã (code snippet) | `project` |
| `import_minicode` | Nhập đoạn mã (code snippet) | `link` |
| `project_list` | Liệt kê các dự án đã nhập | Không có; vẫn kiểm tra tham số điều kiện |
| `project_remove` | Xóa dự án khỏi danh sách | `project` |
| `auto_preview` | Đẩy bản xem trước lên điện thoại | `project` |
| `build_npm` | Build npm | `project` |
| `create_preview_qrcode` | Lấy mã QR xem trước Mini Program | `project` |
| `upload` | Tải gói mã lên (không đồng nghĩa với xét duyệt hoặc phát hành chính thức) | `project`, `upload-version` |
| `simulator_open_page` | Biên dịch và mở trang được chỉ định | `project`, `page` |
| `simulator_refresh` | Làm mới trình giả lập | `project` |
| `get_simulator_console` | Đọc console | `project`, `command` |
| `get_simulator_network` | Đọc network | `project`, `command` |
| `simulator_screenshot` | Chụp màn hình trình giả lập | `project` |
| `get_user_appids` | Lấy toàn bộ AppID mà người dùng có quyền quản lý | Không có; vẫn kiểm tra tham số điều kiện |
| `compile_wxml` | Biên dịch template WXML | `project`, `filePath` |
| `compile_wxss` | Biên dịch style WXSS | `project`, `filePath` |
| `automation_element_action` | Thao tác cấp phần tử | `project`, `action` |
| `automation_game_action` | Thao tác chạm canvas Mini Game | `project`, `action` |
| `automation_evaluate` | Thực thi mã runtime, có thể phát sinh tác dụng phụ | `project`, `action`, `fnSource` |
| `automation_generate_script` | Tạo script automator | Không có; vẫn kiểm tra tham số điều kiện |
| `automation_navigate` | Điều hướng trang | `project`, `action` |
| `automation_page_action` | Thao tác cấp trang | `project`, `action` |
| `automation_runtime_info` | Thông tin runtime | `project`, `action` |
| `automation_testaccount` | Tài khoản thử nghiệm và ticket; giá trị trả về nhạy cảm chỉ xử lý qua kênh cục bộ an toàn | `project`, `action` |
| `automation_viewport_action` | Thao tác trang | `project`, `action` |
| `automation_wx_api` | Gỡ lỗi API Mini Program | `project`, `action`, `method` |
| `debug_clear_cache` | Xóa bộ nhớ đệm (cache) | `project`, `action` |
| `cloud_db_read_doc` | Đọc nội dung cơ sở dữ liệu đám mây | `appid`, `env`, `collectionName` |
| `cloud_db_read_struct` | Đọc cấu trúc cơ sở dữ liệu đám mây | `appid`, `env`, `action` |
| `cloud_db_write_doc` | Sửa đổi nội dung cơ sở dữ liệu đám mây | `appid`, `env`, `action`, `collectionName` |
| `cloud_db_write_struct` | Sửa đổi cấu trúc cơ sở dữ liệu đám mây | `appid`, `env`, `action`, `collectionName` |
| `cloud_env_list` | Liệt kê môi trường đám mây | Không có; vẫn kiểm tra tham số điều kiện |
| `cloud_fn_deploy` | Triển khai Cloud Function | `appid`, `env`, `path` |
| `cloud_fn_inc_deploy` | Triển khai tăng dần Cloud Function | `appid`, `env`, `path`, `file` |
| `cloud_fn_info` | Truy vấn thông tin Cloud Function | `env`, `names` |
| `cloud_fn_list` | Liệt kê Cloud Function | `env` |
| `cloud_query_storage` | Đọc lưu trữ đám mây | `appid`, `env`, `action`, `cloudPath` |
| `cloud_manage_storage` | Sửa đổi lưu trữ đám mây | `appid`, `env`, `action`, `cloudPath` |
| `cloud_query_msg_push` | Truy vấn đẩy tin nhắn | `appid`, `action` |
| `cloud_manage_msg_push` | Quản lý đẩy tin nhắn | `appid`, `env`, `function_name`, `action` |

## Đã ngừng hỗ trợ

`project_setting_get` và `project_setting_update` chỉ được giữ lại trong registry gốc để đối chiếu giao diện lịch sử; không gọi chúng để chỉnh sửa cấu hình. Đọc và sửa trực tiếp tệp cấu hình thực tế theo [Cấu hình dự án](project-config.md).

## Điểm vào theo ngữ cảnh

- Tạo mới, nhập, cửa sổ, biên dịch, xem trước, tải lên dự án: [Quy trình dự án và bàn giao](project-workflows.md).
- Thao tác trang và Mini Game, chụp màn hình, console/network, mock: [Tự động hóa và gỡ lỗi](automation-debugging.md).
- Môi trường đám mây, Cloud Function, dữ liệu, lưu trữ, đẩy tin nhắn: [CloudBase](cloudbase.md).
- Không thể gọi công cụ, sai lệch giao thức hoặc phiên bản cài đặt: [Môi trường và phiên bản](environment.md).
