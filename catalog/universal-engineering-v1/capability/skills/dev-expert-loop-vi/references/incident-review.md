# Tổng kết sự cố & SLO (Incident Review & SLO)

> **Định vị**: Bao quát hai loại hoạt động kỹ thuật đối với sự cố trên môi trường production — **tổng kết sự cố** (truy vết nguyên nhân gốc rễ sau sự cố, khép kín hạng mục hành động, tránh đổ lỗi) và **SLO / ngân sách lỗi** (quản lý độ tin cậy bằng mục tiêu dịch vụ định lượng được, biến câu hỏi "hệ thống có ổn định không" thành dữ liệu đo lường được, cảnh báo được và ra quyết định được). Nạp khi xảy ra sự cố production, lỗi trên môi trường thực tế, quản trị độ tin cậy hoặc thảo luận chiến lược cảnh báo.
> **Kích hoạt**: "tổng kết sự cố", "lỗi production", "incident", "SLO", "ngân sách lỗi", "error budget", "độ khả dụng 99.9%", "ngưỡng cảnh báo", "tỷ lệ đốt", "burn rate".
> **Nguyên tắc thép**: **Tổng kết không đổ lỗi (blameless)**; **SLO là quyết định kinh doanh chứ không phải con số thuần kỹ thuật**; **Tổng kết chưa chốt hạng mục hành động = chưa hoàn thành**.

## Phần 1: Tổng kết sự cố

### Bước 1: Thiết lập dòng thời gian

Khôi phục toàn bộ diễn biến sự cố theo trình tự thời gian, mọi mốc thời gian đều phải ghi rõ nguồn (giám sát / nhật ký / sổ trực):

```
## 时间线
- T-30min: [最后正常状态 / 最近一次成功发布]
- T0:      [首个异常信号：哪条告警 / 哪个用户反馈 / 哪个指标拐点]
- T+5min:  [发现与初步响应]
- T+30min: [定位到根因 / 临时止血]
- T+2h:    [恢复 / 验证]
```

Vai trò của dòng thời gian: phân biệt giữa **độ trễ phát hiện** và **độ trễ khôi phục** để tìm nguyên nhân riêng — phát hiện chậm là vấn đề của giám sát / cảnh báo, khôi phục chậm là vấn đề của phương án ứng phó / khoanh vùng sự cố.

### Bước 2: Đánh giá tác động

- Phạm vi ảnh hưởng: người dùng / tính năng / dữ liệu bị ảnh hưởng
- Thời gian ảnh hưởng: từ T0 đến khi khôi phục
- Phân cấp mức độ nghiêm trọng: S1 (chức năng cốt lõi không khả dụng) / S2 (một phần chức năng bị tổn hại) / S3 (suy giảm nhẹ)
- Có vi phạm SLO / tiêu hao ngân sách lỗi hay không (xem Phần 2)

### Bước 3: Phân tích nguyên nhân gốc rễ (tái sử dụng vòng khép kín cứng của gỡ lỗi nguyên nhân gốc rễ)

- Tái sử dụng danh sách giả thuyết + truy vết ngược + cổng phân định nguyên nhân gốc rễ vs bản vá của `root-cause-debugging.md`
- **Truy vấn 5 Whys**: tiếp tục hỏi "tại sao" cho từng nguyên nhân gốc rễ cho đến khi chạm tới hạng mục cải tiến có thể thực thi được (ví dụ: "phát hành không đi qua canary" → tại sao không đi → quy trình phát hành không có cổng kiểm soát canary)
- **Phân biệt nguyên nhân gốc rễ / yếu tố kích hoạt / yếu tố khuếch đại**: nguyên nhân gốc rễ là đối tượng cần sửa, yếu tố kích hoạt là lý do lần này sự cố xảy ra, yếu tố khuếch đại là lý do tác động lại lớn như vậy (ví dụ: không có dự phòng, không có công tắc hạ cấp)

### Bước 4: Khép kín hạng mục hành động (nguyên tắc không đổ lỗi)

- Định dạng mỗi hạng mục hành động: `[Hành động] + [Người phụ trách/Vai trò] + [Thời hạn] + [Cách xác minh]`
- Hạng mục hành động chia làm ba loại: **Nhóm khắc phục** (sửa nguyên nhân gốc rễ), **Nhóm phòng ngừa** (ngăn ngừa sự cố tương tự: giám sát, cảnh báo, phương án ứng phó, cổng phát hành), **Nhóm quy trình** (cải tiến quy trình)
- Sau khi kết thúc buổi tổng kết phải có người theo dõi các hạng mục hành động; buổi tổng kết lần sau phải rà soát trạng thái các hạng mục hành động của lần trước đầu tiên
- Yêu cầu ngôn từ: nói về khiếm khuyết của "hệ thống / quy trình / công cụ", không nói về "sai sót của ai"; sai sót cá nhân cũng phải chuyển hóa thành cải tiến quy trình / công cụ

### Bước 5: Mẫu báo cáo tổng kết sự cố

```
## 事故复盘报告

**事故编号 / 标题**：[ID] - [一句话]
**严重度**：S1/S2/S3
**时间线**：[见上表，含发现延迟与恢复延迟分析]
**影响**：[范围 / 时长 / 用户与数据影响 / SLO 影响]
**根因**：[根因 + 触发因素 + 放大因素]
**证据**：[监控截图 / 日志 / 时间线数据]
**行动项**：[修复类 / 防护类 / 复盘类，含负责人、截止、验证]
**预防措施**：[同类事故的流程 / 工具改进]
**遗留**：[未验证项 / 未决问题]
```

