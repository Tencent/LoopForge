# Đo lường hiệu suất và chi phí (engineering-metrics)

> Chuyên mục tầng kỷ luật kỹ thuật: biến các câu hỏi "hiệu suất có cao không / nợ kỹ thuật nặng đến đâu / hệ thống này có đắt không / có đáng làm không" thành những con số có thể thu thập và đánh giá được. Không thay thế `incident-review` (SLO độ tin cậy) và `performance-benchmark` (đường cơ sở hiệu năng đơn điểm).

**Kích hoạt**: hiệu suất R&D, DORA, chu kỳ bàn giao, tần suất triển khai, tỷ lệ thay đổi gây lỗi, MTTR, định lượng nợ kỹ thuật, dung lượng, chi phí, ROI, đầu tư - đầu ra, thời gian hoàn vốn.

## Phạm vi áp dụng

- **Nạp**: Khi cần định lượng hiệu quả bàn giao, lãi suất nợ kỹ thuật, mức tải dung lượng, chi phí đơn vị hoặc ROI của phương án.
- **Bỏ qua**: Tinh chỉnh hiệu năng đơn lẻ (dùng `performance-benchmark`); mục tiêu độ tin cậy và ngân sách lỗi (dùng `incident-review`); ước lượng giờ công và lập lịch (ngoài phạm vi của skill này).
- **Tuyên bố phạm vi**: Tài liệu reference này cung cấp **quy chuẩn đo lường và tiêu chí đánh giá**; cơ chế đánh giá nhân sự cấp tổ chức và phê duyệt ngân sách không nằm trong phạm vi.

**Nguyên tắc sắt**: Các chỉ số dùng để xác định điểm nghẽn hệ thống, **nghiêm cấm dùng để đánh giá hiệu suất cá nhân** (xem phản mẫu ở Bước 2).

## Quy trình thực thi

### Bước 1: Quy chuẩn bốn chỉ số DORA

| Chỉ số | Định nghĩa | Mẫu số | Điểm thu thập |
| - | - | - | - |
| Chu kỳ bàn giao (Lead Time) | Thời lượng từ lúc commit mã đến khi sẵn sàng trên production | Mỗi lần phát hành | Dấu thời gian commit → dấu thời gian hoàn tất triển khai |
| Tần suất triển khai (Deploy Freq) | Số lần triển khai lên production trên một đơn vị thời gian | Theo tuần hoặc theo ngày | Nhật ký triển khai |
| Tỷ lệ thay đổi gây lỗi (CFR) | Tỷ lệ phần trăm số lần triển khai dẫn đến rollback / hotfix / sự cố | **Tổng số lần triển khai** | Nhật ký triển khai liên kết với nhật ký sự cố |
| MTTR | Thời lượng trung bình từ khi phát hiện sự cố đến khi khôi phục | **Số lần sự cố** | Thời điểm cảnh báo → thời điểm khôi phục |

Quy tắc:

1. Mỗi chỉ số phải ghi rõ **mẫu số** (những request / lần triển khai / sự cố nào được tính vào); quy chuẩn không rõ ràng thì không đưa ra con số.
2. Không thu thập được dữ liệu → **bổ sung gắn điểm đo (tracking) trước**, nghiêm cấm dùng giá trị ước lượng để giả làm số liệu đo thực tế (đồng bộ với phần "Tiêu chuẩn chất lượng" của `performance-benchmark.md`: không có đường cơ sở thì không được tuyên bố cải thiện).
3. Bốn chỉ số phải được đưa ra **đồng thời**; chỉ đưa một chỉ số (đặc biệt là chỉ đưa tần suất triển khai) bị coi là báo cáo có chọn lọc.

### Bước 2: Phản mẫu đo lường (loại trừ trước, giải thích số liệu sau)

| Phản mẫu | Biểu hiện | Hệ quả |
| - | - | - |
| Đánh giá cá nhân | Dùng DORA để đánh giá hiệu suất cá nhân | Định luật Goodhart: chỉ số bị thao túng (chia nhỏ commit để tăng tần suất ảo, ém nhẹm báo cáo sự cố) |
| Tối ưu đơn chỉ số | Chỉ đẩy cao tần suất triển khai | Tỷ lệ thay đổi gây lỗi tăng theo tương ứng, hiệu quả ròng là âm |
| Trôi lệch quy chuẩn | Quy chuẩn thống kê mỗi kỳ một khác | Không thể so sánh xu hướng, kết luận vô hiệu |
| Không có đường cơ sở | Nói thẳng "hiệu suất cải thiện rõ rệt" | Kết luận vô hiệu |

