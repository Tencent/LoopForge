---
name: charts
description: "Hướng dẫn tạo và kiểm tra biểu đồ cho kỹ năng minimax-xlsx. Đọc tài liệu này khi tác vụ yêu cầu biểu đồ Excel nhúng hoặc trực quan hóa dữ liệu."
---

**Lưu ý về đường dẫn**: Các đường dẫn tương đối trong tài liệu này (ví dụ: `./scripts/`) được neo theo thư mục kỹ năng chứa tệp này.

<embedded_objects>

## Biểu đồ phải là đối tượng nhúng thực sự

**Thái độ chủ động về trực quan hóa:**
- Nếu người dùng yêu cầu biểu đồ hoặc hình ảnh trực quan, hãy tạo ngay lập tức — đừng chờ hướng dẫn cho từng bộ dữ liệu
- Khi một workbook có nhiều bảng dữ liệu, mỗi bảng nên có ít nhất một biểu đồ trừ khi người dùng yêu cầu khác
- Nếu bất kỳ bộ dữ liệu nào thiếu biểu đồ, hãy giải thích lý do và xác nhận trước khi bàn giao

**Những điều KHÔNG được làm:**
- Xuất ra một tab "chart dataset" chỉ mang tính phụ trợ và yêu cầu người dùng tự chèn biểu đồ thủ công
- Đánh dấu công việc biểu đồ đã hoàn tất trong khi vẫn để người dùng cuối tự hoàn thành việc chèn biểu đồ
- Đánh dấu "Add visual charts" là đã hoàn thành mà không nhúng các đối tượng biểu đồ thực tế

**Những điều BẮT BUỘC phải làm:**
- Tạo các biểu đồ nhúng bên trong tệp `.xlsx` thông qua openpyxl theo mặc định
- Chỉ xuất ảnh độc lập (PNG/JPG) khi được yêu cầu rõ ràng

</embedded_objects>

<creation_sequence>

**Trình tự bắt buộc:**
```
1. Construct the workbook with openpyxl (data, styling)
2. Insert charts using openpyxl.chart classes
3. Save the file
4. Run chart to confirm charts have data and detect overlaps
5. If exit code is 1 → fix empty/malformed charts
6. If overlaps reported → reposition charts (see overlap fixing below)
```

</creation_sequence>

<code_samples>

**Các lệnh import:**
```python
from openpyxl import Workbook
from openpyxl.chart import BarChart, LineChart, PieChart, Reference
from openpyxl.chart.label import DataLabelList
```

**Hướng dẫn từng bước tạo biểu đồ cột:**
```python
from openpyxl import Workbook
from openpyxl.chart import BarChart, Reference

wb = Workbook()
ws = wb.active

rows = [
    ['Region', 'Revenue'],
    ['East', 480],
    ['West', 320],
    ['North', 560],
    ['South', 410],
]
for r in rows:
    ws.append(r)

ch = BarChart()
ch.type = "col"
ch.style = 10
ch.title = "Revenue by Region"
ch.y_axis.title = 'Revenue'
ch.x_axis.title = 'Region'

vals = Reference(ws, min_col=2, min_row=1, max_row=5)
cats = Reference(ws, min_col=1, min_row=2, max_row=5)

ch.add_data(vals, titles_from_data=True)
ch.set_categories(cats)
ch.shape = 4

ws.add_chart(ch, "E2")

wb.save('output.xlsx')
```

### Chọn loại biểu đồ

| Dạng dữ liệu | Lớp biểu đồ | Cấu hình chính |
|---|---|---|
| So sánh theo chiều dọc | `BarChart()` | `type="col"` (dọc) hoặc `type="bar"` (ngang) |
| Xu hướng theo thời gian | `LineChart()` | `style=10`, tùy chọn điểm đánh dấu (markers) |
| Phân bổ tỷ lệ | `PieChart()` | Không cần trục tọa độ |
| Phân tán tích lũy | `AreaChart()` | `grouping="standard"` |

