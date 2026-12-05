# Triển khai và Vận hành

Hướng tới máy chủ, nền tảng đám mây, container, thiết bị và pipeline mà người dùng đã sở hữu hoặc được cấp quyền sử dụng. Không giới hạn nhà cung cấp dịch vụ, cũng không mặc định chắc chắn có thể triển khai từ xa.

## Tìm đường dẫn thực sự có hiệu lực

Đối chiếu điểm vào build, artifact, runtime, môi trường đích, cách khởi động tiến trình, thứ tự ưu tiên cấu hình, cổng mạng và các phụ thuộc lưu trữ bền vững. Đọc pipeline và tài liệu hướng dẫn hiện có trước khi triển khai thao tác cụ thể; không bê nguyên cổng mẫu, tài khoản mẫu hoặc lệnh triển khai mẫu sang môi trường production.

Làm rõ thay đổi lần này cần phát hành mã nguồn, chuyển đổi cấu hình, thay đổi tài nguyên hay di trú dữ liệu. Kế hoạch phát hành phải tương ứng với artifact và mục tiêu cụ thể, kèm theo kiểm tra sức khỏe (health check), nghiệm thu nghiệp vụ và đường dẫn khôi phục liên quan. Với di trú dữ liệu, cần đối chiếu thêm tính khả nghịch, dữ liệu tồn đọng hiện có và các phiên bản chạy song song; không được coi việc “image cũ vẫn còn” là dữ liệu có thể khôi phục.

## Thực thi và Quan sát

Ghi nhận tách biệt từng trạng thái: tải lên thành công, tác vụ được tiếp nhận, build hoàn tất, dịch vụ khởi động, endpoint kiểm tra sức khỏe bình thường và nghiệp vụ khả dụng. Thành công ở bước trước không thể thay thế cho bước sau; kiểm tra URL/điểm truy cập thực tế và phiên bản đã triển khai để tránh bộ nhớ đệm trình duyệt hoặc instance cũ che khuất kết quả.

Khi quá thời gian chờ hoặc mất kết nối, trước tiên hãy kiểm tra trạng thái tác vụ, yêu cầu, artifact hoặc phiên bản đã có, không tạo mới ngay một thao tác ghi khác. Giữ nguyên mã định danh tác vụ hiện có và chỉ khôi phục khi đã xác nhận được tính tái nhập (reentrancy).

Đối với sự cố vận hành, thu thập bằng chứng theo từng lớp: điểm vào yêu cầu, định tuyến, ứng dụng, thành phần phụ thuộc và lưu trữ. Sử dụng log, chỉ số (metric) và cấu hình gắn với thời điểm xảy ra lỗi; chỉ xuất ra các đoạn trích giúp ích cho việc phán đoán sau khi đã che giấu dữ liệu nhạy cảm. Khi chưa có bằng chứng, không dùng việc khởi động lại, mở rộng tài nguyên hay xóa trắng dữ liệu để thay thế cho việc khoanh vùng nguyên nhân.

## Khôi phục và Bàn giao

Khi cần thiết, khôi phục về phiên bản hoặc cấu hình đã được kiểm chứng, đồng thời xác minh lại điểm truy cập thực tế. Không được coi việc lệnh khôi phục trả về mã 0 là đã khôi phục xong. Trình bày rõ các tiến trình vẫn đang chạy, biến động tài nguyên, hạng mục cần tiếp tục theo dõi và phương thức dừng/khôi phục; khi kết thúc tác vụ không tự ý tắt các dịch vụ vốn có của người dùng.

Khi chỉ có thể chuẩn bị mã nguồn hoặc pipeline, hãy bàn giao đầy đủ tài liệu thực thi hoàn chỉnh cùng phạm vi chưa được thực thi. Nếu chưa triển khai thực tế thì không tạo địa chỉ trực tuyến giả định, cũng không đánh đồng kết quả mô phỏng cục bộ thành kết quả trên môi trường thật.
