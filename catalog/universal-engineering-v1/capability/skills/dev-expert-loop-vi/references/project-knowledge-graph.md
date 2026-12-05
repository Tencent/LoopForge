# Project Knowledge Graph (Tầng nhận thức cấu trúc mã nguồn)

## Yêu cầu đầu vào

1. **Thư mục gốc workspace `{PROJECT_ROOT}`** (bắt buộc): Thư mục gốc của mã nguồn dự án. Đồ thị được lưu trữ độc lập theo workspace tại `{PROJECT_ROOT}/.ai-memory/knowledge-graph/`, không phụ thuộc vào vòng đời phiên làm việc và có thể tái tạo bất cứ lúc nào.
2. **Danh sách tệp thay đổi** (tùy chọn trước khi lập kế hoạch P1): Khi thay đổi liên mô-đun, truyền vào "tập tệp dự kiến thay đổi đợt này" để tra cứu "bao đóng thay đổi" thay vì toàn bộ.
3. **Đầu vào truy vấn** (tùy chọn truy vấn tường minh P3): `file` (đường dẫn tương đối) hoặc `symbol` (tên lớp/tên hàm, được phân giải qua symbols.json).

## Định vị và ranh giới

- **Đối tượng sử dụng**: Đối tượng duy nhất của đồ thị là agent dùng góc nhìn toàn cục để hiểu dự án trong quá trình phát triển; **không tạo mermaid** (nguồn trực quan hóa cho con người, agent không tải, hoàn toàn dư thừa). Phần dự phòng cho con người là `graph.md` (bảng kề văn bản, agent không đọc).
- **Phân biệt với "Đồ thị phụ thuộc tác vụ"**: Đồ thị này là **phụ thuộc cấu trúc mã nguồn (bền vững, xuyên phiên làm việc)**; đồ thị phụ thuộc trong `task-decomposition` / `software-project` / `refactoring` là **phụ thuộc thực thi tác vụ (tạm thời, trong phạm vi tác vụ hiện tại)**. Cái trước gọi là "đồ thị cấu trúc mã nguồn", cái sau gọi là "phụ thuộc tác vụ", tên gọi được phân định nghiêm ngặt.
- **Bổ trợ cho các cơ chế hiện có**: ① Giao thức tải trễ — tra cứu đồ thị thay cho quét toàn bộ kho; ② `project-memory` — tầng cấu trúc mang theo tham chiếu quyết định (tóm tắt ngắn gọn điểm neo `@decision`, xem phần "Quy ước chú thích @decision" bên dưới), quyết định văn bản dài vẫn thuộc Decision Record; đồ thị chỉ lưu điểm neo + ID + tóm tắt, tương tác qua lại với Decision Record không chồng chéo (Decision Record viết văn bản dài + điều kiện thu hồi + phạm vi ảnh hưởng); ③ Không đi vào quá trình chưng cất bộ nhớ, không tham gia chia sẻ nhóm Git.
- **Bộ tăng tốc thuần túy cho agent, không thay thế cho kiểm chứng**: Thay đổi thông thường dựa vào nó để định vị nhanh; trước khi ra tay, bước kiểm tra grep không được bỏ qua (xem quy tắc kiểm soát nghiêm ngặt).
- **Tính năng nâng cao (không sẵn sàng dùng ngay)**: Chuyên đề này phải được tùy biến theo môi trường riêng (đường dẫn trình thông dịch Python, `{PROJECT_ROOT}`, thư mục bỏ qua); khi `scripts/build_graph.py` hoặc Python không khả dụng, chuyên đề này sẽ **tự động hạ cấp toàn bộ thành grep / kiểm tra tĩnh thủ công**, không làm tắc nghẽn luồng chính.

## Quy trình thực thi

### Bước 1: Kích hoạt cổng kiểm soát quy mô

