# Nguồn tài liệu công cụ WeChat và phiên bản tương thích

Mô-đun này được tích hợp vào ngày 2026-10-08 dựa trên gói cục bộ `wechatide-skill` do người dùng cung cấp và chú thích là gói chính thức của WeChat. Cổng vào gốc và `skill.yaml` đều đánh dấu **0.3.11**; [bảng đăng ký công cụ](tools.yaml) giữ nguyên byte gốc để đối chiếu tên công cụ, tham số và action khi cần. Phiên bản riêng của dev-god độc lập với phiên bản giao thức này, không được truyền phiên bản của dev-god cho `check_wechatide_status --skill-version`.

| Nguồn | Vị trí và cách xử lý trong mô-đun này |
| --- | --- |
| Cổng vào gốc, environment-readiness, tài liệu hướng dẫn installer và bốn script hỗ trợ cài đặt | [Môi trường và phiên bản](environment.md): đối chiếu tĩnh các điều kiện tương thích, không sao chép hoặc chạy script cài đặt |
| initializer, project-manager, compiler, previewer, create-project-guide, hướng dẫn lỗi | [Dự án và bàn giao](project-workflows.md): phân biệt tạo mới/nhập/mở cửa sổ, biên dịch/làm mới, xem trước/tải lên |
| automator, debugger | [Tự động hóa và gỡ lỗi](automation-debugging.md): sử dụng theo trang/canvas, tọa độ ảnh chụp màn hình và tác dụng phụ thực tế |
| project-config, project-config-fields | [Cấu hình dự án](project-config.md): thứ tự ưu tiên cấu hình cục bộ dùng chung/private và ranh giới xác thực |
| cloudbase-operator, tài liệu tham khảo đẩy tin nhắn | [CloudBase](cloudbase.md): ràng buộc công cụ với môi trường, phân biệt đọc/ghi và khôi phục khi kết quả không xác định |
| tools.yaml, tool-index | [Chỉ mục công cụ](tool-index.md) và bảng đăng ký gốc: 49 định nghĩa, bao gồm hai công cụ cấu hình đã ngừng dùng |
| approval-policy, async-task-polling | [Cổng vào chính](index.md): giữ lại quy tắc tương tác của chính công cụ và taskId, kế thừa quyền đã cấp sẵn của người dùng; thông tin xác thực được cách ly bởi máy chủ lưu trú/tệp cục bộ, không sao chép máy móc điều khoản yêu cầu mô hình đòi hỏi hoặc ghi nhớ Token |

Ngưỡng phiên bản cũ hơn do người dùng cung cấp là **Nightly Electron Build 2.02.2607032**; hằng số tương thích trong mã hỗ trợ cài đặt 0.3.11 cục bộ là **2.02.2607152**, khi kiểm tra phiên bản đã cài đặt cho phép bằng giá trị này, còn khi lọc gói tải về mới yêu cầu phải lớn hơn hẳn. Sự khác biệt này bên trong gói nguồn được giữ lại và giải thích rõ ràng, không coi gợi ý cũ là điều kiện đủ ở hiện tại. Cổng tải chính thức là [Nhật ký cập nhật WeChat DevTools/Nightly](https://developers.weixin.qq.com/miniprogram/dev/devtools/log#nightly), trước khi cài đặt cần đối chiếu đúng nền tảng, kênh phát hành và nguồn tệp thực tế.

Đây là bản ảnh chụp tích hợp từ gói cung cấp cục bộ, không cam kết luôn đồng bộ với phiên bản trực tuyến mới nhất của WeChat. Nếu IDE mới cài đặt báo tài liệu tương thích đã lỗi thời, hãy cập nhật tài liệu của mô-đun WeChat này và đối chiếu lại, không được ghi đè trực tiếp toàn bộ thư mục dev-god hoặc thư mục cài đặt công cụ nhà phát triển bằng Skill thượng nguồn.

Schema công cụ là danh mục năng lực, không phải ủy quyền, không đảm bảo công cụ trên máy cục bộ hoặc tài khoản đám mây đã sẵn sàng; mô-đun này không đính kèm IDE, tài khoản dịch vụ đám mây, khóa riêng tư để tải lên, trạng thái đăng nhập hay trình cài đặt công cụ. Tài liệu kiến thức và schema không đồng nghĩa với việc đã đăng nhập, biên dịch, xem trước hoặc tải lên thành công. Trong nguồn gốc không đính kèm tệp giấy phép độc lập; giữ nguyên nguồn gốc và phiên bản giao thức, không dựa vào đó để gắn nhãn lại nội dung bên thứ ba thành nguyên bản của sản phẩm này hoặc MIT.
