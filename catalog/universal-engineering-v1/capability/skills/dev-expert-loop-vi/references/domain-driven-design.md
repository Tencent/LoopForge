# Thiết kế hướng miền (Domain-Driven Design)

> Tệp này là tài liệu tham khảo bổ sung chuyên biệt về mô hình hóa miền của `dev-expert`, không tính là kỹ năng con độc lập và cũng không cung cấp điểm vào gọi tường minh qua `@`. Khi khớp các tín hiệu như "mô hình hóa miền / ngữ cảnh giới hạn / gốc tổng hợp / sự kiện miền / ngôn ngữ thống nhất / lớp chống tham nhũng / mô hình hóa quy tắc nghiệp vụ phức tạp / cô lập hệ thống kế thừa", đồng thời tác vụ là hệ thống nghiệp vụ phức tạp (đa miền con / thuật ngữ đa nghĩa / cộng tác liên ngữ cảnh), hãy nạp phối hợp theo nhu cầu cùng `software-project`, `spec-driven-development`, `architecture-decision`, `mysql-database`, `code-generation`. Không nạp reference này cho các script chủ yếu là CRUD / trang tiếp thị / công cụ nhỏ để tránh thiết kế quá mức (vi phạm nguyên tắc ưu tiên đơn giản của Karpathy).

## Phạm vi áp dụng

- Phù hợp: Hệ thống quy mô vừa và lớn có quy tắc nghiệp vụ phức tạp, thuật ngữ đa nghĩa, cộng tác liên miền con; tái cấu trúc tiệm tiến hệ thống kế thừa cần cô lập mô hình cũ và mới; yêu cầu thay đổi thường xuyên cần lõi miền ổn định để chống chọi biến động.
- Không phù hợp: Công cụ nhỏ / script / trang tiếp thị / trang quản trị đơn giản chủ yếu là CRUD, bảng dữ liệu đồng nhất với nghiệp vụ — dùng trực tiếp `mysql-database` + `code-generation` sẽ hiệu quả hơn.
- Tín hiệu nhận diện: Đối tượng nghiệp vụ ≥ 5 và có hiện tượng đồng âm khác nghĩa, liên kết quy tắc nghiệp vụ liên mô-đun ≥ 2, cần tích hợp với hệ thống kế thừa mà không muốn bị mô hình của nó làm ô nhiễm.

## Tra cứu nhanh khái niệm cốt lõi

| Khái niệm | Định nghĩa | Liên kết với các reference hiện có |
| ------------------------------- | ------------------------------------------------ | ------------------------------------------------------------- |
| Ngôn ngữ thống nhất (Ubiquitous Language) | Dùng chung một bộ thuật ngữ xuyên suốt từ yêu cầu → mã nguồn, loại bỏ hao hụt khi chuyển ngữ | Xuyên suốt Glossary của `project-memory-management`, là ràng buộc bắt buộc chứ không chỉ ghi chép |
| Thực thể (Entity) | Đối tượng có định danh duy nhất, định danh không đổi trong suốt vòng đời | Nhận diện thực thể trước khi thiết kế bảng trong `mysql-database` |
| Đối tượng giá trị (Value Object) | Không có định danh, được định nghĩa bởi giá trị thuộc tính, bất biến | Các khái niệm như số tiền/địa chỉ/tọa độ dùng đối tượng giá trị, giảm độ phức tạp của bảng và ORM |
| Gốc tổng hợp (Aggregate Root) | Cửa ngõ ranh giới nhất quán, bên ngoài chỉ được giữ tham chiếu tới gốc | Ranh giới giao dịch của `mysql-database`: một giao dịch chỉ sửa đổi một tổng hợp |
| Sự kiện miền (Domain Event) | Biểu thị sự thật đã xảy ra trong miền, dùng để tách rời các ngữ cảnh | Biểu đạt phía nghiệp vụ cho Scenario của `spec-driven-development` |
| Ngữ cảnh giới hạn (Bounded Context) | Ranh giới ngữ nghĩa của mô hình; cùng một thuật ngữ ở các ngữ cảnh khác nhau có thể mang nghĩa khác nhau | Bổ sung chiều ngữ nghĩa cho bước rà soát ranh giới mô-đun của `software-project` |
| Bản đồ ngữ cảnh (Context Map) | Mô tả mối quan hệ giữa các ngữ cảnh (như ACL / Nhân dùng chung / Khách hàng - Nhà cung cấp) | Bổ sung lựa chọn mẫu tích hợp cho `architecture-decision` |