| Ngữ cảnh | Hành vi |
| - | - |
| Tác vụ đơn giản / Tệp đơn (L0) | **Không kích hoạt**, đồ thị là nhiễu |
| Thay đổi liên mô-đun / Tái cấu trúc / Kiểm toán / Tiếp quản dự án lạ (≥3 tệp) | Chủ động tra cứu đồ thị (kiểm tra tính mới trước) |
| Tường minh `@project-knowledge-graph` hoặc "vẽ đồ thị phụ thuộc / quan hệ mô-đun" | Xây dựng / Xem / Truy vấn |
| Truy vấn tiếp theo sau khi tệp thay đổi | So sánh mã băm tự động xác định hết hạn → Nhắc nhở hoặc tái tạo tăng dần |

### Bước 2: Xây dựng / Khởi động lạnh (Trích xuất từ phía công cụ, token ≈ 0)

Gọi `scripts/build_graph.py` (script thuần ghi đĩa, không đưa vào ngữ cảnh LLM):

```bash
# Xây dựng toàn bộ
python scripts/build_graph.py --root {PROJECT_ROOT} --rebuild

# Khi tra cứu mà đồ thị không tồn tại → Khởi động lạnh: Xây dựng toàn bộ trước rồi mới tra cứu (xem bước 3)

# Tự kiểm tra E2E tích hợp (xóa tệp không có cạnh treo + phán đoán hết hạn khi sửa tệp, không đổi sản phẩm bàn giao)
python scripts/build_graph.py --root {PROJECT_ROOT} --selftest
```

- **Kỹ thuật trích xuất**: v1 mặc định trích xuất tĩnh bằng biểu thức chính quy thuần túy (không phụ thuộc, đa nền tảng, tốc độ tính bằng giây, dùng chung cho đa ngôn ngữ, không dùng AST/tree-sitter); LSP chỉ dùng để dò tìm khả năng (`detect_lsp` ghi nhận `lsp_available`), việc trích xuất vẫn dùng regex (tăng cường ngữ nghĩa là tùy chọn để mở, hiện chưa được triển khai). Kết quả được ghi vào `meta.json.lsp_available`.
- **Phạm vi ngôn ngữ**: PHP / JS (hỗ trợ hạng nhất); Java / Python / TS / Go cũng dựng đồ thị (cạnh thô regex chung), LSP khả dụng chỉ được ghi nhận chứ không thay đổi cách trích xuất.
  - **Kiểu cạnh Java**: `import` (nhập gói → phân giải ra tệp `.java`) + **`extends` / `implements` (kế thừa/thực thi → chuỗi thượng nguồn)** — sau khi sửa lớp cha hoặc giao diện, `--query <parent.java> --direction up` có thể truy ngược lại toàn bộ lớp con/lớp hiện thực. **Không bao gồm** các ký hiệu cấp lớp/phương thức, cũng không hỗ trợ truy vấn theo tên ký hiệu (bảng `symbols` vẫn dành riêng cho PHP; Java dùng chỉ thị loại độc lập, không làm ô nhiễm ngữ nghĩa của nó).
- **Ghi nguyên tử**: `graph.json` / `meta.json` / `symbols.json` đều được ghi ra tệp `.tmp` trước rồi mới `rename` đè lên để tránh tệp bị cụt dở.
- **Tự kiểm tra trích xuất (Đảm bảo cứng về độ chính xác, bắt buộc ở giai đoạn xây dựng)**:
  1. **Tra ngược mục tiêu cạnh để loại bỏ cạnh treo**: Mỗi cạnh include/require/import sau khi phân giải thành đường dẫn tuyệt đối sẽ được kiểm tra xem mục tiêu có tồn tại hay không; không tồn tại → coi là cạnh treo, **không ghi vào tập cạnh hợp lệ**, chỉ ghi vào `meta.json.dangling_edges` (gồm nguồn:số dòng + giá trị phân giải + base được dùng). Quy tắc phân giải base: ưu tiên thư mục tệp nguồn; không có tiền tố `./`/`../` và không phải tuyệt đối → quay lui `include_path` + thư mục gốc workspace; cả hai đường đều không phân giải được mới tính là cạnh treo.
  2. **Ký hiệu mồ côi chỉ cảnh báo không quyết định**: Nút lớp/hàm tra ngược trong `symbols.json` không tìm thấy định nghĩa → gắn nhãn nhắc nhở `orphan`, **không tự động xóa nút/cạnh** (bản thân symbols có thể trích xuất thiếu dẫn đến gắn nhãn nhầm); việc loại bỏ thực sự phải qua động tác tiếp theo là kiểm tra chéo grep.
  3. **Báo cáo tự kiểm tra độ bao phủ**: Ghi vào `meta.json.accuracy_report` (`edges_total` / `edges_valid` / `edges_dangling` / `symbols_*` / `static_coverage` / `lsp_available`); nhật ký xây dựng xuất ra `[GRAPH-ACCURACY] Cạnh hợp lệ X / Treo Y (đã loại bỏ) / Độ bao phủ Z% / LSP: php`.

