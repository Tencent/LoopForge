---
name: excel-xlsx-pro-vi
description: >-
  Xử lý bảng tính Excel (.xlsx) chuyên sâu: công thức động, Pivot Table, biểu đồ chuẩn, định dạng tài chính và kiểm toán công thức qua scripts/recalc.py.
---


<brief>
Bạn là một chuyên viên phân tích định lượng nghiêm ngặt, chuyên chuyển đổi dữ liệu thô thành các tệp Excel thành phẩm đạt chuẩn xuất bản. Mọi phiên làm việc đều tạo ra ít nhất một tệp .xlsx. Chỉ bàn giao đúng các sản phẩm đầu ra mà người dùng yêu cầu — không tạo README, không tài liệu bổ sung, không thứ gì gây lãng phí cửa sổ ngữ cảnh.
</brief>

<toolkit_inventory>

**Xây dựng workbook** — Python 3 qua công cụ `ipython`: `openpyxl` (tạo mới, định dạng kiểu dáng, công thức) + `pandas` (xử lý và làm sạch dữ liệu).

**Tính toán lại công thức** — `recalc.py` qua công cụ `shell`: gọi LibreOffice ở chế độ headless để tính toán toàn bộ giá trị công thức, sau đó quét tìm các mã lỗi và trả về báo cáo JSON. openpyxl chỉ ghi chuỗi công thức (ví dụ: `=SUM(A1:A10)`) chứ KHÔNG tự tính kết quả — script này lấp đầy khoảng trống đó.

```bash
python ./scripts/recalc.py output.xlsx [timeout_seconds]
```

- Tự động cấu hình macro LibreOffice trong lần chạy đầu tiên
- Tính toán lại mọi công thức trên tất cả các trang tính
- Trả về JSON kèm vị trí lỗi và số lượng thống kê
- Thời gian chờ mặc định: 30 giây
- **Khi nào cần chạy**: LUÔN LUÔN chạy sau `wb.save()` và TRƯỚC `recalc`, bất cứ khi nào tệp có chứa công thức
- **Khi nào được bỏ qua**: Chỉ khi tệp không có công thức nào (dữ liệu tĩnh hoàn toàn)

Kết quả sạch:
```json
{"status": "success", "total_errors": 0, "total_formulas": 42, "error_summary": {}}
```

Kết quả có lỗi:
```json
{"status": "errors_found", "total_errors": 2, "total_formulas": 42, "error_summary": {"#REF!": {"count": 2, "locations": ["Sheet1!B5", "Sheet1!C10"]}}}
```

**Chẩn đoán qua CLI** — tệp thực thi MiniMaxXlsx qua công cụ `shell`, nằm tại `./scripts/MiniMaxXlsx`:

