# Tự động hóa WeChat và Chẩn đoán Runtime

Dựa trên gói chính thức `wechatide-skill 0.3.11`. Chỉ sử dụng trang này khi tác vụ cần bằng chứng chạy trên WeChat; hoàn tất [Chuẩn bị môi trường](environment.md) trước khi gọi, và đối với các thao tác cần trình giả lập hãy xác nhận cửa sổ dự án đã mở. Tham số công cụ gốc có thể tra cứu theo ID trong [Sổ đăng ký công cụ](tools.yaml), tham số CLI lấy theo `--help` hiện tại. Thông tin xác thực, che/khử nhạy cảm log và tác vụ bất đồng bộ chưa hoàn tất thống nhất tuân theo [Trang đầu](index.md).

## Phân biệt Mini Program và Mini Game trước

| Loại dự án | Phương thức tự động hóa | Khả năng không nên áp dụng |
| --- | --- | --- |
| Mini Program `miniprogram` | Điều hướng trang, selector phần tử, trạng thái instance trang và ảnh chụp màn hình | Không sử dụng `automation_game_action` để thao tác trang Mini Program thông thường |
| Mini Game `game` / `gamePlugin` | Chạm theo tọa độ canvas hoặc ảnh chụp màn hình, ảnh chụp màn hình, lời gọi runtime được kiểm soát | Không sử dụng WXML selector, page stack, `automation_navigate`, `automation_page_action`, `automation_element_action`, `automation_runtime_info` hoặc tạo script trang |

Loại cấu hình của cùng một dự án quyết định luồng công cụ; không được dùng lẫn chỉ vì các nút trông giống nhau. Chẩn đoán Mini Game bắt đầu từ ảnh chụp màn hình, log khả dụng và truy vấn `wx.*` được kiểm soát, biểu thức chạy không phụ thuộc vào `Page` / `getCurrentPages()`.

## Xác minh luồng Mini Program

Định nghĩa trước kết quả có thể quan sát được, sau đó mới điều hướng và tương tác, cuối cùng đọc bằng chứng trang/phần tử. Điều hướng trả về thành công không đồng nghĩa với assertion đạt; sửa trực tiếp data để có giao diện đúng cũng không chứng minh được luồng người dùng khả dụng.

| Mục đích | Công cụ | Tham số hoặc hành vi dễ sai |
| --- | --- | --- |
| Đọc trang hiện tại, page stack hoặc thông tin hệ thống | `automation_runtime_info` | Bắt buộc `action`: `currentPage`, `pageStack`, `systemInfo` |
| Điều hướng | `automation_navigate` | `action` có thể nhận `navigateTo`, `redirectTo`, `navigateBack`, `reLaunch`, `switchTab`; truyền `url` hoặc `delta` tùy theo hành động |
| Tìm phần tử, đọc trạng thái trang | `automation_page_action` | `querySelector(All)` dùng `selector`; `dataPath` của `getData` là đường dẫn trường data, không phải đường dẫn trang |
| Nhấp, nhập liệu, đọc phần tử | `automation_element_action` | Dùng `selector` cùng `action` mục tiêu, ví dụ `tap`, `input`, `text`, `offset`; giá trị nhập dùng `value` |
| Cuộn trang | `automation_viewport_action` | `action: pageScrollTo` và `scrollTop`; công cụ này không nhận `tap` / `input` |
| Chụp ảnh màn hình | `simulator_screenshot` | Tùy chọn `path` cục bộ; trả về đường dẫn tệp cùng `imageWidth` / `imageHeight` |

```bash
wechatide -c '<clientName>' automation_runtime_info --project '/absolute/path/to/project' --action currentPage
wechatide -c '<clientName>' automation_page_action --project '/absolute/path/to/project' --action querySelectorAll --selector '.submit-btn'
wechatide -c '<clientName>' automation_element_action --project '/absolute/path/to/project' --selector '.submit-btn' --action tap --wait-for-selector '.submit-btn'
wechatide -c '<clientName>' simulator_screenshot --project '/absolute/path/to/project' --wait-for-selector '.result'
```

