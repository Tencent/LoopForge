# Tài liệu truyền tải tầm ảnh hưởng kỹ thuật (tech-influence)

> Chuyên mục tầng kỷ luật kỹ thuật: Chuyển hóa phán đoán kỹ thuật thành tài liệu **có thể được người khác đánh giá, tiếp nhận và thực thi**. Không thay thế `code-review` (duyệt diff) và `ai-coding-governance` (đặt quy tắc cho Agent).

**Kích hoạt**: RFC, đánh giá phương án kỹ thuật, đánh giá kiến trúc, tài liệu đánh giá, tiêu chuẩn kỹ thuật, quy chuẩn kỹ thuật, dự thảo quy chuẩn, chia sẻ kỹ thuật, thống nhất phương án, phương án liên nhóm, xử lý ý kiến đánh giá.

## Phạm vi áp dụng

- **Nạp vào**: Cần tạo tài liệu kỹ thuật cho **người khác** đánh giá hoặc tiếp nhận; cần thống nhất phương án giữa nhiều nhóm; cần chuẩn hóa các thỏa thuận thành quy chuẩn có thể kiểm tra được.
- **Bỏ qua**: Tài liệu mô tả triển khai chỉ dùng cho bản thân (đi theo `doc-generation`); kiểm duyệt trước khi hợp nhất cho một diff đơn lẻ (đi theo `code-review`).
- **Tuyên bố phạm vi**: Reference này chỉ tạo ra **tài liệu truyền tải và các thao tác trong quy trình đánh giá**; quyền quyết định của tổ chức, điều phối nguồn lực và quản lý nhân sự không nằm trong phạm vi — reference này giúp phán đoán **có thể được tiếp nhận**, chứ không ra quyết định thay cho tổ chức.

**Nguyên tắc thép**: Tài liệu đánh giá không có "Phương án thay thế" và "Lộ trình hoàn tác" thì không được gửi đi đánh giá.

## Quy trình thực hiện

### Bước 1: Xác định xem có cần RFC hay không

| Cần RFC | Không cần RFC |
| - | - |
| Tác động ≥ 2 nhóm hoặc ≥ 2 dịch vụ | Triển khai trong phạm vi một module đơn lẻ |
| Thay đổi hợp đồng công khai (API / cấu trúc bảng / định dạng cấu hình) | Tái cấu trúc nội bộ (không làm thay đổi hành vi hiển thị ra bên ngoài) |
| Không thể đảo ngược hoặc khó hoàn tác | Thay đổi có thể đảo ngược (mức "Có thể đảo ngược" trong bốn cấp độ khả năng đảo ngược của `architecture-decision`) |
| Cần người khác sắp xếp lịch phối hợp | Khép kín, một người có thể tự hoàn thành |

- Khớp bất kỳ dòng nào ở cột bên trái → thực hiện RFC; ngược lại thì triển khai trực tiếp, không tạo gánh nặng quy trình.
- Khi tiêu chí chưa rõ ràng, ưu tiên xét theo "Phạm vi ảnh hưởng": chưa nói rõ được sẽ ảnh hưởng đến ai → làm trước phần câu hỏi bắt buộc trước khi đánh giá ở Bước 3.

### Bước 2: Mẫu RFC 7 phần

| Phần | Nội dung | Tiêu chí đánh giá |
| - | - | - |
| 1 Bối cảnh | Trạng thái hiện tại + điểm neo thực tế (phiếu yêu cầu / chỉ số / sự cố) | Không được chỉ viết "hiện trạng chưa tốt" |
| 2 Vấn đề | Giải quyết vấn đề **đã xảy ra** nào | Đưa ra được ví dụ thực tế |
| 3 Phương án | Chi tiết đến chữ ký giao diện (interface signature) / cấu trúc bảng / luồng xử lý | Người khác có thể làm theo được |
| 4 Phương án thay thế và lý do loại bỏ | ≥ 2 phương án ứng viên + vì sao không chọn (định dạng đồng bộ với `architecture-decision.md`) | Trống → không được gửi đánh giá |
| 5 Phạm vi ảnh hưởng | Nhóm / dịch vụ / dữ liệu / người dùng bị ảnh hưởng, liệt kê từng mục | Không dùng cách diễn đạt chung chung kiểu "có thể ảnh hưởng một số module" |
| 6 Di trú và hoàn tác | Các bước di trú + thao tác hoàn tác + cửa sổ tương thích (tham chiếu xác định cửa sổ của `technical-strategy.md`) | Trống → không được gửi đánh giá |
| 7 Kết luận đánh giá | Đồng ý / Phản đối / Còn nghi vấn + người quyết định + ngày có hiệu lực | **Điền bổ sung sau khi đánh giá**, để trống coi như RFC chưa khép kín |

