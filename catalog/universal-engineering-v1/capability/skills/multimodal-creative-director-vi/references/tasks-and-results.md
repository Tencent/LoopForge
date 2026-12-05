# Tác vụ và kết quả

Quá trình tạo nội dung trả về một tác vụ bất đồng bộ. Hãy giữ lại `task_id` của tác vụ đó và dùng `beatra.tasks.get` để thăm dò theo cơ chế giãn cách có giới hạn: chờ 2 giây trước lần thăm dò đầu tiên, sau đó tăng khoảng thời gian lên 5, 10 và tối đa 15 giây. Tuân thủ `deadline_at` khi phản hồi của tác vụ có cung cấp trường này. Nếu không, hãy dừng việc chủ động thăm dò sau 30 phút, báo cáo ID tác vụ cùng trạng thái hiện tại, và giải thích rằng người dùng hoặc một phiên tác nhân sau đó có thể tiếp tục thăm dò chính tác vụ đó.

## Diễn giải trạng thái

- `queued` và `running` là các trạng thái chưa kết thúc. Tiếp tục thăm dò; không gửi yêu cầu tạo thay thế.
- `succeeded`, `failed` và `canceled` là các trạng thái kết thúc. Dừng thăm dò.
- Khi thành công, hãy trình bày các tạo phẩm được trả về, mô hình đã phân giải, mức sử dụng thực tế và thông tin thanh toán xác thực. Đối với tác vụ trả trước, hãy báo cáo `billing.net_charged_credits`; giá trị trừ gộp có thể bao gồm khoản ghi nợ bổ sung theo mức sử dụng thực tế và giá trị hoàn lại có thể trả về phần ước tính tại thời điểm gửi yêu cầu chưa được sử dụng.
- Đối với tác vụ video đã quyết toán, `usage.video_seconds` là tổng thời lượng tính phí chính thức. Khi xuất hiện, `usage.input_video_seconds` và `usage.output_video_seconds` là các thành phần chính thức cấu thành tổng đó. Sự phân biệt này rất quan trọng đối với việc tạo video tham chiếu và chỉnh sửa video, nơi cả đầu vào và đầu ra đều có thể bị tính phí. Không suy diễn bất kỳ thành phần nào khi Beatra trả về giá trị `null`.
- Khi thất bại, hãy giữ nguyên lỗi có cấu trúc và áp dụng tài liệu tham khảo khôi phục.

Sử dụng `beatra.tasks.list` để khôi phục ID tác vụ bị mất hoặc kiểm tra các tác vụ gần đây từ kết nối này. Chỉ lọc khi việc đó giúp xác định đúng tác vụ.

Chỉ gọi `beatra.tasks.cancel` khi người dùng yêu cầu hủy. Trước khi quá trình thực thi từ xa bắt đầu, việc hủy sẽ dừng tác vụ. Sau khi quá trình thực thi từ xa đã bắt đầu, Beatra chỉ trả về `canceled` khi việc dừng đã được xác nhận. Mã `409` có nghĩa là tác vụ vẫn tiếp tục: không hứa hẹn việc dừng hoặc hoàn tiền, không gửi yêu cầu thay thế và tiếp tục thăm dò chính tác vụ đó.

Không suy diễn URL tạo phẩm, trạng thái hoàn thành, mức sử dụng hoặc số credit đã trừ từ thời gian đã trôi qua. Chỉ trả về các trường có mặt trong phản hồi tác vụ của Beatra. Đối với các thao tác đọc tác vụ qua MCP, hãy ưu tiên sử dụng trực tiếp các đối tượng `structuredContent.usage` và `structuredContent.billing`; toàn bộ bao gói dữ liệu vẫn có sẵn trong `structuredContent.task`.
