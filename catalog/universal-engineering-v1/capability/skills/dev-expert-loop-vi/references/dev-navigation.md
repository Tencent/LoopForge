# Điều hướng giai đoạn (Dev Navigation)

> **Định vị**: **Chỉ đường, không chạy thay người dùng**. Khi người dùng hỏi "bước tiếp theo cần làm gì / hiện tại đang ở bước nào / giúp tôi xâu chuỗi toàn bộ quy trình / sau khi thất bại nên quay lại bước nào", chuyên mục này chỉ xuất kết quả phát hiện giai đoạn và đề xuất bước tiếp theo, **không gọi sub-skill khác, không viết code, không tạo artifact**.
> **Kích hoạt**: "bước tiếp theo cần làm gì", "what's next", "hiện tại đang ở bước nào", "giúp tôi xâu chuỗi lại", "từ yêu cầu đến bàn giao", "chạy trọn một lượt", "xem trạng thái" / "bước tiếp theo làm gì" / "sau khi thất bại quay lại bước nào" (kích hoạt bằng ngôn ngữ tự nhiên, chuyên mục này không có CLI độc lập).
> **Quan hệ với phân rã tác vụ**: `task-decomposition-and-execution` phụ trách chia tác vụ thành các Wave và thực thi; chuyên mục này phụ trách **điều hướng cấp quy trình** — phát hiện giai đoạn hiện tại và đề xuất hành động tiếp theo, cả hai bổ trợ cho nhau: phân rã đi trước, điều hướng xuyên suốt toàn bộ quy trình.

## Bước 1: Phát hiện giai đoạn hiện tại (quét trực tiếp và trả lời ngay, không duy trì state file)

Mỗi lần gọi đều **quét trực tiếp và trả lời ngay** từ hiện trạng repository, không đọc sâu nội dung artifact, không duy trì state file:

| Tín hiệu phát hiện | Giai đoạn được xác định |
| -------- | -------- |
| Không có bất kỳ sản phẩm design / spec / plan / fix nào | Giai đoạn yêu cầu (Phase 0) |
| Có tệp spec / design nhưng chưa có plan | Giai đoạn thiết kế |
| Có plan / danh sách tác vụ nhưng chưa có thay đổi code | Giai đoạn lập kế hoạch |
| Có thay đổi code + chưa commit test | Giai đoạn triển khai / kiểm thử |
| Có failing test hoặc sản phẩm sửa lỗi | Giai đoạn sửa lỗi |
| Toàn bộ test xanh / hoàn tất triển khai | Giai đoạn xác minh (trước khi review) |
| Có bản ghi merge / PR / phát hành | Đã hoàn tất vòng khép kín, có thể tổng kết rút kinh nghiệm |

Đường dẫn quét (chọn theo đường dẫn thực tế tồn tại trong dự án):
- `.design-context.md` / `specs/` / `docs/specs/` / `{PROJECT_ROOT}/.ai-memory/handoff.md`
- Thư mục sản phẩm riêng của dự án (designs / plans / fixes hoặc tương đương, nếu dự án có sử dụng)
- Các mục topics / session_memory / daily bên dưới `.ai-memory/` (xem `project-memory-management`)

## Bước 2: Xuất trạng thái hiện tại và bước tiếp theo

**Chế độ mặc định** (người dùng đưa ra yêu cầu thô / không chắc nên làm gì):

1. **Phân loại**: Luồng = feature / bug / hotfix; Độ phức tạp = đơn giản / phức tạp
2. **Quét hiện trạng**: Phát hiện giai đoạn hiện tại theo Bước 1
3. **Chuỗi đề xuất**: Đưa ra chuỗi đầy đủ từ giai đoạn hiện tại đến khâu kết thúc + bước tiếp theo cho từng chuỗi

**Chế độ `--next`**: Chỉ xuất một lệnh / một hành động + một câu rationale, không triển khai thêm.

**Chế độ `--status`**: Chỉ xuất kết quả phát hiện phase hiện tại, không đưa ra đề xuất.

