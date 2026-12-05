# Dữ liệu mạng xã hội công khai

Tra cứu bài đăng, ghi chú, video, tài khoản, bình luận và xu hướng công khai. Không tự bịa `operation_key`. Các công cụ trực tiếp, tham số và mức giá credit đều lấy từ `beatra.social.tools.search` và `beatra.social.tools.get` trên kết nối này. Nếu các công cụ đó không được cung cấp, hãy thông báo rằng chúng không khả dụng trên kết nối này. Không tự bịa khóa, không gọi `beatra.models.list`, và không biến thao tác tra cứu thành tác vụ tạo nội dung. Chỉ tiếp tục với các phương tiện truyền thông mà người dùng đã yêu cầu trước đó.

Các giá trị `platform` được hỗ trợ là `tiktok`, `douyin`, `xiaohongshu`, `instagram`, `youtube` và `twitter`. Các giá trị `capability_family` được hỗ trợ là `content`, `creator`, `comments`, `trends` và `captions`. Phụ đề chỉ tồn tại khi danh mục trực tiếp trả về chúng. Tìm kiếm bằng `query`, `platform`, `capability_family`, tùy chọn `limit` và tùy chọn `cursor`; không tự bịa tham số `type`.

## Luồng chuẩn

1. Tìm kiếm bằng `beatra.social.tools.search` theo `query`, `platform` hoặc `capability_family`. Lệnh gọi này không tính phí. Phân trang kết quả tìm kiếm bằng `next_cursor` trả về.
2. Kiểm tra một kết quả bằng `beatra.social.tools.get`. Lệnh gọi này không tính phí. Đọc các tham số, mức giá credit và `schema_hash`.
3. Sao chép `schema_hash` mà lệnh `tools.get` này vừa trả về.
4. Gọi `beatra.social.execute` một lần với `operation_key`, `schema_hash` đó, `arguments` và một `client_request_id`.
5. Theo dõi trạng thái tác vụ đó bằng `beatra.tasks.get`.

Mỗi lần gọi `execute` là một lượt tra cứu trả trước và một tác vụ bất đồng bộ. Trang tiếp theo của kết quả tra cứu là một lệnh gọi `execute` khác, không phải mã phân trang trên cùng một lệnh gọi.

## Xác nhận và định danh

Một yêu cầu tra cứu trực tiếp, cụ thể và rõ ràng sẽ cấp phép thực hiện đúng một lần lệnh `execute` có tính phí đó. Nếu không, hãy nêu tên nội dung tra cứu bằng ngôn ngữ thông thường (ví dụ: các bài đăng mới nhất của một tài khoản TikTok) và hiển thị mức giá credit do `tools.get` trả về trước khi thực thi. Lưu lại `operation_key` và `schema_hash` trong ghi chú của bạn. Không hỏi về mô hình. Tra cứu mạng xã hội công khai không có trường `model`.

Chỉ tạo `client_request_id` sau khi payload thực thi đã chốt. Lần thử lại giống hệt phải giữ nguyên ID đó cùng chính xác `operation_key`, `schema_hash` và `arguments`. Mọi thay đổi được chấp nhận đều cần một ID mới và xác nhận mới.

## Bàn giao và khôi phục

Kết quả là JSON nội tuyến hoặc một tệp JSON. Trình bày những gì tra cứu trả về, trạng thái kết thúc của tác vụ và số credit đã trừ bằng ngôn ngữ thông thường; cung cấp `task_id` khi người dùng yêu cầu. Không tìm kiếm mô hình đã phân giải hay tệp phương tiện được tạo.

Nếu bị mất ID tác vụ, hãy liệt kê các tác vụ có khả năng liên quan và đối chiếu từng `operation_key`, các tham số và `schema_hash` chi tiết với payload đã lưu.

Khi tra cứu thất bại, hãy giữ nguyên `error.code` và đọc thông báo nguyên văn từ nền tảng trong `error.message` hoặc `error.data.message`. Chỉ thay đổi tham số khi thông báo đó nêu đích danh một trường hoặc ID, sau đó dùng một `client_request_id` mới. Nếu không, hãy giữ nguyên ID cũ và payload cũ. Không đề xuất đổi mô hình.

Đọc khung hình video hoặc âm thanh lời nói bằng khả năng nhận diện gốc của hệ thống chủ. Các công cụ này chỉ tra cứu dữ liệu công khai.
