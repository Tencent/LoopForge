# Hướng dẫn phát triển dựa trên đặc tả (Spec-Driven Development) — Đối ứng yêu cầu kỹ thuật

## Yêu cầu đầu vào

1. **Mô tả yêu cầu** (bắt buộc): Tính năng hoặc thay đổi cần thực hiện
2. **Ngữ cảnh dự án** (tùy chọn): Trạng thái hệ thống hiện tại, các module liên quan
3. **Spec đã có** (tùy chọn): Nếu đã có sẵn spec cần chỉnh sửa gia tăng
4. **Điều kiện ràng buộc** (tùy chọn): Yêu cầu về hiệu năng, bảo mật, tương thích

## Quy trình thực hiện

### Tiền đề: Truy nguyên nhu cầu (Năm câu hỏi)

Trước khi bắt đầu viết Intent, hãy đưa ra câu trả lời cho 5 câu hỏi — **nếu không trả lời được thì đi hỏi trước, không tự phỏng đoán để bù đắp**:

| # | Cần trả lời gì | Tiêu chí (trả lời như thế nào là đạt) |
| - | - | - |
| 1 | **Ai là người yêu cầu?** | Nêu rõ **người khởi xướng** và **người dùng hưởng lợi** (có thể là cùng một người, nhưng không được là "mọi người") |
| 2 | **Giải quyết vấn đề gì đã xảy ra?** | Nêu **ví dụ cụ thể** (ai, trong tình huống nào, gặp trở ngại gì); không nêu được ví dụ = vấn đề chưa tồn tại |
| 3 | **Không làm thì sẽ thế nào?** | Đưa ra cái giá phải trả (ưu tiên định lượng: ảnh hưởng bao nhiêu người dùng / thời gian bao nhiêu / bao nhiêu tiền; nếu không định lượng được thì mô tả định tính) |
| 4 | **Thế nào là làm xong?** | Đưa ra **tiêu chí kiểm chứng được** (chỉ số, ngưỡng hoặc kịch bản nghiệm thu); không đưa ra được → Quay lại câu hỏi 3 để đánh giá lại mức độ ưu tiên |
| 5 | **Có giải pháp nào nhẹ nhàng hơn không?** | Liệt kê toàn bộ trước khi bắt tay làm: **Không làm / Làm ít hơn / Đổi cấu hình / Mượn năng lực sẵn có / Mua / Quy trình thủ công**, lần lượt hỏi "Nó có đạt được tiêu chí của câu hỏi 4 không" |

Câu hỏi thứ 5 **thường bị bỏ qua nhất, nhưng cũng tiết kiệm chi phí nhất**: Sau khi liệt kê toàn bộ mà vẫn chỉ có thể dựa vào việc phát triển mã nguồn để thực hiện, thì mới chuyển sang bước đầu tiên.

### Điểm tiền đề 5.1: Nhận diện nhu cầu giả

Nếu trùng khớp **≥ 2 tín hiệu** trong bảng dưới đây → **Làm rõ trước rồi mới tiến hành tiếp** (không phải từ chối, mà là hỏi lại / hạ cấp / đánh dấu là giả định):

| Tín hiệu | Cách nói điển hình | Hành động nhận diện |
| - | - | - |
| Giải pháp đi trước vấn đề | "Dùng công nghệ XX để làm YY" / "Làm một nền tảng trung gian / Thêm AI" | Hỏi lại: YY giải quyết vấn đề nào trong 5 câu hỏi tiền đề? |
| Không nói rõ người hưởng lợi | "Hữu ích cho tất cả mọi người" / "Nâng cao trải nghiệm" | Bổ sung câu hỏi 1 và 4; không bổ sung được → Hạ cấp thành "chờ xác định", không đưa vào triển khai |
| Đối chiếu đối thủ cạnh tranh | "Đối thủ có nên chúng ta cũng phải có" | Truy vấn ngược: Người dùng của ta có đồng cấu với đối thủ không? Có dữ liệu hỗ trợ không? |
| Mô tả là công cụ phương tiện | "Thêm một cái nút" / "Xuất file Excel" | Dịch thành **mục tiêu** rồi thuật lại, sau đó xác nhận xem có thực sự cần giải quyết không |
| Nguồn đơn lẻ không kiểm chứng | "Sếp bảo làm" / "Khách hàng đề xuất" | Đánh dấu là **giả định** và xác nhận người ra quyết định, không dùng làm sự thật (đối chiếu `architecture-decision` mục "Sự thật vs Giả định") |
| Chỉ số không thể phủ định / kiểm chứng | "Nâng cao sự hài lòng của người dùng" | Đổi thành tiêu chí đo lường được (NPS / Tỷ lệ hoàn thành / Thời gian tiêu tốn), nếu không thì không thể nghiệm thu |

