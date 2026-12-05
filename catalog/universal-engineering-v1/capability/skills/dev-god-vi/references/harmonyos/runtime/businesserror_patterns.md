# BusinessError: Lỗi API

Biên soạn lại từ tệp kiến thức cùng tên ở thượng nguồn; trước tiên tuân thủ [Quy ước về bằng chứng và nguồn](index.md).

Trước tiên hãy xác nhận **module cụ thể, API, SDK, code, message và ngăn xếp lời gọi (call stack)**. BusinessError cho biết API báo lỗi, xuất hiện đơn lẻ không chứng minh tiến trình bị sập; cùng một mã số phải được giải thích theo bảng mã lỗi của chính API đó. Dưới đây chỉ là các đầu mối được thu thập từ thượng nguồn, không phải toàn bộ nguyên nhân.

| Đầu mối | Khả năng và xác nhận | Sửa lỗi tối thiểu | Kiểm tra lại |
| --- | --- | --- | --- |
| `Parameter error` | Kiểu/phạm vi tham số, thiếu mục bắt buộc hoặc sai nạp chồng (overload); kiểm tra đối số thực tế | Sửa khế ước tại ranh giới đầu vào và xử lý đầu vào không hợp lệ | Hợp lệ, thiếu mục, giá trị biên và sai kiểu |
| Văn bản liên quan đến JSON hoặc `SyntaxError` nội bộ | API/nghiệp vụ có thể đã bọc lỗi phân tích cú pháp, không thể dựa vào văn bản để xác định bên nào ném lại lỗi | Kiểm tra vị trí bọc lỗi và nguồn đầu vào gốc, xử lý lỗi phân tích cú pháp nhưng vẫn giữ lại nguyên nhân | Phản hồi bình thường, bị cắt cụt, không phải JSON |
| `unterminated entity ref` | Thực thể hoặc chuỗi thoát trong chuỗi phân tích XML/HTML có thể không đầy đủ | Sửa phía tạo dữ liệu theo định dạng và bộ tuần tự hóa thực tế, tránh thoát ký tự hai lần | Ký tự đặc biệt, đầu vào đã thoát ký tự, thực thể hợp lệ |
| `Invalid Url string` / `Invalid Uri string` (ví dụ thượng nguồn gồm `10200002`) | URL/URI API hiện tại không chấp nhận đầu vào đó | Đối chiếu bộ phân tích cú pháp được dùng, dạng thức được phép và quy tắc mã hóa; không thể đánh đồng kết luận một vị trí phân đoạn nào đó là bất hợp lệ | Dạng tương đối/tuyệt đối thực tế được hỗ trợ, ký tự tiếng Trung, phân đoạn, dấu phần trăm |
| code/message khác | Quyền hạn, năng lực hệ thống, trạng thái dịch vụ, vòng đời đối tượng vẫn là các khả năng cần xét | Tra cứu khế ước API cụ thể của SDK này, xác minh điều kiện tiên quyết; không quy mọi lỗi về lỗi tham số | Luồng thành công và trạng thái bị từ chối/không khả dụng |

Nếu API trả về rejected Promise, hãy xử lý lỗi bất đồng bộ tương ứng; `try-catch` đồng bộ không thể tự động bắt trạng thái từ chối bất đồng bộ chưa được chờ. Sau khi sửa, hãy xác minh trạng thái có thể phục hồi của nghiệp vụ và đường dẫn từng gây sập ban đầu, không chỉ kiểm tra xem log có còn xuất ra nữa hay không.
