---
name: pivot
description: "Tài liệu hướng dẫn vận hành để tạo PivotTable bằng CLI MiniMaxXlsx. Hãy coi đây là nguồn tham chiếu chuẩn xác trước khi gọi lệnh con pivot."
---

# Sổ tay Vận hành Pivot

Sử dụng hướng dẫn này khi một workbook cần tổng hợp theo nhóm, bảng tóm tắt chéo theo hai trục, hoặc phân tích truy sâu tương tác.

## 1) Cổng Quyết định

Chọn chế độ PivotTable khi có từ một điều kiện sau trở lên:

- Yêu cầu chỉ định rõ ràng cần một bảng pivot
- Tập dữ liệu đủ lớn khiến các bảng tóm tắt chỉ dùng công thức trở nên khó bảo trì
- Người dùng cần tính tổng theo từng danh mục, tách số lượng đếm, hoặc phân tích chi tiết theo hai chiều
- Kết quả đầu ra phải hỗ trợ lọc và nhóm lại thủ công ngay trong Excel

Không ép dùng chế độ PivotTable cho các phép tính tổng một dòng đơn giản. Hãy dùng công thức cho các phép toán tĩnh, đơn giản.

## 2) Quy chuẩn Sẵn sàng Đầu vào

Trước khi chạy bất kỳ lệnh pivot nào, hãy xác nhận:

- Có hàng tiêu đề và mọi tiêu đề đều là duy nhất
- Khối dữ liệu nguồn không có ô gộp (merged cells)
- Không có hàng trống ngắt quãng bên trong khối dữ liệu
- Các trường tổng hợp phải là kiểu số tại những nơi bắt buộc
- Các công thức trong workbook đã vượt qua kiểm tra cấu trúc

Chuỗi kiểm tra tiền kỳ được khuyến nghị:

```bash
./scripts/MiniMaxXlsx refcheck working.xlsx
./scripts/MiniMaxXlsx info working.xlsx --pretty
```

Kết quả từ `info` là nguồn chuẩn xác tuyệt đối. Không bao giờ tự đoán tên trang tính hoặc vùng dữ liệu theo cách thủ công.

## 3) Quy trình Bảy Điểm kiểm soát

Tuân thủ chính xác quy trình này để tránh làm hỏng tệp:

1. **Lắp ráp workbook nền** bằng openpyxl (trang bìa, dữ liệu thô, các trang tính phụ trợ)
2. **Lưu một lần** và chạy `refcheck`
3. **Kiểm tra siêu dữ liệu** bằng `info --pretty`
4. **Soạn thảo lệnh pivot** từ các tiêu đề và vùng dữ liệu đã kiểm tra
5. **Chạy pivot như thao tác ghi cuối cùng**
6. **Chạy xác thực cấu trúc** bằng `check`
7. **Bàn giao mà không mở lại tệp đầu ra bằng openpyxl**

Lý do điểm kiểm soát 7 quan trọng: lần lưu thứ hai bằng openpyxl có thể đóng gói lại các mối liên kết XML và làm mất hiệu lực cấu trúc bên trong của pivot.

## 4) Giao diện Lệnh

### Tham số bắt buộc

| Tham số | Ý nghĩa | Ví dụ |
|---|---|---|
| `input.xlsx` | Workbook nguồn để đọc | `working.xlsx` |
| `output.xlsx` | Workbook mới sẽ được tạo | `deliverable.xlsx` |
| `--source` | Vùng dữ liệu nguồn đầy đủ kèm tiền tố tên trang tính | `"RevenueLog!B3:H920"` |
| `--location` | Ô neo đặt pivot | `"PivotBoard!C4"` |
| `--values` | Danh sách chỉ số + hàm rút gọn | `"NetAmount:sum,OrderNo:count"` |

### Tham số tùy chọn

| Tham số | Ý nghĩa | Ví dụ |
|---|---|---|
| `--rows` | Các trường nhóm theo hàng | `"Region,Channel"` |
| `--cols` | Các trường nhóm theo cột | `"Quarter"` |
| `--filters` | Bộ lọc trang | `"Year,Owner"` |
| `--name` | Tên đối tượng pivot | `"QuarterlyMix"` |
| `--style` | Giao diện (`monochrome` / `finance`) | `"monochrome"` |
| `--chart` | Biểu đồ đi kèm (`bar` / `line` / `pie`) | `"line"` |