Ưu tiên selector ổn định; khi không tìm thấy phần tử cần đối chiếu lại trang hiện tại, selector và điều kiện render. `waitForSelector` chờ trước khi thao tác; để chờ kết quả của trang đích sau điều hướng, cần đọc riêng phần tử đích hoặc chụp ảnh màn hình sau khi điều hướng, không coi việc chờ trước thao tác là assertion kết quả. Đơn vị của `wait` trong công cụ là giây, phạm vi snapshot là 0–10, không được liên tục tăng thời gian chờ để che đậy lỗi định vị.

`tap`, `touch*`, `longpress` có thể chuyển sang dùng `x` + `y`, khi đó không truyền đồng thời selector; tọa độ Mini Program là pixel CSS của viewport. Các hành động khác vẫn cần selector. Pixel của ảnh chụp màn hình sau khi tối ưu chưa chắc bằng pixel CSS, không được sao chép nguyên xi tọa độ. Điều khiển theo tọa độ nên ưu tiên kết hợp `offset` của phần tử với viewport thực tế để đối chiếu.

`automation_generate_script` tạo bản nháp script từ các thao tác đã ghi lại, schema của nó chỉ có các tham số tùy chọn `includeFailed`, `clearHistory`, không được tự bịa tham số đầu vào `project`. Sau khi tạo cần kiểm tra import, assertion, timeout, đường dẫn và tác dụng phụ; chạm theo tọa độ không đảm bảo tạo ra được thao tác nhấp phần tử có thể thực thi. Khi thực sự cần chạy script, tái sử dụng `miniprogram-automator` của dự án hoặc thêm dev dependency cần thiết theo trình quản lý gói hiện tại, không chạy `npm install` vô điều kiện; khi chạy có thể truyền đường dẫn dự án cho script, mặc định sẽ dùng đường dẫn tại thời điểm ghi lại.

## Thao tác tọa độ Mini Game

Chụp ảnh màn hình trước để xác định mục tiêu, sau khi thao tác lại chụp ảnh màn hình kiểm tra kết quả; `automation_game_action` hỗ trợ `tap`, `swipe`, `touchstart`, `touchmove`, `touchend`. Mặc định `coordinateSpace: canvas` sử dụng tọa độ logic của canvas. Khi lấy điểm từ ảnh chụp màn hình hãy chuyển sang `image`, kèm theo chiều rộng và chiều cao do **cùng một ảnh tham chiếu đó** trả về để công cụ tự quy đổi, không tự đoán tỷ lệ thu phóng.

```bash
wechatide -c '<clientName>' simulator_screenshot --project '/absolute/path/to/game'
wechatide -c '<clientName>' automation_game_action --project '/absolute/path/to/game' --action tap --x 240 --y 680 --coordinate-space image --image-width 750 --image-height 1334
```

Chiều rộng, chiều cao và tọa độ ví dụ chỉ dùng để minh họa tham số, trước khi thực thi bắt buộc phải thay bằng giá trị của ảnh chụp màn hình hiện tại. `swipe` dùng `startX` / `startY` / `endX` / `endY`, đơn vị của `duration` là mili-giây; Mini Game không có chờ theo selector, chỉ có thể sắp xếp thao tác và `wait` có giới hạn dựa theo điều kiện khung hình hiện tại. Khi chạm không có phản hồi, trước tiên đối chiếu không gian tọa độ và kích thước ảnh chụp màn hình, sau đó mới kiểm tra log, không nhấp lặp lại một cách mù quáng.

## Bằng chứng chẩn đoán tối thiểu

1. Ghi lại dự án thực tế, base library/môi trường chạy, trang hoặc canvas gặp sự cố, các bước tái hiện; đối với Mini Program dùng `automation_runtime_info` để đọc trang hiện tại.
2. Lấy trước các dòng console / network liên quan và ảnh chụp màn hình cần thiết để định vị vấn đề biên dịch, API, runtime hoặc selector tự động hóa. Log có thể chứa Token, request body và thông tin người dùng, ưu tiên lọc và khử nhạy cảm cục bộ trước khi truyền cho mô hình, tránh xuất nguyên đoạn.
3. Chỉ thực hiện hành động khôi phục dựa trên bằng chứng, quay lại bước ban đầu để tái hiện và xác minh; ghi lại kết quả cùng bằng chứng còn thiếu. Xác minh trên trình giả lập không thay thế cho xác minh trên điện thoại thật.