## Quy trình thực thi

### Bước 1: Thiết lập ngôn ngữ thống nhất

- Trích xuất danh từ miền từ mô tả yêu cầu, xác nhận ý nghĩa với phía nghiệp vụ, loại bỏ đồng âm khác nghĩa / khác tên đồng nghĩa
- Ghi thuật ngữ vào Glossary của `project-memory-management`, chú thích rõ ngữ cảnh giới hạn trực thuộc
- Đặt tên trong mã nguồn phải nhất quán với ngôn ngữ thống nhất (`Order` trong ngữ cảnh bán hàng = đơn đặt hàng, trong ngữ cảnh vận chuyển = vận đơn, phải phân biệt tên gọi như `SalesOrder`/`ShipmentOrder`)

### Bước 2: Event Storming nhận diện sự kiện miền

- Dùng sự kiện miền để suy ngược quy trình nghiệp vụ: liệt kê trước "điều gì đã xảy ra" (OrderPlaced/PaymentReceived/OrderShipped), rồi nối thành quy trình
- Mỗi sự kiện ghi chú rõ: tác nhân kích hoạt, thực thể liên quan, tác động tiếp theo
- Tên sự kiện dùng thì quá khứ, biểu thị sự thật đã hoàn tất

### Bước 3: Nhận diện tổng hợp và gốc tổng hợp

- Phân nhóm theo "ranh giới nhất quán": các đối tượng bắt buộc nhất quán mạnh được gom vào cùng một tổng hợp, gốc là cửa ngõ truy cập từ bên ngoài
- Nguyên tắc thiết kế tổng hợp:
  - Ưu tiên tổng hợp nhỏ: một gốc tổng hợp + một số ít đối tượng giá trị / thực thể nội bộ, tránh tổng hợp lớn gây ra giao dịch lớn
  - Liên tổng hợp dùng tham chiếu (lưu ID) thay vì giữ trực tiếp đối tượng
  - Logic nghiệp vụ trong tổng hợp phải được quy tụ vào gốc hoặc thực thể nội bộ (mô hình giàu hành vi), cấm mô hình thiếu máu
  - Một giao dịch chỉ sửa đổi một tổng hợp; tính nhất quán liên tổng hợp dùng sự kiện miền + nhất quán cuối cùng

### Bước 4: Phân định ngữ cảnh giới hạn

- Chia tách theo ranh giới ngữ nghĩa, không chia theo tầng kỹ thuật: cùng một thuật ngữ ở các ngữ cảnh khác nhau có thể có mô hình khác nhau
- Ranh giới ngữ cảnh căn chỉnh theo nhóm phát triển / hệ thống con / đơn vị triển khai để thuận tiện tiến hóa độc lập
- Xuất danh mục ngữ cảnh: Tên ngữ cảnh / Ngôn ngữ miền cốt lõi / Giao diện đối ngoại / Các ngữ cảnh khác phụ thuộc vào

### Bước 5: Bản đồ ngữ cảnh và lựa chọn mẫu tích hợp

Với từng cặp ngữ cảnh tương tác, chọn mẫu tích hợp (cân nhắc theo quy trình `architecture-decision` kèm lập luận bác bỏ phương án khác):

