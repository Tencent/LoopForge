# Thanh toán, lỗi và khôi phục

Mọi công cụ tạo nội dung đều tiêu tốn tín dụng Beatra và tạo ra một tác vụ bất đồng bộ.
Hãy sử dụng một định danh yêu cầu logic duy nhất xuyên suốt quá trình truyền tải không ổn định để việc khôi phục không vô tình tạo hoặc tính phí cho tác vụ trùng lặp.

## Gửi yêu cầu có tính phí

1. Tập hợp các tham số tạo nội dung cuối cùng.
2. Tạo một `client_request_id` dạng mờ (opaque).
3. Gửi chính xác một lần.
4. Lưu trữ cả `client_request_id` lẫn `task_id` được trả về.
5. Thăm dò trạng thái bằng `beatra.tasks.get`; không gửi lại khi tác vụ đang xếp hàng hoặc đang chạy.

Số tiền trả trước được chấp nhận cùng yêu cầu có thể là mức ước tính. Một tác vụ thành công sẽ được quyết toán dựa trên mức sử dụng thực tế được đo lường chính thức. Hãy đọc các trường ở trạng thái kết thúc `usage` và `billing`, đồng thời báo cáo số tín dụng ròng theo `billing.net_charged_credits`. Không cam kết rằng mức ước tính ban đầu là khoản phí cuối cùng.

## Chạy theo lô

Khi một yêu cầu trở thành nhiều lệnh gọi trả phí (một danh sách các mục, một vòng lặp hoặc một tập lệnh):

1. Trước lệnh gọi trả phí đầu tiên, hãy định giá toàn bộ lô dựa trên bảng giá trực tiếp (`beatra.models.list`, hoặc `beatra.social.tools.get` cho dữ liệu mạng xã hội) và thông báo cho người dùng tổng chi phí ước tính.
2. Để lỗi `insufficient_balance` đầu tiên dừng toàn bộ lô. Không tiếp tục sang mục tiếp theo; báo cáo những mục nào đã hoàn thành và những mục nào chưa.
3. Chỉ tiếp tục các mục chưa hoàn thành, và chỉ thực hiện sau khi người dùng xác nhận đã nạp thêm tiền. Một mục bị từ chối vẫn giữ nguyên `client_request_id` và các tham số của nó.

## Khôi phục khi phản hồi không chắc chắn

- Nếu không nhận được phản hồi, hãy thử lại y hệt với cùng `client_request_id` và các tham số tạo nội dung hoàn toàn giống nhau.
- Nếu bất kỳ prompt, tạo phẩm đầu vào, mô hình, thiết lập đầu ra hoặc tham số tạo nội dung nào khác thay đổi, hãy coi đó là công việc mới và sử dụng một `client_request_id` mới.
- Nếu bị mất ID tác vụ, hãy dùng `beatra.tasks.list` trước khi cân nhắc thử lại.
- Nếu quá trình thực thi từ xa thất bại, hãy báo cáo lỗi kết thúc. Chỉ bắt đầu công việc đã thay đổi hoặc được yêu cầu mới với một ID yêu cầu mới.

## Xử lý lỗi có cấu trúc

