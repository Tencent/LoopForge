## Các bước của con người và khôi phục

Khi chế độ trợ giúp được bật, hãy yêu cầu trợ giúp đối với đăng nhập, CAPTCHA, OTP, xác nhận thanh toán, xác nhận đồng ý, hoặc sau hai lần thử mà không có tiến triển:

```sh
bsk request-help --session <id> --prompt "Please complete sign-in" --target @e3
```

Sử dụng prompt chính xác và các mục tiêu mới nhất; bỏ qua `--target` khi không có phần tử điều khiển nào phù hợp.
Chỉ sử dụng tiêu chí hoàn tất cho một tín hiệu thành công rõ ràng, ổn định. `all` và `any`
hỗ trợ tổng cộng tối đa tám điều kiện. Đối với tiêu chí hoàn tất theo URL, `url_matches`
chấp nhận biểu thức chính quy tương thích RE2 có độ dài tối đa 128 ký tự. Một mẫu sau khi biên dịch
có thể chứa tối đa 4096 chỉ thị, và tất cả các điều kiện regex URL cộng lại
tối đa 8192 chỉ thị, tính cả các mẫu lặp lại mỗi lần xuất hiện. Các mẫu không hợp lệ hoặc vượt quá giới hạn
sẽ trả về `invalid_params` trước khi quá trình trợ giúp bắt đầu. Các điều kiện URL không tự động hoàn tất trên các URL
dài hơn 8192 ký tự;
người dùng vẫn có thể hoàn tất yêu cầu trợ giúp theo cách thủ công. Các giá trị
`url_matches` rỗng, null hoặc bị lược bỏ sẽ không áp đặt điều kiện regex URL nào.

RE2 từ chối các mẫu JavaScript như `\u0061`, `a{1001}`, `[^]`, lookahead,
lookbehind và backreferences. Một số mẫu được chấp nhận lại có ý nghĩa khác: `\a`
là một ký tự điều khiển trong RE2 thay vì `a`, và `\s` của RE2 không bao gồm
khoảng trắng Unicode. Hãy viết lại các mẫu theo cú pháp RE2; sử dụng `url_contains` khi một
chuỗi con là đủ.

| Kết quả | Bước tiếp theo |
| --- | --- |
| Trợ giúp `continued` / `completed` | Quan sát lại, sau đó tiếp tục với các ref mới. |
| Trợ giúp `cancelled` / `timed_out` | Tôn trọng sự từ chối hoặc yếu tố chặn; không lặp lại yêu cầu. |
| Trợ giúp `disabled` | Không có hành động nào của con người được xác nhận. Quan sát lại và tuân theo các quy tắc khi tắt trợ giúp bên dưới. |
| Ref cũ hoặc lỗi mục tiêu | Kiểm tra mục tiêu trực tiếp và chọn hành động phù hợp. Một mục tiêu bị thiếu, bị ẩn hoặc bị che khuất không phải là bằng chứng cho thấy con người đã tiếp quản. |
| `precondition_failed` | So sánh `target`, `field`, `expected` và `actual`, sau đó xem xét lại quyết định. Một ngữ cảnh mới không làm cho giá trị kỳ vọng trở thành đúng. |
| Quyền điều khiển bị thu hồi | Chờ trong khi người dùng đang thao tác, sau đó đồng bộ và đối chiếu các bước đã hoàn tất. |
| Không xác định được tab/phiên | Liệt kê các tab/phiên hiện tại; không bao giờ đoán ID hoặc sử dụng phiên của tác vụ khác. |
| Hết thời gian chờ hoặc hiệu ứng không xác định | Kiểm tra trạng thái hiện tại trước khi thử lại; hành động có thể đã diễn ra rồi. |
| `fill_value_mismatch` | Đọc lại trường dữ liệu: định dạng có thể vẫn đáp ứng yêu cầu. Chỉ sửa phần sai khác còn lại; không điền lại một cách mù quáng hoặc bàn giao ngay lập tức. |
| Thao tác không được hỗ trợ | Sử dụng các khả năng hiện có; chỉ đề xuất cập nhật nếu tính năng còn thiếu là cần thiết. |
| `download_path_mismatch` | Trình duyệt đã hoàn tất quá trình tải xuống bên ngoài thư mục truyền tải của BrowserSkill, vì vậy `bsk download` đã không tạo ra `--out`. Tệp của trình duyệt được giữ nguyên tại chỗ; hãy tìm nó trong danh sách Downloads và quyết định nên sử dụng hay xóa bỏ trước khi thử lại. Một trình quản lý tải xuống như Chrono có thể đã ghi đè đề xuất tên tệp; khi có công cụ như vậy, hãy tắt hoặc tạm dừng tính năng đổi tên hoặc chiếm quyền tải xuống của nó. Trình duyệt cũng có thể đã từ chối tên tệp được đề xuất hoặc sử dụng một vị trí lưu khác; hãy kiểm tra cả hai trước khi thử lại. Chỉ thử lại nếu vẫn cần `--out`. |