### Điểm tiền đề 5.2: Tiêu chí giá trị (Lợi ích và Thời gian thu hồi vốn)

Sau khi vượt qua 5 câu hỏi và trước khi viết Intent, hãy tính toán lại một lần nữa — **Yêu cầu không rõ lợi ích sẽ không được đưa vào thực thi**:

| Mục | Thuật toán | Tiêu chí |
| - | - | - |
| Lợi ích hàng năm | Số lượng người ảnh hưởng × Tần suất × Lợi ích đơn lẻ (hoặc tổn thất đơn lẻ) | Không đưa ra được cả ba yếu tố → Lợi ích không thể định lượng, quay lại câu hỏi 4 để đánh giá lại |
| Tổng chi phí | Chi phí phát triển + **Chi phí bảo trì dài hạn** | Chi phí bảo trì bắt buộc phải được tính vào; chỉ tính chi phí phát triển coi là đánh giá thấp |
| Thời gian thu hồi vốn | Tổng chi phí / Lợi ích hàng năm | > 12 tháng → Phải đưa ra lý do chiến lược, nếu không phải chuyển sang giải pháp nhẹ nhàng hơn |

3 câu hỏi bắt buộc phải trả lời:

1. **Không làm thì sẽ thế nào**? (Tái sử dụng kết luận của câu hỏi 3 trong phần 5 câu hỏi, không tự đặt ra bộ tiêu chí khác)
2. **Ai hưởng lợi từ lợi ích, kiểm chứng thế nào**? (Phải là tiêu chí đo lường được, không phải "trải nghiệm tốt hơn")
3. **Chi phí có bị đánh giá thấp không**? (Bảo trì, di cư, đào tạo có bị bỏ sót hạng mục nào không)

- Nguồn gốc tiêu chuẩn: Tiêu chuẩn đo lường và chi phí trích dẫn từ `engineering-metrics.md` phần "Tiêu chí ROI", phần này chỉ đưa ra tiêu chí, không tính toán lại con số.
- Phản mẫu: Coi "nâng cao trải nghiệm", "dễ mở rộng" là lợi ích (không thể định lượng); chỉ tính chi phí phát triển một lần (bỏ sót chi phí bảo trì).

### Bước 1: Làm rõ ý định (Proposal)

Giải thích trong vòng 3 câu:

- **Intent**: Lý do tại sao phải thực hiện thay đổi này
- **Scope**: Phạm vi thay đổi (In scope / Out of scope)
- **Approach**: Hướng tiếp cận kỹ thuật tổng quan

**Ví dụ**:

```
Intent: Người dùng yêu cầu thêm chế độ tối để giảm mỏi mắt khi sử dụng vào ban đêm
Scope: In scope - Chuyển đổi giao diện, phát hiện tùy chọn hệ thống, lưu trữ bền vững với localStorage
        Out of scope - Tùy chỉnh chủ đề màu sắc, ghi đè chủ đề theo trang
Approach: Thuộc tính tùy chỉnh CSS + Quản lý trạng thái bằng React Context
```

### Bước 2: Đào sâu yêu cầu mơ hồ và trường hợp biên (Boundary Cases)

Khi gặp các biểu đạt mơ hồ như "nhanh, nhanh chóng, ổn định, an toàn, tương thích, tối ưu, thân thiện, đơn giản, thông minh, tự động, càng sớm càng tốt, có thể mở rộng", bắt buộc phải chuyển hóa thành tiêu chuẩn nghiệm thu trước, sau đó mới viết Requirements.

