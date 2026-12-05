# Cộng tác và bàn giao

Sử dụng cho các tác vụ dài, khôi phục sau gián đoạn hoặc khi thực sự cần nhiều Agent. Với một thay đổi cục bộ đơn lẻ, không cần thiết lập hệ thống trạng thái bền vững.

## Chỉ chạy song song đối với các công việc có thể tiến hành độc lập

Khi môi trường chủ hỗ trợ ủy thác, hãy cung cấp cho mỗi tác vụ mục tiêu, phạm vi được đọc/được ghi, đầu vào, đầu ra và tiêu chí nghiệm thu. Xác định rõ quyền sở hữu tệp; thực hiện tuần tự các thay đổi có phụ thuộc trước sau, tránh để hai Agent ghi đè cùng một tệp cùng lúc. Việc tra cứu, triển khai và rà soát đều có thể ủy thác, tùy thuộc vào tác vụ của người dùng và quyền hạn hiện có.

Việc ủy thác không làm mở rộng quyền hạn. Báo cáo từ Agent con chỉ là kết quả chờ đối chiếu; Agent chính phải đối chiếu các thay đổi thực tế, xác minh đúng phiên bản mã nguồn và môi trường tương ứng; khi bằng chứng đã đủ bao phủ đầu ra hiện tại thì tái sử dụng, chỉ xác minh bổ sung đối với các thay đổi phát sinh sau đó hoặc phần bằng chứng còn thiếu. Khi rà soát độc lập, hãy cung cấp tác vụ gốc và đầu ra, tránh định hướng trước cho người rà soát kiểu “chỗ này chắc chắn có lỗi”. Khi không có công cụ ủy thác, hãy thực hiện tuần tự theo cùng một yêu cầu nghiệm thu, không bịa đặt rằng nhiều vai trò đã kiểm tra độc lập.

## Chỉ lưu một điểm bàn giao khi thực sự cần thiết

Ưu tiên cập nhật bản ghi tác vụ có sẵn của dự án hoặc môi trường chủ. Khi chưa có quy ước sẵn và tác vụ kéo dài qua nhiều phiên, bị gián đoạn hoặc tạo ra trạng thái giai đoạn quan trọng, có thể tạo một tệp bàn giao tác vụ bên trong dự án; tránh ghi nhật ký nhiều lớp sau mỗi thao tác.

Nội dung bàn giao cần bao gồm:

- Mục tiêu và các ràng buộc của người dùng vẫn còn hiệu lực.
- Các hạng mục đã hoàn thành, tệp/phiên bản tương ứng và bằng chứng xác minh có thể truy vết được.
- Các hạng mục chưa hoàn thành hiện tại, điểm nghẽn và bước tiếp theo cần thực hiện đầu tiên.
- Các tác vụ/tiến trình đang chạy hiện tại, sự khác biệt về môi trường và phương pháp khôi phục cần thiết.

Không ghi lại thông tin xác thực, trò chuyện không liên quan hoặc suy đoán chưa được xác minh là sự thật. Bàn giao của quá trình rà soát chỉ đọc phải giữ nguyên phạm vi chỉ đọc, các tài liệu cần thiết đặt tại vị trí tạm thời được phép.

## Kiểm tra hiện trạng trước khi khôi phục

Đọc bản ghi hợp lệ gần nhất, kiểm tra thư mục hiện tại, phiên bản mã nguồn, các thay đổi mới do người dùng thêm vào và trạng thái vận hành. Đánh dấu các bằng chứng đã hết hạn, chỉ xác minh bổ sung những phần liên quan đến thay đổi; không tái sử dụng vô điều kiện chỉ vì thấy trạng thái “đã đạt”, cũng không làm lại toàn bộ các tác vụ đã hoàn thành.

Kinh nghiệm dài hạn chỉ được lưu lại khi thực sự có giá trị tái sử dụng và tuân thủ quy tắc ghi chép của dự án/môi trường chủ; cần ghi rõ phạm vi áp dụng, bằng chứng và điều kiện mất hiệu lực. Khi dữ kiện phát sinh sau đó bác bỏ kết luận cũ, phải cập nhật hoặc loại bỏ nó; không được nâng một bản sửa lỗi cục bộ thành quy tắc cứng cho mọi dự án.
