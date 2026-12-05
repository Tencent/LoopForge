# Rà soát sẵn sàng Production và Phát hành lũy tiến

> **Định vị**: Cửa kiểm soát kỹ thuật cuối cùng trước khi lên production — **PRR (Rà soát sẵn sàng Production)** dùng danh sách kiểm tra để xác nhận từng hạng mục xem "hệ thống này có đủ điều kiện lên production hay không", còn **phát hành lũy tiến** dùng phát hành xám (gray release) / canary / phát hành theo đợt để đưa rủi ro khi phát hành về mức kiểm soát được. Nạp tài liệu này khi thực hiện các tác vụ liên quan đến triển khai, phát hành, lên production, phát hành xám, rollback, phối hợp với các bước phát hành và vận hành của `software-project` / `website-project`.
> **Kích hoạt**: "kiểm tra trước khi lên production", "sẵn sàng production", "PRR", "phát hành xám", "triển khai canary", "canary", "phát hành theo đợt", "cổng kiểm soát phát hành", "checklist lên production", "phương án rollback".
> **Nguyên tắc thép**: **Không có phương án rollback thì không lên production**; **PRR đạt xanh toàn bộ là điều kiện tiên quyết để phát hành, nếu có hạng mục chưa đạt bắt buộc phải công bố rõ ràng hoặc chặn phát hành**; **phát hành lũy tiến không phải là tùy chọn, mà là quy trình mặc định cho phát hành production**.

## Phần 1: Rà soát sẵn sàng Production (PRR)

### Bước 1: Kiểm tra từng hạng mục theo từng khía cạnh

**Khả năng quan sát (Observability)**:

- [ ] Log: Các luồng xử lý trọng yếu có structured log (bao gồm request ID), mức độ log có thể cấu hình được
- [ ] Metric: Các SLI cốt lõi đã được gắn đo lường (tính khả dụng / độ trễ / thông lượng, xem phần SLO trong `incident-review.md`)
- [ ] Cảnh báo: Các chỉ số trọng yếu có cảnh báo kèm hành động cụ thể (bao gồm cảnh báo burn rate), cảnh báo có hướng dẫn kiểm tra sơ bộ
- [ ] Tracing: Các lời gọi liên dịch vụ có thể truy vết được (trace ID xuyên suốt)

**Độ tin cậy và Rollback**:

- [ ] Phương án rollback: Xác định rõ thao tác rollback (rollback phiên bản / rollback cơ sở dữ liệu / hạ cấp bằng công tắc tính năng), đã diễn tập hoặc các bước có thể thực thi được
- [ ] Sao lưu: Chiến lược sao lưu dữ liệu đã sẵn sàng (tần suất toàn phần + gia tăng, diễn tập khôi phục)
- [ ] Giới hạn lưu lượng / Ngắt mạch / Hạ cấp: Hành vi hệ thống khi upstream chập chờn đã được định nghĩa rõ
- [ ] Tính lũy đẳng (Idempotency): Các thao tác ghi đảm bảo tính lũy đẳng, thử lại (retry) an toàn

**Năng lực tải và Hiệu năng**:

- [ ] Đánh giá năng lực tải: Kết luận về khả năng chịu tải đối với lưu lượng đỉnh / lượng dữ liệu dự kiến
- [ ] Đường cơ sở hiệu năng: Các luồng xử lý trọng yếu có điểm chuẩn (xem `performance-benchmark.md`), khớp với SLO mục tiêu
- [ ] Giới hạn tài nguyên: Connection pool, hàng đợi, số lượng thread đều có cấu hình giới hạn trên

**Bảo mật**:

- [ ] Đường cơ sở bảo mật: Xác thực / phân quyền / mã hóa truyền tải đã được đối chiếu kiểm tra (xem `threat-modeling.md`)
- [ ] Thông tin nhạy cảm: Không hard-code khóa bí mật / Token hoặc ghi vào log, khóa bí mật đi qua cấu hình bảo mật
- [ ] Phụ thuộc (Dependencies): Kiểm toán thư viện phụ thuộc không còn lỗ hổng mức độ nghiêm trọng cao chưa được công bố (xem phần chuỗi cung ứng trong `threat-modeling.md`)

**Dữ liệu**:

- [ ] Di chuyển dữ liệu (Data migration): Script migration có thể rollback được và đã được xác minh
- [ ] Tính nhất quán dữ liệu: Quá trình xử lý dữ liệu hiện có / dữ liệu phát sinh mới đều có kiểm tra đối soát
- [ ] Lưu giữ / Xóa dữ liệu: Tuân thủ các yêu cầu về quyền riêng tư và tuân thủ quy định

