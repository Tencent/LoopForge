# Triển khai và Hợp đồng

Trang này áp dụng cho các tác vụ về tính năng, giao diện/API, script, tích hợp liên thông và tài liệu. Với dự án mới, xác định mục tiêu tối thiểu có thể chạy được; với dự án đã có, chỉnh sửa xoay quanh điểm vào (entry point) hiện tại, không dựng thêm một luồng riêng để đi vòng qua phần triển khai gốc.

## Từ mục tiêu đến luồng hoàn chỉnh

- Chuyển yêu cầu thành đầu vào, kết quả và các điều kiện không được phép phá vỡ. Ví dụ, “xuất kết quả lọc” liên quan đến nguồn lọc, phạm vi dữ liệu, bảng mã (encoding) và nội dung tệp, chứ không chỉ là một nút tải xuống.
- Theo dõi luồng từ điểm vào đến kết quả: thành phần nhập liệu/bên gọi → tham số và kiểm tra hợp lệ → xử lý nghiệp vụ → trạng thái hoặc lưu trữ bền vững → giá trị trả về → kết quả hiển thị cho người dùng. Chỉ mở rộng các nút có liên quan đến thay đổi lần này.
- Các trường của giao diện/API, đơn vị, múi giờ, mã định danh, thứ tự sắp xếp, giá trị mặc định và giá trị rỗng đều mang ý nghĩa nghiệp vụ. Cần phân biệt giữa thiếu trường, chuỗi rỗng, `0`, `false` và tập rỗng; không được dùng kiểm tra truthy chung để thay thế hợp đồng.
- Khi sửa đổi hợp đồng đọc/ghi, hãy tìm ra toàn bộ bên sản xuất và bên tiêu thụ, bao gồm cả các nhánh thoát sớm, luồng ngoại lệ, bộ nhớ đệm (cache), xuất dữ liệu, tuần tự hóa (serialization), client cũ và đối tượng thay thế trong kiểm thử (test double). Xác định rõ có cần tương thích ngược hay không rồi mới quyết định điều chỉnh tương thích, di trú dữ liệu hoặc thay đổi đồng bộ; không giữ lại định dạng kép không còn mục đích sử dụng.

## Triển khai và tích hợp liên thông

Ưu tiên tái sử dụng các thành phần, lớp bọc và phụ thuộc sẵn có trong dự án. Khi thấy mã nguồn tương tự, hãy đối chiếu trách nhiệm và hành vi trước rồi mới tái sử dụng; không tách máy móc một luồng cục bộ thành framework dùng chung. Năng lực mới thêm phải đi đến được từ điểm vào thực tế, tránh tình trạng chỉ có hàm mới, nút chưa nối luồng, route chưa đăng ký hoặc chỉ cập nhật định nghĩa kiểu.

Khi dịch vụ bên ngoài chưa sẵn sàng, có thể dùng đối tượng thay thế được đánh dấu rõ ràng để xác minh ranh giới nội bộ, nhưng phải giữ lại luồng thích ứng thực tế và các hạng mục chưa được xác minh; không để dữ liệu minh họa (demo) trở thành hành vi mặc định trên môi trường sản xuất. Trạng thái lỗi và trạng thái rỗng phải nhất quán với kết quả nghiệp vụ, không được quy đổi mọi ngoại lệ thành thành công hoặc danh sách rỗng.

Khi thay đổi cấu hình, cần đối chiếu vị trí có hiệu lực thực tế và mức độ ưu tiên. Với tệp được sinh tự động, phải sửa từ nguồn gốc rồi sinh lại; không chỉnh sửa trực tiếp các tệp sẽ bị ghi đè ở lần build tiếp theo. Tài liệu phải ghi nhận lệnh thực tế, tên cấu hình và ranh giới hành vi, không được tự suy diễn để viết là “đã hỗ trợ”.

## Thuật toán và khả năng xác minh

Khi liên quan đến đệ quy, đồ thị, đồng thời (concurrency), tính toán số hoặc máy trạng thái, hãy viết ra trước các bất biến then chốt và điều kiện dừng mà thuật toán lần này phụ thuộc vào, đồng thời chọn các đầu vào có thể bác bỏ cách triển khai sai. Không yêu cầu áp dụng chứng minh hình thức cho mọi mã nghiệp vụ. Việc đếm, khử trùng lặp, điều kiện biên, tràn số và giải phóng tài nguyên phải được kiểm tra theo thuật toán cụ thể.

Tiêu chí nghiệm thu phải xuất phát từ yêu cầu hoặc căn cứ độc lập, tránh sao chép lại phần triển khai để làm kỳ vọng kiểm thử. Sau khi sửa xong, kiểm tra toàn bộ diff để xác nhận không có phần triển khai cô lập, không bỏ sót hợp đồng cần sửa và không ghi đè các chỉnh sửa của người dùng có từ trước khi bắt đầu tác vụ.