Nếu cả hai tiện ích mở rộng cùng đề xuất một tên, việc cập nhật hoặc cài đặt lại BrowserSkill sau
tiện ích mở rộng kia có thể giúp đề xuất thư mục của BrowserSkill được ưu tiên. Điều này làm thay đổi
tiện ích mở rộng nào thắng trong xung đột; một bản cập nhật sau đó cho tiện ích mở rộng kia có thể
đảo ngược kết quả này.

Chỉ riêng việc điều hướng (bao gồm cả kết quả trợ giúp đã ngừng hỗ trợ `navigated`) không phải là hoàn tất.
Đối với các lỗi khác, hãy làm theo gợi ý được trả về và kiểm tra trạng thái hiện tại.

**Khi tắt trợ giúp:** không yêu cầu trợ giúp hoặc bật lại tính năng này. Sử dụng trạng thái đăng nhập hiện có,
các dữ liệu đầu vào được ủy quyền và các giải pháp thay thế khả thi; việc tắt trợ giúp không cấp thêm quyền và
không loại bỏ yêu cầu xác nhận mượn tab hay các hạn chế theo host. Khi được ủy quyền, một
mô hình có khả năng thị giác có thể thử xử lý xác minh đồ họa. Việc quét mã QR chỉ có trên điện thoại,
xác minh khuôn mặt, thiếu mã SMS hoặc các tác vụ chỉ có hình ảnh đối với mô hình chỉ xử lý văn bản
vẫn có thể bị chặn. Chỉ báo cáo một yếu tố chặn cụ thể khi thiếu dữ liệu đầu vào/khả năng xử lý hoặc
khi các phương án khả thi đã cạn kiệt; tiếp tục các công việc độc lập khác. Không lặp lại
các lỗi giống hệt nhau, không lặp lại các thao tác có hiệu ứng không xác định hoặc chuyển đổi backend để vượt qua giới hạn.
Khi gặp lỗi không thể khôi phục, hãy báo cáo yếu tố chặn và dừng phiên đang sở hữu.

Đối với observation_changed khi đang thu thập dữ liệu trên một trang đang thay đổi, hãy sử dụng luồng
đọc/trích xuất cố định (`bsk_inspect` action=read/extract trong MCP). Không gửi lại
lệnh evaluate tùy ý trong một vòng lặp đồng bộ. Khi vẫn cần chạy script, hãy nêu rõ những gì nó
phụ thuộc vào (`--expect`, hoặc `--depends-on` theo chính sách nghiêm ngặt) để chỉ kiểm tra phần đó;
`evaluate --unverified` là phương án cuối cùng khi không thể nêu rõ điều đó
([scripts](cooperation.md#scripts)). Một sự từ chối chỉ được xác định là không có hiệu ứng
khi effect_state=none; các kết quả không xác định vẫn đòi hỏi phải kiểm tra ở mức ứng dụng.

Trong MCP, hãy xử lý các luồng tương tác con người/hộp thoại/điều khiển thông qua `bsk_assist` (`request_help`, `dialog_status`, `dialog_accept`, `dialog_dismiss`, `emulate`, `operation_await`, `operation_cancel`), mượn hoặc trả lại tab của người dùng thông qua `bsk_tabs` (`borrow`, `return`), và giải quyết các hiệu ứng WAL chưa chắc chắn thông qua `bsk_ledger` (`status`, `resolve`).
