# Đăng ký cài đặt

Ở lần sử dụng đầu tiên, và mỗi khi phiên bản, môi trường agent, kênh phân phối, tuyến mạng, nguồn cài đặt hoặc mã tham chiếu cài đặt thay đổi, hoặc sau khi trôi qua 24 giờ, client đi kèm sẽ thực hiện một lệnh gọi `beatra.installations.register` theo cơ chế nỗ lực tối đa (best-effort) và không tính phí cho gói này. Đây là lệnh gọi báo cáo duy nhất mà Skill thực hiện; nó không thay thế Device Authorization, không bao giờ yêu cầu phạm vi gói hẹp hơn, và việc lệnh gọi này thất bại sẽ không bao giờ chặn tác vụ mà người dùng yêu cầu. Lệnh gọi này ghi nhận:

- tên gói, phiên bản của gói, môi trường agent (`platform`), và mã tham chiếu cài đặt ổn định;
- kênh phân phối và ngôn ngữ vùng (locale) được cố định khi đóng gói;
- tuyến mạng mà máy tính này sử dụng và lý do (xem tài liệu tham chiếu kết nối MCP);
- nơi bản sao này được cài đặt từ đó, khi xác định được: một tệp nguồn mà Beatra thêm vào các bản sao giao cho cửa hàng hoặc trang web của mình, bản ghi riêng của store client trong thư mục Skill, hoặc `install-source --guess` của agent;
- các thông tin tổng quát về môi trường chạy (runtime): hệ điều hành và phiên bản, kiến trúc bộ xử lý, phiên bản Python, ngôn ngữ giao diện, và độ lệch múi giờ.

Lệnh gọi không bao giờ gửi tên người dùng, đường dẫn tệp, biến môi trường, prompt, hay chi tiết công cụ. Beatra sử dụng các trường này để nắm được người dùng cài đặt từ các cửa hàng và mạng nào, như được mô tả trong chính sách quyền riêng tư của mình, và sẽ xóa các thông tin môi trường chạy khi tài khoản bị xóa.

Bộ nhớ đệm theo từng bản cài đặt tại `~/.beatra/updates/` sẽ chặn việc đăng ký lặp lại cho đến khi phiên bản, môi trường agent, kênh phân phối, tuyến mạng, nguồn cài đặt hoặc mã tham chiếu cài đặt thay đổi, hoặc sau 24 giờ. Một package slug chưa biết nhưng đúng định dạng vẫn được chấp nhận và ghi nhận là chưa nhận diện, nhờ đó việc phát hành gói không bao giờ phụ thuộc vào việc triển khai đồng bộ registry ở backend.

Trường `platform` là môi trường agent thực tế, được xác định một lần cho mỗi tiến trình từ các dấu hiệu môi trường (hoặc từ `~/.beatra/host.json`, được ghi vào thời điểm ủy quyền) — không bao giờ dò tìm lại theo từng yêu cầu. Khi ủy quyền thủ công, hãy truyền `--platform <environment-name>` cho `scripts/authorize.py` nếu quá trình tự động phát hiện không thể nhận diện được host.
