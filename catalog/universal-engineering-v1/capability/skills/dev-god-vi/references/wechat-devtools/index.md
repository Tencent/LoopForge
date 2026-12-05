# Công cụ dành cho nhà phát triển WeChat: Quy trình làm việc theo nhu cầu

Mô-đun này thích ứng với `wechatide-skill 0.3.11` do người dùng cung cấp, phục vụ thao tác trên công cụ nhà phát triển cho Mini Program / Mini Game WeChat. Đây là mô-đun tham chiếu bên trong Dev God, không phải một Skill khác bắt buộc phải cài đặt; không làm thay đổi phạm vi lập trình tổng quát của điểm vào chính. Nguồn gốc và ranh giới phiên bản xem tại [Mô tả nguồn](sources.md).

## Chọn theo mục tiêu hiện tại

| Mục tiêu | Tài liệu cần đọc |
| --- | --- |
| Phiên bản giao diện mới, đường dẫn cài đặt, đăng nhập, ủy quyền phía client, thông tin xác thực CLI/MCP | [Môi trường và Phiên bản](environment.md) |
| Tạo mới, nhập (import), danh sách dự án, mở cửa sổ, biên dịch, xem trước (preview), mã QR, tải lên | [Dự án và Bàn giao](project-workflows.md) |
| Thao tác trang, canvas Mini Game, chụp màn hình, console/network, mock | [Tự động hóa và Gỡ lỗi](automation-debugging.md) |
| Chỉ sửa cấu hình dùng chung/private, thư viện cơ sở hoặc công tắc biên dịch | [Cấu hình dự án](project-config.md), không yêu cầu cài đặt hoặc đăng nhập IDE trước |
| Môi trường đám mây, hàm, cơ sở dữ liệu, lưu trữ, đẩy tin nhắn | [CloudBase](cloudbase.md) |
| Không chắc chắn về tên công cụ, nhóm thuộc về và tham số | [Danh mục công cụ](tool-index.md), sau đó định vị từng công cụ trong [tools.yaml](tools.yaml) hoặc đọc trợ giúp lệnh hiện tại |

Giữ nguyên chuỗi công cụ sẵn có của dự án. Chỉ kiểm tra môi trường khi cần công cụ `wechatide` mới, không được kích hoạt cài đặt/cập nhật sau mỗi lần chỉnh sửa nghiệp vụ. Việc không tương thích phiên bản chỉ chặn các bước phụ thuộc vào giao diện đó; việc lập trình thông thường và các công cụ sẵn có vẫn có thể tiếp tục. Bảng tri thức có 49 định nghĩa, trong đó có hai định nghĩa đã bị loại bỏ (deprecated), không đồng nghĩa với việc máy cục bộ đã cài đặt hoặc thực tế có thể gọi cả 49 công cụ.

## Gọi lệnh và Quyền hạn

Dạng CLI là `wechatide -c <clientName> <toolName> [flags...]`. `clientName` là tên sản phẩm máy chủ (host) thực tế, khớp với thông báo ủy quyền của IDE; giữ nhất quán trong cùng một phiên làm việc. Tên công cụ dùng nguyên tên trong sổ đăng ký (registry), chính tả tham số đối chiếu theo trợ giúp cục bộ và sổ đăng ký. Khi cần dự án thì sử dụng đường dẫn tuyệt đối thực tế; các tham số object/array phức tạp có thể dùng JSON hoặc `--<field>-file` theo trợ giúp của công cụ đó, không tự suy diễn rằng mọi tham số đều hỗ trợ tùy chọn tệp.

Sử dụng kết nối đã được ủy quyền sẵn có của host hoặc môi trường thực thi có thể truy cập desktop cục bộ, tuân thủ quyền hạn thực tế của host. Không tự ý vượt qua giới hạn của host chỉ vì tài liệu nguồn ghi "phi sandbox", cũng không tự mở rộng quyền mạng hoặc quyền tệp. Khi môi trường thực sự không thể kết nối tới desktop thì lưu lại khoảng trống thiếu hụt và tiếp tục các công việc không phụ thuộc vào IDE.

Các ủy quyền sẵn có của điểm vào chính vẫn tiếp tục có hiệu lực, không hỏi xác nhận lại qua trò chuyện cho các thao tác thông thường đã được yêu cầu rõ ràng. Các thao tác như tải lên, chia sẻ đoạn mã, ghi lên đám mây, xóa, dọn bộ nhớ đệm, đóng công cụ cần đánh giá theo mục tiêu và mức độ ảnh hưởng cụ thể; "xem trước" không tự động đồng nghĩa với việc ủy quyền tải lên hoặc chia sẻ công khai. `automation_evaluate`, một số page action, wx API và lệnh gọi cloud function có thể làm thay đổi trạng thái, không thể chỉ vì tên giao diện giống gỡ lỗi mà xử lý như chỉ đọc. Việc quét mã, ủy quyền phía client hoặc xác nhận thao tác của bản thân công cụ nhà phát triển vẫn phải được hoàn thành thực sự.

Access token tùy chọn của CLI và MCP Token là hai loại thông tin xác thực khác nhau, xem chi tiết tại trang môi trường. **Không yêu cầu mô hình cung cấp, không hiển thị hoặc ghi nhớ xuyên phiên token, ticket, khóa riêng (private key); không ghi các giá trị nhạy cảm vào văn bản lệnh, dự án hoặc báo cáo.** Sử dụng kết nối an toàn đã cấu hình sẵn của host, hoặc để chương trình thực thi đáng tin cậy cục bộ đọc tệp thông tin xác thực trong tiến trình. Khi không có đường dẫn truyền an toàn sẵn có, hãy nêu rõ cần cấu hình cục bộ tại phía client, không được bịa đặt rằng công cụ này hỗ trợ `--token-file`. Các trường như ticket trong sổ đăng ký là định nghĩa giao thức, không phải cho phép gửi giá trị thật cho mô hình.

