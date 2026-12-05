# Quyết định Kiến trúc (Architecture Decision)

Tài liệu reference này là mẫu quyết định kiến trúc tối thiểu dùng chung, bao phủ mọi tình huống cân nhắc lựa chọn phương án (phương án kiến trúc / tách module / lựa chọn phương án triển khai). Tài liệu này bổ trợ cho `tech-selection` (lựa chọn ở cấp tech stack) và `spec-driven-development` (cấp Spec), không định nghĩa trùng lặp quy trình quyết định.

## Yêu cầu đầu vào

1. **Điểm quyết định** (bắt buộc): Vấn đề cần cân nhắc lựa chọn, diễn đạt trong một câu
2. **Phương án ứng viên** (bắt buộc): Ít nhất 2 phương án thực tế có thể lựa chọn (nghiêm cấm chỉ liệt kê 1 phương án cho đủ số lượng)
3. **Điều kiện ràng buộc** (tùy chọn): Các ràng buộc cứng như hiệu năng / SLA / năng lực đội ngũ / tính tương thích / chi phí
4. **Ngữ cảnh** (tùy chọn): Ranh giới module, bên gọi (caller), quy mô dữ liệu, mã nguồn hiện trạng

## Quy trình thực hiện

### Bước 1: Nhận diện điểm quyết định

- Xác định rõ "cần quyết định điều gì", tách riêng nhiều điểm quyết định và đi qua quy trình này cho từng điểm một
- Đánh giá xem có chạm ngưỡng độ phức tạp hay không (xem bên dưới)

### Bước 2: Liệt kê các phương án ứng viên

- Ít nhất 2 phương án thực tế; giữa các phương án phải là **chiến lược khác nhau**, chứ không phải tinh chỉnh tham số trong cùng một chiến lược
- Triển khai hợp lý duy nhất (thay đổi có độ phức tạp thấp) → có thể được miễn trừ, ghi chú "Triển khai hợp lý duy nhất, bỏ qua lập luận phản biện loại trừ"

### Bước 3: Phân tích trade-off cho từng phương án

Đối với mỗi phương án ứng viên:

| Khía cạnh | Nội dung |
| - | - |
| Ưu điểm | Điểm mạnh cốt lõi / mức độ phù hợp dưới các ràng buộc |
| Nhược điểm | Chi phí đánh đổi / rủi ro / giới hạn |
| Kịch bản phù hợp | Trong trường hợp nào phương án này là tối ưu |
| Kịch bản không phù hợp | Các trường hợp loại trừ rõ ràng |

### Bước 3.5: Tự kiểm tra chất lượng quyết định (bắt buộc trả lời trước khi lựa chọn)

Trước khi bước vào lựa chọn, hãy trả lời ba câu hỏi sau——**không trả lời được thì không bước sang Bước 4**:

1. **Quyết định này có thể đảo ngược đến mức nào?** Chia làm 4 cấp, tăng dần yêu cầu theo từng cấp:

   | Cấp độ | Tiêu chí xác định | Hành động bắt buộc bổ sung |
   | - | - | - |
   | Có thể đảo ngược | Chỉ cần sửa cấu hình / sửa mã nguồn là rollback được, không để lại tồn dư | Không có |
   | Có thể rollback | Có script migration hoặc quản lý phiên bản, rollback cần thời gian | Viết rõ các bước rollback và thời gian tiêu tốn |
   | Khó rollback | Dữ liệu đã thay đổi / hệ thống bên ngoài đã nhận biết / có cam kết tương thích | **Phương án rollback phải được tạo ra trước khi triển khai** |
   | Không thể đảo ngược | Xóa dữ liệu / thay đổi contract công khai / liên quan đến tài chính hoặc thương hiệu | **Cổng xác nhận người dùng** (căn chỉnh với `execution-safety`) + phát hành từng phần (canary) + diễn tập trước |

