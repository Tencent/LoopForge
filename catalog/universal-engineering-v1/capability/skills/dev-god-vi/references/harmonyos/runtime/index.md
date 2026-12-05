# Sự cố runtime HarmonyOS: Chẩn đoán theo bằng chứng

Dùng khi biên dịch đã thông qua nhưng xảy ra crash, thoát đột ngột, màn hình trắng, ngoại lệ chưa được bắt hoặc lỗi tương tác. Chỉ đọc mục lục này và chuyên đề khớp tương ứng; lỗi biên dịch quay lại hướng dẫn chính về HarmonyOS. Chuỗi lỗi dùng để thu hẹp ứng viên, không thể tự chứng minh nguyên nhân gốc.

## Thu thập bằng chứng hợp lệ tối thiểu trước

1. Khi đã có log, stack trace hoặc trang lỗi rõ ràng thì dùng các bằng chứng này trước, không thu thập lại log toàn thiết bị. Ghi nhận thời điểm ngoại lệ, thao tác kích hoạt, gói cài đặt/phiên bản build và OS/SDK; chỉ trích xuất khung thời gian liên quan, ẩn tài khoản, token và dữ liệu nghiệp vụ.
2. Khi cần bằng chứng từ thiết bị, tiếp tục sử dụng công cụ thiết bị, `hdc` và khả năng ghi log hiện có của dự án hoặc máy chủ, không yêu cầu bọc thêm CLI hay trình phân tích Node. Thiết bị đích ưu tiên kế thừa thiết bị người dùng đã chỉ định; nếu có nhiều thiết bị và không thể xác định từ ngữ cảnh thì mới hỏi lại, không tùy tiện chọn thiết bị đầu tiên.
3. Tên gói phải đối chiếu từ cấu hình ứng dụng thực tế của dự án (thường là `AppScope/app.json5`) và sản phẩm đang cài đặt hiện tại, không được đoán bằng vendor, tên module hoặc tên gói mẫu. Lệnh thu thập, quyền và đường dẫn faultlog lấy theo trợ giúp của công cụ hiện hành và thiết bị thực tế, không hardcode đường dẫn máy người dùng.
4. Căn khớp tiến trình/tên gói đích, thời gian, phiên bản, rồi mới trích xuất `Reason`, loại lỗi, message đầy đủ, code (nếu có), stack trace của ứng dụng, luồng và ngữ cảnh cần thiết. Stack bị làm rối hoặc bản release cần symbol/SourceMap tương ứng với bản build đó; ánh xạ của bản build sai không thể làm bằng chứng.
5. Không có log ngoại lệ không đồng nghĩa không có vấn đề. Với tình trạng màn hình trắng/giật lag, kiểm tra cục bộ dọc theo trang, vòng đời, kết xuất, mạng, luồng hoặc thay đổi gần đây do người dùng cung cấp; không gán ép lỗi không phải crash vào JSError, cũng không dừng toàn bộ phân tích chỉ vì thiếu công cụ thu thập.

## Lối vào theo nhu cầu

| Manh mối | Đọc |
| --- | --- |
| Chưa phân loại, stack hỗn hợp, ArrayBuffer, Map, AggregateError, TerminationError | [Bảng tổng hợp mẫu lỗi](fault-mode-library.md) |
| Tham chiếu, khởi tạo, Provide/Consume | [ReferenceError](referenceerror_patterns.md) |
| Giá trị rỗng, không thể gọi, tuần tự hóa vòng tròn, đối tượng N-API | [TypeError](typeerror_patterns.md) |
| Ngoại lệ API như ngữ cảnh UI, Web, cửa sổ, cơ sở dữ liệu, tài nguyên | [Error / API framework](error_patterns.md) |
| Lỗi giao diện nghiệp vụ như tham số, quyền, trạng thái, URL/XML | [BusinessError](businesserror_patterns.md) |
| JSON hoặc đầu vào phân tích động | [SyntaxError](syntaxerror_patterns.md) |
| Độ dài mảng, stack đệ quy | [RangeError](rangeerror_patterns.md) |
| Cấp phát thất bại, tăng trưởng bộ nhớ | [OutOfMemoryError](outofmemoryerror_patterns.md) |
| Mã hóa/giải mã URI | [URIError](urierror_patterns.md) |