| Chiều sâu đào sâu | Câu hỏi cần trả lời | Yêu cầu đầu ra |
| - | - | - |
| Tiêu chuẩn phán đoán | Trong điều kiện nào thì được coi là thỏa mãn? Dùng chỉ số gì để phán đoán? | Đưa ra ngưỡng kiểm thử, quy tắc hoặc ví dụ có thể kiểm chứng |
| Biên giới áp dụng | Những tình huống nào được bao phủ, những tình huống nào không? | Ghi rõ vào In scope / Out of scope |
| Trường hợp thuận (Positive) | Những đầu vào/tình huống nào nên được thông qua? | Ít nhất 1 Given/When/Then |
| Trường hợp ngược (Negative) | Những đầu vào/tình huống nào nên bị từ chối, báo lỗi hoặc hạ cấp? | Ít nhất 1 Scenario biên hoặc thất bại |
| Hiểu lầm thường gặp | Dễ bị hiểu lầm thành cái gì? | Làm rõ không làm gì, tránh lan rộng phạm vi |
| Bằng chứng kiểm chứng | Làm thế nào để chứng minh đã thỏa mãn? | Kiểm thử, ảnh chụp màn hình, phản hồi API, benchmark, nghiệm thu người dùng |

**Ví dụ**:

```markdown
Từ khóa mơ hồ: "Nhanh chóng"
Tiêu chuẩn phán đoán: Thời gian phản hồi P95 của API danh sách PHẢI nhỏ hơn 300ms, với lượng dữ liệu kiểm thử là 10.000 bản ghi.
Trường hợp thuận: GIVEN 10.000 bản ghi WHEN yêu cầu trang đầu tiên THEN P95 < 300ms.
Trường hợp ngược: GIVEN thiếu chỉ mục (index) WHEN truy vấn lọc phức tạp THEN hệ thống PHẢI trả về thông báo quá thời gian rõ ràng hoặc kết quả hạ cấp.
Hiểu lầm thường gặp: Không cam kết toàn bộ việc xuất dữ liệu lịch sử hoàn thành trong vòng 300ms; việc xuất dữ liệu sẽ chạy qua tác vụ bất đồng bộ (async task).
```

### Bước 3: Viết Requirements (ADDED/MODIFIED/REMOVED)

Tạo ra 3 loại Requirements dựa trên loại thay đổi, sử dụng từ khóa RFC 2119 (MUST/SHALL/SHOULD/MAY), mỗi Requirement phải có ít nhất một Scenario.

#### ADDED Requirements (Thêm tính năng mới)

```markdown
## ADDED Requirements

### Requirement: [Tên yêu cầu]

The system SHALL [Mô tả hành vi cụ thể].

#### Scenario: [Tên kịch bản]

- GIVEN [Điều kiện tiên quyết]
- WHEN [Hao tác của người dùng / Sự kiện hệ thống]
- THEN [Kết quả mong đợi]
- AND [Kết quả mong đợi bổ sung]
```

#### MODIFIED Requirements (Sửa đổi tính năng hiện có)

```markdown
## MODIFIED Requirements

### Requirement: [Tên yêu cầu]

The system MUST [Mô tả hành vi mới].
(Previously: [Mô tả hành vi ban đầu])

#### Scenario: [Tên kịch bản]

- GIVEN [Điều kiện tiên quyết]
- WHEN [Thao tác của người dùng / Sự kiện hệ thống]
- THEN [Kết quả mong đợi mới]
```

#### REMOVED Requirements (Gỡ bỏ tính năng)

```markdown
## REMOVED Requirements

### Requirement: [Tên yêu cầu]

[Giải thích lý do gỡ bỏ]
```

### Bước 4: Viết Design (Phương án kỹ thuật)

