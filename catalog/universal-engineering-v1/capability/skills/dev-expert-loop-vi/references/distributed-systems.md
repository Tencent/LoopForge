# Thiết kế hệ thống phân tán (distributed-systems)

Tài liệu reference này là chuyên đề thiết kế hệ thống phân tán, bao quát các vấn đề về tính nhất quán, giao dịch (transaction), tính lũy đẳng (idempotency) và điều phối trong các kịch bản liên dịch vụ/liên máy chủ/liên cơ sở dữ liệu. Tài liệu bổ trợ cho quyết định NFR của `code-generation` (khía cạnh đồng thời/race condition) — quyết định NFR bao quát xử lý đồng thời trên một máy đơn lẻ, còn tài liệu reference này bao quát xử lý đồng thời phân tán và tính nhất quán liên dịch vụ.

## Phạm vi áp dụng

- **Nạp**: Phối hợp đa dịch vụ / giao dịch liên cơ sở dữ liệu / hướng thông điệp (message-driven) / khóa phân tán (distributed lock) / kiến trúc hướng sự kiện (event-driven)
- **Bỏ qua**: CRUD trên một máy đơn lẻ và một cơ sở dữ liệu (dùng trực tiếp `code-generation` + `mysql-database`); không có bài toán nhất quán liên dịch vụ (tránh thiết kế quá mức, đồng điệu với nguyên tắc ưu tiên sự đơn giản của Karpathy)

## Tra cứu nhanh khái niệm cốt lõi

| Khái niệm | Định nghĩa | Quyết định then chốt |
| - | - | - |
| Định lý CAP | Tam giác Nhất quán (Consistency) / Sẵn sàng (Availability) / Chịu lỗi phân vùng (Partition Tolerance); hệ thống phân tán tối đa chỉ đáp ứng đồng thời hai yếu tố | Đa số nghiệp vụ chọn AP + nhất quán cuối cùng (eventual consistency); lĩnh vực tài chính yêu cầu nhất quán mạnh chọn CP |
| Giao dịch phân tán | Đảm bảo tính nhất quán dữ liệu liên dịch vụ/liên cơ sở dữ liệu | 2PC (nhất quán mạnh/gây nghẽn) / TCC (xâm lấn nghiệp vụ) / Saga (bù trừ) / Bảng thông điệp cục bộ (nhất quán cuối cùng) |
| Tính nhất quán cuối cùng | Chấp nhận không nhất quán tạm thời, đạt được sự nhất quán thông qua xử lý bất đồng bộ | Hướng sự kiện / CDC / đối soát định kỳ |
| Tính lũy đẳng (Idempotency) | Gọi lặp lại không gây ra tác dụng phụ | Khóa lũy đẳng / ràng buộc duy nhất / bảng khử trùng lặp / máy trạng thái |
| Khóa phân tán | Điều phối loại trừ lẫn nhau liên tiến trình | Redis (ưu tiên hiệu năng) / Zookeeper (ưu tiên độ tin cậy) / khóa cơ sở dữ liệu (ưu tiên đơn giản) |

## Quy trình thực thi

### Bước 1: Nhận diện kịch bản phân tán

Đánh giá xem có rơi vào các đặc trưng phân tán hay không:
- Gọi liên dịch vụ (Dịch vụ đơn hàng → Dịch vụ tồn kho → Dịch vụ thanh toán)
- Liên cơ sở dữ liệu / phân mảnh cơ sở dữ liệu liên bảng (sharding)
- Hướng thông điệp (MQ / event bus)
- Nhiều instance ghi đồng thời vào cùng một tài nguyên

Không có các đặc trưng trên → Thoát khỏi tài liệu reference này, đi theo phương án máy đơn lẻ.

### Bước 2: Lựa chọn CAP

| Đặc trưng nghiệp vụ | Lựa chọn | Lý do |
| - | - | - |
| Tài chính / tồn kho / số dư tài khoản | CP (nhất quán mạnh) | Không nhất quán sẽ gây thất thoát tiền trực tiếp |
| Nội dung / mạng xã hội / chỉ mục tìm kiếm | AP (nhất quán cuối cùng) | Có thể chấp nhận không nhất quán tạm thời, ưu tiên tính sẵn sàng |
| Luân chuyển trạng thái đơn hàng | Kết hợp (trạng thái then chốt dùng CP, trạng thái không then chốt dùng AP) | Phân cấp theo độ mịn nghiệp vụ |

### Bước 3: Lựa chọn mô hình giao dịch