### Bước 3: 8 câu hỏi bắt buộc trước khi đánh giá kiến trúc

1. Nó giải quyết vấn đề **đã xảy ra** nào?
2. Nếu không làm thì sao? (Ưu tiên định lượng chi phí; nếu không thể định lượng thì giải thích định tính)
3. Các phương án thay thế là gì, vì sao không chọn?
4. Ảnh hưởng đến những nhóm / dịch vụ nào? Họ cần làm gì?
5. Mô hình dữ liệu thay đổi những gì? Thực hiện di trú và hoàn tác như thế nào?
6. Các chế độ lỗi là gì? Thiết kế hạ cấp / ngắt mạch / giới hạn tốc độ ra sao?
7. Kiểm chứng bằng cách nào? Loại bằng chứng là gì? Khi nào được coi là thành công?
8. Trong điều kiện nào sẽ đánh giá lại (điều kiện thu hồi)?

- Những câu chưa trả lời được cần đánh dấu "Chờ bổ sung" và ghi rõ cách thức hoàn thiện; **không được mang câu hỏi bỏ trống vào buổi đánh giá**.
- Câu 2, 3, 6 là các mục cốt lõi, thiếu bất kỳ mục nào đều coi như tài liệu chưa hoàn chỉnh.

### Bước 4: Cấu trúc dự thảo quy chuẩn kỹ thuật

| Phần | Nội dung | Tiêu chí đánh giá |
| - | - | - |
| Phạm vi áp dụng | Những module / ngôn ngữ / ngữ cảnh nào | Có thể liệt kê cụ thể, không dùng kiểu chung chung "mọi mã nguồn" |
| Điều khoản | Mỗi điều khoản một khẳng định | Thuộc một trong ba loại: **có thể grep / có thể lint / có thể kiểm thử** |
| Ngoại lệ | Trong trường hợp nào thì không áp dụng | Ngoại lệ phải kèm lý do và người phê duyệt |
| Cách thức kiểm tra | Kiểm tra như thế nào (lệnh / công cụ / kiểm tra ngẫu nhiên thủ công) | Đưa ra lệnh hoặc hạng mục kiểm tra cụ thể |

- Phản mẫu: "Mã nguồn cần giữ rõ ràng" không thể kiểm tra → viết lại thành "Mỗi hàm ≤ 50 dòng (có thể kiểm tra bằng lint)".
- Các điều khoản liên kết với tệp quy tắc của `ai-coding-governance.md`: điều khoản có thể kiểm tra được đưa trực tiếp thành mục quy tắc.

### Bước 5: Xử lý ý kiến đánh giá

| Ý kiến | Xử lý | Ghi nhận |
| - | - | - |
| Đồng ý | Tiếp thu và gộp vào phương án | Ghi vào Phần 7 của RFC |
| Phản đối | Hoặc sửa phương án, hoặc **phản hồi bằng văn bản** đối với lý do phản đối | Lưu trữ cả lý do phản đối lẫn nội dung phản hồi |
| Còn nghi vấn | Chuyển thành hạng mục cần kiểm chứng + cách kiểm chứng + người phụ trách | Đưa vào danh sách việc cần làm của RFC, không được âm thầm bỏ qua |

- Cấm dùng lý do "đã trao đổi riêng" để thay thế cho kết luận bằng văn bản; buổi đánh giá không có kết luận được coi là chưa hoàn thành.
- Kết luận đánh giá phải ghi rõ người quyết định (theo vai trò chứ không chỉ là tên người) và ngày có hiệu lực.

### Bước 6: Tích lũy và lưu trữ

- Sau khi RFC được chốt bản cuối và quy chuẩn được ban hành, lập chỉ mục vào bộ nhớ dự án (hai chế độ: Decision Record / Convention Capture).
- Cách thức kiểm tra các điều khoản quy chuẩn được chuyển giao cho phía kỹ thuật để chuẩn hóa (quy tắc lint / hạng mục kiểm tra CI / danh sách kiểm tra khi đánh giá).