**Quy trình**:

- [ ] Khung giờ phát hành và người chịu trách nhiệm đã được xác định rõ
- [ ] Phiếu thay đổi / Nhật ký phát hành đã được điền đầy đủ
- [ ] Các bên liên quan đã được thông báo (đội trực vận hành, chăm sóc khách hàng, các nhóm upstream/downstream)

### Bước 2: Phân cấp kết luận PRR

| Kết luận | Tiêu chí đánh giá | Hành động |
| ---- | ---- | ---- |
| Đạt | Toàn bộ hạng mục bắt buộc ✅ | Có thể chuyển sang phát hành lũy tiến |
| Đạt có điều kiện | Có hạng mục không mang tính chặn chưa thỏa mãn (như hạng mục tối ưu mức độ thấp) | Liệt kê điều kiện và thời hạn; giới hạn phạm vi phát hành trước khi điều kiện được đáp ứng |
| Chặn phát hành | Có hạng mục mang tính chặn chưa thỏa mãn (như thiếu phương án rollback, hạng mục bảo mật nghiêm trọng cao) | Chặn phát hành, bổ sung đầy đủ rồi rà soát lại |

**Bắt buộc công bố hạng mục gây chặn**: Cố tình đưa lên production khi PRR chưa đạt = bỏ qua bước xác minh bàn giao, kết quả bàn giao bị coi là không hợp lệ (xem mục「Bắt buộc công bố hạng mục chưa xác minh (L0)」trong SKILL.md).

### Bước 3: Mẫu báo cáo PRR

```
## PRR 报告

**发布对象**：[版本 / 提交 / 服务]
**审查时间 / 审查人**：
**逐项结论**：[可观测性 / 可靠性 / 容量 / 安全 / 数据 / 流程 各维度 ✅/❌/条件]
**阻断项**：[如无则写"无"]
**条件项**：[条件 + 期限]
**发布建议**：[通过 / 条件通过 / 阻断，附理由]
```

### Bước 4: Trực vận hành và quản lý thay đổi (tuyến phòng thủ về mặt tổ chức trước và sau phát hành)

| Hạng mục | Nội dung | Tiêu chí đánh giá |
| - | - | - |
| Lịch trực | Ai trực, khung giờ, người dự phòng | Mỗi khung giờ đều có người chịu trách nhiệm chính và người dự phòng rõ ràng |
| Lộ trình leo thang | L1 trực vận hành → L2 phụ trách module → L3 người ra quyết định | Mỗi cấp phải ghi rõ giới hạn thời gian định lượng "bao lâu không có tiến triển thì leo thang" |
| Khung giờ thay đổi | Khung giờ cho phép phát hành và thời gian đóng băng (cao điểm nghiệp vụ / khuyến mãi lớn / ngày lễ) | Phát hành ngoài khung giờ phải có hồ sơ phê duyệt ngoại lệ |
| Phê duyệt phát hành | Ai phê duyệt, dựa trên căn cứ nào (kết luận PRR + phương án rollback sẵn sàng) | Không có phương án rollback thì không được phép phê duyệt (nguyên tắc thép) |
| Bàn giao ca trực | Nội dung bàn giao: thay đổi đang diễn ra / cảnh báo chưa khép lại / rủi ro đã biết | Không có ghi chép bằng văn bản được coi là chưa bàn giao |

- Trực vận hành và quản lý thay đổi thuộc **cổng kiểm soát quy trình**, không tính vào thang điểm 6 khía cạnh của PRR; tuy nhiên **khi thiếu thì kết luận PRR không được phép là "Đạt"** (cao nhất chỉ là "Đạt có điều kiện", với điều kiện là phải bổ sung đầy đủ trực vận hành và quản lý thay đổi).
- Phối hợp với `incident-review.md`: Phản ứng cảnh báo và lộ trình leo thang phải khớp với mức độ burn rate (Pager / Ticket) trong tệp tham chiếu đó.

## Phần 2: Phát hành lũy tiến

### Bước 1: Chọn chiến lược phát hành

| Chiến lược | Áp dụng cho | Đặc điểm |
| ---- | ---- | ---- |
| Canary | Phát hành phía server | Xác minh trước với 1%-5% lưu lượng, rồi tăng dần lưu lượng |
| Phát hành xám / Theo đợt (Rollout) | Phát hành quy mô lớn | Mở lưu lượng theo từng đợt / nhóm người dùng / khu vực, xác minh xong mỗi đợt mới mở đợt tiếp theo |
| Công tắc tính năng (Feature Flag) | Logic cũ và mới cùng tồn tại | Mã nguồn đã đưa lên nhưng tính năng vẫn tắt, công tắc điều khiển khả năng hiển thị, rollback nhanh nhất |
| Blue-Green / Rolling | Phát hành phía server | Chuyển đổi hai môi trường / thay thế cuốn chiếu, rollback = chuyển về lại môi trường cũ |

