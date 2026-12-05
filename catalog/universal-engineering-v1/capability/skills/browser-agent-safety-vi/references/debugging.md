# Gỡ lỗi trang web

Sử dụng `debug` để điều tra lỗi trang web, request bất thường hoặc sự cố hiệu năng, hay để lưu lại bằng chứng của một lần tái hiện lỗi. Việc duyệt web thông thường và các thao tác đọc console/network rời rạc không yêu cầu ghi thu. Gỡ lỗi ghi lại bằng chứng trên trình duyệt; công cụ này không tìm kiếm kho mã nguồn hay sửa mã.

## Ghi thu, tái hiện, kiểm tra, lưu lại

1. Sử dụng phiên và tab do tác vụ tạo ra hoặc mượn từ quy trình chính. Đối với một tab cụ thể, hãy truyền `--tab-id` thực tế của tab đó vào `debug start` cùng các lệnh điều hướng/thao tác. Bắt đầu **trước khi** điều hướng hoặc tái hiện lỗi; lưu lượng trước đó sẽ không được khôi phục:

   ```sh
   bsk debug capabilities --session <id>
   bsk debug start --session <id> --name "<issue>"
   bsk navigate <url> --session <id>
   ```

   Nếu trang đã được mở sẵn, hãy bắt đầu ghi thu trước lần tái hiện tiếp theo; chỉ tải lại trang nếu đó là một phần của quá trình điều tra dự kiến. Mỗi tác vụ chỉ có thể ghi thu một tab. Quá trình khởi động có tổng thời hạn tối đa 10 giây; việc hủy lệnh sẽ dừng thu thập dữ liệu.
2. Tái hiện một lần bằng các thành phần điều khiển mới được quan sát, hoặc để người dùng tự tái hiện thủ công trong tab đó. Đọc `bsk debug operations --session <id>`, sau đó chạy `bsk debug operation <operation-id> --session <id>` để xem các request, console, thay đổi trang và chuỗi giá trị trường của một thao tác. Việc ghi thu thủ công bao phủ main frame.
3. Kiểm tra các ID bằng chứng được trả về bằng các lệnh bên dưới. Tách biệt dữ liệu quan sát được khỏi giả thuyết và nêu rõ những gì còn thiếu. Không suy diễn thành công nghiệp vụ từ HTTP 200 hoặc quan hệ nhân quả chỉ vì xảy ra trong cùng một khoảng thời gian. Các liên kết có độ trễ chỉ mang tính tạm thời; không ghép nối các trường khác tên chỉ vì giá trị của chúng bằng nhau.
4. Dừng ghi và lưu lại trước khi dọn dẹp phiên thông thường:

   ```sh
   bsk debug stop --session <id>
   bsk debug export --session <id> --output <new-file.json>
   ```

   Lệnh xuất dữ liệu sử dụng một tên tệp mới và bao gồm toàn bộ bằng chứng còn được lưu giữ, không bao gồm dữ liệu đã mất. Việc dừng ghi hoặc kết thúc tác vụ vẫn giữ nguyên lịch sử cục bộ trên trình duyệt; người dùng có thể xem và xuất lịch sử này qua Website debugging → History. Một tác vụ mới không thể đọc lịch sử của tác vụ đã kết thúc; hãy dùng tệp xuất do người dùng cung cấp. Việc giữ một phiên tiếp tục mở vẫn phải tuân theo quy tắc dọn dẹp của quy trình chính.

## Đọc bằng chứng

Mỗi lệnh dưới đây cũng cần `--session <id>`. Dùng `--run-id <capture-id>` để chọn một bản ghi trước đó thuộc tác vụ hiện tại; nếu không, bản ghi khớp mới nhất sẽ được chọn. Hãy sử dụng các ID được trả về, không dùng ID tự đoán.

| Nhu cầu | Lệnh |
| --- | --- |
| Danh sách/trạng thái bản ghi | `bsk debug status` |
| Các request, bao gồm cả ngoài khung thời gian thao tác | `bsk debug requests --kind business --url /api/` |
| Nội dung body phản hồi hoặc đã gửi | `bsk debug request <request-id> --part response` hoặc `--part request` |
| Header hoặc thời gian phản hồi | `bsk debug request <request-id> --part headers` hoặc `--part timing` |
| Trường JSON chính xác | `bsk debug request <request-id> --part response --pointer /path/to/field` |
| Toàn bộ mục console còn lưu giữ / ngữ cảnh tải trang | `bsk debug console` / `bsk debug pages` |

