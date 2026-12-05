# Định vị và sửa lỗi

Dùng cho kết quả sai, ngoại lệ, kiểm thử thất bại, bất thường hiệu năng hoặc các vấn đề sửa đi sửa lại vẫn không dứt. Khi cần sửa lỗi, kết luận chẩn đoán là một phần của quá trình thực thi, không phải điểm dừng mới.

## Thiết lập bằng chứng phân biệt được nguyên nhân

Xác nhận đầu vào thực tế, kết quả kỳ vọng, hiện tượng, môi trường và phiên bản mã nguồn, tìm ra đường dẫn tái hiện thực tế ngắn nhất. Phân loại các lỗi thất bại hiện có trước: lỗi import/phụ thuộc không thể chứng minh khiếm khuyết nghiệp vụ; bài kiểm thử tái hiện được kỳ vọng là thất bại cũng không phải là "sửa xong lại thất bại thêm một lượt".

Chọn bước tiếp theo dựa trên sự khác biệt có thể quan sát:

| Điểm chưa chắc chắn | Hành động hữu ích |
| --- | --- |
| Lỗi xảy ra ở đâu | Thu hẹp phạm vi về điểm vào, biên, thay đổi trạng thái hoặc lời gọi tối thiểu |
| Do môi trường hay do triển khai | So sánh cấu hình/phiên bản/đầu vào thực tế, dùng lời gọi cô lập để loại trừ yếu tố môi trường |
| Đồng bộ hay điều kiện tranh chấp | Cố định đầu vào và thứ tự thời gian, kiểm tra yêu cầu cũ, hủy bỏ, lặp lại và các luồng đồng thời |
| Lỗi lúc xuất hiện lúc biến mất | Lưu giữ mẫu lỗi và điều kiện chạy, kiểm tra bộ nhớ đệm, tính ngẫu nhiên và vòng đời tài nguyên |
| Đã sửa nhưng vẫn thất bại | Đối chiếu giả thuyết sửa lỗi với đầu ra mới nhất, xác nhận thứ đang chạy đúng là mã mới/tạo tác mới |

Duy trì một số ít nguyên nhân ứng viên vẫn có thể bị bác bỏ, mỗi lần kiểm chứng cố gắng phân biệt chúng. Không sửa đồng thời nhiều biến không liên quan rồi dựa vào việc chạy qua ngẫu nhiên để chốt nguyên nhân gốc; khi loại trừ nguyên nhân cũng phải ghi lại bằng chứng tương ứng.

## Sửa lỗi phải thay đổi cơ chế gây lỗi

Trước khi bổ sung kiểm tra rỗng, hãy xác nhận ý nghĩa nghiệp vụ của giá trị; trước khi thêm cơ chế thử lại, hãy xác nhận thao tác có thể lặp lại được hay không; trước khi nuốt ngoại lệ, hãy xác nhận trách nhiệm xử lý lỗi. Gỡ bỏ kiểm tra hợp lệ, cố định giá trị trả về, ép xóa bộ nhớ đệm hoặc tăng độ trễ cực lớn — chỉ khi yêu cầu vốn dĩ như vậy và có bằng chứng hỗ trợ thì mới có thể là phương án đúng.

Chuyển mẫu lỗi thành kiểm chứng hồi quy có kỳ vọng độc lập: chứng minh hành vi cũ có vấn đề trước, rồi mới xác nhận kết quả sau khi sửa và các biên liên quan. Khi không thể chạy phiên bản cũ thì nêu trung thực, không được tạo giả nhật ký "thất bại trước khi sửa". Khi bản thân ca kiểm thử có lỗi, hãy viện dẫn hợp đồng để chỉnh sửa, thay vì cấm mọi chỉnh sửa đối với kiểm thử.

## Hội tụ và khôi phục

Liên tục theo dõi "sự thật đã xác nhận, nguyên nhân đã loại trừ, phạm vi vẫn chưa rõ". Khi cùng một hướng điều tra không cung cấp thêm thông tin mới, hãy chuyển sang lấy bằng chứng từ chuỗi lời gọi, luồng dữ liệu, cấu hình, tạo tác khi chạy hoặc thí nghiệm tối thiểu. Khi công cụ không tồn tại, không lấy được nhật ký hoặc dịch vụ bên ngoài không thể truy cập, hãy hoàn thành phần việc còn lại có thể thực hiện được và bàn giao các khoảng trống cụ thể.

Với các điểm dò tạm thời, chỉ giữ lại phần có giá trị bảo trì; sau khi gỡ bỏ các điểm dò làm ảnh hưởng hành vi thì kiểm chứng lại đường dẫn mục tiêu. Khi kết thúc, cần phân biệt giữa đã xác nhận nguyên nhân gốc và chỉ giảm nhẹ tạm thời, không coi việc lỗi ngẫu nhiên không xuất hiện nữa là đã sửa hoàn toàn.