- Lỗi xác thực HTTP 401: không tự động phát lại lệnh gọi trả phí. Chạy `python3 scripts/authorize.py` và làm theo đầu ra của lệnh cho đến khi in ra `Beatra is ready`, sau đó khôi phục bằng định danh yêu cầu ban đầu và các tham số không đổi.
- Hết thời gian chờ (timeout), lỗi DNS/TLS, HTTP 429, HTTP 5xx hoặc lỗi truyền tải khác: giữ nguyên thông tin xác thực. Nếu không chắc chắn lệnh gọi trả phí đã được gửi đến nơi hay chưa, chỉ thử lại với cùng `client_request_id` và các tham số hoàn toàn giống nhau sau khi kết nối được khôi phục.
- Thiếu phạm vi quyền: giải thích rằng kết nối đang hoạt động thiếu quyền truy cập bắt buộc; chỉ chạy `python3 scripts/authorize.py --force` sau khi người dùng chọn rõ ràng việc kết nối lại toàn bộ ủy quyền Beatra. Không bao giờ yêu cầu cấp quyền riêng cho từng loại phương tiện.
- Không đủ số dư (mã lỗi `insufficient_balance`): chuyển tiếp thông báo trả về cho người dùng — thông báo đó đã chứa đầy đủ các thông tin quan trọng: chưa có khoản phí nào bị trừ, liên kết nạp tiền, tín dụng có hiệu lực ngay lập tức và cùng một yêu cầu có thể được thử lại nguyên trạng. Dịch sang ngôn ngữ của người dùng nhưng giữ nguyên chính xác URL như được trả về. Dừng toàn bộ công việc trả phí còn lại, bao gồm phần còn lại của một lô, và không thử lại cho đến khi người dùng xác nhận đã nạp thêm tiền. Một tác vụ thành công cũng có thể để lại số dư âm khi mức sử dụng thực tế được đo lường vượt quá mức ước tính; đầu ra vẫn hợp lệ, nhưng công việc tính phí mới phải chờ nạp thêm tiền.
- Sau lần từ chối đó, `scripts/mcp_client.py` sẽ tạm giữ các lệnh gọi tiếp theo tới cùng công cụ trên máy tính này: nó trả lời các lệnh đó bằng cùng thông báo và không gửi gì đi (`details.local_hold`). Trường `details.agent_note` của nó nêu tên bước kiểm tra số dư giúp gỡ bỏ trạng thái tạm giữ ngay khi người dùng xác nhận đã nạp thêm tiền. Nếu thay vào đó người dùng chọn một yêu cầu rẻ hơn, hãy chạy lệnh gọi rẻ hơn đó một lần với `--recheck-balance`. Không bao giờ đặt `--recheck-balance` trong vòng lặp hoặc tập lệnh.
- Một số thông báo từ chối cũng nêu ra một hướng đi khác (`details.recovery.alternative`; thông báo sẽ diễn đạt điều này bằng lời). Hãy chuyển tiếp đúng theo lời trong thông báo cùng với tùy chọn nạp tiền và không tự ý gọi lại. Việc chọn phương án này là công việc mới, không phải thử lại: gửi yêu cầu được mô tả một lần với một `client_request_id` mới; `charges_now_credits` là số tiền lần gửi đó tính phí. Khi giá trị này bằng 0, lựa chọn của người dùng chính là sự phê duyệt; nếu lớn hơn 0, hãy hiển thị thẻ có mức giá đó trước.
  Việc chọn phương án này sẽ thay thế yêu cầu bị từ chối: bỏ qua yêu cầu đó cùng `client_request_id` của nó, không bao giờ phát lại nó sau khi nạp tiền về sau, và tiếp tục từ kết quả của yêu cầu mới.
  Khi kết quả của nó cần chờ người dùng (ví dụ một giọng nói có trạng thái `pending_activation` cùng giá kích hoạt của nó), hãy trình bày kết quả và mức giá đó, và chỉ tiếp tục sau khi người dùng đồng ý. Quy tắc này áp dụng ngay cả khi dòng số dư trên thẻ sản xuất chỉ ghi là chờ nạp tiền. Máy khách đi kèm không tạm giữ công cụ sau một lần từ chối có mang `details.offer`, chẳng hạn như bản nghe thử giọng nói miễn phí.
- Xung đột tính lũy đẳng: định danh yêu cầu đã được tái sử dụng với các tham số khác nhau. Không thử lại. Giữ nguyên tác vụ ban đầu nếu nó tồn tại, hoặc chỉ sử dụng một `client_request_id` mới cho công việc đã thay đổi được người dùng phê duyệt.
- Giới hạn tốc độ hoặc số lượng đồng thời: tuân thủ thời gian trễ thử lại được trả về, sau đó thử lại với các tham số hoàn toàn giống nhau cùng định danh yêu cầu ban đầu. Không tạo tác vụ thay thế.
- Lỗi xác thực dữ liệu hoặc mô hình không tương thích: gọi `beatra.models.list` để xem các ràng buộc hiện tại, sửa các tham số không hợp lệ và sử dụng một `client_request_id` mới vì các đầu vào tạo nội dung đã thay đổi.
- Hết hạn tải lên, sai lệch MIME hoặc sai lệch độ dài byte: yêu cầu một quyền cấp mới và tải lại tệp không đổi. Không bao giờ tái sử dụng một quyền cấp đã tiêu thụ hoặc đã hết hạn.
- Lỗi thực thi từ xa: giữ nguyên mã lỗi Beatra và ID tác vụ; chỉ báo cáo phân loại lỗi và các trường thanh toán/hoàn tiền do Beatra trả về. Không suy diễn nguyên nhân khác hoặc hứa hẹn khoản hoàn tiền không được hiển thị.

Không bao giờ để lộ mã thông báo xác thực, toàn bộ prompt riêng tư hoặc nội dung đầu vào nhạy cảm khi giải thích cách khôi phục.