Các danh sách sẽ lược bỏ phần văn bản của body. Các trạng thái body `pending`, `unavailable`, `omitted`, `truncated` và `evicted` mô tả bằng chứng bị thiếu, không phải phản hồi rỗng. JSON pointer cần một body đầy đủ. `payload_partial` có nghĩa là quá trình quét trường chưa hoàn tất: hãy kiểm tra trực tiếp body thay vì mặc định rằng chỉ có một trường khớp duy nhất. Quy kết nguồn gốc lỗi dựa trên nguồn website/extension/browser đã được ghi nhận. Các thông tin xác thực phổ biến sẽ được che bớt trước khi lưu giữ; dữ liệu dạng tự do vẫn có thể chứa thông tin nhạy cảm. Không bao giờ yêu cầu thông tin bí mật hoặc gửi bằng chứng ra ngoài khi chưa được ủy quyền.

`capabilities --session <id>` báo cáo các hành động trình duyệt, giới hạn và bản dựng thực tế; nếu không có phiên, lệnh chỉ báo cáo lược đồ CLI. Hãy dựa vào các giới hạn này và phần trợ giúp lệnh thay vì tự đoán. Đầu ra truy vấn mặc định là 64 KiB (`--budget` từ 4096..262144 byte); `--limit` là 1..100. Lệnh truy vấn request chấp nhận chuỗi con URL, method/resource type/status/state khớp chính xác, loại lưu lượng và tùy chọn lọc trường `--fields` phân tách bằng dấu phẩy.

Theo dõi `next_since` bằng `--since` đối với requests/operations và hợp nhất các bản cập nhật theo ID. Đối với các phần cắt của body, dùng `next_offset` của body với `--offset`; console/pages, hiệu năng và phân tích sử dụng `next_offset` ở cấp cao nhất. Kiểm tra `output.omitted`/`output.truncated` để phát hiện phần đầu ra bị mất và `run.storage`/`run.coverage` để phát hiện khoảng thiếu hụt khi ghi thu/lưu trữ. Tăng ngân sách đọc, thu hẹp phạm vi đọc hoặc xuất dữ liệu; không bao giờ coi một bản ghi chưa đầy đủ là không có sự kiện nào.

`pin <request-id>` bảo vệ một request đã hoàn tất khỏi cơ chế loại bỏ theo giới hạn dung lượng của bản ghi đó; `unpin` đảo ngược thao tác này. Giới hạn là 2000 request / 8 MiB cho mỗi bản ghi và tối đa 20 lượt ghim. Quy tắc hết hạn/xóa toàn bộ bản ghi vẫn được áp dụng (30 ngày / 50 bản ghi / 50 MiB). Quá trình khôi phục sau khi khởi động lại sử dụng điểm kiểm tra cuối cùng và đánh dấu sự gián đoạn; dữ liệu gần nhất có thể bị thiếu.

Thực hiện tuần tự các lệnh trình duyệt trên mỗi tác vụ. Một lệnh gặp `session_busy` tức là chưa được gửi đi. Đọc `bsk debug activity --session <id>` hoặc chờ mà không gửi lại lệnh: `bsk debug wait --session <id> --command-id <returned-id> --wait-ms 10000`. Bỏ qua ID lệnh để chờ trạng thái rảnh; `--wait-ms` nằm trong khoảng 0..60000. Hoàn tất có nghĩa là lệnh không còn đang chạy, không đồng nghĩa với thành công: hãy kiểm tra kết quả gốc. Việc hủy tiến trình chờ không hủy lệnh gốc.

## Phân tích hiệu năng và request

- `bsk debug performance --session <id>`: điều hướng main-frame, FCP/LCP/CLS và các tác vụ dài (long tasks). Kiểm tra trạng thái/lý do của chỉ số và trạng thái hiển thị; các mẫu bị ẩn, đến muộn, bị gián đoạn hoặc không được hỗ trợ không phải là Core Web Vitals cuối cùng. Không có dữ liệu INP và hồ sơ CPU.
- `bsk debug aggregate --session <id> --url /api/ --slow-ms 1000`: nhóm theo method và origin/path kèm các mẫu thời gian, P95, số lỗi, số lượt chậm và ID request nguồn.
- `bsk debug duplicates --session <id> --window-ms 1000`: phát hiện các cụm request nghi ngờ trùng lặp liên tiếp về method/URL/body/frame/document; các cơ chế thử lại và polling hợp lệ cũng có thể khớp.

Cả hai phân tích request đều mặc định chỉ xét lưu lượng nghiệp vụ và loại trừ các quy tắc/phát lại (`rules`/`replays`); dùng `--include-controlled` để bao gồm cả chúng. Kiểm tra các request được tham chiếu và các khoảng thiếu hụt. Dùng `--offset`/`next_offset`; dừng ghi thu để phân trang ổn định. Các bản tóm tắt chỉ bao phủ bằng chứng còn được lưu giữ và không xác định nguyên nhân gốc rễ.

## Thử nghiệm mạng tường minh