| Mô hình | Tính nhất quán | Chi phí đánh đổi | Kịch bản áp dụng |
| - | - | - | - |
| 2PC | Nhất quán mạnh | Gây nghẽn / hiệu năng kém / điểm lỗi đơn tại bộ điều phối | Cùng cơ sở dữ liệu liên bảng, số lượng ít liên cơ sở dữ liệu |
| TCC | Nhất quán mạnh | Mức độ xâm lấn nghiệp vụ lớn (ba giao diện Try/Confirm/Cancel) | Tiền tệ / tồn kho cần nhất quán mạnh |
| Saga | Nhất quán cuối cùng | Logic bù trừ phức tạp | Điều phối nghiệp vụ luồng dài |
| Bảng thông điệp cục bộ | Nhất quán cuối cùng | Cần gửi thông điệp tin cậy + tiêu thụ lũy đẳng | Kịch bản tách ghép bất đồng bộ |

Việc lựa chọn phải đi qua `architecture-decision` để xuất ra bản ghi quyết định, bao gồm cả lập luận phản biện các phương án bị loại.

### Bước 4: Thiết kế tính lũy đẳng

Mọi thao tác ghi đều phải có tính lũy đẳng (việc thử lại qua mạng là không thể tránh khỏi):
- **Khóa lũy đẳng**: Dùng định danh duy nhất nghiệp vụ (mã đơn hàng + loại thao tác) làm khóa lũy đẳng
- **Ràng buộc duy nhất**: Dùng chỉ mục duy nhất (unique index) của cơ sở dữ liệu làm lớp chốt chặn cuối cho việc ghi lặp
- **Máy trạng thái**: Luân chuyển trạng thái chỉ cho phép tiến tới, yêu cầu lặp lại chạm trạng thái kết thúc thì trả về trực tiếp
- **Bảng khử trùng lặp**: Tra cứu bảng khử trùng lặp trước khi xử lý, ghi vào bảng sau khi xử lý xong

### Bước 5: Bù trừ và khôi phục (Rollback)

- **Bù trừ Saga**: Mỗi bước thao tác thuận phải có thao tác bù trừ tương ứng
- **Bù trừ lũy đẳng**: Bản thân thao tác bù trừ phải có tính khả tái nhập (reentrant, vì bù trừ có thể thất bại và thử lại)
- **Chiến lược thử lại**: Lùi lũy thừa (exponential backoff) + giới hạn số lần tối đa + hàng đợi thư chết (DLQ)
- **Can thiệp thủ công**: Thông điệp trong hàng đợi thư chết được chuyển sang xử lý thủ công, không âm thầm loại bỏ

### Bước 6: Khả năng quan sát (Observability)

- **Truy vết phân tán**: TraceId xuyên suốt toàn bộ chuỗi gọi
- **Nhật ký lũy đẳng**: Ghi lại trạng thái khớp (hit) / trượt (miss) của khóa lũy đẳng
- **Cơ chế đối soát**: Kịch bản nhất quán cuối cùng bắt buộc phải có đối soát định kỳ, phát cảnh báo khi phát hiện sai lệch

### Bước 7: Kiểm chứng và tích lũy

- Kiểm thử các kịch bản đồng thời / lặp lại / sai thứ tự / lỗi cục bộ (liên kết với `test-generation`)
- Lưu trữ bản ghi quyết định phân tán vào bộ nhớ dự án (liên kết với `project-memory-management`)

## Quy tắc kiến trúc

1. Giao dịch liên dịch vụ phải lựa chọn mô hình một cách tường minh, nghiêm cấm giả định ngầm rằng "sẽ thành công"
2. Thao tác ghi bắt buộc phải lũy đẳng (việc thử lại qua mạng là không thể tránh khỏi)
3. Tính nhất quán cuối cùng bắt buộc phải có cơ chế đối soát, không được "phát sự kiện xong là bỏ mặc"
4. Khóa phân tán bắt buộc phải thiết lập thời gian hết hạn (timeout) + định danh bên nắm giữ, nghiêm cấm bế tắc (deadlock)
5. Bù trừ bắt buộc phải có tính khả tái nhập (bản thân bù trừ có thể thất bại và thử lại)
6. Nghiêm cấm giao dịch lớn liên dịch vụ, phải tách thành giao dịch cục bộ + sự kiện
7. Sự kiện phải có thứ tự hoặc chịu được sai thứ tự, phía tiêu thụ (consumer) bắt buộc phải lũy đẳng

## Cạm bẫy thường gặp

