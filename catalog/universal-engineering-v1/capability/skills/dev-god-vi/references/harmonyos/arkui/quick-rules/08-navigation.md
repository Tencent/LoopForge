# Điều hướng và Định tuyến

Các dự án đa trang mới có thể ưu tiên đánh giá Navigation + NavDestination; các dự án Router hiện có vẫn duy trì theo kiến trúc hiện tại, trừ khi yêu cầu liên quan rõ ràng đến việc di chuyển. Không được xóa hết `@Entry` của từng trang.

Điểm trọng tâm của luồng Navigation:
- Ngăn xếp định tuyến được quản lý bởi một host rõ ràng, trang đích đọc ngăn xếp mà nó thuộc về; NavDestinationContext của `onReady` có thể cung cấp pathStack/pathInfo. `queryNavigationInfo()` có thể không lấy được kết quả khi chưa được gắn (mount), không được giả định rằng luôn có sẵn ngăn xếp ở mọi thời điểm.
- .navDestination(builder) cấu hình một điểm vào ánh xạ duy nhất; việc thiết lập nhiều lần không phải là đăng ký nhiều route.
- Khi sử dụng bảng định tuyến hệ thống, hãy cấu hình các trường như name, pageSourceFile, **buildFunction** trong schema được SDK hiện tại hỗ trợ và export đúng Builder tương ứng. Không nên sao chép nguyên xi buildMethod như tài liệu gốc đã viết.
- Ánh xạ builder tùy chỉnh vẫn là một lựa chọn hợp lệ đối với các dự án nhỏ, không bắt buộc mọi dự án đa trang đều phải chuyển sang router_map.
- Tham số truyền đi phải có kiểu nghiệp vụ rõ ràng và được kiểm tra xác thực tại trang đích. Kiểu param của NavPathInfo khá rộng; khi đối tượng lồng nhau nội tuyến thiếu ngữ cảnh kiểu, hãy định nghĩa interface và biến trước.
- Khi sử dụng overload pushDestination trả về Promise cần xử lý trường hợp thất bại; các lệnh gọi pushPath hợp lệ hiện có không cần phải thay thế đồng loạt.
- hideNavBar ẩn vùng thanh điều hướng/trang điều hướng, có thể dẫn đến màn hình trống khi ngăn xếp rỗng; nếu chỉ ẩn tiêu đề hãy dùng hideTitleBar. Cần tra cứu mục đích sử dụng và phiên bản của các API như fullScreenOverlay, không coi đó là phương án thay thế chung cho mọi nhu cầu toàn màn hình.
- Việc hoàn tất chuyển cảnh phải dùng vòng đời/callback tương ứng, không được gắn cứng việc hoàn thành nghiệp vụ bằng độ trễ vài mili-giây; khi kết hợp chuyển cảnh thủ công và chuyển cảnh hệ thống cần kiểm chứng thao tác quay lại và hủy.

Giới hạn số trang của Router, sự kiện NavDestination, titleMode và API chuyển cảnh đều có thể thay đổi theo phiên bản; đừng chỉ dựa vào các thẻ cũ để khẳng định thuộc tính mãi mãi không tồn tại.

Đối chiếu schema định tuyến hệ thống: [Tài liệu di chuyển định tuyến OpenHarmony](https://gitee.com/openharmony/docs/blob/master/zh-cn/application-dev/ui/arkts-router-to-navigation.md).

[API Điều hướng](../quick-apis/12-navigation.md) · [Di chuyển phiên bản](14-deprecated.md)