**Xử lý slug**: Khi có nhiều tác vụ in-flight thì liệt kê để người dùng chỉ định; khi chỉ có 1 tác vụ thì dùng mặc định; khi có 0 tác vụ (yêu cầu mới) thì đề xuất slug trước để người dùng xác nhận.

## Bước 3: Khôi phục sau thất bại (`--recover`)

Khi người dùng báo một bước nào đó thất bại (BLOCK / REJECT / NEEDS_DESIGN_CHANGE / xác minh thất bại), đề xuất quay lại bước tương ứng theo loại thất bại:

| Tín hiệu thất bại | Quay lại | Lý do |
| -------- | ---- | ------ |
| Yêu cầu chưa đồng bộ / quy tắc nghiệp vụ chưa rõ | Làm rõ yêu cầu (SKILL.md Step 1.5) | Đặc tả không rõ thì các bước sau đều sai |
| spec không khớp với phần triển khai | Giai đoạn thiết kế để căn chỉnh lại spec | Triển khai dựa trên đặc tả sai |
| Test thất bại (không phải Bug) | Giai đoạn triển khai để sửa code triển khai | Phân biệt giữa "triển khai sai" và "đặc tả sai" |
| Test thất bại (xác định là Bug) | Giai đoạn sửa lỗi (`root-cause-debugging`) | Tái hiện lỗi thất bại trước rồi mới sửa nguyên nhân gốc rễ |
| Review phát hiện vấn đề | Giai đoạn triển khai để khắc phục các hạng mục có vấn đề | Khép kín theo danh sách kiểm tra review |
| Kết thúc / bàn giao thất bại | Giai đoạn xác minh | Xử lý hạng mục gây nghẽn / bổ sung danh sách kiểm tra bàn giao |

**Không tự quyết định thay người dùng**: Khi luồng (feature / bug / hotfix) và độ phức tạp còn mơ hồ, liệt kê các lựa chọn để người dùng tự chọn.

## Bước 4: Tham chiếu chuỗi đề xuất (quy trình đầy đủ)

- **Luồng feature**: Làm rõ yêu cầu → Căn chỉnh Spec (`spec-driven-development`) → Lập kế hoạch (`task-decomposition-and-execution`) → TDD / Triển khai (`code-generation` + `test-generation`) → Xác minh (Step 4) → Review (`code-review`) → Bàn giao kết thúc (`delivery-assurance`)
- **Luồng bug**: Triage → Tái hiện test thất bại → Truy vết nguyên nhân gốc rễ → Sửa lỗi → Giữ test hồi quy trong repo (`root-cause-debugging`) → Bàn giao kết thúc
- **Luồng hotfix**: Triage → Sửa lỗi tối thiểu → Xác minh → Kết thúc → Tổng kết rút kinh nghiệm (`incident-review`, nếu là sự cố trên production)

## Mẫu đầu ra

```
## 阶段导航

**当前阶段**：[阶段名 + 检测依据（哪个文件/信号）]
**进行中任务**：[slug / 描述]
**下一步**：[一个动作 + 一句 rationale]
**推荐链**：[从当前到收尾的链路，标注每个环节对应 reference]
**阻塞项**：[如有，含原因与建议动作]
```

## Dự phòng khi thất bại

| Loại thất bại | Hành động |
| -------- | ---- |
| Tín hiệu quét không đủ (không có bất kỳ artifact nào) | Coi như Phase 0, đi theo chế độ mặc định như yêu cầu mới |
| Có nhiều in-flight không thể phân định | Liệt kê các lựa chọn giao cho người dùng chỉ định, không đoán |
| Yêu cầu của người dùng xung đột với giai đoạn phát hiện được | Lấy ý định nêu rõ của người dùng làm chuẩn, giải thích rằng kết quả phát hiện chỉ mang tính tham khảo |

Chuyên mục này **tuyệt đối không viết code, tuyệt đối không tạo artifact** — khi người dùng yêu cầu tài liệu / triển khai, điều hướng quay lại sub-skill tương ứng.