### Bước 3: Giao diện truy vấn và cắt tỉa đồ thị con (Cốt lõi, quyết định cách agent sử dụng đồ thị)

```bash
python scripts/build_graph.py --root {PROJECT_ROOT} --query <file|symbol> [--direction up|down|both] [--depth N]
```

- `--query`: `file` định vị trực tiếp; `symbol` được phân giải qua `symbols.json` thành tệp:số dòng rồi mới tra cứu (nếu thiếu chỉ mục thì in ra "Thiếu chỉ mục ký hiệu" và trả về đồ thị con trống, không quét toàn bộ đồ thị); nhiều điểm vào phân cách bằng dấu phẩy (như `--query a.php,b.php`), trả về đồ thị con hợp nhất; mơ hồ về ký hiệu trùng tên → trả về danh sách ứng viên (mỗi ứng viên gồm tệp:số dòng + mô-đun trực thuộc), để mô hình hoặc người dùng chọn một.
- `--direction`: Phụ thuộc thượng nguồn (ai phụ thuộc nó) / Hạ nguồn (nó phụ thuộc ai) / Hai chiều.
- `--depth N`: **Mặc định 2 bước nhảy** — ngăn chặn việc một lần truy vấn đọc một nửa dự án vào ngữ cảnh, tuân thủ cam kết "tiết kiệm token".
- **Phát hiện chu trình**: Duyệt qua duy trì tập hợp đã truy cập, gặp nút đã truy cập sẽ gấp gọn gắn nhãn `cycle:true` không triển khai tiếp, triệt tiêu hiện tượng phồng to / lặp vô hạn dạng A→B→A; đầu ra kèm theo `[GRAPH-CYCLE] Phát hiện N chu trình`.
- **Giới hạn cứng ngân sách nút**: Số nút trong đồ thị con vượt quá `MAX_NODES=80` sẽ bị cắt cụt (tránh bùng nổ 2 bước nhảy ở mô-đun trục, như `connect.php`).
- **Đầu ra**: Chỉ trả về đoạn JSON gọn gàng gồm `{nodes, edges, cycle, decisions}` trong phạm vi N bước nhảy (dự kiến 2K–10K token) đi vào ngữ cảnh; `decisions` là tóm tắt điểm neo `@decision` liên quan đến tập tệp của đồ thị con (`[{id, text, file, line}]`), có thể nhìn thấy "Mã trông như thế nào + Tại sao lại viết thế" ngay xuyên suốt các phiên làm việc.

### Bước 4: Kiểm tra tính mới (Quan trọng nhất, ngăn chặn hiệu quả việc dẫn hướng sai do lỗi thời)

**Cơ chế phán đoán duy nhất: So sánh mã băm khi tra cứu** (không dựa vào cờ bẩn PostToolUse, tránh phân rã thành hai bộ logic):