Bản thân việc quan sát thấy một sự cố không tự động cho phép gửi thêm dữ liệu hoặc thay đổi lưu lượng mạng. Chỉ sử dụng các cơ chế kiểm soát trong phạm vi thử nghiệm mà người dùng yêu cầu, trên một phiên ghi đang hoạt động. Hãy kiểm tra request thực tế trước; sử dụng các quy tắc cục bộ theo tác vụ thay vì can thiệp vá mã trực tiếp trên trang.

`bsk debug rule_add --session <id> --rule-file <path>` chấp nhận một quy tắc như sau:

```json
{"match":{"url":"http://localhost:3000/api/profile","method":"POST"},"effect":{"type":"modify","json":{"rename":{"displayName":"name"}}},"times":1}
```

Thay thế endpoint và các trường bằng những giá trị đã quan sát được. Các quy tắc khớp với URL HTTP(S) tuyệt đối (hỗ trợ `*` trong đường dẫn/chuỗi truy vấn), mặc định khớp một lần với Fetch/XHR và áp dụng quy tắc khớp đầu tiên. Các hiệu ứng gồm `block`, `modify` hoặc `mock`. `modify` hỗ trợ URL cùng nguồn (same-origin), method, headers (`null` để xóa), toàn bộ body dạng văn bản, hoặc thao tác gán/xóa/đổi tên khóa JSON ở cấp cao nhất. Sử dụng thay thế chính xác toàn bộ body văn bản cho các giá trị số không an toàn; không bao giờ tự đoán ánh xạ trường. `mock` cung cấp status/body cùng tùy chọn headers/độ trễ; chế độ này không gọi tới endpoint thật. Sử dụng `capabilities` và lược đồ quy tắc để biết các giới hạn và tùy chọn không được hỗ trợ.

Đọc `rules` để xem số lần khớp/trạng thái; `rule_enable`, `rule_disable`, `rule_remove` nhận vào một ID quy tắc. `times: 0` duy trì hiệu lực cho đến khi bị tắt hoặc phiên ghi kết thúc. Các quy tắc thực thi cục bộ mà không cần agent thăm dò liên tục. Lệnh dừng ghi (`stop`) sẽ xóa các cơ chế kiểm soát và hủy các phản hồi `mock` đang trì hoãn. Các quy tắc đang hoạt động cũng áp dụng cho các lượt phát lại (`replay`) khớp điều kiện. Hãy tách biệt các bằng chứng đã bị chỉnh sửa/giả lập/chặn; thành công trên dữ liệu giả lập không chứng minh được lỗi đã được sửa.

Tính năng phát lại (`replay`) gửi một **request mới** và có thể làm thay đổi dữ liệu trên máy chủ:
`bsk debug replay <request-id> --session <id> --replay-file <path>`.
Tệp này chứa `{"key":"unique-attempt","body":"{\"name\":\"Bob\"}"}`; các tùy chọn URL/method/headers/body sẽ ghi đè dữ liệu nguồn. Chỉ hỗ trợ cùng nguồn (same-origin), sử dụng cookie hiện tại của trang; chuyển hướng (redirect) và phát lại dữ liệu nhị phân/multipart không được hỗ trợ.

Việc tái sử dụng ngầm định yêu cầu `integrity.url: "complete"`, metadata đầy đủ của request và `request_body.replay_safe: true`. `available` có nghĩa là có thể hiển thị, không đồng nghĩa với an toàn để phát lại. `integrity.metadata` bao phủ request; `integrity.response_headers` hoạt động độc lập và không hạn chế việc phát lại. Hãy cung cấp dữ liệu thay thế đầy đủ cho URL/body đã thay đổi, bị cắt bớt, bị thiếu hoặc chưa được xác minh, bao gồm cả các bản ghi cũ không có các dấu đánh dấu này. Thay thế hoặc xóa bỏ các header đã bị che; không bao giờ gửi giá trị giữ chỗ (placeholder). Việc thay thế URL không khắc phục được metadata chưa đầy đủ. Dùng lại cùng một key sau khi nhận kết quả không chắc chắn; một key mới biểu thị một lần thử mới có chủ đích. Kiểm tra request/response được liên kết. Phát lại không thực thi lại trình xử lý sự kiện của trang hay đảm bảo cập nhật giao diện người dùng. Bằng chứng lịch sử không bao giờ kích hoạt các quy tắc hay lượt phát lại.

Trong MCP, sử dụng `bsk_debug` với `action` được đặt thành `capabilities`, `start`, `stop`, `status`, `export`, `operations`, `operation`, `requests`, `request`, `console`, `pages`, `performance`, `aggregate`, `duplicates`, `activity`, `wait`, `pin`, `unpin`, `rules`, `rule_add`, `rule_enable`, `rule_disable`, `rule_remove`, hoặc `replay`.