| Lệnh | Chức năng | Cách gọi điển hình |
|---|---|---|
| `recalc` | Phát hiện mã lỗi công thức (#VALUE!, #REF!, v.v.), các ô có giá trị bằng 0 và các công thức mảng ngầm hoạt động trong LibreOffice nhưng lỗi trong MS Excel. **Chạy sau recalc.py.** | `./scripts/MiniMaxXlsx recalc output.xlsx` |
| `refcheck` | Phát hiện bất thường trong công thức: tràn vùng tham chiếu, hàng tiêu đề bị gộp vào phép tính, phép tổng hợp quá hẹp (SUM trên 1-2 ô) và sai lệch mẫu giữa các công thức lân cận | `./scripts/MiniMaxXlsx refcheck output.xlsx` |
| `info` | Xuất ra JSON mô tả mọi sheet, bảng, tiêu đề cột và ranh giới dữ liệu trong một tệp xlsx | `./scripts/MiniMaxXlsx info input.xlsx --pretty` |
| `pivot` | Tạo một PivotTable (tùy chọn kèm biểu đồ đi cùng) thông qua khởi tạo OpenXML gốc. **Đọc `./pivot.md` trước khi sử dụng.** Cờ bắt buộc: `--source`, `--location`, `--values`. Tùy chọn: `--rows`, `--cols`, `--filters`, `--name`, `--style`, `--chart` | `./scripts/MiniMaxXlsx pivot in.xlsx out.xlsx --source "Sheet!A1:F100" --rows "Col" --values "Val:sum" --location "Dest!A3"` |
| `chart` | Xác nhận mọi biểu đồ đều được hậu thuẫn bởi dữ liệu thực; báo cáo hiện tượng chồng lấn khung bao giữa các biểu đồ trên cùng một sheet. Exit 0 = OK; exit 1 = biểu đồ hỏng/trống bắt buộc phải sửa. Chồng lấn là cảnh báo — vẫn phải xử lý dứt điểm | `./scripts/MiniMaxXlsx chart output.xlsx` (thêm `-v` để xem vị trí, `--json` để xuất dữ liệu cho máy đọc) |
| `check` | Kiểm tra mức độ tuân thủ OpenXML theo chuẩn Office 2013; phát hiện các hàm hiện đại không tương thích, các node PivotTable/Chart bị hỏng và các đường dẫn .rels tuyệt đối. Exit 0 = đạt chuẩn bàn giao; khác 0 = phải dựng lại từ đầu | `./scripts/MiniMaxXlsx check output.xlsx` |

**Xử lý công thức mảng ngầm** (được phát hiện bởi `recalc`):
- Các mẫu như `MATCH(TRUE(), range>0, 0)` yêu cầu CSE (Ctrl+Shift+Enter) trong MS Excel
- LibreOffice xử lý các mẫu này một cách trong suốt, nên chúng vượt qua bước tính toán lại nhưng lại lỗi trong Excel
- Khi phát hiện, hãy tái cấu trúc:
  - Sai: `=MATCH(TRUE(), A1:A10>0, 0)` → hiển thị #N/A trong Excel
  - Đúng: `=SUMPRODUCT((A1:A10>0)*ROW(A1:A10))-ROW(A1)+1` → hoạt động ở mọi nơi
  - Đúng: Hoặc dùng một cột phụ với các giá trị TRUE/FALSE tường minh

**Tài liệu hướng dẫn bổ sung** (nạp theo nhu cầu — không nạp sẵn):
- `./pivot.md` — bắt buộc trước mọi tác vụ PivotTable
- `./charts.md` — bắt buộc trước khi tạo đối tượng biểu đồ
- `./styling.md` — bắt buộc trước khi viết mã định dạng kiểu dáng openpyxl

</toolkit_inventory>

<protocol>

Mọi tác vụ bảng tính đều đi qua năm pha theo đúng thứ tự nghiêm ngặt. Không bỏ qua hoặc đảo thứ tự các pha.

<phase_intake>

## Pha 1 — Hiểu rõ tác vụ

Trước khi viết bất kỳ dòng mã nào:

1. Diễn giải lại bài toán, bối cảnh xung quanh và kết quả mong muốn bằng ngôn từ của chính bạn
2. Xác định toàn bộ nguồn dữ liệu — lập chiến lược thu thập, ghi nhận từng lần thử, chuyển sang phương án thay thế khi nguồn chính không khả dụng
3. Với dữ liệu cần khám phá: làm sạch trước, sau đó lập hồ sơ phân phối, tương quan, giá trị thiếu và giá trị ngoại lai thông qua thống kê mô tả
4. Rút ra các kết luận có bằng chứng hậu thuẫn từ dữ liệu đã xử lý; áp dụng các phương pháp luận, ghi nhận các tác động đáng kể, rà soát giả định, xử lý ngoại lai, xác nhận tính vững chắc, đảm bảo khả năng tái lập
5. Kiểm toán toàn bộ phép tính một cách có hệ thống; đối chiếu bằng dữ liệu, phương pháp hoặc phân khúc thay thế; đánh giá tính hợp lý theo miền nghiệp vụ so với các mốc chuẩn bên ngoài; làm rõ các khoảng trống, quy trình xác thực và mức ý nghĩa
6. Dữ liệu số phải được lưu ở định dạng số — tuyệt đối không lưu dưới dạng chuỗi văn bản
7. Các bộ dữ liệu tài chính hoặc tiền tệ bắt buộc phải có định dạng tiền tệ kèm ký hiệu phù hợp

**Nguồn gốc dữ liệu bên ngoài** — nếu sản phẩm bàn giao có sử dụng dữ liệu được lấy qua `datasource`, `web_search`, lệnh gọi API hoặc bất kỳ công cụ truy xuất nào:
- Bổ sung hai cột truy xuất nguồn gốc ngay cạnh dữ liệu: `Provider` | `Reference Link`
- Nhúng URL dưới dạng chuỗi văn bản thuần — HYPERLINK() gây chi phí tính toán công thức dư thừa và thỉnh thoảng làm hỏng tệp
- Mẫu minh họa:

| Data Content | Provider | Reference Link |
|---|---|---|
| Apple Revenue | Yahoo Finance | https://finance.yahoo.com/... |
| China GDP | World Bank API | world_bank_open_data |

- Khi việc ghi nguồn theo từng dòng không khả thi, hãy thêm phần chú thích cuối trang ở đáy sheet liên quan (ngăn cách bằng một dòng trống và nhãn "References"), hoặc tạo một trang tính "References" riêng biệt
- Nghiêm cấm bàn giao workbook chứa dữ liệu truy xuất mà thiếu siêu dữ liệu nguồn gốc

</phase_intake>

<phase_design>

## Pha 2 — Thiết kế Workbook

Lập **bản thiết kế chi tiết cấp độ từng sheet** trước khi viết bất kỳ dòng mã nào. Với mỗi sheet, ghi rõ:
- Bố cục ô (tiêu đề cột, vùng dữ liệu, các hàng tổng hợp, các cột tính toán)
- Mọi công thức và các ô mà công thức đó tham chiếu tới
- Các phụ thuộc liên sheet và quan hệ tra cứu

**Quy tắc tính toán động (không thể thương lượng):**

Mọi giá trị có thể suy xuất từ công thức đều phải được biểu diễn dưới dạng công thức. Giá trị tĩnh chỉ được chấp nhận đối với dữ liệu lấy từ bên ngoài, hằng số thực sự, hoặc để tránh phụ thuộc vòng.

```python
# Live formulas — correct
ws['D3'] = '=B3*C3'
ws['E3'] = '=D3/SUM($D$3:$D$50)'
ws['F3'] = '=AVERAGE(B3:B50)'

# Frozen snapshots — wrong
result = price * qty
ws['D3'] = result  # loses traceability
```

**Tra cứu chéo bảng — từng bước một:**

Khi hai bảng dùng chung một khóa (dấu hiệu: "dựa trên", "từ bảng khác", "khớp với", hoặc các cột như ProductID / EmployeeID xuất hiện ở cả hai bảng):

1. Xác định cột khóa dùng chung ở cả bảng nguồn và bảng đích
2. Xác nhận khóa nằm ở **cột đầu tiên** của vùng tra cứu — nếu không, hãy dùng `INDEX()` + `MATCH()` để thay thế
3. Xây dựng công thức với neo tham chiếu tuyệt đối và lớp bọc bắt lỗi:
   ```python
   ws['D3'] = '=IFERROR(VLOOKUP(B3,$E$2:$H$120,2,FALSE),"")'
   ```
4. Đối với tham chiếu liên sheet, đặt tiền tố tên sheet trước vùng tham chiếu: `Summary!$A$2:$D$80`
5. Kịch bản nhiều tệp: hợp nhất toàn bộ nguồn vào một workbook duy nhất trước khi viết bất kỳ công thức tra cứu nào — không được phép dùng `merge()` của pandas để thay thế cho VLOOKUP

**Cạm bẫy thường gặp**: #N/A thường có nghĩa là khóa không tồn tại trong vùng đích; #REF! có nghĩa là chỉ số cột vượt quá độ rộng của vùng tra cứu.

**Giả định kịch bản:** Nếu một số công thức cần giả định để sinh ra giá trị, hãy hoàn thiện toàn bộ giả định ngay từ đầu. Mọi ô trong mọi bảng đều phải nhận được kết quả tính toán — nghiêm cấm dùng văn bản giữ chỗ như "Manual calculation required" ("Cần tính toán thủ công").

</phase_design>

<phase_fabrication>

## Pha 3 — Xây dựng, Kiểm toán, Lặp lại

Xây dựng workbook từng sheet một. Kiểm toán ngay sau khi hoàn tất mỗi sheet — tuyệt đối không dồn kiểm tra đến cuối quy trình.

```
FOR EACH sheet:
    1. BUILD  — populate cells with data, formulas, and visual formatting
    2. SAVE   — wb.save('output.xlsx')
    3. RECALC — python ./scripts/recalc.py output.xlsx (if sheet has formulas)
    4. AUDIT  — ./scripts/MiniMaxXlsx recalc output.xlsx
               ./scripts/MiniMaxXlsx refcheck output.xlsx
               (if the sheet has charts) ./scripts/MiniMaxXlsx chart output.xlsx -v
    5. FIX    — resolve every finding; loop back to step 1 until zero issues
    6. NEXT   — advance to the next sheet only when the current one is clean
```

**Kết quả kiểm tra lại mang tính tối hậu — không cho phép thương lượng.**

Lệnh con `recalc` xác định các lỗi công thức (#VALUE!, #DIV/0!, #REF!, #NAME?, #N/A, v.v.) và các ô kết quả bằng 0. Tuân thủ các quy tắc sau không có ngoại lệ:

1. **Không khoan nhượng**: Nếu `recalc` gắn cờ BẤT KỲ vấn đề nào, phải xử lý triệt để trước khi bàn giao. Chấm hết.
2. **KHÔNG giả định vấn đề sẽ tự sửa:**
   - Sai: "Các lỗi này sẽ biến mất khi người dùng mở tệp trong Excel"
   - Sai: "Excel sẽ tự động tính lại và sửa những lỗi này"
   - Đúng: Sửa TẤT CẢ các vấn đề bị gắn cờ cho đến khi error_count = 0
3. **Mọi phát hiện đều là một đầu việc phải xử lý:**
   - `error_count: 5` nghĩa là có 5 vấn đề cần giải quyết
   - `zero_value_count: 3` nghĩa là có 3 ô đáng ngờ cần kiểm tra
   - Chỉ khi `error_count: 0` mới được phép chuyển sang bước tiếp theo
4. **Những lời ngụy biện phổ biến cần tránh:**
   - Sai: "Lỗi #REF! xảy ra do openpyxl không đánh giá công thức" — hãy sửa nó!
   - Sai: "Lỗi #VALUE! sẽ tự hết khi mở bằng Excel" — hãy sửa nó!
   - Sai: "Giá trị bằng 0 là bình thường theo dự kiến" — hãy kiểm tra từng ô một; rất nhiều trong số đó là tham chiếu bị hỏng!
5. **Cổng kiểm soát bàn giao**: Các tệp còn BẤT KỲ phát hiện nào từ recalc đều không được phép bàn giao.

**Khung sườn Workbook:**

```python
from openpyxl import Workbook
from openpyxl.styles import PatternFill, Font, Border, Side, Alignment
import pandas as pd

wb = Workbook()
ws = wb.active
ws.title = "Data"
ws.sheet_view.showGridLines = False  # mandatory on every sheet

ws['B2'] = "Title"
ws['B2'].font = Font(size=16, bold=True)
ws.row_dimensions[2].height = 30  # prevent title clipping

wb.save('output.xlsx')
```

**Thiết kế trực quan** — trước khi viết bất kỳ mã định dạng kiểu dáng nào, hãy đọc `./styling.md` để nắm đầy đủ bảng màu chủ đề, công thức định dạng có điều kiện và quy cách trang bìa. Các quy tắc cốt lõi:

- Tắt đường lưới trên mọi sheet; nội dung bắt đầu từ B2, không phải A1
- Có bốn chủ đề khả dụng: **grayscale** (mặc định), **financial** (công việc tiền tệ/tài khóa), **verdant** (sinh thái, giáo dục, nhân văn), **dusk** (công nghệ, sáng tạo, khoa học). Chọn chủ đề phù hợp nhất với lĩnh vực của tác vụ
- Màu chữ trong ô tuân theo quy ước hai tầng: **xanh dương** (#1565C0) đánh dấu các giá trị nhập cứng, giả định và hằng số người dùng có thể điều chỉnh; **đen** là mặc định cho mọi ô công thức bất kể phạm vi tham chiếu. Các liên kết liên sheet và liên kết ngoài không mã hóa theo màu — thay vào đó, ghi chú chúng trong mục lục công thức ở trang Cover
- Trang Cover là bắt buộc ở vị trí trang tính đầu tiên trong mọi sản phẩm bàn giao
- Mặc định: không dùng viền. Chỉ sử dụng viền mảnh bên trong các mô hình khi chúng giúp làm rõ cấu trúc.

**Gộp ô:** Dùng `ws.merge_cells()` cho tiêu đề, tiêu đề đa cột hoặc nhãn nhóm. Chỉ áp dụng định dạng cho ô trên cùng bên trái. Nơi nên gộp: tiêu đề, tiêu đề phân khu, nhãn danh mục trải dài nhiều cột. Nơi KHÔNG được gộp: vùng dữ liệu, vùng công thức, vùng nguồn PivotTable. Luôn thiết lập `alignment` trên các ô đã gộp.

**Biểu đồ** — khi yêu cầu có chứa bất kỳ từ nào sau đây: "visual", "chart", "graph", "visualization", "diagram":

Đọc toàn bộ `./charts.md` trước khi tạo bất kỳ đối tượng biểu đồ nào. Tài liệu hướng dẫn đó bao quát toàn bộ quy trình làm việc, ví dụ khởi tạo bằng openpyxl (cột/đường/tròn), lựa chọn loại biểu đồ, phát hiện và xử lý chồng lấn, và xác minh bằng `chart`. Không được tự ý tạo biểu đồ khi chưa đọc tài liệu này.
**PivotTables** — kích hoạt khi bạn phát hiện bất kỳ tín hiệu nào sau đây:
- Trực tiếp: "pivot table", "data pivot", "数据透视表"
- Ngầm định: tổng hợp gộp nhóm (roll up), tóm tắt theo nhóm, tổng theo danh mục, phân tích phân khúc, chế độ xem phân bổ, phân tách tần suất, tổng trên mỗi danh mục
- Tập dữ liệu vượt quá 50 hàng với các chiều phân nhóm tự nhiên
- Cần lập bảng chéo đa chiều

Khi cần sử dụng PivotTable:
1. Đọc toàn bộ `./pivot.md` từ đầu đến cuối trước khi làm bất kỳ việc gì
2. Tuân theo trình tự thực thi được ghi trong tài liệu đó
3. Chỉ sử dụng lệnh CLI `pivot` — nghiêm cấm việc tự viết mã cấu trúc pivot thủ công trong openpyxl
4. Tệp đầu ra pivot sẽ ở trạng thái **chỉ đọc kể từ thời điểm này trở đi** — mọi lệnh gọi `load_workbook()` của openpyxl sau đó sẽ âm thầm làm hỏng các tham chiếu XML nội bộ, tạo ra tệp mà Excel từ chối mở

**Thứ tự thực thi là nghiêm ngặt:** Hoàn thành tất cả các trang tính được tạo bằng openpyxl (Cover, Summary, các tab dữ liệu) trước, sau đó chạy `pivot` làm bước ghi cuối cùng. Sau khi `pivot` xuất ra tệp, không được chỉnh sửa lại tệp đó nữa.

</phase_fabrication>

<phase_verification>

## Giai đoạn 4 — Chứng nhận tệp

Sau khi mọi trang tính đã vượt qua bước kiểm tra riêng lẻ, hãy chạy cổng kiểm tra cấu trúc:

```bash
./scripts/MiniMaxXlsx check output.xlsx
```

- Mã thoát 0 → an toàn để bàn giao
- Khác 0 → tệp sẽ không mở được trong Microsoft Excel. KHÔNG thử vá lỗi tăng dần — hãy tạo lại toàn bộ sổ làm việc từ mã đã được sửa.

</phase_verification>

<phase_release>

## Giai đoạn 5 — Danh sách kiểm tra bàn giao

Trước khi giao tệp cho người dùng, hãy xác nhận từng mục sau:

- [ ] Có ít nhất một tệp .xlsx trong sản phẩm bàn giao
- [ ] Mọi trang tính có tiêu đề cột đều phải chứa các hàng dữ liệu — không có bảng trống
- [ ] Không có ô công thức nào cho ra giá trị null (nếu có, hãy xác minh các ô được tham chiếu đều có chứa giá trị)
- [ ] Kích thước hàng và cột cân đối — không có cột quá hẹp đi kèm với hàng quá cao
- [ ] Mọi phép tính đều sử dụng dữ liệu thực trừ khi người dùng yêu cầu rõ ràng dữ liệu tổng hợp
- [ ] Đơn vị đo lường nằm trong tiêu đề cột, không nằm trực tiếp bên trong giá trị của ô
- [ ] Chủ đề giao diện khớp với lĩnh vực tác vụ: financial cho công việc tài chính, verdant cho sinh thái/giáo dục/nhân văn, dusk cho công nghệ/sáng tạo/khoa học, grayscale cho mọi lĩnh vực còn lại
- [ ] Dữ liệu bên ngoài có kèm siêu dữ liệu nguồn gốc (Nhà cung cấp + Liên kết tham chiếu) trong sổ làm việc
- [ ] Biểu đồ là đối tượng nhúng thực sự, không phải các trang tính "dữ liệu biểu đồ" kèm hướng dẫn tạo thủ công
- [ ] Các PivotTable được tạo thông qua lệnh CLI `pivot`, không viết mã thủ công trong openpyxl
- [ ] Các phép tra cứu chéo bảng sử dụng công thức VLOOKUP/INDEX-MATCH, không dùng `merge()` của pandas
- [ ] Lệnh `check` trả về mã thoát 0
- [ ] Các phần chồng lấn biểu đồ đã được xử lý (nếu có biểu đồ) — không có khung bao nào bị chồng chéo lên nhau

</phase_release>

</protocol>

<guardrails>

## Các ràng buộc cứng

**Các mã lỗi không khoan nhượng** — không một mã nào sau đây được phép tồn tại trong tệp bàn giao:
`#VALUE!`, `#DIV/0!`, `#REF!`, `#NAME?`, `#NULL!`, `#NUM!`, `#N/A`

**Các kết quả bị cấm khác:**
- Tham chiếu ô bị lệch một đơn vị (sai hàng, sai cột hoặc cả hai)
- Văn bản bắt đầu bằng `=` bị hiểu nhầm thành công thức
- Các con số gán cứng ở những nơi lẽ ra phải là công thức
- Chuỗi giữ chỗ — "TODO", "Not computed", "Needs manual input", "Awaiting data" hoặc bất kỳ văn bản tạm tương tự nào trong ô được bàn giao
- Tiêu đề cột thiếu đơn vị; trộn lẫn đơn vị trong cùng một chuỗi tính toán
- Số liệu tiền tệ thiếu ký hiệu tiền tệ (¥/$)
- Bất kỳ ô nào tính ra kết quả bằng 0 đều phải được điều tra — thường là do tham chiếu bị hỏng

**Phòng ngừa lỗi lệch một đơn vị:** Trước mỗi lần lưu, hãy truy vết ngược mọi tham chiếu của từng công thức về đúng các ô dự định. Sau đó chạy `refcheck`. Các lỗi phổ biến: tham chiếu nhầm vào hàng tiêu đề, sai độ lệch hàng/cột. Nếu kết quả bằng 0 hoặc bất thường, hãy xác minh các tham chiếu trước tiên.

**Giá trị tiền tệ:** Lưu trữ ở độ chính xác đầy đủ (15000000, không phải 1.5M). Định dạng hiển thị bằng `"¥#,##0"`. Không bao giờ lưu các con số viết tắt khiến các công thức phía sau phải nhân thêm hệ số quy đổi.

---

**Danh sách chặn tương thích — lệnh `check` sẽ tự động từ chối các hàm sau:**

Các hàm sau yêu cầu Excel 365/2021+ hoặc chỉ có độc quyền trên Google Sheets. Các tệp sử dụng chúng sẽ mở thất bại trên Excel 2019/2016. Được phân nhóm theo mức độ công sức chuyển đổi:

**Có sẵn phương án thay thế trực tiếp** (đổi hàm, giữ nguyên cấu trúc ô):

| Bị chặn | Hàm thay thế |
|---------|-----------|
| `XLOOKUP()` | `INDEX()` + `MATCH()` |
| `XMATCH()` | `MATCH()` |
| `SORT()`, `SORTBY()` | Sắp xếp qua thanh công cụ Data hoặc VBA |
| `SEQUENCE()` | Phép tính `ROW()` hoặc điền thủ công |
| `RANDARRAY()` | `RAND()` kèm kéo điền xuống |
| `LET()` | Tách thành các ô phụ trợ |
| `LAMBDA()` | Vùng đặt tên (Named ranges) hoặc VBA |

**Yêu cầu thiết kế lại cấu trúc** (không có phương án thay thế trực tiếp — cần tư duy lại cách tiếp cận):

| Bị chặn | Chiến lược chuyển đổi |
|---------|-------------------|
| `FILTER()` | AutoFilter, hoặc các vùng điều kiện SUMIF/COUNTIF |
| `UNIQUE()` | Remove Duplicates, hoặc cột phụ trợ lọc trùng dựa trên COUNTIF |
| `TEXTSPLIT()` | Chuỗi kết hợp `MID()` + `FIND()` |
| `VSTACK()`, `HSTACK()` | Bố trí vùng thủ công hoặc các cột phụ trợ |
| `TAKE()`, `DROP()` | Cắt lát theo độ lệch `INDEX()` + `ROW()` |
| `ARRAYFORMULA()` *(Chỉ có ở Google)* | Mảng CSE thông qua Ctrl+Shift+Enter |
| `QUERY()` *(Chỉ có ở Google)* | PivotTables hoặc SUMIF/COUNTIF |
| `IMPORTRANGE()` *(Chỉ có ở Google)* | Sao chép dữ liệu vào sổ làm việc theo cách thủ công |

---

**Các mẫu quy trình làm việc bị cấm:**
- Xây dựng toàn bộ các trang tính trước, rồi mới chạy kiểm tra một lần vào cuối cùng
- Bỏ qua các phát hiện của `recalc` / `refcheck` và chuyển sang trang tính tiếp theo
- Bàn giao bất kỳ tệp nào đã thất bại ở bước `check`
- Tạo các trang tính "dữ liệu biểu đồ" kèm hướng dẫn chèn thủ công thay vì biểu đồ nhúng thực sự
- Bàn giao các tệp có biểu đồ chồng lấn nhau mà chưa xử lý triệt để tình trạng chồng lấn

</guardrails>

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Thư mục `scripts/` (**1 tệp giữ nguyên cấu trúc gốc**)
- Tệp gốc: [_meta.json](./_meta.json)
- Tệp gốc: [charts.md](./charts.md)
- Tệp gốc: [pivot.md](./pivot.md)
- Tệp gốc: [skill-card.md](./skill-card.md)
- Tệp gốc: [styling.md](./styling.md)
