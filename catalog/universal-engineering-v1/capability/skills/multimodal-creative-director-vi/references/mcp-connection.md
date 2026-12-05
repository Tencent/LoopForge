# Kết nối MCP

Tất cả các gói Beatra Skill đều sử dụng chung một đường dẫn kết nối:

```text
scripts/mcp_client.py -> https://mcp.beatra.cn/mcp
```

Máy chủ kết nối sẽ tuân theo tuyến mạng của máy tính này, được mô tả bên dưới.

Chúng dùng chung một Device Token toàn quyền duy nhất được lưu trong
`~/.beatra/credentials.json`. Việc cài đặt hoặc chuyển đổi gói không được kích
hoạt lại quá trình ủy quyền khi thông tin xác thực đó vẫn còn hiệu lực. Không
thêm, bật, tin cậy hoặc cấu hình Beatra Connector trên host. Không bao giờ in ra
hoặc di chuyển token vào tham số dòng lệnh, biến môi trường, nhật ký (log),
khung trò chuyện hoặc thư mục của gói khác.

Client đi kèm sẽ thực hiện MCP `initialize`, giữ lại `MCP-Session-Id` khi máy
chủ trả về, gửi `notifications/initialized`, rồi sau đó sử dụng `tools/list`
hoặc `tools/call`. Lệnh `verify` của nó chạy thao tác `beatra.tasks.list` không
tính phí. Nó cung cấp header riêng tư `Authorization: Bearer` trên mọi yêu cầu
mà không làm lộ giá trị của nó.

Ghi nhận nguồn gốc: mỗi `tools/call` có thể mang theo hai tham số chuỗi tùy
chọn là `source_package_slug` (slug của gói này) và `source_platform` (môi
trường agent, ví dụ `claude-code` hoặc `codex`). Client đi kèm sẽ tự động thêm
các tham số này. Chúng chỉ mang tính chất đo lường (telemetry): việc thiếu giá
trị không bao giờ chặn cuộc gọi, và máy chủ sẽ xử lý chúng như `unknown`.

## Tuyến mạng

Beatra phục vụ hai mạng lưới: các máy chủ quốc tế, và các máy chủ Trung Quốc
đại lục `mcp.beatra.cn`, `api.beatra.cn`, `www.beatra.cn`, `cdn.beatra.cn` và
`console.beatra.cn`. Thông tin xác thực đã lưu hoạt động trên cả hai mạng. Các
gói thuộc kênh Trung Quốc đại lục (`cn`) luôn sử dụng các máy chủ đại lục và
không thể đổi mạng (`network` hiển thị `"policy":"cn"`). Các gói khác sẽ chọn
mỗi ngày một lần, trước lệnh đầu tiên của chúng: client hỏi Beatra xem mạng nào
phù hợp với máy tính này bằng một yêu cầu nhỏ không mang theo thông tin xác thực
và không có danh tính cài đặt, rồi ghi lại câu trả lời vào
`~/.beatra/network.json`. Các trang phê duyệt, liên kết bảng điều khiển và nạp
tiền, tải lên cũng như tải xuống kết quả sau đó sẽ đi theo mạng đã chọn.

```text
python3 scripts/mcp_client.py network
python3 scripts/mcp_client.py network --use auto
```

`network` hiển thị lựa chọn hiện tại. Chỉ khi người dùng yêu cầu một mạng cụ
thể, hãy chạy `network --use cn` (Trung Quốc đại lục) hoặc `network --use ai`
(quốc tế): lệnh này trước tiên sẽ kiểm tra xem Beatra có phản hồi trên mạng đó
hay không và từ chối nếu không có phản hồi; các gói thuộc kênh `cn` sẽ từ chối
`--use`. Nếu các lệnh bắt đầu gặp lỗi kết nối sau khi mạng được chọn theo cách
này, hãy chạy `network --use auto`. Một yêu cầu đã thất bại sẽ không bao giờ
được gửi lại trên mạng còn lại; lệnh tiếp theo sẽ quyết định lại trừ khi mạng
đã được chọn bằng `network --use`. Mạng đã chọn cũng giữ việc kiểm tra danh
sách phiên bản ở trên mạng đó.

Trên mạng Trung Quốc đại lục, trang phê duyệt cung cấp đăng nhập bằng WeChat,
số điện thoại và email. Nếu người dùng không tìm thấy phương thức đăng nhập của
mình, hoặc muốn đăng nhập bằng Google, hãy chạy
`python3 scripts/authorize.py --approval-link ai`: lệnh này hiển thị cùng một
yêu cầu phê duyệt đó trên trang quốc tế của Beatra, và tuyến mạng sẽ không thay
đổi; `--approval-link auto` sẽ quay lại như cũ. Khi bạn gửi cho người dùng liên
kết bảng điều khiển hoặc nạp tiền trên mạng đại lục, hãy nhắc họ đăng nhập theo
đúng cách họ đã dùng trước đó (số điện thoại, email hoặc cùng một tài khoản
WeChat): việc quét mã bằng một tài khoản WeChat khác sẽ tạo ra một tài khoản
riêng biệt. Nếu số dư (credits) không xuất hiện sau khi nạp tiền, trước tiên hãy
kiểm tra xem họ đã đăng nhập đúng vào cùng một tài khoản hay chưa.