```markdown
## Design: [Tên thay đổi]

### Technical Approach

[Ý tưởng thực thi kỹ thuật, 1-2 đoạn]

### Architecture Decisions

- Decision: [Điểm quyết định]
  - Reason: [Lý do lựa chọn]
  - **Alternatives Considered**: [Các phương án thay thế bị bác bỏ]
  - **Rejected Because**: [Lý do phản tuyển / Tại sao đánh đổi (trade-off) của phương án thay thế đó không thể chấp nhận được]
  - **Trade-offs Accepted**: [Cái giá phải trả và khoản nợ kỹ thuật đã biết mà phương án này chấp nhận]
  - **Revisit When**: [Đánh giá lại quyết định này trong điều kiện nào]

> ⚠️ Trọng điểm: Khi tồn tại **nhiều phương án thay thế / quyết định có ảnh hưởng lớn**, bắt buộc phải viết rõ "Lý do phản tuyển" và "Cái giá phải trả được chấp nhận", nếu chỉ đưa ra phương án cuối cùng thì được coi là không hoàn chỉnh — đây là yêu cầu cốt lõi để làm nổi bật quá trình suy luận cân nhắc kiến trúc, ngăn chặn việc thực thi mù quáng. Các thay đổi độ phức tạp thấp với một hiện thực hợp lý đơn lẻ có thể bỏ qua phần luận chứng phản tuyển, tránh phản mẫu "làm rõ quá mức".

### File Changes

- `[Đường dẫn tệp]` (new/modified/deleted)
```

### Bước 5: Sinh danh sách Tasks (Danh sách thực thi)

```markdown
## Tasks

### Wave 1 (Không có phụ thuộc, có thể chạy song song)

- [ ] Task 1.1: [Công việc cụ thể]
- [ ] Task 1.2: [Công việc cụ thể]

### Wave 2 (Phụ thuộc vào Wave 1)

- [ ] Task 2.1: [Công việc cụ thể]
```

### Bước 6: Kiểm chứng Spec trước khi viết mã

Trước khi bắt đầu viết mã, hãy kiểm tra:

- [ ] Mỗi Requirement có ít nhất một Scenario hay chưa
- [ ] Mỗi Scenario có kiểm thử được không (có Given/When/Then rõ ràng)
- [ ] Tiêu chuẩn thành công có rõ ràng không ("Hệ thống nên..." thay vì "Hệ thống có thể...")
- [ ] Phạm vi thay đổi có tập trung không (không lan rộng vô thức)
- [ ] Từ khóa mơ hồ đã được chuyển hóa thành tiêu chuẩn phán đoán, trường hợp biên và bằng chứng kiểm chứng chưa

**Nếu không có spec, thông báo**:

```
⚠️ Không phát hiện thấy spec. Khuyến nghị hoàn thành việc đối ứng spec trước khi viết mã.
Sử dụng `spec-driven-development` để sinh spec, hoặc cung cấp spec có sẵn.
```

**Nếu có spec, dùng làm căn cứ viết mã**:

```
✓ Phát hiện thấy spec. Quá trình viết mã sẽ thực thi nghiêm ngặt theo các scenario sau:
- [Danh sách Scenario]
```

### Bước 7: Ghi lại vào bộ nhớ dự án

Sau khi kiểm chứng Spec thành công, ghi lại đặc tả yêu cầu và quyết định thiết kế vào bộ nhớ dự án (tham khảo `project-memory-management.md`):
- Ghi lại Intent/Scope/Approach của Spec (Chế độ Decision Record): Làm căn cứ cho việc viết mã và rà soát sau này
- Ghi lại các quyết định kiến trúc và danh sách File Changes trong Design (Chế độ Convention Capture)
- Nếu quá trình viết Spec làm lộ ra sự mơ hồ về nhu cầu hoặc ràng buộc mới phát hiện, cập nhật vào quy chuẩn dự án để tránh giẫm lên vết xe đổ lần sau

## Định dạng đầu ra

```
## Spec: [Tên thay đổi]

### Proposal
Intent: [Ý định]
Scope: [Phạm vi]
Approach: [Hướng đi]

ADDED Requirements:
...

MODIFIED Requirements:
...

REMOVED Requirements:
...

### Design
...

### Tasks
...

### Kiểm chứng Spec
- [ ] Requirements có thể kiểm thử
- [ ] Scenarios bao phủ đường đi chính và đường biên
- [ ] Tiêu chuẩn thành công rõ ràng
```

## Tiêu chuẩn chất lượng