| Mẫu | Tình huống áp dụng | Chi phí đánh đổi |
| ------------------------- | --------------------------------------------- | ------------------------------ |
| Lớp chống tham nhũng (ACL) | Kết nối hệ thống kế thừa / API bên ngoài không kiểm soát được, tránh bị mô hình của nó làm ô nhiễm | Thêm một lớp chuyển dịch, tăng độ phức tạp |
| Nhân dùng chung (Shared Kernel) | Nhiều ngữ cảnh bắt buộc phải dùng chung cùng một mô hình con | Thay đổi phần dùng chung cần nhiều bên phối hợp |
| Khách hàng - Nhà cung cấp | Thượng nguồn (Nhà cung cấp) phục vụ hạ nguồn (Khách hàng), hai bên có thể thương lượng | Cần cơ chế thương lượng, thượng nguồn áp đảo sẽ lấn át hạ nguồn |
| Tuân thủ (Conformist) | Hạ nguồn buộc phải tuân theo mô hình thượng nguồn | Hạ nguồn mất quyền tự chủ về mô hình |
| Đường ai nấy đi (Separate Ways) | Các ngữ cảnh không có liên kết thực tế, tiến hóa độc lập | Có thể mô hình hóa trùng lặp, nhưng tách rời triệt để |

### Bước 6: Hiện thực hóa mô hình miền

- Gốc tổng hợp đóng vai trò cửa ngõ giao dịch và nhất quán, bên ngoài thao tác đối tượng nội bộ thông qua phương thức của gốc
- Sự kiện miền được tạo ra bên trong phương thức của gốc tổng hợp, do dịch vụ ứng dụng / bộ phân phối sự kiện phát hành
- Dịch vụ ứng dụng điều phối tổng hợp, giao dịch, phát hành sự kiện; dịch vụ miền đảm nhận logic miền phi trạng thái liên tổng hợp
- Kho lưu trữ (Repository) cung cấp lưu trữ bền vững theo độ mịn của gốc tổng hợp, cấm kho lưu trữ kiểu JOIN liên tổng hợp
- Phối hợp với `code-generation`: mã nguồn sinh ra phải thể hiện mô hình giàu hành vi và ranh giới tổng hợp, cấm sinh ra mô hình thiếu máu + Service khổng lồ

### Bước 7: Kiểm chứng và kết tinh

- Dùng kiểm thử đơn vị bao phủ các phương thức của gốc tổng hợp cho quy tắc miền (không phụ thuộc cơ sở dữ liệu)
- Dùng kiểm thử tích hợp bao phủ luồng sự kiện cho cộng tác liên ngữ cảnh
- Kết tinh mô hình miền và thuật ngữ vào `project-memory-management` để làm chuẩn tham chiếu cho các thay đổi về sau

## Quy tắc kiến trúc

1. Một giao dịch chỉ sửa đổi một gốc tổng hợp; tính nhất quán liên tổng hợp dùng sự kiện miền + nhất quán cuối cùng, cấm giao dịch lớn liên tổng hợp.
2. Logic nghiệp vụ trong tổng hợp quy tụ vào đối tượng miền (mô hình giàu hành vi), cấm mô hình thiếu máu (thực thể chỉ có getter/setter).
3. Bên ngoài chỉ được giữ tham chiếu tới gốc tổng hợp, không được truy cập trực tiếp đối tượng nội bộ bên trong tổng hợp.
4. Tham chiếu liên tổng hợp chỉ lưu ID, cấm giữ trực tiếp đối tượng.
5. Sự kiện miền phát sinh ở tầng miền và phát hành ở tầng ứng dụng, cấm tầng miền phụ thuộc trực tiếp vào hiện thực của phần mềm trung gian truyền tin.
6. Lớp chống tham nhũng là hạng mục bắt buộc chứ không phải tùy chọn; khi kết nối hệ thống kế thừa / bên ngoài bắt buộc phải thiết lập, cấm để mô hình miền bị mô hình bên ngoài xâm nhập trực tiếp.
7. Ngôn ngữ thống nhất là ràng buộc cứng: đặt tên mã nguồn không khớp với Glossary được coi là khiếm khuyết, phải chặn ở giai đoạn `code-review`.
8. Tạo mới tổng hợp / ngữ cảnh phải có động lực nghiệp vụ thực tế, cấm mô hình hóa phỏng đoán (speculative) (hưởng ứng nguyên tắc ưu tiên đơn giản của Karpathy).

