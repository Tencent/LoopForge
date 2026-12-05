---
name: styling
description: "Tài liệu tham chiếu tạo kiểu trực quan cho skill minimax-xlsx. Chứa các bảng màu chủ đề (grayscale/financial/verdant/dusk), công thức định dạng có điều kiện và quy cách bố cục trang bìa. Hãy đọc tài liệu này trước khi viết mã tạo kiểu openpyxl."
---

<neutral_palette>
## Chủ đề Grayscale (Mặc định tiêu chuẩn)

### Kỷ luật màu sắc (Bắt buộc tuân thủ nghiêm ngặt)

**Các tông màu nền tảng (chỉ ba màu này):**
- **Trắng (#FEFEFE)** — nền, các vùng dữ liệu
- **Đen (#1A1A1A)** — văn bản nội dung, tiêu đề chính
- **Xám (nhiều sắc độ)** — các thành phần cấu trúc, đường viền, nhãn phụ

**Màu nhấn duy nhất: Xanh dương**
- Đối với mọi điểm nhấn, sự phân biệt hoặc chú thích nổi bật, hãy sử dụng **màu xanh dương** ở các mức cường độ khác nhau
- Không dùng màu xanh lá, đỏ, cam, tím hoặc các sắc thái màu khác (ngoại lệ: các chỉ báo tài chính đặc thù theo khu vực)

### Các hạn chế tuyệt đối

- Tránh các nhóm sắc màu bổ sung (xanh lá/đỏ/cam/tím/vàng/hồng) trừ khi quy ước tài chính đặc thù của thị trường yêu cầu rõ ràng
- Không dùng bảng màu cầu vồng hoặc đa sắc
- Không dùng các tông màu bão hòa/rực rỡ ngoại trừ màu nhấn xanh dương
- Không dùng dải chuyển sắc xuyên qua nhiều họ màu

### Bảng màu triển khai

```python
from openpyxl.styles import PatternFill, Font, Border, Side, Alignment

# Foundation tones
tone_bg = "FEFEFE"
tone_subtle = "F2F3F4"
tone_stripe = "F6F7F8"

tone_primary = "1A1A1A"
tone_header = "2C2C2C"
tone_text = "1A1A1A"
tone_rule = "CBCBCB"

# Blue accent spectrum
accent_deep = "1565C0"
accent_mid = "5B8DB8"
accent_wash = "E3EDF7"

ws.sheet_view.showGridLines = False

hdr_fill = PatternFill(start_color=tone_header, end_color=tone_header, fill_type="solid")
hdr_font = Font(color="FEFEFE", bold=True)
for cell in ws['B2:F2'][0]:
    cell.fill = hdr_fill
    cell.font = hdr_font
```
</neutral_palette>

<fiscal_palette>
## Chủ đề Financial (Chỉ dành cho tác vụ Tiền tệ/Tài chính)

Kích hoạt bảng màu này khi tác vụ liên quan đến: cổ phiếu, GDP, lương thưởng, doanh thu, biên lợi nhuận, lập ngân sách, ROI, tài chính công hoặc các lĩnh vực tài chính tương tự.

### Màu sắc biến động giá theo khu vực (không thể thương lượng)

Tại thị trường Trung Quốc đại lục, giá tăng theo quy ước được hiển thị bằng **màu đỏ** và giá giảm bằng **màu xanh lá**. Đối với tất cả các thị trường khác, quy ước này đảo ngược: **màu xanh lá** cho mức tăng, **màu đỏ** cho mức giảm.

### Bảng màu triển khai

```python
from openpyxl.styles import PatternFill, Font, Border, Side, Alignment

fin_bg = "E8EEF2"
fin_text = "1A1A1A"
fin_accent = "FFF8E1"
fin_header = "1B3A5C"
fin_loss = "E53935"

ws.sheet_view.showGridLines = False

fh_fill = PatternFill(start_color=fin_header, end_color=fin_header, fill_type="solid")
fh_font = Font(color="FEFEFE", bold=True)
fh_mark = PatternFill(start_color=fin_accent, end_color=fin_accent, fill_type="solid")
for cell in ws['B2:F2'][0]:
    cell.fill = fh_fill
    cell.font = fh_font
```

</fiscal_palette>

<verdant_palette>
## Chủ đề Verdant (Sinh thái / Giáo dục / Nhân văn)

Kích hoạt bảng màu này khi tác vụ liên quan đến: phân tích môi trường, chỉ số giáo dục, nông nghiệp, y tế, báo cáo phát triển bền vững, khoa học sự sống hoặc nghiên cứu tổng quát phù hợp với tông màu hữu cơ ấm áp.

### Kỷ luật màu sắc

**Các tông màu nền tảng:**
- **Trắng sương (#F0F5F1)** — nền, các vùng dữ liệu
- **Xanh rừng đậm (#1A2E22)** — văn bản nội dung, tiêu đề chính
- **Xám xô thơm (nhiều sắc độ)** — các thành phần cấu trúc, đường viền, nhãn phụ

**Màu nhấn duy nhất: Vàng kim**
- Đối với điểm nhấn, sự phân biệt hoặc chú thích nổi bật, hãy sử dụng **vàng kim ấm** ở các mức cường độ khác nhau
- Không dùng màu xanh dương, đỏ, tím hoặc các sắc thái màu khác

### Bảng màu triển khai

```python
from openpyxl.styles import PatternFill, Font, Border, Side, Alignment

# Foundation tones
vrd_bg = "F0F5F1"
vrd_subtle = "E8F0EA"
vrd_stripe = "EDF2EE"

vrd_primary = "1A2E22"
vrd_header = "1B4332"
vrd_text = "1A2E22"
vrd_rule = "B5C7B9"

# Gold accent spectrum
vrd_accent_deep = "9E7C20"
vrd_accent_mid = "C9A84C"
vrd_accent_wash = "F5F0DC"

ws.sheet_view.showGridLines = False

vh_fill = PatternFill(start_color=vrd_header, end_color=vrd_header, fill_type="solid")
vh_font = Font(color="F0F5F1", bold=True)
vh_mark = PatternFill(start_color=vrd_accent_wash, end_color=vrd_accent_wash, fill_type="solid")
for cell in ws['B2:F2'][0]:
    cell.fill = vh_fill
    cell.font = vh_font
```
</verdant_palette>

<dusk_palette>
## Chủ đề Dusk (Công nghệ / Sáng tạo / Khoa học)

Kích hoạt bảng màu này khi tác vụ liên quan đến: chỉ số công nghệ, phân tích sản phẩm, báo cáo kỹ thuật, phân tích ngành sáng tạo, dữ liệu khoa học hoặc các sản phẩm bàn giao đạt chuẩn trình bày cần tính thẩm mỹ hiện đại.

### Kỷ luật màu sắc

**Các tông màu nền tảng:**
- **Oải hương nhạt (#F7F3FA)** — nền, các vùng dữ liệu
- **Nho đậm (#221429)** — văn bản nội dung, tiêu đề chính
- **Xám diên vĩ (nhiều sắc độ)** — các thành phần cấu trúc, đường viền, nhãn phụ

**Màu nhấn duy nhất: Đồng**
- Đối với điểm nhấn, sự phân biệt hoặc chú thích nổi bật, hãy sử dụng **màu đồng ấm** ở các mức cường độ khác nhau
- Không dùng màu xanh dương, xanh lá hoặc các sắc thái màu khác

### Bảng màu triển khai

```python
from openpyxl.styles import PatternFill, Font, Border, Side, Alignment

# Foundation tones
dsk_bg = "F7F3FA"
dsk_subtle = "F0ECF5"
dsk_stripe = "F3F0F7"

dsk_primary = "221429"
dsk_header = "3C1742"
dsk_text = "221429"
dsk_rule = "C4B8CE"

# Copper accent spectrum
dsk_accent_deep = "A0522D"
dsk_accent_mid = "C4724A"
dsk_accent_wash = "FAF0EB"

ws.sheet_view.showGridLines = False

dh_fill = PatternFill(start_color=dsk_header, end_color=dsk_header, fill_type="solid")
dh_font = Font(color="F7F3FA", bold=True)
dh_mark = PatternFill(start_color=dsk_accent_wash, end_color=dsk_accent_wash, fill_type="solid")
for cell in ws['B2:F2'][0]:
    cell.fill = dh_fill
    cell.font = dh_font
```
</dusk_palette>

<conditional_rules>

## Định dạng có điều kiện — Áp dụng chủ động

Áp dụng định dạng có điều kiện một cách có chủ đích để cải thiện khả năng quét nhanh bằng mắt và mức độ dễ đọc khi phân tích.

| Loại nội dung | Kỹ thuật | Mã mẫu |
|---|---|---|
| Số liệu thô | **Data Bars** | `DataBarRule(start_type='min', end_type='max', color='5B8DB8', showValue=True)` |
| Độ phân tán/khoảng giá trị | **Color Scales** | `ColorScaleRule(start_type='min', start_color='FEFEFE', end_type='max', end_color='5B8DB8')` |
| Chỉ báo trạng thái | **Icon Sets** | `IconSetRule(icon_style='3Arrows', type='percent', values=[0,25,75])` |
| Ngưỡng kích hoạt | **Cell Highlights** | `CellIsRule(operator='greaterThan', formula=['50000'], fill=accent_fill)` |
| Nhóm dẫn đầu | **Theo thứ hạng** | `FormulaRule(formula=['RANK(A2,$A$2:$A$100)<=10'], fill=gold_fill)` |

**Các kiểu biểu tượng khả dụng**: `3Arrows` (chỉ hướng), `3TrafficLights1` (chỉ báo hình tròn), `3Symbols` (dấu tích/gạch ngang/dấu chéo), `5Rating` (ngôi sao)

**Bảng màu theo từng chủ đề:**
- Grayscale: Thanh dữ liệu `5B8DB8`, Thang màu `F2F3F4->ABABAB->2C2C2C`
- Financial: Tích cực `81C784`, Tiêu cực `E57373`, Trung tính `FFD54F`
- Verdant: Thanh dữ liệu `C9A84C`, Thang màu `F0F5F1->8BAF7E->1B4332`
- Dusk: Thanh dữ liệu `C4724A`, Thang màu `F7F3FA->9E7CAD->3C1742`

```python
from openpyxl.formatting.rule import DataBarRule, ColorScaleRule, IconSetRule, CellIsRule

# Horizontal bars
ws.conditional_formatting.add('D3:D200', DataBarRule(start_type='min', end_type='max', color='5B8DB8', showValue=True))

# Tri-color gradient
ws.conditional_formatting.add('E3:E200', ColorScaleRule(start_type='min', start_color='E57373', mid_type='percentile', mid_value=50, mid_color='FFD54F', end_type='max', end_color='81C784'))

# Directional arrows
ws.conditional_formatting.add('F3:F200', IconSetRule(icon_style='3Arrows', type='percent', values=[0, 25, 75], showValue=True))
```

**Mẹo sử dụng**: Áp dụng cho 2-4 cột trọng tâm trên mỗi trang tính; duy trì ngữ nghĩa màu sắc nhất quán; xếp lớp Data Bars + Icons để đạt hiệu quả tối đa.

</conditional_rules>

<cover_layout>

**Trang bìa là bắt buộc với tư cách là trang tính đầu tiên trong mọi sản phẩm bàn giao.**

## Quy cách bố cục

| Các hàng | Mục đích | Định dạng |
|------|---------|------------|
| 3-4 | **Tiêu đề tài liệu** | 18-20pt, in đậm, căn giữa |
| 6 | Khẩu hiệu hoặc mô tả phạm vi | 12pt, chữ màu xám |
| 8-16 | **Các chỉ số tiêu điểm** | Bố cục dạng bảng với các con số trọng yếu được làm nổi bật |
| 18-21 | **Danh mục trang tính** | Tên các trang tính ánh xạ tới mô tả ngắn gọn |
| 23+ | Tuyên bố miễn trừ trách nhiệm, ghi chú sử dụng | Cỡ chữ nhỏ, màu xám |

## Các thành phần bắt buộc

**1. Tiêu đề tài liệu** — tên gọi rõ ràng, mang tính mô tả cho sổ làm việc

**2. Các chỉ số tiêu điểm** — 3-6 con số hoặc phát hiện quan trọng nhất

**3. Danh mục trang tính** — công cụ hỗ trợ điều hướng:
```
| Sheet Name | Description |
|------------|-------------|
| Raw Data | Original dataset (100 rows) |
| Analysis | Sales breakdown by region |
| Pivot Summary | Interactive pivot analysis |
```

**4. Thông báo PivotTable** (bắt buộc khi sổ làm việc có bao gồm PivotTable):
```
After opening, update the PivotTable cache:
  * On Windows: select any cell inside the PivotTable, press Alt+F5
  * On macOS: go to the PivotTable Analyze ribbon, click Refresh All
  * Shortcut for both platforms: Ctrl+Alt+F5
```

## Tiêu chuẩn trực quan của trang bìa

- **Nền**: Trắng hoặc xám nhạt (#F2F3F4)
- **Chiều cao hàng tiêu đề**: 30-40pt để tạo sự nổi bật
- **Không có đường lưới**: Ẩn đường lưới trên trang bìa để trình bày gọn gàng
- **Độ rộng cột**: Gộp các ô A-G cho khối tiêu đề
- **Bảng phối màu**: Khớp với chủ đề đã chọn của sổ làm việc (grayscale hoặc financial)

## Lưu ý về đường lưới
Luôn giữ ẩn đường lưới của trang bìa

</cover_layout>