- Mỗi lần **trước khi tra cứu đồ thị**, so sánh danh sách tệp `meta.json` với workspace hiện tại: Trước tiên **lọc thô bằng mtime** (mtime không đổi → trực tiếp phán đoán là chưa cũ), chỉ tính toán lại **mã băm nội dung để lọc tinh** với các tệp đã thay đổi.
- Hết hạn → Xuất ra `[GRAPH-STALE] Đồ thị có thể đã cũ (N tệp thay đổi), đang tái tạo tăng dần...` và kích hoạt tái tạo (v1 tăng dần = trích xuất lại toàn bộ, ghi đè thống nhất bốn loại thêm/xóa/sửa/đổi tên); hoặc trực tiếp nhắc nhở người dùng tái tạo.
- **Khởi động lạnh**: Thiếu `meta.json`/sản phẩm (sử dụng lần đầu hoặc đồ thị bị xóa nhầm) → Xuất ra `[GRAPH-STALE] Đồ thị có thể đã cũ (N tệp thay đổi / thiếu sản phẩm), đang tái tạo tăng dần...` và tiến hành xây dựng toàn bộ ngay tại chỗ; xây xong mới tra cứu. Nếu mức độ tự chủ thấp hoặc thời gian xây dựng quá lâu → Hạ cấp thành "grep cục bộ tạm thời" và ghi chú trong phần bàn giao rằng "Đồ thị chưa được xây dựng, đã dùng phân tích tạm thời thay thế", không cản trở tác vụ chính.

### Bước 5: Quy chuẩn hành động sau tra cứu (C, quyết định việc triển khai "thay đổi vững chắc hơn")

Sau khi mô hình nhận được đồ thị con, bắt buộc phải chuyển hóa tường minh thành hành động thực thi thay vì chỉ "liếc nhìn":

1. Nếu điểm vào là "mô-đun cần sửa", liệt kê **tất cả các bên phụ thuộc thượng nguồn (ai phụ thuộc nó)** trong đồ thị con → Đưa vào phạm vi đánh giá ảnh hưởng thay đổi.
2. Đối với danh sách tệp bị ảnh hưởng, **đồng thời sửa ở giai đoạn sửa đổi, đồng thời chạy lint/khẳng định ở giai đoạn kiểm tra** (tránh bỏ sót việc sửa các bên phụ thuộc).
3. Xuất ra "Bản tóm tắt diện ảnh hưởng" cho người dùng (sửa A sẽ ảnh hưởng B/C, đã được đưa vào phạm vi), như một phần của việc bàn giao "giới hạn/phạm vi đã biết".

### Bước 6: Cổng kiểm soát nghiêm ngặt (Đường ranh giới bảo hiểm kép, không nhẹ dạ tin tưởng bàn giao ngay cả khi đồ thị không chuẩn)

Tự kiểm tra đảm bảo "cạnh không chuẩn không vào đồ thị" (Bước 2), nhưng việc trích xuất thiếu (phụ thuộc động) thì tự kiểm tra không phát hiện được, bắt buộc phải dựa vào cổng kiểm soát để làm lưới đỡ — nếu bất kỳ điều kiện nào sau đây không thỏa mãn, **tuyệt đối không được bàn giao, và SELF-AUDIT trực tiếp phán quyết không đạt**:

- **G1 Xung đột grep ưu tiên theo grep**: Kết luận về diện ảnh hưởng của đồ thị không khớp với thực tế kiểm tra grep → Luôn lấy grep làm chuẩn, đồ thị chỉ dùng để nhắc nhở, không được dùng đồ thị để ghi đè kết quả grep.
- **G2' Diện ảnh hưởng của đồ thị phải kèm bằng chứng thực tế grep**: Danh sách diện ảnh hưởng do đồ thị cung cấp, **bắt buộc** phải được kiểm tra chéo độc lập bằng grep (xác nhận sự phụ thuộc thực tế đối với từng tệp trong danh sách); sản phẩm bàn giao **bắt buộc phải kèm theo đoạn đầu ra gốc của grep** (như `grep -rn "class X" khớp N vị trí @ file:line`), SELF-AUDIT đối chiếu bằng chứng phải tồn tại và bao trùm toàn bộ tệp trong danh sách; **không có bằng chứng coi như không đạt, bị kẹt lại trước khi bàn giao** (đồng nguồn gốc với lằn ranh đỏ "không có bằng chứng xác thực = chưa hoàn thành"). Agent không thể qua mặt bằng cách tự đánh giá rồi báo cáo gian dối.
- **G3 Thao tác không thể đảo ngược phải xác nhận riêng**: Các thao tác không thể đảo ngược như xóa / đổi tên / DDL..., **không được thực thi chỉ dựa vào kết luận của đồ thị**; bắt buộc phải dùng grep độc lập để kiểm tra chéo phụ thuộc thực tế + đi qua cổng xác nhận của người dùng (tái sử dụng thiết luật sắt "hủy mặc định các thao tác phá hoại" đã có).

