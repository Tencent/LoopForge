# Nguồn tài liệu HarmonyOS và ranh giới sử dụng

Mô-đun tri thức này được tổng hợp vào ngày 2026-10-08 dựa trên tài liệu cục bộ do người dùng cung cấp, đóng vai trò tài liệu tham khảo theo nhu cầu cho Thần Lập Trình, không đăng ký vai trò độc lập hoặc Skill bổ sung.

| Tài liệu nguồn | Nội dung được gói này sử dụng | Cách thức điều chỉnh |
| --- | --- | --- |
| `hmos-arkui-develop-skill` | [Thẻ ArkUI API và quy tắc mã hóa](arkui/index.md) | Giữ nguyên cấu trúc tra cứu theo chủ đề, hiệu chỉnh các lỗi đã xác nhận, xung đột và quy tắc ép buộc quá mức; không sao chép thêm một điểm vào điều phối tổng khác |
| `arkts-error-fixes`, có tham khảo `arkts-grammar-standards` / `arkui-knowledge` | [Chẩn đoán lỗi biên dịch](compile-errors.md) | Sắp xếp lộ trình sửa lỗi theo bằng chứng lỗi, loại bỏ các phép ép kiểu chưa được SDK mục tiêu xác thực và các mẫu lỗi thời |
| Tri thức lỗi của `hmos-runtime-fix-skill` | [Chẩn đoán runtime](runtime/index.md) | Giữ nguyên tra cứu theo triệu chứng, phân biệt giữa nguyên nhân ứng viên và nguyên nhân gốc rễ đã được chứng thực; không bao gồm bộ thu thập, bộ thực thi hoặc logic cài đặt từ thượng nguồn |

Tài liệu phiên bản mới đến từ bộ kỹ năng cục bộ của người dùng, phiên bản của bộ này được gắn nhãn là `0.2.1`; nhãn của từng thư mục con là tên kỹ năng, không thể dựa vào đó để suy ra số phiên bản độc lập hoặc phiên bản HarmonyOS SDK áp dụng. Tài liệu phiên bản cũ không có số phiên bản thống nhất có thể kiểm chứng. Tuyên bố này không khẳng định tên cũ và tên mới cấu thành quan hệ di chuyển chính thức.

Điểm vào thượng nguồn cho phần runtime ghi rõ tri thức đến từ [hmos-jscrash-analysis của HarmonyOS Skills](https://gitcode.com/HarmonyOS_Skills/harmonyos-agent-skills/tree/main/03-solutions/quality/stability/hmos-jscrash-analysis). Các API/quy tắc còn lại lấy nguồn từ các tệp đã cung cấp, không mạo nhận toàn bộ gói tổng hợp đã được Huawei chứng nhận. Tuyên bố gốc và các liên kết thượng nguồn có thể đối chiếu được giữ nguyên theo nội dung, không đổi tên tài liệu bên thứ ba thành nguyên tác của sản phẩm này, và cũng không dùng tài liệu này để cấp phép riêng cho nội dung của bên thứ ba.

Mô-đun này bổ sung thêm việc phân luồng giữa giai đoạn biên dịch và runtime, đọc theo nhu cầu, đối chiếu phiên bản môi trường và yêu cầu kiểm chứng lại thực tế. Các ví dụ và thẻ tham số trong tài liệu chưa được đo kiểm từng mục trên toàn bộ SDK, thiết bị hoặc máy chủ lưu trữ; khi có xung đột, hãy định vị khai báo SDK của dự án hiện tại cùng tài liệu chính thức tương ứng, điều chỉnh cách sử dụng cho tác vụ hiện tại, không được áp đặt thẻ bằng cách xóa kiểm tra hợp lệ hoặc đổi sang SDK mới. Phải lưu giữ bằng chứng riêng biệt cho việc build thành công, cài đặt thành công và tương tác trang mục tiêu đạt yêu cầu.