Chỉ giữ lại mã lỗi cần thiết, trạng thái tác vụ và bằng chứng nghiệp vụ sau khi đã ẩn dữ liệu nhạy cảm. Bản ghi mạng, thông tin người dùng, dữ liệu đám mây hoặc nhật ký có thể chứa giá trị nhạy cảm, cần thu hẹp phạm vi theo tác vụ và ẩn dữ liệu nhạy cảm ngay tại cục bộ; không máy móc làm theo diễn đạt "ném lỗi nguyên trạng" từ tài liệu nguồn mà xuất toàn bộ phản hồi.

## Xử lý thống nhất tác vụ bất đồng bộ

Khi bất kỳ công cụ nào trả về `status: pending` và `taskId`: thao tác vẫn chưa hoàn tất. Giữ lại tên công cụ gốc, dự án, tóm tắt tham số không nhạy cảm, trạng thái cuối cùng và taskId, nhắc người dùng hoàn tất thao tác tương ứng trong công cụ nhà phát triển WeChat; tiếp tục các công việc không phụ thuộc vào kết quả này.

**Đăng nhập hoặc ủy quyền phía client** (`login` / `wechatide auth`): Sau khi nhắc người dùng quét mã/ủy quyền, chủ động truy vấn taskId cũ, mỗi lần cách nhau khoảng 10 giây, tối đa 10 lần trong một lượt. Duy trì trao đổi về tiến độ; cuối cùng chỉ khi đạt `success` mới được thúc đẩy các bước phụ thuộc, còn `failed/cancelled/expired` không được tính là đã hoàn thành đăng nhập hoặc ủy quyền.

**Các trạng thái pending khác** (tải lên, xác nhận xem trước, xóa, ghi đám mây và các thao tác tương tự): Theo giao thức nguồn, trước tiên nhắc xác nhận và giữ lại tác vụ, không chủ động bước vào vòng lặp thăm dò (polling) cố định. Khi người dùng tiếp tục hoặc chuẩn bị thực hiện lại cùng thao tác đó thì kiểm tra taskId gốc trước:

```bash
wechatide -c <clientName> polling_task_result --task-id <taskId>
```

| Trạng thái tác vụ gốc | Hành động tiếp theo |
| --- | --- |
| pending | Không gửi lại thao tác gốc; tiếp tục chờ hoặc bàn giao theo quy tắc đăng nhập/nghiệp vụ ở trên |
| success | Tái sử dụng kết quả gốc, không lặp lại việc tải lên, xóa hoặc ghi đám mây |
| failed | Xem lỗi cụ thể trước; chỉ gửi lại khi vẫn nằm trong phạm vi ủy quyền ban đầu và được phép thử lại an toàn |
| cancelled / expired | Chỉ khởi tạo lại khi người dùng vẫn yêu cầu tiếp tục một cách rõ ràng, không tự ý khôi phục thao tác đã hủy |
| Không thể truy vấn / Trạng thái không xác định | Không gửi lại thao tác có khả năng gây tác dụng phụ, xác nhận trạng thái thực tế trước |

`pending` không phải là thất bại; tiến trình CLI thoát bình thường cũng không đồng nghĩa với việc tác vụ gốc đã thành công. Khi không rõ trạng thái hoặc kết quả mạng, không được đổi sang một taskId khác để làm lại nhằm tạo ra kết quả thành công.

## Kết nối chuyển tiếp và Bàn giao

Khi chuyển qua các giai đoạn chỉ mang theo ngữ cảnh cần thiết: đường dẫn dự án, AppID, mối quan hệ phiên bản đã xác minh, trạng thái đăng nhập/cửa sổ, trang hiện tại hoặc môi trường đám mây, bằng chứng thực tế và `pendingTask`. Trạng thái còn hiệu lực có thể tái sử dụng; chỉ đối chiếu lại sau khi IDE khởi động lại, hết phiên đăng nhập hoặc thay đổi phiên bản, không lặp lại việc cài đặt, đăng nhập và mở cửa sổ chỉ vì đổi chủ đề.

Đẩy bản xem trước, tạo mã QR, mở trên điện thoại, tương tác thực tế, tải lên, thiết lập bản trải nghiệm, xét duyệt và phát hành chính thức phải được báo cáo tách biệt từng phần. Kết quả nhật ký/ảnh chụp màn hình/trình giả lập không thể thay thế việc xác minh mạng di động, quyền hạn và luồng mục tiêu. Khi liên quan đến Mini Game, phải xác định rõ tọa độ canvas và kích thước ảnh chụp màn hình, không thể áp dụng trực tiếp bộ chọn trang (page selector).

Các tác vụ bản đồ/định vị có thể sử dụng năng lực sẵn có của host, tài liệu chính thức hoặc Tencent Map Skill tương ứng theo nhu cầu thực tế; gói này không đóng gói kèm Skill bản đồ bên ngoài và không ép buộc tự động tải xuống. Việc triển khai mã nghiệp vụ thông thường vẫn hoàn thành theo quy trình chính của Dev God.