2. **Đâu là sự thật, đâu là giả định?** Tách riêng và liệt kê từng mục:

   - **Sự thật**: Có dữ liệu đo thực tế / tài liệu chính thức / tiền lệ đã chạy thông hỗ trợ (**bắt buộc ghi rõ nguồn**).
   - **Giả định**: Phần suy đoán theo kinh nghiệm hoặc mang tính "chắc là sẽ"——**mỗi giả định bắt buộc phải ghi rõ 「cách xác minh」**, hoặc ghi rõ 「cái giá phải trả nếu tạm thời chưa xác minh」.
   - Số lượng giả định nhiều hơn sự thật → thiếu thông tin, chuyển sang câu hỏi 3.

3. **Bây giờ nên quyết định luôn, hay nên làm thử nghiệm trước?** Chạm bất kỳ tín hiệu nào sau đây → làm Spike/POC trước, **chưa chốt quyết định**:

   - **Chênh lệch hiệu năng / chi phí giữa các phương án ứng viên không thể phán đoán tĩnh** (bắt buộc đo thực tế mới so sánh được)
   - **Hành vi của hệ thống bên ngoài phụ thuộc chưa rõ** (giới hạn tốc độ / rate limit, tính nhất quán, timeout, hạn mức / quota)
   - **Đội ngũ chưa có kinh nghiệm thực chiến với công nghệ / kịch bản này**
   - Trade-off giữa hai phương án gần tương đương nhau, trong khi **cái giá của việc chọn sai lại cao**

### Bước 4: Lựa chọn và lập luận phản biện loại trừ

- **Lựa chọn**: Phương án ưu tiên + lý do lựa chọn (dựa trên mức độ đáp ứng yêu cầu và các ràng buộc)
- **Lập luận phản biện loại trừ (bắt buộc)**: Giải thích từng mục 「tại sao không chọn phương án dự phòng」——tại sao trade-off của phương án dự phòng không thể chấp nhận được dưới các ràng buộc của dự án này. Chỉ đưa ra "phương án ưu tiên + lý do" bị coi là chưa đầy đủ; lập luận phản biện loại trừ phải giải thích 「tại sao không chọn B」, chứ không chỉ liệt kê 「tại sao chọn A」 (căn chỉnh với phần lập luận phản biện loại trừ trong `tech-selection.md`)
- **Cái giá chấp nhận**: Nợ kỹ thuật và các giới hạn đã biết của phương án ưu tiên

### Bước 5: Điều kiện hủy bỏ quyết định và xác minh

- **Điều kiện hủy bỏ quyết định**: Trong trường hợp nào cần đánh giá lại quyết định này (điểm kích hoạt từ sự thay đổi của quy mô dữ liệu / đội ngũ / môi trường kỹ thuật)
- **Xác minh**: Sau khi triển khai lựa chọn, bắt buộc thực hiện xác minh theo phương án (benchmark / EXPLAIN / ca kiểm thử biên / đo thực tế), khớp nối với vòng khép kín xác minh của `performance-benchmark.md` và `mysql-database.md`

### Bước 5.5: Phán đoán không làm (khi nào cần từ chối đưa vào)

Trước khi đưa vào bất kỳ **lớp trừu tượng mới / dependency mới / công nghệ mới / mô hình mới** nào, hãy trả lời một câu:

> **Nó giải quyết vấn đề nào 「đang thực sự xảy ra ở hiện tại」?**

Không trả lời được vấn đề cụ thể → **Không làm**. (Cùng nguồn gốc với 「Ngũ giới phòng bệnh thường gặp của AI」 (giới kỹ thuật hóa quá mức / YAGNI) trong `execution-safety.md`: ở đó là danh mục kiểm tra cổng kiểm soát trong giai đoạn thực thi, còn ở đây là tiêu chí trả lời trước khi đưa vào.)

**Tín hiệu bắt buộc từ chối đưa vào** (chạm bất kỳ tín hiệu nào → không làm, và ghi nhận là "Tạm thời chưa đưa vào + điều kiện kích hoạt"):