| Cạm bẫy | Hậu quả | Cách phòng tránh |
| - | - | - |
| Dùng giao dịch cơ sở dữ liệu liên dịch vụ | 2PC gây nghẽn / hiệu năng kém / mất khả dụng | Dùng Saga hoặc bảng thông điệp cục bộ |
| Quên tính lũy đẳng | Thử lại dẫn đến trừ tiền lặp / đặt đơn lặp | Khóa lũy đẳng + ràng buộc duy nhất |
| Mất sự kiện mà không hay biết | Dữ liệu không nhất quán mà không có cảnh báo | Lưu trữ sự kiện + cơ chế đối soát |
| Khóa phân tán không đặt thời gian hết hạn | Bên nắm giữ sập → bế tắc (deadlock) | Thời gian hết hạn + định danh bên nắm giữ + gia hạn kiểu watchdog |
| Bù trừ không khả tái nhập | Bù trừ thất bại → dữ liệu bị kẹt | Bù trừ lũy đẳng + thử lại + hàng đợi thư chết |
| Giao dịch lớn liên dịch vụ | Tranh chấp khóa / quá thời gian (timeout) / sụp đổ dây chuyền (avalanche) | Tách giao dịch cục bộ + tách ghép bằng sự kiện |
| Không xử lý sự kiện sai thứ tự | Loạn trạng thái (ví dụ hủy trước rồi mới thanh toán) | Số phiên bản / dấu thời gian / chốt chặn máy trạng thái |

## Các reference liên quan

| Điểm phối hợp | Mô tả |
| - | - |
| `code-generation` | Bổ sung khía cạnh phân tán cho quyết định NFR; mã sinh ra phải thể hiện tính lũy đẳng / bù trừ / thời gian hết hạn khóa |
| `architecture-decision` | Lựa chọn mô hình giao dịch / mô hình nhất quán / CAP đi theo quy trình quyết định kiến trúc, kèm lập luận phản biện phương án bị loại |
| `mysql-database` | Ranh giới giao dịch cục bộ, khóa cơ sở dữ liệu, chốt chặn cuối bằng ràng buộc duy nhất |
| `api-design` | Thiết kế giao diện lũy đẳng, ngữ nghĩa thử lại, giao ước tác vụ dài Init-Step-Poll |
| `test-generation` | Kiểm thử kịch bản phân tán (đồng thời / sai thứ tự / lặp lại / lỗi cục bộ) |
| `code-review` | Rà soát việc thiếu tính lũy đẳng / bù trừ không khả tái nhập / khóa không có thời gian hết hạn / sự kiện không có đối soát |
| `domain-driven-design` | Tính nhất quán cuối cùng liên aggregate, hướng sự kiện miền (domain event), ánh xạ giữa các bounded context |
| `project-memory-management` | Lưu trữ bản ghi quyết định mô hình giao dịch phân tán / lựa chọn CAP |

## Tiêu chuẩn chất lượng

- Việc lựa chọn mô hình giao dịch phải dựa trên đánh đổi CAP, không được mặc định "nhất quán mạnh"
- Tính lũy đẳng phải bao phủ mọi thao tác ghi, không được "lũy đẳng một phần"
- Bù trừ phải có tính khả tái nhập, không được "bù trừ một lần là hỏng"
- Tính nhất quán cuối cùng phải có đối soát, không được "gửi xong là mặc kệ"
- Khóa phân tán phải phòng chống bế tắc (thời gian hết hạn + bên nắm giữ + gia hạn)
- Các kịch bản đơn giản ngoài phạm vi áp dụng không được áp đặt mô hình phân tán (đồng điệu với nguyên tắc ưu tiên sự đơn giản của Karpathy)

## Cơ chế lùi dự phòng khi thất bại


> Quy chuẩn số lần thử lại thống nhất xem tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`; bảng này chỉ liệt kê các mục khác biệt (Mục tiêu lùi dự phòng / Lộ trình leo thang).

| Bước | Điều kiện thất bại | Mục tiêu lùi dự phòng | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 2: Lựa chọn CAP | Nghiệp vụ không thể chấp nhận bất kỳ sự không nhất quán nào | Đi qua `architecture-decision` để đánh giá chi phí của 2PC | Chuyển người dùng quyết định cuối cùng |
| Bước 3: Mô hình giao dịch | Logic bù trừ Saga phức tạp không thể triển khai | Hạ cấp xuống bảng thông điệp cục bộ + nhất quán cuối cùng | Đánh dấu giới hạn, một phần nhất quán mạnh và một phần nhất quán cuối cùng |
| Bước 4: Thiết kế tính lũy đẳng | Không có khóa lũy đẳng tự nhiên | Dùng định danh duy nhất nghiệp vụ hoặc sinh khóa lũy đẳng UUID | Tham vấn phía nghiệp vụ để xác nhận định danh duy nhất |
| Bước 5: Thiết kế bù trừ | Bù trừ không thể lũy đẳng | Hàng đợi thư chết + can thiệp thủ công | Đánh dấu cần đối soát thủ công, không tự động thử lại |
| Bước 6: Khả năng quan sát | Không có hạ tầng truy vết / đối soát | Xuất danh mục hạ tầng cần xây dựng bổ sung | Đánh dấu "Khả năng quan sát chưa đủ", đề xuất bổ sung sau |