- Spec là **hợp đồng hành vi**, không phải kế hoạch thực hiện (không viết tên lớp/tên hàm cụ thể)
- Sử dụng từ khóa RFC 2119: MUST/SHALL (yêu cầu bắt buộc), SHOULD (khuyến nghị), MAY (tùy chọn)
- Mỗi Requirement có ít nhất một Scenario
- Scenario sử dụng định dạng Given/When/Then, có thể chuyển hóa thành kiểm thử tự động
- Duy trì sự gọn nhẹ: Phần lớn các thay đổi sử dụng Lite spec (yêu cầu ngắn gọn + kiểm tra nghiệm thu), các thay đổi rủi ro cao mới dùng Full spec — Tiêu chí phân biệt: liên quan đến dữ liệu sản xuất / quyền hạn / tiền bạc / di cư không thể đảo ngược, hoặc thay đổi hợp đồng đa module ⇒ Full; Các trường hợp còn lại ⇒ Lite
- Yêu cầu mơ hồ bắt buộc phải được đào sâu thành tiêu chuẩn phán đoán, trường hợp biên thuận ngược và bằng chứng nghiệm thu, không được trực tiếp bước vào giai đoạn viết mã

## Cơ chế quay lui khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu quay lui | Đường nâng cấp khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Làm rõ ý định (Proposal) | Nêu yêu cầu quá mơ hồ, không thể đúc kết Intent/Scope/Approach | Liệt kê 2-3 cách hiểu, yêu cầu người dùng lựa chọn | Xuất ra "Bảng hỏi làm rõ nhu cầu", chờ người dùng bổ sung rồi tiếp tục |
| Bước 2: Đào sâu yêu cầu mơ hồ và trường hợp biên | Từ khóa mơ hồ không thể chuyển hóa thành tiêu chuẩn nghiệm thu | Liệt kê 2-3 giải thích loại trừ lẫn nhau, xin người dùng lựa chọn | Xuất ra "Bảng hỏi làm rõ nhu cầu", chờ người dùng bổ sung rồi tiếp tục |
| Bước 3: Viết Requirements (ADDED/MODIFIED/REMOVED) | Requirement quá rộng, không thể sinh Scenario kiểm thử được | Chia nhỏ thành nhiều sub-Requirement, mỗi cái ứng với một Scenario | Xuất ra bộ khung Requirement, đánh dấu "Chờ làm rõ", chờ người dùng bổ sung |
| Bước 4: Design (Phương án kỹ thuật) | Phương án kỹ thuật xung đột với kiến trúc hiện tại | Xuất ra điểm xung đột + phương án thay thế | Chuyển giao quyết định kiến trúc, xuất ra Architecture Decision Record |
| Bước 5: Sinh Tasks (Danh sách thực thi) | Mối quan hệ phụ thuộc tác vụ phức tạp, không thể phân nhóm rõ ràng thành Wave | Phân nhóm theo chiều kích tệp, đánh dấu "Phụ thuộc hạt thô" | Xuất đồ thị phụ thuộc, khuyến nghị tách thành nhiều spec độc lập |
| Bước 6: Kiểm chứng Spec trước khi viết mã | Scenario không thể kiểm thử hoặc Given/When/Then không đầy đủ | Quay lại bước 3 để sửa đổi Scenario | Xuất danh sách "Spec không đầy đủ", khuyến nghị con người bổ sung rồi mới viết mã |
| Bước 7: Ghi lại vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất Spec và Design ra tệp cục bộ | Đánh dấu "Quy cách chưa lắng đọng", nhắc nhở người dùng lưu thủ công |


> Quy chuẩn thống nhất về số lần thử lại xem tại `delivery-assurance.md` mục "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các điểm khác biệt (Mục tiêu quay lui / Đường nâng cấp).

## Tài liệu tham khảo liên quan

- **task-decomposition-and-execution** (Phân tách và thực thi nhiệm vụ) — Sau khi spec hoàn thành, dùng `task-decomposition-and-execution` để chuyển các tasks thành kế hoạch thực thi được
- **code-generation** (Sinh mã) — Dùng spec làm căn cứ nghiệm thu khi viết mã
- **code-review** (Rà soát mã) — Kiểm tra xem hiện thực có tuân thủ spec hay không trong quá trình rà soát
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại spec và các quyết định thiết kế vào bộ nhớ dự án