- Trong đầu ra phải **tuyên bố tường minh** "Nhóm chỉ số này không dùng để đánh giá cá nhân", và coi tuyên bố đó là một phần của sản phẩm bàn giao.

### Bước 3: Định lượng nợ kỹ thuật (phương pháp tính lãi)

- Lãi của từng khoản nợ = chi phí phát sinh thêm hàng tháng (giờ công nhân sự / chi phí máy móc / tổn thất do sự cố, chọn bất kỳ quy chuẩn nào **có thể định lượng được** và ghi chú rõ).
- Tổng lãi của sổ theo dõi = Σ lãi từng khoản, dùng cho `technical-strategy.md` để sắp xếp thứ tự ưu tiên và đánh giá trường hợp "phá lệ".
- Quy chuẩn tính lãi phải nhất quán với các trường trong sổ theo dõi của `technical-strategy.md`, **nghiêm cấm tồn tại song song hai bộ thuật toán tính**.

### Bước 4: Dung lượng và chi phí

| Hạng mục | Quy chuẩn | Cổng kiểm soát (hành động kích hoạt) |
| - | - | - |
| Mức tải dung lượng | Đỉnh tải hiện tại / Dung lượng thiết kế | > 70% → kích hoạt đánh giá mở rộng dung lượng |
| Chi phí trên mỗi request | Chi phí tháng / Tổng lượng request tháng | Tăng > 20% so với kỳ trước → kích hoạt rà soát nguyên nhân |
| Hồi quy chi phí | Chi phí đơn vị phiên bản mới so với trước khi phát hành | Cứ tăng là bị coi là hồi quy, phải giải trình lý do bằng văn bản |

- Thiếu dữ liệu dung lượng → xuất ra "Danh mục cần bổ sung thu thập", không bịa đặt con số mức tải.
- Quy chuẩn chi phí phải ghi rõ có bao gồm mạng / lưu trữ / lời gọi bên thứ ba hay không (khi quy chuẩn chưa đầy đủ thì ghi chú rõ chứ không dùng giá trị xấp xỉ).

### Bước 5: Tiêu chí đánh giá ROI

- Lợi ích quy năm = Số người bị ảnh hưởng × Tần suất × Lợi ích mỗi lần (hoặc tổn thất mỗi lần).
- Thời gian hoàn vốn = Tổng chi phí / Lợi ích quy năm; **tổng chi phí bắt buộc phải bao gồm chi phí bảo trì dài hạn** (chi phí phát triển một lần không tính vào bảo trì).
- Tiêu chí đánh giá: Thời gian hoàn vốn > 12 tháng → phải đưa ra lý do chiến lược; nếu không đưa ra được thì chuyển sang giải pháp nhẹ hơn (đồng bộ với câu hỏi thứ 5 trong phần "Tiền điều kiện: Truy nguyên yêu cầu (Năm câu hỏi)" của `spec-driven-development.md`).
- Nghiêm cấm: chỉ tính lợi ích mà không tính chi phí bảo trì; đưa các hạng mục không thể định lượng như "cải thiện trải nghiệm" vào phần lợi ích.

### Bước 6: Ranh giới với các chỉ số hiện có (tránh tính trùng)

| Cơ chế hiện có | Phạm vi phụ trách | Tài liệu reference này có trùng lặp không |
| - | - | - |
| SLO / Ngân sách lỗi / Tốc độ tiêu hao (`incident-review.md`) | Độ tin cậy | Không trùng lặp |
| Đường cơ sở thời gian xử lý / bộ nhớ / QPS (`performance-benchmark.md`) | Hiệu năng đơn điểm | Không trùng lặp |
| Tài liệu reference này | Hiệu quả bàn giao + Nợ kỹ thuật + Chi phí dung lượng + ROI | — |

- Khi tham chiếu các chỉ số từ hai nơi còn lại, **chỉ trích dẫn chứ không tính lại**, tránh để cùng một con số xuất hiện hai quy chuẩn khác nhau.

## Định dạng đầu ra