## Điểm neo tác dụng (Neo vào SKILL.md Bước 2 ④ Phân tích phụ thuộc / Bước 3 Diện ảnh hưởng P2)

| Điểm tác dụng | Điều kiện kích hoạt | Neo vào Bước | Tra cứu cái gì | Đầu ra đặt ở đâu |
| - | - | - | - | - |
| **P1 Phân tích phụ thuộc tiền đề lập kế hoạch** | Tác vụ phức tạp (≥3 tệp / liên mô-đun) vào giai đoạn phương án | **Bước 2 Lập kế hoạch (Trước PLAN-GATE)** | **Bao đóng tập tệp thay đổi** (`--query <file_thay_doi_1,file_thay_doi_2,…> --direction both --depth 3`), không phải toàn bộ dự án | Đưa vào ma trận phụ thuộc của `_plan.md`, thay thế grep tạm thời |
| **P2 Diện ảnh hưởng cục bộ trước khi thực thi** | Bước 3 chuẩn bị sửa mô-đun cụ thể | **Bước 3 Thực thi (Trước khi sửa mã, phải kiểm tra tính mới trước)** | 2 bước nhảy thượng nguồn của mô-đun đó (`--query <mo_dun> --direction up --depth 2`) | Đưa vào quy chuẩn hành động sau tra cứu (sửa đồng thời các tệp bị ảnh hưởng + kiểm tra) |
| **P3 Yêu cầu tường minh** | Người dùng `@project-knowledge-graph` hoặc "vẽ đồ thị phụ thuộc / quan hệ mô-đun" | Bất kỳ Bước nào, người dùng trực tiếp yêu cầu | Theo điểm vào của người dùng | Xây dựng / Xem / Truy vấn |
| **Không kích hoạt** | Tác vụ đơn giản / Tệp đơn (L0) | — | — | Đồ thị là nhiễu, bỏ qua |

