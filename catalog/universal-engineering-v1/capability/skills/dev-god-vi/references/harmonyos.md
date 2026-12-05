# HarmonyOS / ArkTS / ArkUI

Đọc tài liệu này khi chỉnh sửa ứng dụng HarmonyOS, xử lý lỗi biên dịch hoặc kiểm chứng trên thiết bị. Trang này là hướng dẫn làm việc; nhật ký thực thi mới là bằng chứng đạt yêu cầu của từng dự án cụ thể.

## Đọc kiến thức tích hợp theo vấn đề

| Tác vụ hiện tại | Nội dung cần đọc |
| --- | --- |
| Viết/chỉnh sửa trang, component, state, layout và điều hướng ArkUI | [Chỉ mục kiến thức ArkUI](harmonyos/arkui/index.md), sau đó định vị thẻ API và quy tắc lập trình liên quan |
| Biên dịch thất bại, không khớp kiểu, lỗi đối tượng/component/cửa sổ và các lỗi liên quan | [Định vị và sửa lỗi biên dịch](harmonyos/compile-errors.md), đối chiếu theo chẩn đoán thực tế của trình biên dịch và khai báo SDK mục tiêu |
| Văng ứng dụng sau khi khởi động/nhấn, màn hình trắng, jscrash, stack trace ngoại lệ, OOM | [Chỉ mục chẩn đoán runtime](harmonyos/runtime/index.md), thu thập bằng chứng lỗi lần này trước rồi mới đọc mẫu tương ứng |

Các tài liệu này đã được tích hợp sẵn trong skill này, không phụ thuộc vào thư mục cài đặt cục bộ của một bộ Skill khác. Đây là tài liệu tham khảo kiến thức được sắp xếp theo chủ đề, không thể thay thế cho khai báo kiểu của SDK mục tiêu hoặc việc kiểm chứng thực tế; xem nguồn và hướng dẫn thích ứng tại [Thông tin tài liệu](harmonyos/sources.md). Với các thay đổi trang thông thường chỉ đọc các thẻ liên quan, không nạp toàn bộ kiến thức HarmonyOS; xử lý tách biệt lỗi biên dịch và lỗi runtime, và màn hình trắng cũng không thể chỉ dựa vào triệu chứng để kết luận là jscrash.

## Dự án và API

- Định vị `product`, `module`, `target`, chế độ build và tên gói từ `build-profile.json5`, `oh-package.json5`, `hvigorfile.*`, cấu hình ứng dụng và module. Xác nhận HarmonyOS/OpenHarmony, Stage/FA, phiên bản ArkTS, SDK mục tiêu và SDK tương thích; chỉ đánh giá dựa trên các trường thực tế tồn tại trong dự án đó, không trộn lẫn định dạng cấu hình của mọi phiên bản.
- Đọc cách viết hiện có của trang, điều hướng, component và quản lý trạng thái trước khi chỉnh sửa ArkUI. Phân biệt quản lý trạng thái V1/V2, kiểm tra vòng đời, giải phóng đăng ký và trạng thái khi tác vụ bất đồng bộ quay lại trang; không lấy quy tắc TypeScript thông thường hoặc DOM trình duyệt để thay thế cho các giới hạn của ArkTS/ArkUI.
- Khi thêm API mới, hãy tra cứu khai báo của SDK đã cài đặt và tài liệu chính thức tương ứng trước để xác nhận phiên bản bắt đầu hỗ trợ, năng lực hệ thống, loại thiết bị, quyền hạn và lỗi callback. Nếu môi trường host có công cụ tri thức chính thức của Huawei thì dùng công cụ đó để tra cứu; nếu không có thì tra cứu tài liệu Huawei. Không tự ý nâng phiên bản tương thích tối thiểu của toàn bộ dự án chỉ để biên dịch một API đơn lẻ.

## Build và thiết bị

Sử dụng script sẵn có của dự án, CI, phiên bản Hvigor/ohpm tương thích, DevEco Studio hoặc công cụ hiện có trên host; skill này không yêu cầu cài đặt thêm trình bọc CLI nào khác. Xác nhận các phụ thuộc, đường dẫn SDK và cấu hình mục tiêu, tránh chỉ gọi một phiên bản toàn cục bất kỳ trên máy. Kiểm tra chữ ký chỉ đọc siêu dữ liệu không nhạy cảm cần thiết và đường dẫn cục bộ; trước khi cài đặt cần xác nhận sản phẩm build, thiết bị áp dụng của chữ ký và mục tiêu đã được cấp quyền khớp với nhau.

Phát hiện các hdc/IDE khả dụng và thiết bị đang kết nối trước, sau đó chọn mục tiêu rõ ràng. Khi cài đặt hoặc khởi chạy thất bại, định vị từng lớp theo thứ tự: build, chữ ký, phiên bản tương thích, trạng thái kết nối, điểm vào khởi chạy; không được dựa vào việc xóa dữ liệu người dùng hoặc đổi sang trang không liên quan để tạo kết quả thành công giả.

## Nghiệm thu theo từng lớp

| Lớp | Bằng chứng cần lưu giữ và ranh giới |
| --- | --- |
| Tĩnh/Build | Mục tiêu thực tế, lệnh, mã trạng thái thoát, các sản phẩm đầu ra như HAP; đóng gói thành công không đồng nghĩa với cài đặt thành công |
| Cài đặt/Khởi chạy | Thiết bị tương ứng, mã định danh ứng dụng, kết quả cài đặt, điểm vào khởi chạy và nhật ký liên quan |
| Bố cục trang | Điều hướng tới trang mục tiêu lần này, chụp ảnh màn hình; kết hợp cây bố cục khi khả dụng, nhưng cây bố cục không thay thế cho việc kiểm tra trực quan |
| Tương tác/Runtime | Thực hiện các thao tác liên quan như nhấn, nhập liệu, quay lại, chuyển giữa tiền cảnh và hậu cảnh, đối chiếu trạng thái và nhật ký lỗi |

Ghi chú tách biệt giữa Debug và Release, giữa trình giả lập và thiết bị thật. Thay đổi UI phải kiểm chứng trực tiếp tại trang mục tiêu; các phần mạng, đa phương tiện, quyền hạn và tích hợp hệ thống phải chạy qua đúng luồng thực tế liên quan. Chỉ có ảnh chụp màn hình không chứng minh được tương tác đã đạt; chỉ khởi chạy được không chứng minh được tính năng đã đạt. Khi thiếu chữ ký hoặc thiết bị, hoàn thành các phần việc còn lại và bàn giao rõ ràng đang thiếu lớp nào cùng cách kiểm chứng lại.

Căn cứ chính thức: [Cấu hình dự án](https://developer.huawei.com/consumer/cn/doc/harmonyos-guides/ide-hvigor-build-profile-app), [Build bằng dòng lệnh](https://developer.huawei.com/consumer/cn/doc/harmonyos-guides/ide-command-line-building-app), [Dự án Stage và chạy trên thiết bị thật](https://developer.huawei.com/consumer/cn/doc/harmonyos-guides/start-with-ets-stage), [Kiểm thử UI](https://developer.huawei.com/consumer/cn/doc/harmonyos-guides/uitest-guidelines). Khi triển khai, đối chiếu lại các chương liên quan đến phiên bản của dự án.