## Định dạng đầu ra

```
## RFC: [标题]
1 背景：…  2 问题：…
3 方案：…  4 替代方案与反选：候选 A/B + 为何不选
5 影响面：团队 / 服务 / 数据 / 用户
6 迁移与回滚：步骤 + 回滚 + 兼容窗口
7 评审结论：同意/反对/存疑 + 决议人 + 生效日期

## 评审前必答 8 问
| # | 问题 | 答复 | 状态（已答/待补） |

## 规范草案
| 条款 | 可检查方式 | 例外 |
```

## Tiêu chuẩn chất lượng

- Tài liệu thiếu Phần 4 hoặc Phần 6 không được gửi đánh giá (nguyên tắc thép).
- Phạm vi ảnh hưởng phải liệt kê từng mục cụ thể, nghiêm cấm cách diễn đạt kiểu "có thể ảnh hưởng một số module".
- Điều khoản quy chuẩn phải kiểm tra được; điều khoản không kiểm tra được phải viết lại hoặc ghi rõ lý do miễn trừ.
- Cả ba loại ý kiến đánh giá (Đồng ý / Phản đối / Còn nghi vấn) đều phải có hướng xử lý bằng văn bản, không được âm thầm bỏ qua.
- Không được tuyên bố rằng reference này có thể thay thế cho quyết định của tổ chức hoặc quản lý nhân sự (tuyên bố phạm vi).

## Cơ chế hoàn lui khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu hoàn lui | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Có cần RFC không | Không thể xác định phạm vi ảnh hưởng | Thực hiện trước câu 4 bắt buộc ở Bước 3 (ảnh hưởng những nhóm nào) | Xử lý theo hướng "thận trọng đi theo RFC" và ghi chú rõ |
| Bước 2: RFC 7 phần | Không nghĩ ra phương án thay thế thứ 2 | Tham chiếu Bước 2 của `architecture-decision.md` (ít nhất 2 phương án thực tế) | Ghi chú "Triển khai hợp lý duy nhất", miễn trừ phần lý do loại bỏ và giải thích rõ |
| Bước 3: 8 câu hỏi bắt buộc | Không thể trả lời câu 6 (chế độ lỗi) | Tham chiếu `threat-modeling.md` để bổ sung phân tích chế độ lỗi | Ghi chú "Chờ bổ sung" và xác định rõ người chịu trách nhiệm hoàn thiện |
| Bước 4: Dự thảo quy chuẩn | Điều khoản không thể chuyển thành hạng mục có thể kiểm tra | Hạ cấp xuống thành "Hạng mục trong danh sách kiểm tra đánh giá + tần suất kiểm tra ngẫu nhiên thủ công" | Ghi chú "Không thể kiểm tra tự động", đưa vào kiểm toán thủ công |
| Bước 5: Xử lý ý kiến | Không thể phản hồi ý kiến phản đối | Giữ lại bản ghi phản đối + ghi chú chưa đạt được đồng thuận | Trình lên người quyết định để phân xử, không được âm thầm thúc đẩy tiếp |
| Bước 6: Tích lũy và lưu trữ | Bộ nhớ dự án không khả dụng | Xuất ra tệp cục bộ và ghi chú chưa được tích lũy lưu trữ | Nhắc người dùng tự lưu thủ công |

> Thống nhất tiêu chuẩn số lần thử lại xem mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các mục khác biệt (mục tiêu hoàn lui / lộ trình leo thang).

## Reference liên quan

- **architecture-decision** (Quyết định kiến trúc) — Nguồn định dạng lập luận loại bỏ phương án cho Phần 4 của RFC
- **technical-strategy** (Chiến lược và tiến hóa kỹ thuật) — Tài liệu mang thông báo ngừng hỗ trợ và giai đoạn di trú
- **ai-coding-governance** (Quản trị lập trình AI) — Liên kết các điều khoản quy chuẩn thành quy tắc mà Agent có thể kiểm tra
- **doc-generation** (Tạo tài liệu) — Tài liệu chỉ sử dụng nội bộ đi theo reference này
- **project-memory-management** (Quản lý bộ nhớ dự án) — Lập chỉ mục và lưu trữ RFC cùng quy chuẩn
- **production-readiness** (Sẵn sàng cho sản xuất) — Liên kết phần phát hành / hoàn tác ở Phần 6 của RFC với PRR