| Tín hiệu | Cách nói điển hình | Hành động |
| - | - | - |
| Thì tương lai | "Sau này có thể sẽ…""Tương lai cần mở rộng" | Không làm; ghi thành mục chờ kích hoạt, viết rõ **khi xuất hiện điều kiện nào mới đưa vào** |
| Chạy theo số đông | "Trong ngành đều làm vậy""Giải pháp của các hãng lớn" | Không làm; yêu cầu đưa ra bằng chứng lợi ích cho **chính dự án này** |
| Thuần túy bóng bẩy | "Tao nhã hơn / hiện đại hơn", nhưng không có lợi ích hiện tại | Không làm; trừ khi đồng thời giảm chi phí hoặc rủi ro ở hiện tại |
| Kỹ thuật vì kỹ thuật | Dùng nó để giải quyết vấn đề mà **công nghệ sẵn có đã giải quyết rồi** | Không làm |
| Che giấu độ phức tạp | Sau khi đưa vào độ phức tạp tổng thể tăng lên, lợi ích chỉ là "viết ít đi vài dòng" | Không làm |

**Tiêu chí phán đoán**: Chi phí nhận thức và bảo trì do dependency / lớp trừu tượng mới mang lại mang tính **kéo dài lâu dài**, nên lợi ích bắt buộc phải **nhìn thấy được ngay trong kỳ hiện tại**——nếu không, đó là nợ phải trả chứ không phải tài sản.

### Bước 5.6: Cập nhật hồi tố quyết định (đánh giá lại sau quyết định)

Quyết định không phải cứ lưu vết là kết thúc——**dù giả định đúng hay sai đều phải cập nhật hồi tố**, nếu không sẽ không có căn cứ để đánh giá chất lượng quyết định:

| Trường thông tin | Nội dung |
| - | - |
| Quyết định | Tham chiếu phương án ưu tiên đã ghi nhận ở Bước 3.5 |
| Giả định tại thời điểm đó | Chép nguyên từng mục từ 「Sự thật vs Giả định」, không được sửa lại sau sự việc |
| Kết quả thực tế | Kết quả quan sát được (chỉ số / sự cố / phản hồi) |
| Đánh giá giả định | Đánh dấu từng giả định: Trúng / Sai lệch / Chưa xác minh |
| Hành động điều chỉnh khi sai lệch | Thay đổi quyết định / tăng giám sát / chuyển thành nợ kỹ thuật (dẫn chiếu sổ theo dõi trong `technical-strategy.md`) / không có |
| Thời điểm hồi tố | Khi điều kiện hủy bỏ quyết định được kích hoạt, hoặc tròn một chu kỳ iteration |

- **Thời điểm kích hoạt** (bất kỳ điều kiện nào): Điều kiện hủy bỏ quyết định bị kích hoạt / quyết định tròn một chu kỳ iteration / chỉ số liên quan bất thường.
- **Tiêu chí phán đoán**: Giả định sai lệch nhưng không ai cập nhật hồi tố → **bản ghi quyết định bị coi là chưa khép kín** (chốt tại dòng 「Tự kiểm tra kiến trúc」 trong SELF-AUDIT).
- Liên kết với sổ theo dõi: Nếu giả định sai lệch phát sinh chi phí kéo dài, chuyển thành mục nợ kỹ thuật trong `technical-strategy.md` (có tính lãi).

### Bước 6: Lưu vết và tích lũy

- Bản ghi quyết định được ghi vào mục 「Bản ghi quyết định」 (xem bên dưới)
- Thông qua mẫu Decision Record của `project-memory-management` để tích lũy vào bộ nhớ dự án, điều kiện hủy bỏ quyết định được lưu kèm theo bản ghi

## Ngưỡng độ phức tạp

| Điều kiện | Hành động |
| - | - |
| Nhiều phương án ứng viên / ảnh hưởng liên module / quyết định có tác động lớn | Bắt buộc đi qua đầy đủ quy trình và xuất bản ghi quyết định |
| Triển khai hợp lý duy nhất / thay đổi độ phức tạp thấp (tính năng nhỏ trong một tệp) | Được miễn trừ, xuất giải thích "Triển khai hợp lý duy nhất, không có phương án ứng viên" |

