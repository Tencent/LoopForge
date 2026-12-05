# Tab và hồ sơ

## Hồ sơ trình duyệt bắt buộc

Khi người dùng yêu cầu một hồ sơ trình duyệt cụ thể, hãy gắn tác vụ với instance extension của hồ sơ đó trước khi bắt đầu phiên, ngay cả khi chỉ có một trình duyệt đang kết nối. Tên hoặc thư mục hồ sơ Chrome không phải là BrowserSkill instance ID hay nhãn được gán tự động.

Sử dụng instance ID từ cửa sổ popup của BrowserSkill trong hồ sơ được yêu cầu. Người dùng có thể chọn **Copy profile instructions** tại đó và gửi lại chỉ dẫn thu được. Nếu chỉ có tên hoặc đường dẫn hồ sơ được cung cấp mà chưa biết ánh xạ tương ứng, hãy yêu cầu người dùng mở hồ sơ đó, kiểm tra Profile Path tại `chrome://version`, rồi sao chép chỉ dẫn hồ sơ. Không suy đoán ánh xạ từ việc chỉ có một trình duyệt đang kết nối (Connected browser) hay từ dòng lệnh tiến trình Chrome.

Chạy `bsk browsers --json` để kiểm tra xem instance được cung cấp đã kết nối chưa, sau đó truyền `--browser <instance-id>` vào mọi phiên mới cho tác vụ này. Một nhãn duy nhất đã được xác minh trước đó cũng dùng được. Nếu thiếu đích hoặc đích bị mơ hồ, hãy dừng lại và báo cáo; tuyệt đối không bỏ qua bộ chọn hay thay thế bằng một instance khác để khôi phục. Việc mở một hồ sơ Chrome khác không chuyển hướng phiên hiện có sang hồ sơ đó. Sau khi cài lại extension hoặc đặt lại bộ nhớ lưu trữ, phải lấy lại ánh xạ instance.

## Tác vụ ẩn danh

Khi cần cách ly đăng nhập tạm thời khỏi hoạt động duyệt web thông thường, hãy dùng `bsk session start --incognito --browser <instance-id> --json`. Extension phải được bật **Allow in incognito**; cả daemon và extension đều phải dùng protocol 2.0. Hãy báo cáo lỗi quyền hạn hoặc lỗi tương thích thay vì thử lại ở chế độ thông thường.

Phiên ẩn danh không thể mượn tab, và phiên thông thường không thể mượn tab ẩn danh. Hãy tạo tab trong cửa sổ tác vụ. Mọi cửa sổ ẩn danh trong cùng một hồ sơ đều dùng chung trạng thái đăng nhập với nhau; chúng tách biệt với các cửa sổ thông thường của hồ sơ đó. Dữ liệu trang web vẫn tồn tại cho đến khi mọi cửa sổ ẩn danh được đóng lại. Việc dừng phiên vẫn giữ lại tab của người dùng và các popup được bảo vệ, nên không đảm bảo xóa dữ liệu ngay lập tức.

## Mượn tab và cài đặt trình duyệt

Liệt kê trước khi mượn và trả lại tab ngay khi bước liên quan kết thúc:

```sh
bsk tab list --scope user --session <id>
bsk tab borrow <tab-id> --session <id>
bsk tab return <tab-id> --session <id>
```

Thao tác mượn sẽ chọn tab được mượn bên trong Agent Window, giữ nguyên mặc định cho các lệnh tiếp theo không truyền `--tab-id`. Thao tác này không tự động focus thêm vào cửa sổ. Với tab được tạo ở chế độ nền (`tab create --no-active`), hãy giữ lại `tab_id` trả về và truyền `--tab-id <tab-id>` cho các lệnh quan sát, điều hướng và nhập liệu. Các trang web đã tạo và đã mượn vẫn tiếp tục chạy trong khi đang được điều khiển ngay cả sau khi chúng chuyển sang chạy nền. Tab tạo mặc định bắt đầu tại `about:blank`. Ảnh chụp màn hình vùng nhìn thấy (viewport) và toàn trang của các tab đang được điều khiển đều hoạt động ở chế độ nền; chỉ cần truyền `--tab-id` mà không cần chọn tab đích hay focus cửa sổ. Ưu tiên quan sát ngữ nghĩa trước và chỉ chụp ảnh màn hình khi tác vụ cần nội dung hình ảnh. Ảnh chụp viewport không cấp `capture_id` của Canvas; hãy dùng luồng `--ref` hiện có cho các thao tác nhấp chuột trên Canvas gắn với ảnh chụp màn hình.

Tuyệt đối không tự bịa tab ID hoặc giữ tab của người dùng xuyên suốt các công việc không liên quan. Không lặp lại các yêu cầu mượn đang chờ xử lý, đã bị từ chối hoặc đã hết thời gian chờ. Với `borrow_outcome_unknown`, hãy kiểm tra trạng thái tab/phiên trước: có thể tab đã được chuyển đi rồi. Không lách kết quả thông qua một backend trình duyệt khác.

Khi lệnh mượn trả về `not_found`, hãy kiểm tra lỗi: phiên hoặc tab đích có thể không khả dụng. Nếu thiếu phiên, hãy xác minh session ID và instance trình duyệt; khôi phục phiên hoặc báo cáo rằng phiên không khả dụng trước khi tiếp tục. Nếu thiếu tab đích, hãy liệt kê lại các tab của người dùng. Khi tab đó không còn hiển thị nữa và tác vụ phụ thuộc vào trạng thái của nó, hãy yêu cầu người dùng khôi phục hoặc mở lại nó trong một cửa sổ người dùng của cùng hồ sơ thay vì âm thầm thay bằng một tab mới. Liệt kê lại các tab và xác định ID hiện tại trước khi mượn; hỏi người dùng nếu đích bị mơ hồ. Sau khi mượn, hãy xác minh đúng tài khoản kỳ vọng và trạng thái trang bắt buộc. Việc mở lại trang có thể không khôi phục được trạng thái chưa lưu.