## Bẫy thường gặp và phản mẫu

| Tình huống | Rủi ro | Cách xử lý |
| ---------------------------- | ------------------------------------------ | --------------------------------------------------------- |
| Mô hình thiếu máu + Service khổng lồ | Logic nghiệp vụ phân tán, đối tượng miền biến thành DTO | Quy tụ hành vi vào gốc tổng hợp, Service chỉ làm điều phối |
| Giao dịch liên tổng hợp | Giao dịch lớn, tranh chấp khóa, ranh giới nhất quán mờ nhạt | Tách thành giao dịch nội bộ tổng hợp + nhất quán cuối cùng qua sự kiện miền |
| Tổng hợp lớn (một gốc gom hàng chục thực thể) | Giao dịch quá lớn, hiệu năng nạp kém | Tách thành tổng hợp nhỏ, liên tổng hợp dùng tham chiếu ID |
| Giữ trực tiếp đối tượng của ngữ cảnh bên ngoài | Mô hình phụ thuộc chặt, ranh giới ngữ cảnh mất hiệu lực | Chỉ lưu ID + chuyển dịch qua lớp chống tham nhũng |
| Phát hành sự kiện miền đồng bộ gây chặn | Giao dịch hoàn tác nhưng sự kiện đã phát đi, hoặc sự kiện lỗi làm sập luồng chính | Phát hành sau khi xác nhận giao dịch (như `DB::afterCommit` / điều phối sau giao dịch) |
| Ép buộc dùng tổng hợp / sự kiện cho tình huống CRUD | Thiết kế quá mức, vi phạm ưu tiên đơn giản | Tình huống ngoài phạm vi áp dụng đi thẳng qua `mysql-database` + `code-generation` |
| Nhân dùng chung phình to không kiểm soát | Nhiều ngữ cảnh bị trói chặt với nhau, khó thay đổi | Giới hạn nhân dùng chung ở tập con cực nhỏ và ổn định, phần còn lại đi qua ACL |
| Ngôn ngữ thống nhất chỉ ghi chép mà không ràng buộc | Trượt thuật ngữ, mô hình tách rời yêu cầu | Bắt buộc đối chiếu sự nhất quán giữa tên gọi và Glossary ở giai đoạn `code-review` |

## Các reference liên quan

| Điểm phối hợp | Giải thích |
| ----------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Rà soát ranh giới mô-đun bước 3.5 của `software-project` | Reference này cung cấp chiều ranh giới ngữ nghĩa (ngữ cảnh giới hạn), bổ trợ cho ranh giới kỹ thuật (phụ thuộc / giao diện / sở hữu dữ liệu); khi rà soát xét ngữ nghĩa trước rồi mới xét kỹ thuật |
| `mysql-database` | Nhận diện thực thể / đối tượng giá trị / gốc tổng hợp trước khi thiết kế bảng; ranh giới giao dịch căn chỉnh theo ranh giới tổng hợp |
| `spec-driven-development` | Scenario có thể biểu đạt bằng sự kiện miền; mô hình miền đóng vai trò sản phẩm cốt lõi của tầng Design trong spec |
| `architecture-decision` | Lựa chọn mẫu tích hợp bản đồ ngữ cảnh đi theo quy trình quyết định kiến trúc, kèm lập luận bác bỏ phương án khác |
| `code-generation` | Mã nguồn sinh ra phải thể hiện mô hình giàu hành vi và ranh giới tổng hợp; phân tầng dịch vụ ứng dụng / dịch vụ miền / kho lưu trữ |
| `code-review` | Rà soát mô hình thiếu máu, giao dịch liên tổng hợp, tính nhất quán ngôn ngữ thống nhất, thiếu lớp chống tham nhũng |
| `refactoring` | Tái cấu trúc hệ thống kế thừa ưu tiên thiết lập lớp chống tham nhũng rồi mới từng bước trích xuất mô hình miền |
| `project-memory-management` | Ghi ngôn ngữ thống nhất vào Glossary và chú thích ngữ cảnh trực thuộc; kết tinh mô hình miền thành bản ghi quyết định |