```bash
wechatide -c '<clientName>' get_simulator_console --project '/absolute/path/to/project' --command 'grep -i error'
wechatide -c '<clientName>' get_simulator_network --project '/absolute/path/to/project' --command 'grep -i fail'
```

`command` của công cụ log bắt buộc phải là biểu thức grep không kèm tên tệp, không được truyền `all`. Trả về chuỗi rỗng chỉ có nghĩa là không có dòng nào khớp. Khi thực sự cần mở rộng phạm vi có thể dùng `grep -n .`, nhưng vẫn phải kiểm soát không để dữ liệu nhạy cảm lọt vào ngữ cảnh. Không ghép nối biểu thức shell có nguồn gốc không đáng tin cậy.

`simulator_screenshot` mặc định tối ưu thành ảnh JPEG có cạnh dài 1280; khi cần đối chiếu chính xác từng pixel có thể yêu cầu `optimize: false` để lấy ảnh PNG gốc. Xem ảnh thực tế trước rồi mới đánh giá bố cục, bản thân đường dẫn ảnh chụp màn hình không phải là nghiệm thu trực quan. Chụp ảnh màn hình có thể tạo tệp tạm cục bộ; khi cần lưu bằng chứng lâu dài hãy chọn tường minh vị trí đầu ra.

## Nhận diện tác dụng phụ theo hành động

| Công cụ hoặc hành động | Đánh giá trước khi thực thi và xử lý sau khi thực thi |
| --- | --- |
| `getData` của trang, truy vấn văn bản/kiểu phần tử | Thường là chỉ đọc, nhưng cần giới hạn trường được đọc, không thu thập hàng loạt dữ liệu không liên quan như danh tính, phiên đăng nhập |
| `setData`, `callMethod`, nhấp/nhập liệu | Sẽ làm thay đổi trạng thái hoặc kích hoạt request nghiệp vụ; `patch` của `setData` là chuỗi JSON, không thể coi là xác minh tương tác thực tế |
| `automation_evaluate` | `fnSource` là mã nguồn hàm sẽ được thực thi, không phải truy vấn thuần túy; đọc mã trước, đánh giá theo tác động thực tế lên mạng, dữ liệu và tệp; không thực thi mã nguồn không đáng tin cậy |
| `automation_wx_api` | Hiệu ứng của `call` phụ thuộc vào API; `mock` làm thay đổi hành vi, sau khi kiểm thử hãy thực thi `restore` cho cùng `method` đó; ghi lại những kết quả nào đến từ mock |
| `automation_testaccount` | `getTicket` sẽ trả về ticket đăng nhập nhạy cảm; không được lấy tùy tiện để chẩn đoán. `setTicket` / `refreshTicket` thay đổi ngữ cảnh đăng nhập, xử lý theo [Quy ước thông tin xác thực](environment.md) |
| `debug_clear_cache` | Bắt buộc truyền `action` cụ thể; dọn dẹp tối thiểu theo nguyên nhân và lưu bằng chứng trước; `clearAuth` / `clearSession` / `cleanStorageCache` sẽ ảnh hưởng đến danh tính hoặc dữ liệu cục bộ, không mặc định dùng `cleanAll` |
| `remote` / `close` của viewport, thoát IDE | Sẽ bật gỡ lỗi trên thiết bị thật hoặc đóng công cụ, không xen vào các bước chụp ảnh/đọc thông thường |

Tài khoản kiểm thử, request giả lập và backend thật cần được đánh dấu rõ ràng; mọi thao tác nhấp hoặc lời gọi API có khả năng gửi đơn hàng, gửi tin nhắn, sửa dữ liệu đám mây vẫn phải tuân thủ phạm vi ủy quyền của người dùng. Khi xuất hiện hộp thoại xác nhận của nền tảng hoặc tác vụ chưa hoàn tất, giữ nguyên `taskId` ban đầu theo [Xử lý bất đồng bộ dùng chung](index.md); không vượt qua bước xác nhận bằng cách chuyển sang dùng script, nhấp lặp lại hoặc gửi lại công cụ.