```
## 效能指标（DORA）
| 指标 | 数值 | 分母口径 | 采集点 | 数据来源（实测/待补） |

## 度量声明
本组指标用于定位系统瓶颈，不用于个人绩效评价。

## 技术债利息
| 债务 ID | 每月成本 | 口径 | 总利息 |

## 容量与成本
| 项 | 当前值 | 门禁阈值 | 是否触发 |

## ROI 结论
年化收益 / 总成本（含维护）/ 回收期 / 结论（做 / 改更轻解法 / 不做）
```

## Tiêu chuẩn chất lượng

- Bốn chỉ số phải đầy đủ và ghi rõ mẫu số; quy chuẩn không rõ ràng thì không được đưa ra con số.
- Bắt buộc phải xuất ra tuyên bố "không dùng để đánh giá cá nhân".
- Quy chuẩn tính lãi nợ kỹ thuật phải nhất quán với sổ theo dõi; nếu không nhất quán thì phải làm lại.
- Khi thiếu dữ liệu dung lượng / chi phí thì phải đưa ra danh mục thu thập, nghiêm cấm bịa đặt.
- ROI bắt buộc phải bao gồm chi phí bảo trì, tiêu chí thời gian hoàn vốn (12 tháng) phải đưa ra kết luận tường minh.

## Cơ chế dự phòng khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu dự phòng | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Quy chuẩn DORA | Thiếu dữ liệu tại điểm thu thập | Xuất danh mục yêu cầu gắn điểm đo (tracking) + các chỉ số xấp xỉ hiện có (phải ghi chú là xấp xỉ) | Ghi chú "Chỉ số chờ bổ sung", không được đưa ra kết luận xu hướng |
| Bước 2: Loại trừ phản mẫu | Người dùng khăng khăng dùng để đánh giá hiệu suất cá nhân | Giải thích rủi ro bằng văn bản (Định luật Goodhart) và giữ nguyên quyết định của họ | Ghi chú "Đã cảnh báo rủi ro, người dùng quyết định giữ nguyên" |
| Bước 3: Lãi nợ kỹ thuật | Không thể định lượng lãi của từng khoản nợ | Lùi về sắp xếp định tính theo "Phạm vi ảnh hưởng × Tần suất" | Ghi chú "Lãi chờ định lượng" |
| Bước 4: Dung lượng và chi phí | Quy chuẩn chi phí chưa đầy đủ | Xuất danh mục quy chuẩn và các khoảng thiếu hụt | Ghi chú "Quy chuẩn chưa đủ", không đưa ra chi phí đơn vị |
| Bước 5: ROI | Không thể định lượng lợi ích | Chuyển sang giải trình lợi ích định tính + nêu rõ không thể định lượng | Ghi chú thời gian hoàn vốn là "Không thể tính toán", giao người dùng quyết định |
| Bước 6: Đối chiếu ranh giới | Xung đột quy chuẩn với SLO / đường cơ sở | Lấy quy chuẩn của cơ chế hiện có làm chuẩn và trích dẫn lại, không tính lại | Ghi chú điểm xung đột và giao người dùng phán quyết |



> Quy chuẩn số lần thử lại xem thống nhất tại phần "Đường cơ sở thử lại khi thất bại" của `delivery-assurance.md`, bảng này chỉ liệt kê các hạng mục khác biệt (Mục tiêu dự phòng / Lộ trình leo thang).

## Các reference liên quan

- **technical-strategy** (Chiến lược và tiến hóa kỹ thuật) — Nguồn dữ liệu về quy chuẩn lãi và thứ tự trả nợ trong sổ theo dõi nợ kỹ thuật
- **performance-benchmark** (Kiểm thử chuẩn hiệu năng) — Đường cơ sở hiệu năng đơn điểm, tài liệu reference này không lặp lại
- **incident-review** (Hậu kiểm sự cố và SLO) — Các chỉ số độ tin cậy (SLI/SLO/ngân sách lỗi), tài liệu reference này không lặp lại
- **spec-driven-development** (Phát triển hướng Spec) — Lợi ích / thời gian hoàn vốn trong tiêu chí giá trị tham chiếu theo quy chuẩn của tài liệu reference này
- **production-readiness** (Sẵn sàng cho production) — Cổng kiểm soát dung lượng và chi phí được đưa vào kiểm tra PRR
- **project-memory-management** (Quản lý bộ nhớ dự án) — Lưu giữ đường cơ sở chỉ số và các thay đổi về quy chuẩn