- **P1 và P2 không xung đột**: P1 quét rộng toàn cục (cung cấp cho plan), P2 tập trung sâu cục bộ (cung cấp cho thực thi), bổ trợ lẫn nhau.
- **P2 đã tự động có phương án dự phòng (Điều kiện tiên quyết: hooks đã được triển khai; nếu chưa triển khai thì không có phương án dự phòng này, đi thẳng qua kiểm tra chéo grep)**: Sau khi ghi tệp mã nguồn, `hooks/graph_impact.py` (PostToolUse) sẽ tự động đính kèm "Tóm tắt phụ thuộc 2 bước nhảy thượng nguồn" (gửi cho agent tối đa 3 dòng); **Bộ ba đồ thị (graph / meta / symbols) bị thiếu hoặc mục tiêu không phải là tệp mã nguồn → Im lặng**, và chạy `--no-rebuild` chỉ tái sử dụng bộ nhớ đệm, **tuyệt đối không kích hoạt tái tạo**; **Chỉ là tóm tắt, diện ảnh hưởng đầy đủ vẫn phải kiểm tra chéo grep (G1/G2'/G3 không đổi)**. Việc gọi tường minh từ agent vẫn áp dụng cho các truy vấn sớm hơn (trước khi ghi đĩa) hoặc sâu hơn (`both` / `depth≥3`).
- **Luồng mặc định**: `Tác vụ phức tạp → Trước Bước 2 P1 tra cứu phụ thuộc toàn bộ → Viết ma trận phụ thuộc plan → Trước khi sửa mô-đun ở Bước 3 P2 tra cứu thượng nguồn → Quy chuẩn hành động sau tra cứu → Thực thi`.

## Schema lưu trữ

```
{PROJECT_ROOT}/.ai-memory/knowledge-graph/
├── graph.json      # Nút + Cạnh + decisions (có cấu trúc, máy đọc, nguồn tiêu thụ duy nhất của agent; decisions là tập hợp điểm neo @decision, key=rel::id)
├── meta.json       # Thời gian xây dựng, phiên bản công cụ, mã băm danh sách tệp, cấu hình phạm vi, độ bao phủ, accuracy_report, script_hash
├── graph.md        # Bảng kề văn bản (phòng thủ dễ đọc cho con người, agent không tải)
└── symbols.json    # Chỉ mục ký hiệu: Tên lớp/tên hàm → tệp:số dòng (hỗ trợ --query <symbol>)
```

- **Nút**: file (độ chi tiết mặc định) / module (đơn vị tổng hợp cấp thư mục, suy ra từ thư mục nghiệp vụ cấp một dưới gốc mã nguồn, v1 không gom cụm chi tiết namespace).
- **Kiểu cạnh**: `include` (gồm require/require_once/include_once, quy về chung là include) `use` (namespace use) `autoload` (new \Ns\Class / \Ns\Class:: tự động tải) `extends` (kế thừa lớp) `template` ({include file=}/template()) `tpimport` (ThinkPHP import()/vendor()/Loader::import()) `import` (nhập mô-đun ngôn ngữ phi PHP) `cssimport` (CSS @import) `asset` (Tài nguyên HTML link/script) `calls` (gọi xuyên tệp) `decision` (chú thích `@decision` tại chỗ mã nguồn → tóm tắt quyết định, dùng để hiển thị ở đồ thị dự phòng cho con người `graph.md`, query không dựa vào cạnh này để duyệt). Lưu ý: `implements`/`require` không phải là kiểu cạnh độc lập — `require` được gom vào `include`, `implements` được ghi nhận như thuộc tính lớp, không đứng độc lập thành cạnh.
- **Ràng buộc cạnh nhạy cảm**: Cạnh `calls` chỉ ghi nhận lời gọi xuyên tệp/xuyên mô-đun, lọc bỏ thư viện chuẩn/nội bộ framework/đọc khóa bí mật và các lời gọi nội bộ khác, tránh làm lộ đường dẫn nhạy cảm và giảm nhiễu.
- **Không tham gia chưng cất bộ nhớ**: Đồ thị dựa trên mã nguồn, được tái tạo theo mã nguồn, không được đưa vào diện "chưng cất/xóa trên 30 ngày".
- **Chuyển đổi đa workspace**: Khi chuyển đổi ngữ cảnh `{PROJECT_ROOT}` của phiên làm việc, ngữ cảnh đồ thị sẽ chuyển đổi theo, không can thiệp lẫn nhau.

## Định dạng đầu ra

- **Bộ ba tiêu thụ của agent**: `graph.json` (nút + cạnh, đầu vào có cấu trúc duy nhất) + `meta.json` (xây dựng/độ bao phủ/tính mới) + `symbols.json` (chỉ mục ký hiệu). Luôn đi qua giao diện truy vấn `--query` để trả về JSON đồ thị con đã cắt tỉa, tuyệt đối không đọc tệp toàn bộ.
- **Dự phòng cho con người**: `graph.md` (bảng kề văn bản), chỉ dành cho nhà phát triển là con người thỉnh thoảng xem; **agent không tải**.
- **Loại trừ rõ ràng**: Không tạo `graph.mmd` / mermaid; không hiển thị đồ thị được kết xuất trong README/FAQ.

## Quy ước chú thích @decision (Phương án A hoàn thiện bộ nhớ quyết định)

Đồ thị chỉ ghi nhận cấu trúc, dễ bị tuột neo; Decision Record dựa vào sự tự giác viết của agent, tỷ lệ bao phủ thấp. Phương án A viết chú thích `@decision` **tại chỗ mã nguồn**, được `build_graph.py` trích xuất bằng regex thành các điểm neo `graph.json.decisions`, tốn 0 token LLM, tự động tích lũy xuyên phiên làm việc theo mã nguồn, trị dứt điểm việc tuột neo và độ bao phủ yếu.

- **Cú pháp**: Bất kỳ hình thức chú thích nào cũng được, mỗi dòng một câu — `// @decision DEC-1 Lý do chọn A: Ràng buộc tương thích từ bỏ B (chi tiết xem project_memory Decision Record: Tên quyết định)`; hỗ trợ `// @decision` (PHP/JS), `/* @decision */`графіка, `# @decision` (Python), `<!-- @decision -->` (Mẫu HTML). Khuyến nghị ID là duy nhất toàn cục (ID trùng nhau giữa các tệp được cách ly bởi khóa ghép `rel::id`).
- **Trích xuất**: `build_graph.py` trích xuất bằng regex từ **mã nguồn gốc** (không đi qua bước loại bỏ chú thích PHP) chuỗi `@decision\s+<ID>\s+<ly_do>`, sinh ra `rel::id -> {id, text, file, line}` và cạnh `file --decision--> decision`.
- **Truy vấn**: `--query <file>` trả về trường `decisions` của JSON chứa tóm tắt của tất cả các quyết định liên quan trong tệp đó và bao đóng phụ thuộc; phần "## Quyết định" cuối tệp `graph.md` dễ đọc đối với con người.
- **Bổ trợ cho Decision Record**: `@decision` viết **điểm neo một câu + ID tại chỗ mã nguồn** (nhẹ, theo sát mã nguồn); Decision Record viết **văn bản dài + phân tích lựa chọn + điều kiện thu hồi + phạm vi ảnh hưởng** (nặng, nằm trong `project-memory.md`). Hai bên tương tác qua lại không chồng chéo: trong chú thích dẫn tên Decision Record, phần "Tệp ảnh hưởng" của Decision Record có thể bổ sung `(xem @decision DEC-1 của <file>)`.
- **Chọn ngược lại / Tắt**: Dự án của người dùng cấm thêm chú thích vào mã nguồn, hoặc tỷ lệ báo động giả cao → Đặt `RE_DECISION` trong `build_graph.py` thành rỗng hoặc thêm công tắc `--no-decision` để tắt tính năng trích xuất (không ảnh hưởng đến đồ thị cấu trúc).

## Tiêu chuẩn chất lượng

1. Token LLM ở giai đoạn xây dựng ≈ 0 (đầu ra ghi đĩa không đi vào ngữ cảnh).
2. Token đồ thị con N bước nhảy trả về bởi `--query` < 10K (độ sâu mặc định 2 + giới hạn phòng thủ `MAX_NODES=80`).
3. Tự kiểm tra phát huy tác dụng: Cạnh treo không vào tập cạnh hợp lệ, mồ côi chỉ cảnh báo không quyết định, nhật ký xây dựng xuất ra `[GRAPH-ACCURACY]`.
4. Phủ sóng bốn loại tăng dần: Sau khi xóa tệp, đồ thị không có cạnh treo; sau khi sửa tệp, tra cứu đồ thị kích hoạt phán đoán hết hạn (STALE).
5. Hạ cấp khả dụng: Xây dựng thất bại không cản trở tác vụ chính, quay về grep cục bộ + ghi chú bàn giao "Đồ thị không khả dụng, đã dùng phân tích tạm thời thay thế".
6. Trích xuất quyết định chuẩn xác: Vượt qua selftest E2E-11 (Trích xuất @decision + cạnh quyết định + hợp nhất query) và E2E-12 (Quyết định được giữ lại xuyên phiên theo mã nguồn); điểm neo Decision Record và @decision tương tác qua lại không chồng chéo.

## Reference liên quan

- **task-decomposition-and-execution** (Phân tách và thực thi tác vụ) — Tác vụ phức tạp được thực thi theo nhóm Wave: Bao đóng phụ thuộc P1 của đồ thị được đưa vào ma trận phụ thuộc của `_plan.md`
- **code-review** (Đánh giá mã nguồn) — Khi đánh giá liên mô-đun, sử dụng đồ thị để định vị diện ảnh hưởng và bao đóng phụ thuộc, kết luận vẫn phải được kiểm tra chéo bằng grep
- **execution-safety** (An toàn thực thi) — Kết luận của đồ thị chịu sự ràng buộc của G1 "Xung đột grep ưu tiên theo grep"; các thao tác không thể đảo ngược đi qua G3 xác nhận riêng
- **project-memory-management** (Quản lý bộ nhớ dự án) — Sản phẩm của đồ thị và cạnh quyết định tích lũy theo phiên làm việc (`.ai-memory/knowledge-graph/`)

## Cơ chế dự phòng khi thất bại

| Loại thất bại | Hành động dự phòng |
| - | - |
| Script xây dựng thiếu Python / Quyền / Lỗi môi trường | Hạ cấp thành "grep cục bộ tạm thời", bàn giao ghi chú "Đồ thị không khả dụng, đã dùng phân tích tạm thời thay thế", không cản trở tác vụ chính |
| Đồ thị hết hạn nhưng tái tạo quá thời gian | Hạ cấp tương tự: grep cục bộ + ghi chú |
| Thiếu chỉ mục ký hiệu (--query <symbol> không có kết quả) | Trả về đồ thị con trống + nhắc nhở "Thiếu chỉ mục ký hiệu"; nếu vẫn không có → Grep tạm thời |
| Diện ảnh hưởng của đồ thị xung đột với grep (G1) | Luôn lấy grep làm chuẩn, đồ thị chỉ dùng làm nhắc nhở |
| Trước khi ra tay không kiểm tra chéo grep (G2') | SELF-AUDIT phán quyết không đạt, bị kẹt trước khi bàn giao, bổ sung bằng chứng grep |
| Thao tác không thể đảo ngược chỉ dựa vào đồ thị (G3) | Kiểm tra chéo độc lập bằng grep + Cổng xác nhận của người dùng |
| Đồ thị con vượt quá 80 nút (mô-đun trục) | Truy vấn tự động cắt cụt + nhắc nhở thu hẹp điểm vào / hạ depth |

## Bẫy thường gặp

- **Trích xuất sót đường dẫn ghép động**: `require($base.'/class/'.$c.'.php')` / `import(resolve(dirname))` regex không trích xuất được, thuộc ranh giới chung (không phải đặc thù của riêng framework nào), README phải làm rõ "Không tuyên bố khôi phục cấu trúc 100%"; phần sót được khép kín bằng kiểm tra chéo grep sau tra cứu + phản hồi chỉnh đính từ người dùng.
- **Đồ thị ≠ Sự thật**: Tự kiểm tra trích xuất sót không có sự thật để đối chiếu, sẽ không báo lỗi cũng không tự bổ sung, vì vậy các cổng kiểm soát G1/G2'/G3 là ranh giới cuối cùng.
- **Target đường dẫn tuyệt đối chưa được chuẩn hóa**: Khi xây dựng, nếu nguồn dùng các hằng số như `ECMS_PATH` để ghép đường dẫn tuyệt đối, các cạnh sẽ xuất hiện target là đường dẫn tuyệt đối (như `j:/devx-sim/e`), khi truy vấn khớp theo đường dẫn tương đối sẽ bị lệch — có thể cân nhắc chuẩn hóa bên trong build ở các phiên bản sau (tối ưu hóa tùy chọn, không ảnh hưởng đến các cạnh đường dẫn tương đối hiện có).

--- KẾT THÚC BẢN DỊCH ---