### Mẫu biểu đồ đường
```python
from openpyxl.chart import LineChart, Reference

ch = LineChart()
ch.title = "Trend Analysis"
ch.style = 13
ch.y_axis.title = 'Value'
ch.x_axis.title = 'Month'

vals = Reference(ws, min_col=2, min_row=1, max_row=13, max_col=3)
ch.add_data(vals, titles_from_data=True)
cats = Reference(ws, min_col=1, min_row=2, max_row=13)
ch.set_categories(cats)

ws.add_chart(ch, "E2")
```

### Mẫu biểu đồ tròn
```python
from openpyxl.chart import PieChart, Reference

pie = PieChart()
pie.title = "Market Share"

vals = Reference(ws, min_col=2, min_row=1, max_row=5)
labels = Reference(ws, min_col=1, min_row=2, max_row=5)

pie.add_data(vals, titles_from_data=True)
pie.set_categories(labels)

ws.add_chart(pie, "E2")
```

</code_samples>

<post_check>

**Kiểm tra sau khi tạo (bắt buộc không thể bỏ qua):**
```bash
./scripts/MiniMaxXlsx chart output.xlsx -v
```
Mã thoát 1 có nghĩa là biểu đồ bị lỗi — bắt buộc phải sửa. Không biện minh — nếu chart báo lỗi, biểu đồ ĐÓ bị lỗi bất kể dữ liệu được nhúng như thế nào.

</post_check>

<collision_handling>

### Phát hiện và xử lý chồng chéo

`chart` tự động phát hiện va chạm biểu đồ trên mỗi trang tính. Khi có báo cáo chồng chéo, hãy đặt lại vị trí biểu đồ trước khi bàn giao.

**Các trường trong báo cáo chồng chéo**: `ChartA`, `ChartB`, `SheetName`, `RangeA`, `RangeB`, `OverlapRegion`, `OverlapPercentage`

**Hướng dẫn đặt lại vị trí:**
- **Xếp chồng theo chiều dọc** (ưu tiên): Đặt các biểu đồ bên dưới nhau với **2 hàng trống** ở giữa
- **Đặt cạnh nhau**: Khi chiều rộng trang tính cho phép, đặt theo chiều ngang với khoảng cách **1 cột trống**
- **Kích thước đồng nhất**: Giữ các biểu đồ trên cùng một trang tính có kích thước đồng đều (mặc định: rộng 10 cột x cao 15 hàng)
- Sử dụng dữ liệu vị trí từ đầu ra `-v` để tính toán các neo (anchor) không chồng chéo

**Ví dụ sửa lỗi chồng chéo:**
```python
# chart reported: chart1 at E2:N17, chart2 at E15:N30 (overlap at E15:N17)
# Fix: stack vertically with 2-row gap
from openpyxl import load_workbook

wb = load_workbook('output.xlsx')
ws = wb['SheetName']

for i, chart in enumerate(ws._charts):
    chart.anchor = f'E{2 + i * 17}'  # 15 rows height + 2 rows gap

wb.save('output.xlsx')
```

Sau khi đặt lại vị trí, chạy lại `chart -v` để xác nhận không còn chồng chéo.

**Màu sắc biểu đồ phù hợp với chủ đề:**
- Thang độ xám: `2C2C2C`, `6B6B6B`, `1565C0`, `5B8DB8`
- Tài chính: `1B3A5C`, `2A6496`, `5B9BD5`, `8FBCD8`

**Hướng dẫn chọn loại biểu đồ:**
| Kịch bản dữ liệu | Biểu đồ | Trường hợp sử dụng |
|---|---|---|
| Diễn biến theo thời gian | Line | Chuỗi thời gian |
| So sánh danh mục | Column/Bar | Các chỉ số đặt cạnh nhau |
| Tỷ trọng bộ phận trên tổng thể | Pie/Doughnut | Tỷ lệ phần trăm (tối đa 6 mục) |
| Độ phân tán dữ liệu | Histogram | Hình dạng phân phối |
| Mối quan hệ giữa các biến | Scatter | Phân tích tương quan |

</collision_handling>