`confirmation_ui_unavailable` có nghĩa là không thể hiển thị hộp thoại xác nhận. Một nguyên nhân có thể xảy ra là không có cửa sổ người dùng hợp lệ nào đang chọn một trang http(s) thông thường. Hãy yêu cầu người dùng chọn một trang như vậy, ngoại trừ các cửa hàng extension, trong một cửa sổ thông thường không phải Agent của cùng hồ sơ trình duyệt, sau đó thử lại một lần. Các tab tác vụ trong Agent Window không thể hiển thị hộp thoại nhắc này. Nếu vẫn thất bại, hãy dừng lại và báo cáo lỗi.

`tab borrow --timeout 120s` chỉ thay đổi thời gian chờ xác nhận (mặc định 60s); mọi luồng phiên và mượn tab đều yêu cầu các thành phần ngang hàng khớp protocol 2.0.

Các cài đặt Automation đã lưu của extension điều khiển độc lập việc xác nhận mượn tab và hỗ trợ từ con người; cả hai mặc định đều bật và áp dụng cho cả các phiên hiện có. Đọc trường `interaction` trong `session start --json` hoặc `session list --json` khi cần. Các tùy chọn đã lỗi thời như `--unattended`, `--no-confirm` và `BSK_REQUEST_HELP=off` không thể ghi đè các cài đặt này. Tuyệt đối không thay đổi bộ nhớ lưu trữ/cài đặt của trình duyệt để vượt qua chúng. Việc có sẵn tùy chọn nhờ con người hỗ trợ không đồng nghĩa với việc phải xin phép cho mọi hành động hay cấp thêm thẩm quyền. Hãy cập nhật đồng bộ CLI, daemon và extension cùng lúc để mọi thành phần đều dùng protocol 2.0.

Các thao tác đọc/tác động nội dung từ xa yêu cầu các tab do tác vụ tạo ra hoặc tab đã mượn. Các popup do trang web mở ra không tự động có quyền điều khiển; một tab chưa có chủ sở hữu bên trong Agent Window cần người dùng di chuyển nó sang cửa sổ người dùng trước khi mượn. Tải lên/tải xuống từ xa không được hỗ trợ; chụp ảnh màn hình hoạt động bình thường.

## Tác vụ song song và trạng thái đăng nhập dùng chung

Hướng dẫn này áp dụng cho `bsk` CLI và máy chủ `bsk mcp`; mỗi phạm vi lời gọi sở hữu khả năng hiển thị phiên tách biệt.

Các phiên thông thường được khởi chạy trong cùng một hồ sơ trình duyệt sẽ dùng chung một kho cookie (cookie jar) và một tập trạng thái trang web. Hai tác vụ thao tác trên cùng một trang đã đăng nhập — hoặc chuyển đổi tài khoản/tenant tại đó — có thể ghi đè trạng thái đăng nhập của nhau mà không phát sinh lỗi hay dấu vết rõ ràng nào. Hãy xem sự trùng lặp tên miền là tín hiệu để đánh giá rủi ro đó; bản thân nó không bắt buộc phải tuần tự hóa. Các thao tác đọc độc lập dưới cùng một tài khoản, hoặc các tác vụ vốn đã chạy trên các hồ sơ tách biệt, không cần ép chạy tuần tự.

Trước khi bắt đầu các tác vụ song song:

1. Chạy `bsk session list --json` và giữ lại các phiên có `browser_instance_id` khớp với trình duyệt bạn sẽ sử dụng.
2. Loại bỏ phiên của chính bạn, sau đó với mỗi phiên còn lại hãy chạy `bsk tab list --session <id> --scope agent --json` và thu thập các URL của tab.
3. So sánh các URL đó với tên miền đích dự kiến của từng tác vụ.

`tab list --scope all` không đủ cho mục đích này: lệnh này chỉ trả về các tab Agent của phiên đang yêu cầu cộng với các tab của người dùng, và ẩn các Agent Window của những phiên khác.

Kết quả không phát hiện trùng lặp chỉ là một quan sát có giới hạn, không phải sự đảm bảo về tính cô lập. Một tác vụ có thể vẫn đang ở `about:blank`, bắt đầu cùng lúc với một tác vụ khác, hoặc điều hướng sang nơi khác sau khi kiểm tra. Hãy kiểm tra lại khi đích đến thay đổi.

Khi các tác vụ chạy song song, mỗi tác vụ độc lập phải giữ session ID riêng và truyền cùng `--session <id>` đó cho mọi lệnh về sau. Không suy luận tính cô lập từ số lượng phiên đang hoạt động: N phiên đang hoạt động không có nghĩa là N tác vụ đang dùng N phiên khác nhau.

Việc thực thi tuần tự không khôi phục trạng thái đăng nhập trước đó, vì vậy mỗi tác vụ vẫn phải xác minh đúng tài khoản hoặc tenant kỳ vọng trên trang đích của mình. Khi cô lập bằng một hồ sơ riêng biệt, hãy tuân theo các bước xác minh ánh xạ hồ sơ-sang-instance và gắn kết tường minh ở trên, đồng thời giữ nguyên bất kỳ hồ sơ nào người dùng đã yêu cầu.