## Phần 2: SLO và ngân sách lỗi

### Bước 1: Định nghĩa SLI (Chỉ số dịch vụ)

SLI phải thu thập được và tính toán được; các ví dụ phổ biến:

| Chiều đo | Ví dụ SLI |
| ---- | -------- |
| Độ khả dụng | Tỷ lệ yêu cầu hợp lệ thành công (không phải 5xx / tổng số yêu cầu) |
| Độ trễ | Tỷ lệ yêu cầu có P50 / P95 / P99 nằm trong ngưỡng |
| Thông lượng | Số yêu cầu / số thông điệp xử lý mỗi phút |
| Độ tươi dữ liệu | Độ lệch giữa thời điểm đồng bộ thành công gần nhất và thời điểm hiện tại |
| Tính bền vững | Tỷ lệ ghi thành công và không bị mất dữ liệu |

Định nghĩa SLI phải xác định rõ **mẫu số** (những yêu cầu nào được tính) và **cửa sổ thời gian** (trượt 28 ngày / 30 ngày / theo quý).

### Bước 2: Thiết lập SLO (Mục tiêu dịch vụ)

- SLO là **quyết định kinh doanh**: được thiết lập sau khi cân bằng với kỳ vọng người dùng, cam kết thương mại và chi phí, không phải con số 99.99% nghĩ đại
- Khuyến nghị thiết lập ở mức "đủ dùng và có khoảng dự phòng": ví dụ cam kết với người dùng là 99.9%, SLO có thể đặt 99.95% (chừa ngân sách lỗi để ứng phó sự cố)
- Phân cấp: thiết lập tách biệt giữa luồng cốt lõi (SLO cao) và tính năng phụ trợ (SLO thấp), tránh áp dụng cào bằng một mức cho tất cả

### Bước 3: Ngân sách lỗi (Error Budget)

```
错误预算 = 1 - SLO
消耗 = 窗口内实际不可用时间 / 窗口总时间
剩余 = 错误预算 - 消耗
```

- Ngân sách lỗi cạn kiệt → dừng phát hành tính năng mới, ưu tiên làm các công việc về độ tin cậy (đây là giá trị quản trị cốt lõi của SLO)
- Tốc độ tiêu hao được giám sát bằng **tỷ lệ đốt**: `Tỷ lệ đốt = Mức tiêu hao hiện tại / Tỷ lệ thời gian`. Ví dụ: cửa sổ 30 ngày, mới 10 ngày đã tiêu hao 50% ngân sách → tỷ lệ đốt = 0.5 / (10/30) = 1.5 (vượt tốc độ cho phép)

### Bước 4: Chiến lược cảnh báo (dùng tỷ lệ đốt thay vì ngưỡng thô)

| Tỷ lệ đốt | Cửa sổ | Mức cảnh báo | Hành động |
| ------ | ---- | -------- | ---- |
| ≥ 14.4 | 1h | Pager (Ngay lập tức) | Rất có thể đang vi phạm SLO, phản hồi ngay lập tức |
| ≥ 6 | 6h | Pager (Khẩn cấp vừa) | Rủi ro cao, phản hồi sớm nhất có thể |
| ≥ 3 | 24h | Ticket (Trong ngày) | Cần chú ý, sắp xếp kiểm tra |
| ≥ 1 | 3d | Ticket (Trong tuần) | Sắp chạm lằn ranh đỏ ngân sách, lên kế hoạch xử lý độ tin cậy |
| < 1 | Dài hạn | Không | Khỏe mạnh |

Cảnh báo phải dẫn tới hành động được: mỗi cảnh báo cần ghi rõ tác động, nguyên nhân gốc rễ có thể xảy ra và lệnh kiểm tra sơ bộ; nghiêm cấm cảnh báo vô nghĩa kiểu "chỉ số quá cao".

### Bước 5: Vòng khép kín quản trị SLO

- Cập nhật sau mỗi lần tổng kết sự cố: lần này đã tiêu hao bao nhiêu ngân sách lỗi? Còn lại bao nhiêu? Theo tỷ lệ đốt hiện tại thì bao giờ cạn?
- Rà soát hàng tháng: SLO có còn phù hợp với kỳ vọng kinh doanh không? Cảnh báo có hiệu quả không (tỷ lệ báo giả / tỷ lệ bỏ sót)?
- Thay đổi SLO phải đi qua bản ghi quyết định: lý do thay đổi, tác động, điều kiện thu hồi (xem `architecture-decision.md`)

## Xử lý dự phòng khi thất bại

| Loại thất bại | Hành động |
| -------- | ---- |
| Không có dữ liệu giám sát để tổng kết | Ghi rõ trung thực là "thiếu dữ liệu", thêm hạng mục hành động "bổ sung giám sát", không bịa đặt dòng thời gian |
| Không thu thập được SLI | Tạm xấp xỉ bằng nhật ký / chỉ số hiện có, xác định rõ khoảng trống thu thập và đưa vào hạng mục hành động |
| Hạng mục hành động không có người nhận | Không đóng hồ sơ tổng kết, chỉ lưu trữ sau khi xác định rõ vai trò tiếp nhận |
| Quy chuẩn tính ngân sách lỗi chưa rõ ràng | Thống nhất quy chuẩn cửa sổ và mẫu số trước rồi mới xuất số liệu |