## Tiêu chuẩn chất lượng

- Ngữ cảnh giới hạn phải có ranh giới ngữ nghĩa rõ ràng và ngôn ngữ miền cốt lõi, không được chia tách theo tầng kỹ thuật
- Gốc tổng hợp phải là cửa ngõ ranh giới nhất quán, bên ngoài không được đi vòng qua gốc để truy cập đối tượng nội bộ
- Tính nhất quán liên tổng hợp phải lựa chọn tường minh giữa giao dịch hoặc nhất quán cuối cùng, cấm giao dịch liên tổng hợp ngầm định
- Ngôn ngữ thống nhất phải xuyên suốt từ yêu cầu → mã nguồn, Glossary nhất quán với cách đặt tên trong mã nguồn
- Kết nối hệ thống kế thừa / bên ngoài bắt buộc phải có lớp chống tham nhũng, mô hình miền không được để mô hình bên ngoài xâm nhập trực tiếp
- Quy tắc miền bắt buộc phải có kiểm thử đơn vị bao phủ (không phụ thuộc cơ sở dữ liệu)
- Không được ép buộc áp dụng mẫu DDD cho các tình huống đơn giản ngoài phạm vi áp dụng (hưởng ứng nguyên tắc ưu tiên đơn giản của Karpathy)

## Cơ chế lùi bước khi thất bại

> Quy chuẩn số lần thử lại xem thống nhất tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các mục khác biệt (mục tiêu lùi bước / lộ trình leo thang).

| Bước | Điều kiện thất bại | Mục tiêu lùi bước | Lộ trình leo thang khi không thể khôi phục |
| ---------------------- | ----------------------------------------------- | ------------------------------------ | --------------------------------------- |
| Bước 1: Thiết lập ngôn ngữ thống nhất | Phía nghiệp vụ giải thích thuật ngữ không rõ ràng hoặc có bất đồng | Liệt kê 2-3 cách hiểu, mời phía nghiệp vụ xác nhận | Đánh dấu thuật ngữ chờ xác nhận, tạm dùng tên giữ chỗ |
| Bước 2: Event Storming | Quy trình nghiệp vụ không thể nối thành chuỗi sự kiện | Quay lại Bước 1 để bổ sung đầy đủ ngôn ngữ thống nhất | Xuất danh sách điểm đứt gãy quy trình giao phía nghiệp vụ bổ sung |
| Bước 3: Nhận diện tổng hợp | Khó xác định ranh giới tổng hợp (không rõ nhất quán mạnh vs nhất quán cuối cùng) | Phân nhóm theo tần suất thay đổi và yêu cầu nhất quán, ghi chú giả định | Đi theo quy trình `architecture-decision` để quyết định ranh giới tổng hợp |
| Bước 4: Phân định ngữ cảnh giới hạn | Ranh giới ngữ cảnh xung đột với cấu trúc mô-đun / nhóm phát triển hiện có | Xuất danh sách xung đột ranh giới ngữ nghĩa vs ranh giới kỹ thuật | Giao kiến trúc sư / phía nghiệp vụ chốt phương án |
| Bước 5: Bản đồ ngữ cảnh | Khó lựa chọn giữa các mẫu tích hợp | Đi theo quy trình lập luận bác bỏ của `architecture-decision` | Kiểm chứng POC xong để người dùng chốt phương án |
| Bước 6: Hiện thực hóa mô hình miền | Xung đột với framework / ORM hiện có (như Eloquent thiên về mô hình thiếu máu) | Xuất điểm xung đột + phương án thỏa hiệp | Ghi chú giới hạn đã biết, một phần quy tụ nội bộ một phần điều phối |
| Bước 7: Kiểm chứng và kết tinh | Kiểm thử quy tắc miền khó cô lập khỏi cơ sở dữ liệu | Dùng kho lưu trữ trong bộ nhớ / Factory để cô lập | Đánh dấu các hạng mục kiểm thử chưa cô lập |