Các hàm rút gọn được hỗ trợ: `sum`, `count`, `avg`, `average`, `min`, `max`.

## 5) Mẫu Lắp ghép Tham số

Xây dựng các tham số theo thứ tự sau để giảm thiểu sai sót:

1. `--location` (đích đến trước tiên)
2. `--values` (nội dung cần tổng hợp)
3. `--source` (nguồn gốc dữ liệu)
4. `--rows` / `--cols` / `--filters` (cách phân lát dữ liệu)
5. `--name` / `--style` / `--chart` (cách trình bày)

Thứ tự này là có chủ đích: bắt đầu từ mục tiêu báo cáo, tiếp đến ý định chỉ số, rồi mới tới nguồn gốc dữ liệu.

## 6) Bộ Ví dụ Mới

### Kịch bản A: Tổng hợp độ trễ vận hành

```bash
./scripts/MiniMaxXlsx pivot \
    ops_raw.xlsx ops_pivot.xlsx \
    --location "OpsPivot!B5" \
    --values "LatencyMs:avg,RequestId:count" \
    --source "ApiEvents!A1:G1800" \
    --rows "Service,Cluster" \
    --filters "ReleaseTag" \
    --name "LatencyOverview" \
    --style "monochrome" \
    --chart "line"
```

### Kịch bản B: Cơ cấu lượt khám phòng khám theo tháng

```bash
./scripts/MiniMaxXlsx pivot \
    clinic_daily.xlsx clinic_report.xlsx \
    --location "VisitSummary!A4" \
    --values "VisitFee:sum,VisitId:count" \
    --source "VisitLog!A1:F2400" \
    --rows "Department" \
    --cols "VisitMonth" \
    --name "DeptVisitMix" \
    --style "finance" \
    --chart "bar"
```

### Kịch bản C: Thành phần hư hỏng tại kho bãi

```bash
./scripts/MiniMaxXlsx pivot \
    warehouse_events.xlsx warehouse_dashboard.xlsx \
    --location "LossShare!D3" \
    --values "LossCost:sum" \
    --source "DamageRecords!A1:E460" \
    --rows "LossType" \
    --filters "Warehouse" \
    --name "LossStructure" \
    --chart "pie"
```

## 7) Quy tắc Xác thực và Phát hành

Chạy:

```bash
./scripts/MiniMaxXlsx check deliverable.xlsx
```

- Mã thoát `0`: đạt chuẩn ứng viên phát hành
- Khác không: không vá trực tiếp tệp xlsx tại chỗ; hãy tạo lại từ đầu theo luồng nguồn đã được sửa lỗi

## 8) Sổ tay Xử lý Lỗi

| Triệu chứng | Nguyên nhân khả dĩ | Hành động |
|---|---|---|
| Pivot không hiển thị bản ghi nào | Vùng dữ liệu nguồn bị cắt xén | Chạy lại `info`, mở rộng `--source` ra toàn bộ khối dữ liệu |
| "Field not found" | Tên tiêu đề không khớp hoặc gõ sai chính tả | Sao chép nguyên văn tên tiêu đề trực tiếp từ kết quả của `info` |
| Xác thực thất bại trên các nút pivot | Các mối liên kết pivot bị hỏng | Dựng lại từ workbook nền, chạy pivot một lần ở bước cuối cùng |
| Thực thi CLI thất bại bất thường | Workbook đang bị khóa bởi ứng dụng khác | Đóng tiến trình Excel/WPS và thử lại |

## 9) Các Điều Cấm Tuyệt đối

- Không tự dựng thủ công mã XML của pivot
- Không chạy pivot trước khi hoàn tất toàn bộ chỉnh sửa trang tính bằng openpyxl
- Không mở và lưu lại tệp đầu ra của pivot bằng openpyxl
- Không bàn giao các tệp không vượt qua lệnh `check`

Nếu bất kỳ điều cấm nào bị vi phạm, hãy tạo lại workbook hoàn toàn từ đầu đến cuối.