**Lộ trình mặc định**: Phát hành phía server đi theo hướng canary hoặc phát hành xám; các đợt phát hành rủi ro cao / lưu lượng lớn / thay đổi dữ liệu bắt buộc phải chia theo đợt.

### Bước 2: Cổng kiểm soát phát hành và nhịp độ mở lưu lượng

- **Cổng kiểm soát**: Trước khi mở lưu lượng cho mỗi đợt phải đối chiếu kiểm tra — tỷ lệ lỗi không tăng, độ trễ không tăng, SLO không bị tiêu hao bất thường (xem phần burn rate trong `incident-review.md`), không phát sinh cảnh báo mới
- **Ví dụ nhịp độ mở lưu lượng**: 1% (theo dõi 15 phút) → 10% (theo dõi 30 phút) → 50% (theo dõi 30 phút) → 100% (theo dõi 60 phút)
- **Đối chiếu chỉ số trọng yếu**: Sau khi mở lưu lượng mỗi đợt phải đối chiếu với đường cơ sở (tỷ lệ lỗi / độ trễ P95 / tỷ lệ thành công), thấy bất thường là tạm dừng mở lưu lượng ngay
- **Điều kiện kích hoạt rollback** (chỉ cần chạm bất kỳ điều kiện nào là rollback ngay, không chờ quyết định thủ công): Tỷ lệ lỗi vượt ngưỡng N lần / ngân sách SLO tiêu hao nhanh / phản hồi lỗi từ người dùng dồn dập / dữ liệu bất thường

### Bước 3: Thực thi rollback

- Thao tác rollback phải được **cố định sẵn** trong kế hoạch phát hành: số phiên bản rollback, câu lệnh rollback, script rollback cơ sở dữ liệu, cách tắt công tắc tính năng
- Xác minh sau rollback: Xác nhận hệ thống đã quay về phiên bản ổn định trước đó, dữ liệu không bị hư hỏng tồn đọng
- Rollback là một phần bình thường của quy trình phát hành, không bị coi là "nỗi nhục thất bại"; sau khi rollback cần thực hiện tổng kết rút kinh nghiệm (xem `incident-review.md`)

### Bước 4: Theo dõi sau phát hành

- Hoàn tất phát hành chưa phải là điểm kết thúc: Trong suốt khung thời gian theo dõi phải liên tục bám sát tỷ lệ lỗi / độ trễ / cảnh báo / phản hồi của người dùng
- Cập nhật nhật ký phát hành khi kết thúc khung thời gian theo dõi: Nhịp độ mở lưu lượng thực tế, có kích hoạt rollback hay không, diễn biến các chỉ số
- Nếu xuất hiện bất thường trong vòng 24 giờ sau khi phát hành thì xử lý theo quy trình sự cố (`incident-review.md`)

## Mẫu đầu ra

```
## 发布计划

**发布对象 / 版本**：
**策略**：[金丝雀 / 灰度 / 功能开关 / 蓝绿]
**放量节奏**：[各批次 + 观察时长]
**门禁指标**：[每批放量的通过标准]
**回滚方案**：[回滚版本 + 命令 / 脚本 + 触发条件]
**发布后观察**：[观察窗口 + 盯哪些指标]
**PRR 结论**：[引用 PRR 报告结论]
```

## Phương án dự phòng khi thất bại

| Loại thất bại | Hành động |
| -------- | ---- |
| Không thể triển khai canary / phát hành xám (do giới hạn kiến trúc) | Dùng công tắc tính năng hoặc blue-green để thay thế; nếu cả hai đều không khả thi thì công bố rõ rủi ro và thu hẹp khung giờ phát hành |
| Đợt mở lưu lượng gặp bất thường | Tạm dừng mở lưu lượng, khoanh vùng nguyên nhân trước (`root-cause-debugging.md`), không nhảy cóc đợt |
| Script rollback chưa được xác minh | Coi là hạng mục gây chặn, phải diễn tập trước rồi mới phát hành |
| Thiếu đường cơ sở chỉ số sau phát hành | Bổ sung đường cơ sở rồi mới đối chiếu; trước khi bổ sung không được tuyên bố "phát hành không gây ảnh hưởng" |