## Định dạng đầu ra

```
## 架构决策记录（Architecture Decision Record）

- **决策点**：[一句话]
- **候选方案**：A / B / [C]
- **选择**：[方案]
- **选择理由**：[基于需求与约束]
- **反选论证**：[为何不选 B/C，逐条 trade-off]
- **接受的代价**：[已知技术债 / 限制]
- **撤销条件**：[什么情况下重新评估]
- **验证**：[验证方式 + 预期结果]
```

## Mẫu bản ghi quyết định (dùng để tích lũy vào bộ nhớ dự án)

```
## Decision Record: [决策名称]

**日期**: [YYYY-MM-DD]
**问题**: [要解决的技术问题]

### 选项分析
| 选项 | 优势 | 劣势 | 适用场景 |
| - | - | - | - |
| [选项A] | ... | ... | ... |
| [选项B] | ... | ... | ... |

### 决策
**选择**: [最终选项]
**理由**: [核心原因]
**Trade-offs**: [接受的代价]

### 撤销条件
[什么情况下重新评估]
```

## Cơ chế lùi khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu lùi | Đường dẫn leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 2: Liệt kê phương án ứng viên | Chỉ nghĩ ra được 1 phương án | Ghi chú "Triển khai hợp lý duy nhất", miễn trừ quy trình này | Đi thẳng vào triển khai, khi bàn giao giải thích không có phương án ứng viên |
| Bước 4: Lập luận phản biện loại trừ | Trade-off giữa phương án dự phòng và phương án ưu tiên gần nhau nên khó cân nhắc | Xuất ma trận quyết định, ghi chú mục đề xuất và căn cứ | Kiến nghị sau khi xác minh POC sẽ để người dùng chốt quyết định |
| Bước 5: Xác minh | Phương tiện xác minh không khả dụng (không có môi trường / không có công cụ) | Ghi chú "Xác minh bị giới hạn" + đường dẫn xác minh tối thiểu có thể thực thi | Xuất mô tả giới hạn, giao người dùng quyết định có tiếp tục hay không |


> Quy chuẩn số lần thử lại xem thống nhất tại mục 「Đường cơ sở thử lại khi thất bại」 trong `delivery-assurance.md`, bảng này chỉ liệt kê các mục khác biệt (mục tiêu lùi / đường dẫn leo thang).

## Tiêu chuẩn chất lượng

- Quyết định bắt buộc phải dựa trên các ràng buộc thực tế (yêu cầu / quy mô / đội ngũ / tính tương thích), không được nói chung chung
- Lập luận phản biện loại trừ phải cụ thể: nói rõ "tại sao không phải B", chứ không phải "B cũng ổn"
- Điều kiện hủy bỏ quyết định phải có tính khả thi vận hành (kích hoạt được, phán đoán được), không được viết "đánh giá lại nếu cần"
- Quyết định có tác động lớn mà chưa lưu vết đã bàn giao → xử lý theo lằn ranh đỏ 「Không có bằng chứng xác minh = chưa hoàn thành」

## Tài liệu reference liên quan

- **tech-selection** (Lựa chọn công nghệ) — Lựa chọn ở cấp tech stack, tài liệu reference này tập trung vào cân nhắc ở cấp phương án triển khai
- **spec-driven-development** (Phát triển hướng Spec) — Mục 「Architecture Decisions」 của nó là phần áp dụng tài liệu reference này cho kịch bản Spec
- **code-generation** (Sinh mã nguồn) — Trước khi sinh mã, nếu chạm ngưỡng độ phức tạp thì bắt buộc phải đi qua quy trình này để tạo bản ghi quyết định trước
- **project-memory-management** (Quản lý bộ nhớ dự án) — Tích lũy bản ghi quyết định