## Bằng chứng → Ứng viên → Sửa tối thiểu → Kiểm chứng lại

- Tách biệt giữa "log thực sự hiển thị gì" và "suy đoán do đâu mà ra". Stack ứng dụng là điểm khởi đầu để đọc mã nguồn; frame trên cùng của framework, mã lỗi số giống nhau hoặc khớp từ khóa đều không thể tự mình kết luận trách nhiệm.
- Kiểm tra lời gọi gần sự cố nhất, nguồn gốc giá trị, thứ tự bất đồng bộ và vòng đời đối tượng, liệt kê một phép kiểm tra có thể phân biệt các ứng viên. Hành vi API đặc thù của SDK, mã lỗi và decorator tra cứu theo tài liệu chính thức cùng khai báo tương ứng với phiên bản dự án; kho này không phải danh sách nguyên nhân gốc đóng kín.
- Sửa tại ranh giới sở hữu dữ liệu hoặc vòng đời đó. Không được che giấu sự cố bằng cách nuốt ngoại lệ toàn cục, trì hoãn tùy tiện, thử lại không giới hạn, âm thầm sửa dữ liệu hoặc tùy ý đổi framework định tuyến. Việc bắt lỗi phải tạo ra trạng thái khôi phục rõ ràng và giữ lại thông tin chẩn đoán cần thiết.
- Kiểm chứng lại các bước ban đầu và ranh giới liền kề: cùng trang/thao tác, chuyển nền trước/sau hoặc hủy rồi vào lại, thao tác lặp lại và các trường hợp tương tự. Phân biệt rõ giữa chỉnh sửa mã, biên dịch thành công, cài đặt thành công và kết quả tái hiện trên thiết bị; nếu không có thiết bị thì chỉ báo cáo đến cấp độ đã hoàn thành.
- Bằng chứng mạnh: log đầy đủ của cùng một bản build, lời gọi ứng dụng và giá trị/vòng đời có thể đối chứng lẫn nhau và tái hiện được; trung bình: khớp mẫu nhưng thiếu giá trị then chốt hoặc ánh xạ; yếu: chỉ có mảnh vụn/triệu chứng. Dù ở mức độ nào cũng không được tuyên bố "đã xác minh bản sửa" khi chưa kiểm chứng lại.

Bàn giao ngắn gọn: `Điều kiện kích hoạt → Bằng chứng then chốt → Ứng viên nguyên nhân gốc và cách xác nhận → Thay đổi → Kiểm chứng lại thực tế và khoảng trống còn lại`. Tái sử dụng các bằng chứng hợp lệ vẫn áp dụng được cho mã nguồn/thiết bị hiện tại.

## Nguồn và ranh giới

Ngày 2026-10-08 tổng hợp dựa trên chín tệp tri thức trong `hmos-runtime-fix-skill/reference/` trên máy cục bộ của người dùng, và đối chiếu với quy trình ưu tiên bằng chứng của `arkts-runtime-fix` cũ. Giữ nguyên tên tệp nguồn để tiện truy vết; không đưa vào tệp đầu vào, script thu thập/phân tích, dữ liệu đánh giá hoặc hướng dẫn cài đặt công cụ của nó.

Nguồn tri thức được ghi nhận tại lối vào thượng nguồn là [HarmonyOS_Skills / hmos-jscrash-analysis](https://gitcode.com/HarmonyOS_Skills/harmonyos-agent-skills/tree/main/03-solutions/quality/stability/hmos-jscrash-analysis). Lần này sử dụng tư liệu cục bộ do người dùng cung cấp; nguồn tích hợp và ranh giới thích ứng xem tại [Tài liệu nguồn](../sources.md).

Các tài liệu này là hướng dẫn chẩn đoán, không phải phương án sửa lỗi đã được xác minh trên mọi phiên bản HarmonyOS, thiết bị và API.
