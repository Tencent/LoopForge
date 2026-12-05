# Sổ tay chính–phản (errors/ sổ mẫu âm + success/ sổ mẫu dương)

> Được chốt ở giai đoạn đúc kết hồi cứu Step 6. Reference này là **phương tiện phương pháp** được phát hành cùng skill: mẫu âm chống tái phát, mẫu dương có thể thăng cấp, hai sổ nuôi lẫn nhau, mỗi ứng viên đều có lối xử lý.
> Phương pháp bắt nguồn từ kỷ luật bộ nhớ thuộc hệ quy tắc (kỷ luật ghi / sắt luật bộ nhớ về hố đã giẫm); **vị trí lưu, tên tệp, định dạng chỉ mục lấy theo mã thực của hooks trong skill này** (nghĩa vụ đồng nguồn xem §0) — cấm sao chép nguyên đường dẫn của dự án khác làm tài liệu và hiện thực bị tách rời.
> Nâng cấp định vị: không chỉ ghi «kết quả của hố», mà còn biến mỗi mục thành **mẫu thất bại quyết định** (điểm phán đoán sai / tiêu chí đúng / điểm mù), để chẩn đoán nâng từ «trúng từ khóa» lên «khớp hình dạng phán đoán sai».

## 0. Quy ước vị trí lưu (hai trạng thái, cấm viết lẫn)

| Chiều | Mặc định của skill (đa IDE) | Thẩm quyền của host (nếu có hệ quy tắc) | Cách căn chỉnh |
|---|---|---|---|
| Gốc bộ nhớ | `{PROJECT_ROOT}/.ai-memory/` | `.codebuddy/memory/` | Đặt `AI_MEMORY_DIR` trỏ tới gốc host là đồng nguồn |
| Chỉ mục sổ âm | `error_index.md` (**3 cột**: `năm/tháng/ERR-XXX ｜ từ khóa kích hoạt ｜ tiêu đề`; các trường như phân loại nguyên nhân gốc lưu ở từng mục, chỉ mục không lặp lại; mẫu cũ ≥6 cột vẫn được `parse_row` tương thích) | `errors/errors_index.md` (sản phẩm sinh ra) | Theo bên tiêu thụ của mỗi bên, cấm hoán đổi định dạng |
| Chỉ mục sổ dương | `success_index.md` (sản phẩm sinh ra bởi `scripts/success_index_gen.py` đi kèm skill, cấm thêm tay) | `success/success_index.md` | Như trên |
| Thư mục từng mục | `errors/<năm>/<tháng>/ERR-XXX.md` (xếp theo ngày thấy đầu tiên; bố cục phẳng cũng được `ERR_FILE_RE` nhận diện) | Như bên trái | Khuyến nghị phân tầng (cả hai bố cục đều được guard nhận diện) |
| Khóa thống kê trúng | front-matter `hit_count` / `last_hit_at` / `low_quality_hit_count` (**do `hooks/errors_recall_guard.py` đi kèm skill tự động ghi sổ khi triệu hồi**: xác định trúng thành lập thì `hit_count` +1, làm mới `last_hit_at`; chỉ trúng từ ngắn dùng chung (kênh boundary) mới ghi `low_quality_hit_count`; ghi sổ thất bại thì để lại dấu vết theo số mục) | Như bên trái (guard của host tự tăng) | Giá trị máy ghi cấm sửa tay; thiếu thì tính là 0, cấm suy ra tái sử dụng từ việc thiếu |
| Script kiểm tra/sinh | Đi kèm skill (`scripts/`): `err_next_id.py` (lấy số) / `err_index_gen.py`·`success_index_gen.py` (sinh chỉ mục) / `err_id_dup_check.py` (xét trùng số và nội dung) / `err_fields_check.py`·`success_fields_check.py` (kiểm tra tồn kho); tiêu chí đơn nguồn qua `hooks/ledger_common.py` | Nếu host có công cụ cùng tên thì lấy từ host | **Cấm hai bản** (một tiêu chí hai hiện thực ắt lệch, họ ERR-226) |
| Dạng lưu trữ | front-matter `archive: true` ＋ dòng chỉ mục chuyển vào «khu lưu trữ» (**từng mục không di chuyển thư mục**) | Như bên trái | Cấm lưu trữ bằng cách di chuyển tệp (mất khả năng định vị theo đường dẫn) |

- Thứ tự phân giải gốc bộ nhớ (mã thực `hooks/ledger_common.py::memory_root` / `err_index_path`): biến môi trường `AI_MEMORY_DIR` → `PROJECT_ROOT/.ai-memory` → cwd leo ngược từng cấp → vị trí script leo ngược từng cấp; tất cả không trúng ⇒ lặng lẽ cho qua (không chặn, không báo lỗi).
- **Nghĩa vụ đồng nguồn**: nếu hooks của skill này đổi gốc bộ nhớ / định dạng chỉ mục / tên trường, tài liệu này phải sửa **cùng đợt**, nếu không tài liệu sẽ «khả đạt giả».
- **Tiêu chí lấy số (chống trùng số)**: trước khi tạo số `ERR-XXX` / `Plan/NN` mới, phải **duyệt xác định** để lấy số lớn nhất toàn cục +1, cấm tiếp số theo trí nhớ phiên; sau khi duyệt phải sắp xếp theo **giá trị số** rồi lấy lớn nhất (cấm sắp theo chuỗi rồi lấy phần tử cuối — khóa sắp xếp không khớp miền giá trị sẽ lấy sai), cấm dùng kết quả tìm kiếm «0 trúng» để kết luận «chưa đăng ký».

## 1. Vòng khép kín tám khâu (toàn cảnh)

| # | Khâu | Hành động | Hậu quả nếu không làm |
|---|---|---|---|
| 1 | Phải tra trước khi làm (gồm **cầu chì lỗi lặp lại**) | Nhiệm vụ/thao tác trúng từ kích hoạt trong chỉ mục → tìm định vị từng mục trước rồi mới làm; **cùng một tín hiệu kích hoạt mà thất bại cùng loại 2 lần liên tiếp ⇒ lập tức theo khâu 2 định vị đọc từng mục, cấm thử cách sai đó lần thứ 3; đạt 3 lần → liệt kê 2-3 phương án theo cột «không kẹt cứng»** (tiêu chí xem «Đếm thất bại và leo thang» trong `execution-safety.md`) | Giẫm lại cùng hố; thiếu cầu chì ⇒ vòng thử sai từ đầu |
| 2 | Đọc xác định | Tìm từng từ → chỉ đọc dòng trúng → chỉ đọc mục đó; cấm đọc toàn bộ | Bùng nổ ngữ cảnh; âm tính giả bị coi nhầm là «không có hố này» |
| 3 | Hố mới ghi ngay | Qua ngưỡng thành quả là lập mục (§2.7), cấm chờ người dùng nhắc | Mất quá trình vật lộn, cùng hố tái phạm |
| 4 | Số duy nhất | Duyệt lấy số lớn nhất +1; ghi đĩa xong tự kiểm tính duy nhất | Trùng số → định vị đọc phải **hố của người khác** |
| 5 | Chỉ mục là cửa vào | Chỉ mục là cửa tìm kiếm duy nhất, và **luôn là sản phẩm sinh ra** (`scripts/err_index_gen.py` / `success_index_gen.py`, guard phía ghi chặn sửa tay) | Mục không với tới được ＝ viết uổng |
| 6 | Trúng là rà soát | Trúng thì kiểm «cách làm đúng» còn thành lập không; tái hiện thì `Recurrence-Count` +1 | Mục âm thầm mất hiệu lực, càng hay dùng thì nội dung sai càng khó bị phát hiện |
| 7 | Đánh giá lưu trữ | Đánh giá do kích hoạt phán đoán, không tự động di chuyển; hố còn hoạt động không bị chuyển đi vì số lượng | Sổ phình to, hoặc hố sống bị ngưỡng số lượng chuyển nhầm |
| 8 | Phán quyết thăng cấp | Agent tự đánh giá phán quyết + **lối xử lý** (có thể hoàn tác, bộ đếm tắt tiếng hiển thị được) | Ứng viên nhắc lặp mỗi vòng, thoái hóa thành nhiễu |

## 2. Sổ mẫu âm errors/

### 2.1 Guard phía ghi và triệu hồi (đi kèm skill, mã thực)

| hook | Trách nhiệm | Ký hiệu then chốt (con trỏ tiêu chí) |
|---|---|---|
| `errors_recall_guard.py` | **Triệu hồi hai sổ**: sổ âm → `[ERR-RECALL]`, sổ dương → `[SUC-RECALL]`, mỗi sổ có ngân sách riêng `MAX_HITS=3` (một kênh triệu hồi duy nhất, cấm lập kênh thứ hai); **trúng tự ghi sổ** (`hit_count`/`last_hit_at`/`low_quality_hit_count`, trước khi cắt theo ngân sách hiển thị) | `LC.load_triggers` / `LC.tokenize` / `_bump` / `MAX_HITS` |
| `errors_dup_guard.py` | Khi tạo mới/thêm vào mục ERR thì nhắc xét trùng (`[ERR-DUP]`): nghi trùng→đối chiếu trước (tách từ xét trùng whole/bigram cố ý khác với tiêu chí triệu hồi) | `LC.ledger_target` / `LC.load_triggers` / `tokenize` / `content_tokens` |
| `err_entry_guard.py` | **Chặn cứng phía ghi** (PreToolUse, exit 2): năm khóa front-matter＋`year_month`/enum type/miền giá trị category/chú thích ngoặc loại dự phòng/dòng ngày dạng nội tuyến không phải giữ chỗ/từ kích hoạt là từ nguyên văn/số đã bị chiếm; cấm sửa tay chỉ mục | `FM_KEYS_NEW` / `LC.fm_block` / `LC.date_parse` / `LC.code_tokens` / `LC.ids_used` |
| `success_entry_guard.py` | **Chặn cứng phía ghi** (đối xứng): năm khóa front-matter SUC/ba giá trị type/phần thân bắt buộc có `Revisit if`/enum utility/số đã bị chiếm; cấm sửa tay chỉ mục | `BODY_KEYS` / `LC.load_success_types` / `LC.ids_used` |
| `capture_learning.py` | Lắng nghe tín hiệu lỗi từ đầu ra công cụ → xuất nhắc nhở «đề nghị ghi lại» (không tự ghi tệp) | tham số `--index`, văn bản hành động trỏ tới sổ này |
| `scripts/recurrence_promote.py` (CLI thủ công, không phải hook) | **Thủ công** quét toàn bộ ERR/SUC, xuất **đề nghị** thăng cấp (quy tắc cứng xem §2.11; phán quyết thuộc Agent tự đánh giá＋lối xử lý). ⚠️ Thăng cấp kiểu nhắc tự động (sau thao tác ghi tự đẩy ứng viên) thuộc **hình thái đã bị đào thải** — thực đo chi phí nhiễu cao hơn lợi ích; công cụ này chỉ chạy thủ công, **cấm** nối vào kênh nhắc tự động | `scripts/ledger_judge.py::RECURRENCE_THRESHOLD` / `MIN_TASKS` / `WINDOW_DAYS` / `SUC_HIT_THRESHOLD` (tiêu chí một hiện thực duy nhất, CLI và tầng chỉ số dùng chung) |

### 2.2 Mẫu chỉ mục `error_index.md` (mẫu chính 3 cột, đồng nguồn với `errors_dup_guard.py::parse_row`)

```markdown
# 错误索引（确定性定位：命中触发词 → 只读对应单条）

> 每行以 `年/月/` 前缀开头（直接定位 `errors/<年>/<月>/ERR-XXX.md`）；根因分类等字段存单条文件，索引不重复列。

2026/08/ERR-001 | 改 PHP 内嵌 JS 字符串拼接（window.open 参数）/php -l | php -l 只验 PHP 语法不验生成物，未闭合引号到浏览器才报 SyntaxError
2026/08/ERR-002 | ... | ...

## 归档区
2026/01/ERR-0XX | ... | ...（已归档：单条 front-matter `archive: true`，单条不移动目录）
```

- **Mẫu chính 3 cột** (`năm/tháng/ERR-XXX ｜ từ khóa kích hoạt ｜ tiêu đề`) là hình thái hiện hành; mẫu cũ ≥6 cột (`ERR-ID｜mô tả｜phân loại nguyên nhân gốc｜từ khóa kích hoạt｜ngày｜Recurrence-Count`) vẫn được `parse_row` tương thích theo cách định cột từ phải, nhưng **cấm trộn hai thứ tự cột trong cùng một tệp**.
- **Khả năng triệu hồi của từ kích hoạt (L1)**: từ khóa kích hoạt phải chứa **ít nhất một từ nguyên văn thật sự xuất hiện trong mã** (định danh / tên hàm / đường dẫn / hậu tố), đặt song song với mô tả tiếng Trung (`từ nguyên văn/mô tả`). Tiêu chí mã thực: chữ Hán ≥2 ký tự khớp chuỗi con, **có thể triệu hồi cơ học** (`tokenize`); từ khóa kiểu thuần mô tả chỉ hỗ trợ tra cứu thủ công, kênh triệu hồi cơ học không trúng được. **Phạm vi áp dụng ＝ từ kích hoạt của mục thêm/sửa, tồn kho không sửa ngược**.
- Chỉ mục luôn là **sản phẩm sinh ra**: từng mục là nguồn dữ liệu duy nhất, cấm sửa tay chỉ mục (guard phía ghi chặn sửa tay); sau khi sửa từng mục phải chạy lại `scripts/err_index_gen.py` trong cùng đợt.

### 2.3 Mẫu từng mục `errors/ERR-XXX.md`

````markdown
---
err: ERR-XXX
year_month: YYYY/MM
type: 事实型
category: 工具行为
keywords: |-
  触发词1/触发词2/至少一个代码字面词
summary: |-
  一句话说清「什么场景 + 什么原因 + 什么后果」
hit_count: 0
last_hit_at: null
low_quality_hit_count: 0
---

# ERR-XXX: 一句话标题
- 类型: 事实型（取值 事实型 | 决策失败型，与 front-matter `type` 一致）
- 根因分类: 工具行为（取值见 §2.6，与 front-matter `category` 一致）
- 触发信号: 当要做 ___ 时
- 排查路径: ___（定位步骤，可附 `路径:行号` 证据，行号须真实存在）
- 根因: ___
- 错判点: ___（决策失败型必填：当时误信了哪个信号、忽略了哪个反例）
- 正确判据: ___（决策失败型必填：可证伪的判定标准）
- 盲区: ___（决策失败型必填：为什么之前没想到——认知缺口）
- 错误做法: ___（累计犯 N 次）
- 正确做法: ___
- 防范措施: ___
- 规避方案: ___
- 关联知识库: ___
- 来源: ___（任务名/日期，可选）
- Recurrence-Count: 1（同类触发累计次数；命中即复核驱动累加）
- Tasks: 1（跨不同任务数）
- First-Seen: YYYY-MM-DD
- Last-Seen: YYYY-MM-DD（仍成立 / 已修订：___）
- quality: 可用（可用 | 待补 | 不可用）
- utility: 现行（现行 | 待复核 | 已失效）
- Pattern-Key: ___（可选，稳定去重键，如 cms.routing.table_loaded）
````

**Quy ước khóa front-matter**: `year_month` ＝ tháng chứa ngày thấy đầu tiên (dùng để sinh chỉ mục và xếp vào thư mục, **chỉ lấy front-matter của chính từng mục đó**, cấm suy ra từ «tháng hiện tại»); `hit_count`/`last_hit_at`/`low_quality_hit_count` là **khóa thống kê trúng** — do `hooks/errors_recall_guard.py` đi kèm skill **tự động ghi sổ** khi xác định triệu hồi thành lập (trước khi cắt theo ngân sách hiển thị; chỉ trúng từ ngắn dùng chung mới ghi `low_quality_hit_count`), **giá trị máy ghi cấm sửa tay**; thiếu thì xử lý là 0, cấm suy ra tái sử dụng từ việc thiếu.

**Tên trường đồng nguồn với phân tích của hooks (ràng buộc cứng)**: bốn trường `Recurrence-Count` / `Tasks` / `First-Seen` / `Last-Seen` phải viết dạng nội tuyến «`tên: giá trị`», và **trước giá trị cấm thêm ngoặc** (`scripts/recurrence_promote.py::field` lấy giá trị theo tên theo sau là dấu hai chấm, cách viết như `末核(Last-Seen):` không phân tích được → đánh giá thăng cấp mất hiệu lực âm thầm). **Sau** giá trị ngày có thể kèm chú thích trong ngoặc toàn角.

**Quy phạm trường ngày (tạo mới bắt buộc, cổng chặn cứng)**: ① cách viết duy nhất được phép ＝ hai dòng trên ở **dạng nội tuyến** (`- First-Seen: YYYY-MM-DD` / `- Last-Seen: YYYY-MM-DD（仍成立 / 已修订：___）`); ② tiêu chí phân tích phải đơn nguồn (dự án có hiện thực phân tích ngày thống nhất thì theo đó, cấm bên gọi mỗi nơi tự viết regex); ③ **bổ sung tồn kho**: khi bản ghi gốc thật sự thiếu thì viết `YYYY-MM-DD（占位：原始记录缺失）` — giá trị giữ chỗ không được dùng cho phán định lưu trữ / mức utility / phán định cửa sổ 30 ngày; ④ **tạo mới cấm giữ chỗ**: ngày của mục tạo mới tất nhiên xác định được (chính là hôm nay), viết giữ chỗ là vi phạm; ⑤ tháng thư mục ＝ `year_month` trong front-matter (＝ tháng chứa ngày thấy đầu tiên), `errors/<năm>/<tháng>/` phải tự nhất quán với ngày thấy đầu tiên.

### 2.4 Ba cột của loại thất bại quyết định (nâng cấp cốt lõi của sổ này)

Lỗi chia hai loại: ①**loại sự thật** — chỉ cần ghi nguyên nhân gốc và cách làm đúng; ②**loại thất bại quyết định** — lúc đó dựa trên bằng chứng sai/bỏ qua phản ví dụ nên phán đoán sai. Loại sau **bắt buộc điền** ba cột: `错判点` (đã tin nhầm tín hiệu nào) / `正确判据` (tiêu chí phán định có thể chứng ngụy) / `盲区` (vì sao không nghĩ tới). Mục đích: lần sau so khớp không phải từ khóa mà là **hình dạng phán đoán sai**. **Cấm** gán nhầm loại thất bại quyết định thành loại sự thật để né ba cột — đó chính là then chốt phòng «cùng hình dạng phán đoán sai tái phát».

### 2.5 Đối chiếu đúng/sai về hình thái (từng trường, con trỏ tiêu chí ＝ ký hiệu thật của hooks skill này)

| Trường | ✅ Hình thái đúng | ❌ Hình thái sai (hậu quả) | Con trỏ tiêu chí |
|---|---|---|---|
| Tên tệp chỉ mục | `error_index.md` (mẫu chính 3 cột) | Định dạng dòng 3 cột hoặc ≥6 cột đều được `parse_row` tương thích, nhưng cấm trộn thứ tự cột trong cùng tệp. ⚠️ `errors_index.md` (tên số nhiều) **đã được `ledger_common._BOOKS` hỗ trợ hai tên**, không còn mất hiệu lực âm thầm; nếu bên tích hợp dùng bố cục tên số nhiều, `ledger_common` sẽ lấy cái đã tồn tại theo thứ tự «thư mục gốc → thư mục sổ» | `hooks/ledger_common.py::_BOOKS['err']['indexes']`、`parse_row` |
| Từ khóa kích hoạt | `不会加载/路由表` (tiếng Trung song song với **từ nguyên văn trong mã**, L1 có thể triệu hồi) | Thuần mô tả tiếng Trung ⇒ kênh triệu hồi cơ học **không với tới** (chỉ tra thủ công); từ ngắn tiếng Trung dùng chung (như «测试/新增») → mỗi lần ghi đĩa trúng vô số thứ không liên quan, nhiễu cao hơn lợi ích | `errors_recall_guard.py::tokenize` (chữ Hán ≥2 ký tự khớp chuỗi con) |
| `category` | `业务逻辑（无长度保护）` (giá trị cơ sở hợp lệ, từ giới hạn đặt trong ngoặc) | Tự đặt giá trị ngoài enum (như «代码行为»); loại dự phòng «其他» không có ngoặc ⇒ `err_entry_guard.py` chặn cứng phía ghi | `err_entry_guard.py`＋`LC.load_categories` (nguồn thật ＝ §2.6 của tài liệu này; trạng thái triển khai giáng cấp có để lại dấu vết) |
| front-matter `keywords` | Một trong năm khóa bắt buộc, và chứa ít nhất một từ nguyên văn trong mã | Thiếu cả khóa ⇒ `err_entry_guard.py` chặn cứng phía ghi; thuần mô tả tiếng Trung ⇒ mục **tạo mới** bị tiêu chí `LC.code_tokens` chặn cứng (sửa tồn kho không chặn, dựa người đọc bổ sung) | `err_entry_guard.py::FM_KEYS_NEW`＋`LC.code_tokens` (chặn cứng phía ghi) |
| `type` | `事实型` / `决策失败型`, nhất quán với dòng loại trong phần thân | Tự đặt giá trị (như «判断失败型») — `err_entry_guard.py::main` kiểm tra phía ghi `type` trong front-matter (`VALID_TYPES`), `err_fields_check.py:63` kiểm tra tồn kho, không hợp lệ thì bị chặn/phán FAIL | `hooks/err_entry_guard.py::main`、`scripts/err_fields_check.py` |
| Trường ngày | `- Last-Seen: 2026-10-11（仍成立）` | Tên tự đặt ngoài hai dạng nội tuyến và tiêu đề (như `- 末次核验:`) → đánh giá thăng cấp mất hiệu lực âm thầm. ⚠️ **Dạng chú thích ngoặc** của `末核(Last-Seen):` **đã được `_PAREN` của `date_parse` hỗ trợ**, không còn phân tích không ra | `hooks/ledger_common.py::date_parse`、`value` |
| Đường dẫn ghi bộ nhớ | `.ai-memory/` (hoặc nơi `AI_MEMORY_DIR` trỏ tới) | Ghi vào thư mục bộ nhớ cấp hệ thống của IDE (không di chuyển theo dự án) | `errors_recall_guard.py::resolve_index_path` |
| Nhắc triệu hồi | Sau khi trúng thì `Read` từng mục tương ứng để rà soát | Làm ngơ lời nhắc / đọc toàn bộ errors/ | `errors_recall_guard.py::MAX_HITS` (ngân sách 3 mục, chống tràn màn hình) |

### 2.6 Phân loại nguyên nhân gốc (kỷ luật miền giá trị)

| Loại | Tín hiệu phán định | Ranh giới dễ lẫn (không thuộc loại này thì xếp vào đâu) |
|---|---|---|
| 框架行为假设 | Hành vi thật của một API không khớp kỳ vọng, tính đúng đắn dựa vào giả định tùy tiện | Cùng một ngữ nghĩa có hai hiện thực không nhất quán → 业务逻辑 |
| 平台差异 | Giới hạn thời gian biên dịch / hiện thực nhân / ràng buộc phiên bản phần mở rộng | Do cách ghép nối nghiệp vụ kích hoạt → 业务逻辑 |
| 配置冲突 | Cùng một công tắc cấu hình được ở nhiều nơi, thứ tự có hiệu lực quyết định hành vi | Biến không tồn tại → 环境变量 |
| 缓存竞态 | Đọc/ghi sai do đồng thời, thời điểm, cửa sổ mất hiệu lực | Thứ tự rối loạn trong một yêu cầu → 业务逻辑 |
| 工具行为 | **Hành vi từ vựng và thực thi** của chính chuỗi IDE/CLI/hook (phân tích tham số, phân phối kênh, mã hóa thoát ký tự, thời điểm thực thi, hành vi hệ tệp) | Công cụ hoạt động đúng thiết kế, sai ở «cách dùng/quy trình/quyết định» → 方法论 |
| 业务逻辑 | Khiếm khuyết logic miền trong mã nghiệp vụ (xóa quy tắc đi là không còn) | Hành vi API không khớp kỳ vọng → 框架行为假设 |
| 安全沙箱 | Quyền hạn, thoát ký tự, tiêm nhiễm, thông tin xác thực và ranh giới tin cậy | Chỉ ghi sai giá trị quyền → 配置冲突 |
| 环境变量 | Hành vi đổi khi đổi máy / đổi shell / đổi IDE | Tái hiện ổn định trong cùng môi trường → phân loại theo nguyên nhân gốc |
| 方法论 | Khiếm khuyết phương pháp làm việc: thiếu quy trình / thiết kế tiêu chí không thỏa đáng / khiếm khuyết lấy chứng cứ xác minh / thiên kiến nhận thức / thiết kế lưu dấu và khả năng quan sát chưa đủ (công cụ/khung/nền tảng đều hoạt động đúng thiết kế) | Ngữ nghĩa thật của công cụ không khớp kỳ vọng → 工具行为; ngữ nghĩa ngôn ngữ/khung → 框架行为假设; thay đổi theo môi trường máy → 环境变量 |
| 其他 | 9 loại trên **từng loại** đều không khớp (loại dự phòng duy nhất, phải chú thích ngoặc nguyên nhân gốc thật, như `其他（流程缺失：评审环节无独立证据源）`) | Không phán chắc thì rà từng loại trong 9 loại trên trước; không có ngoặc ⇒ guard phía ghi của dự án chặn cứng |

- **Ánh xạ loại lịch sử**: «算法正确性» cũ → 业务逻辑 (ghi chú kịch bản thuật toán); «设计取舍(taste)» → 方法论 (đánh đổi không thỏa đáng thuộc tầng tiêu chí/nhận thức).
- **type × category trực giao (L1)**: `type` phán «có phải thất bại quyết định không» (tồn tại tiêu chí vốn có thể chứng ngụy mà không kiểm), `category` phán «nguyên nhân gốc rơi ở tầng nào», hai cái **không thể suy ra lẫn nhau**; loại thất bại quyết định thiếu bất kỳ cột nào trong `错判点/正确判据/盲区` là không hợp quy (§2.4).
- **Ràng buộc cơ học về miền giá trị (L1)**: ① giá trị ghi phải là **nguyên giá trị** trong bảng, từ giới hạn đặt trong ngoặc (như `业务逻辑（无长度保护）`), kiểm tra so sánh theo giá trị cơ sở sau khi bóc ngoặc; ② **hiện thực phân tích phía skill** ＝ `hooks/ledger_common.py` (`load_categories` / `load_success_types`), nguồn thật ＝ §2.6 của tài liệu này / cột đầu của bảng §3.2 — trong cây skill khi chạy **phân tích trực tiếp tài liệu này** (đơn nguồn cấm hai bản, thư mục hook cấm đặt tệp triển khai miền giá trị); `FALLBACK_CAT` (tên loại dự phòng) là điểm ghép nối thủ công duy nhất (cấu trúc bảng không mang thông tin «dòng nào là dự phòng»), sửa bảng phải sửa hằng số trong cùng đợt; khi hook được triển khai vào dự án không với tới tài liệu này thì kiểm tra miền giá trị **giáng cấp và để lại dấu vết** (cấm lặng lẽ cho qua), bảng miền giá trị riêng của dự án có thể ghi đè qua `ERR_CATEGORY_RULES`; ③ xác minh thật số dòng trích dẫn, nếu dự án có hiện thực thống nhất thì theo đó, cấm mỗi nơi viết một bản.
- **Chuẩn nhập loại mới**: bất kỳ loại hiện có nào cũng không chứa được + kèm ≥2 mục tồn kho làm ví dụ và căn cứ phán định + bổ sung trước tín hiệu phán định và ranh giới dễ lẫn, **cấm chỉ thêm tên loại mà không thêm tiêu chí**; đồng thời xác nhận kết quả phân tích của hai script phía dự án (nếu có) nhất quán.
- **Chống biến thành thùng rác**: tỷ lệ loại dự phòng tăng (ngưỡng khuyến nghị 10%) hoặc một loại nuốt quá nửa (60%) → kích hoạt đánh giá «là tiêu chí loại mới chưa đủ, hay tiêu chí loại hiện có viết sai» (`scripts/metrics_report.py` liệt kê riêng M6 tỷ lệ loại dự phòng, M7 tỷ lệ thùng phân loại lớn nhất, mẫu ≥20 mới cảnh báo; vượt ngưỡng chỉ kích hoạt đánh giá, không cấu thành lý do nới phân loại hay thêm loại mới); **tỷ lệ tăng không phải lý do nới phân loại**.

### 2.7 Hố mới ghi ngay (ngưỡng thành quả một phiếu phủ quyết)

- **Ngưỡng một phiếu phủ quyết**: nhiệm vụ bị hủy / chưa giải quyết / xác minh không qua / bị từ chối hoặc phải sửa lớn làm lại / thử đi thử lại không tạo được vòng khép kín hiệu quả ⇒ **tất cả đều không ghi** (quá trình vật lộn không phải kinh nghiệm; «mất 40 phút» không cấu thành lý do ghi).
- Sau khi qua ngưỡng, thỏa **bất kỳ** điều nào thì ghi: ①thời gian điều tra ≥40 phút (tương tác ≥4 vòng coi là gần đạt) ②≥4 vòng tương tác ③**lỗi gây làm lại** (bất kể tốn thời gian, gồm cả bẫy công cụ/môi trường).
- Nhiệm vụ dài xuyên phiên/có thể bị nén thì phải **ghi tăng dần cuối mỗi giai đoạn**, phòng mất do nén.
- **Định vị động đường dẫn ghi (L1)**: khi ghi/sửa đường dẫn chứa **thư mục năm-tháng** hoặc tiền tố trang (`errors/<năm>/<tháng>/ERR-XXX.md`, `success/<năm>/<tháng>/SUC-XXX.md`, `Plan/*.md`, v.v.), **phải** **định vị động** qua `Glob` hoặc `os.walk` trước rồi mới ghép tên tệp; `year_month` **chỉ lấy front-matter của chính từng mục**, **cấm** suy ra từ «tháng hiện tại»; **cấm** ghép tên thư mục theo trí nhớ. Thông báo thất bại của guard phía ghi **phải chỉ đúng nguyên nhân thật**: đường dẫn đích không tồn tại ⇒ báo vấn đề đường dẫn, **cấm** báo kết luận của tiêu chí phía sau.
- **Ngưỡng chất lượng nhập sổ (AND với ngưỡng thành quả)**: ①có giá trị tái sử dụng rõ ràng ②giúp định vị/quyết định/triển khai/xác minh nhanh hơn về sau ③chứa thông tin **không hiển nhiên** ④có thể trừu tượng thành phương pháp/mẫu hình/danh sách kiểm/quy tắc quyết định không gắn với dự án. Mặc định lọc bốn loại: bản ghi thao tác dùng một lần, kết luận thường thức, nhật ký hiện thực gắn chặt với cách đặt tên thư mục của dự án cụ thể, bản tóm tắt vỏ rỗng chỉ ghi kết quả không ghi suy luận. **Cấm biến «trừu tượng hóa» thành xóa nội dung** — nội dung cụ thể giữ lại làm bằng chứng, cái được trừu tượng hóa là phạm vi áp dụng của kết luận.
- **Xét trùng khi ghi đĩa (tinh xét thủ công)**: đọc so sánh các mục liền kề cùng phân loại (ba điểm: từ kích hoạt/tiêu đề/nguyên nhân gốc) — trùng cao → **gộp** (giữ thân chính, mục bị gộp ghi «并入〈主条〉»); trùng một phần → giữ độc lập + bổ sung giải thích ranh giới và tham chiếu chéo. Nhắc cơ học do `errors_dup_guard` đưa ra (`若确为新坑，请在描述中明确差异点后再建；若重复，更新既有 ERR 的 Recurrence-Count`), có gộp hay không do người đọc từng mục tinh xét.
### 2.8 Kích hoạt và đọc (thủ thuật truy xuất tất định)

Khớp từ kích hoạt → tìm trên chỉ mục theo **từng từ đơn** trong từ kích hoạt (tìm cả chuỗi sẽ chắc chắn bỏ sót) → chỉ đọc dòng khớp → chỉ `Read` đúng mục đơn tương ứng; **cấm** `Read` toàn bộ chỉ mục, **cấm** đọc toàn bộ errors/. Chống âm tính giả khi truy xuất:

1. `0 khớp` phải đổi từ ngắn hơn/đồng nghĩa và tìm lại một lần rồi mới kết luận; `0 khớp` ≠ `không có lỗi này`.
2. Khi xét "không khớp" dùng chế độ content, cấm chế độ count; khi truy xuất cấm truyền glob cụ thể hơn (sẽ bị quy tắc bỏ qua cắt tỉa thành 0 khớp).
3. Khi công cụ báo "rỗng / File is empty" mà sản phẩm lẽ ra phải tồn tại, phải dùng số byte hoặc phân tích bằng script để lấy **nguồn sự thật độc lập** rồi mới kết luận.
4. Dừng lỗ theo bậc: khớp chưa đủ → đổi từ đơn tìm lại, vẫn chưa đủ thì đọc mục "cơ sở tri thức liên quan" của mục ứng viên để mở rộng; **hoàn toàn không khớp → tuyên bố rõ "sổ này không có ghi chép liên quan"** (cấm coi vấn đề chưa được ghi lại là "đã từng gặp").
5. Chỉ mục và mục đơn không nhất quán → **ngừng sử dụng** và chạy lại `scripts/err_index_gen.py`, cấm tự thêm dòng chỉ mục thủ công để "căn chỉnh".

### 2.9 Khớp là rà soát (tự hiệu chỉnh, không thăm dò định kỳ)

Mỗi lần khớp và đọc một mục, tiện thể rà soát xem "cách làm đúng" có còn đúng không (môi trường/công cụ/cấu hình thay đổi có thể làm nó mất hiệu lực). Mất hiệu lực hoặc ghi sai → sửa ngay mục đơn đó + làm mới `Last-Seen`; vẫn đúng → chỉ làm mới `Last-Seen`; lần này **thực sự tái diễn** → `Recurrence-Count` +1. Không khớp thì không thăm dò, không tự sửa.

- **Khi hai kết luận mâu thuẫn, cấm chọn bừa một trong hai** (cấm phán quyết kiểu "xóa A giữ B"): trước hết xét xem có phải **biên áp dụng khác nhau** (phiên bản/nền tảng/tiền đề/điều kiện kích hoạt) hay không; nếu đúng là khác biên thì viết lại thành các điều kiện biên riêng và tham chiếu chéo; chỉ khi một mục bị bác bỏ và không còn tình huống áp dụng mới được sửa hoặc gộp.

### 2.10 Đánh giá lưu trữ (kích hoạt bởi đánh giá, không tự động di chuyển)

- Kích hoạt＝① trình bày chỉ số khi kết thúc lô/tác vụ dài (mỗi lần trình bày là hoàn thành một lần đánh giá, 0 mục cũng là một kết luận) ② mục đơn >500 dòng.
- Chỉ được di chuyển: `Last-Seen` cách nay >12 tháng mà vẫn đúng, và không phải lỗi thường trú cấp môi trường; hoặc liên tục 12 tháng không tái sử dụng và `Recurrence-Count=1`. **Lỗi còn hoạt động (có lần rà soát cuối trong 12 tháng) không bị chuyển ra chỉ vì số lượng mục.**
- **Hình thức lưu trữ**: đặt `archive: true` trong front-matter của mục đơn ＋ chạy lại `scripts/err_index_gen.py` để dòng chỉ mục được đưa vào "khu lưu trữ" (cấm tự thêm dòng chỉ mục thủ công); **mục đơn không di chuyển thư mục** (giữ khả năng định vị đường dẫn). Cấm lưu trữ bằng cách di chuyển tệp.
- Tiêu chí "không tái sử dụng" phải thận trọng: khi bộ đếm khớp có khoảng trống lịch sử, "đếm bằng 0" **không được** đơn độc kết luận mục đã chết — phải đặt cạnh việc "từ kích hoạt có chứa từ nguyên văn trong code hay không" (**không thể truy cập tới** và **thực sự vô dụng** là hai chuyện khác nhau).

### 2.11 Phán quyết nâng cấp (Agent tự đánh giá + lối xử lý)

- **Quy tắc cứng (đề xuất đầu ra)**: `Recurrence-Count ≥ 3` và `Tasks ≥ 2` và trong cửa sổ 30 ngày (mã thực `scripts/ledger_judge.py::RECURRENCE_THRESHOLD / MIN_TASKS / WINDOW_DAYS` — tiêu chí chỉ có một cài đặt, `recurrence_promote.py` (CLI thủ công) và `metrics_report.py` (tổng hợp R1) dùng chung). Đầu ra là **đề xuất**, không tự động ghi lại tệp quy tắc.
- **Phán quyết＝Agent tự đánh giá**: đọc nguyên văn mục đơn → xét "nâng / không nâng / chờ rà soát" → ghi lại bằng **đoạn xử lý có thể hoàn tác** (kèm lý do và cách hoàn tác); cấm treo vì "chờ người dùng xác nhận" — treo nghĩa là mỗi phiên lặp lại nhắc nhở, thoái hóa thành nhiễu.
- **Ngưỡng chất lượng nâng cấp**: `quality=可用` và `utility=现行`; `Recurrence-Count` cao mà `utility=已失效` ⇒ xác định mất hiệu lực và đưa vào đánh giá lưu trữ, **cấm** lấy số lần xảy ra thay cho đánh giá hiệu dụng.
- **Nâng cấp phải ghi điểm hoàn tác**: trong mục ghi rõ "nếu mục này bị bác bỏ, hoàn tác ở chỗ nào của nội dung quy tắc" — nâng cấp là ghi cách làm vào nội dung quy tắc, chỉ ghi điều kiện mất hiệu lực là chưa đủ, phải có thể định vị ngược.
- **Người dùng xác nhận chỉ bốn loại**: thao tác sản xuất (triển khai/lên môi trường thật/DDL/gửi thư/thanh toán), nới lỏng rào chắn an toàn, thay đổi tài sản cổng kiểm/chấm điểm, thao tác phá hủy. Cấm suy rộng "Agent tự đánh giá" thành "có thể tự sửa tài sản cổng kiểm".
- **Hai bậc (cấm điểm chủ quan)**: `quality` ∈ 可用|待补|不可用 (thuộc tính dài hạn); `utility` ∈ 现行|待复核|已失效 (mỗi lần đánh giá). Quy ước định lượng: `Last-Seen` ghi "已修订" ⇒ 已失效; cách nay quá 90 ngày hoặc không có `Last-Seen` ⇒ 待复核; còn lại ⇒ 现行.
- **Quy ước điền bù tồn kho**: điền bù hai trường **phải ghi nguồn** (`（存量初筛 YYYY-MM-DD）`); điền bù `Recurrence-Count`／`Tasks` cho tồn kho lấy giá trị 1 với căn cứ "mục đó đã được lập và được chỉ mục thu nhận", **cấm** bổ sung khi không có căn cứ; **cấm** mở rộng tập trường bắt buộc phía ghi — trường mới luôn chỉ "kiểm tra khi tồn tại", tồn kho thiếu không bị coi là không tuân thủ.
- **Lối xử lý (hợp đồng tắt tiếng)**: phán "không nâng" phải append vào mục đơn đó một đoạn xử lý (`**处置：不升**（理由：___）`), xóa đoạn là khôi phục ứng viên; **ứng viên phải có đường tắt tiếng, và tắt tiếng phải đếm được, cấm lặng lẽ bỏ qua — chỉ số không có lối ra coi như chưa hoàn thành**.

### 2.12 Ghi đồng thời và lưu giữ (nhiều phiên/nhiều tiến trình cùng kho)

- Mục đơn và chỉ mục do **người tạo** duy trì; **cấm** phiên/tiến trình khác xóa hàng loạt mục đơn, hoặc dùng thao tác dựng lại để ghi đè mục đang được tạo mới.
- Chỉ mục là sản phẩm sinh ra, chỉ tổng hợp từ các mục đơn đã lưu đĩa: hai bên không nhất quán chỉ có thể do phía mục đơn bị mất → xử lý về phía mục đơn, **cấm** tự thêm/xóa dòng chỉ mục để "căn chỉnh".
- Xóa mục đơn phải đồng thời thỏa ngưỡng thành quả và nguyên tắc người tạo; **cấm chủ động xóa** (dọn dẹp/khử trùng/"trông có vẻ lỗi thời" đều không phải lý do).

## 3. Sổ mẫu dương success/ (đối xứng, bù khoảng trống "chỉ học từ mẫu âm")

### 3.1 Vị trí và mẫu

- `{記憶根}/success/success_index.md` (chỉ mục) + `success/<năm>/<tháng>/SUC-XXX.md` (mục đơn, xếp thư mục theo ngày thấy đầu tiên); định dạng dòng chỉ mục cùng nguồn với sổ phản (`năm/tháng/SUC-XXX ｜ từ khóa kích hoạt ｜ tiêu đề`).
- Trường mục đơn: `类型` / `场景` / `做法` / `验证证据` / `Recurrence-Count` (số lần tái sử dụng, người xác nhận) / `Tasks` / `Revisit if` (điều kiện hủy) / `utility`.

````markdown
---
suc: SUC-XXX
year_month: YYYY/MM
type: 方法型
keywords: |-
  触发词1/触发词2/至少一个代码字面词
summary: |-
  一句话说清「什么场景 + 什么做法 + 凭什么有效」
hit_count: 0
last_hit_at: null
low_quality_hit_count: 0
---

# SUC-XXX 一句话标题
- 类型: 方法型（环境型 | 工具型 | 方法型）
- 场景: 当要 ___ 时
- 做法: ①___ ②___（可直接照做的步骤，禁只写原则）
- 验证证据: YYYY-MM-DD <任务名> —— <命令输出 / 断言结果 / 回读结论>
- Recurrence-Count: 1
- Tasks: 1
- Revisit if: <什么条件变化即本条失效>
- utility: 现行
````

- **Khóa thống kê khớp (front-matter, cấm sửa tay giá trị máy ghi)**: `hit_count` (số lần được gọi lại, **tự động tăng khi `hooks/errors_recall_guard.py` đi kèm kỹ năng xác định gọi lại thành lập**) / `last_hit_at` (dấu thời gian gọi lại gần nhất, `null`＝chưa từng được gọi lại) / `low_quality_hit_count` (khớp chất lượng thấp＝tổng **số phiên** tích lũy: trong các phiên đó việc gọi lại mục này **chỉ do từ ngắn thông dụng khớp** — ⚠️ **≠ "khớp xong mà không giải quyết được vấn đề"**, gọi lại là khớp nguyên văn, không có điểm liên quan, nên lấy "nghi ngờ từ thông dụng" làm xấp xỉ; từ tiếng Trung luôn là khớp mạnh, không tính; từ ngắn ASCII 4~5 chữ cái (như `form`/`null`) thì tính; chỉ làm đầu vào cho đánh giá tinh chỉnh thủ công, **không kích hoạt bất kỳ hạ cấp/lưu trữ tự động nào**). Phân công: `hit_count`＝**được gọi lại** (máy ghi), `Recurrence-Count`＝**thực sự tái sử dụng** (người xác nhận), hai cái cấm thay thế nhau.
- **Tiêu chí tiêu thụ kép**: `hit_count` kéo dài bằng 0 ⇒ **từ kích hoạt chết** (liên tục 3 tháng gọi lại 0 lần ⇒ vào đánh giá tinh chỉnh/lưu trữ); `low_quality_hit_count` chỉ làm đầu vào đánh giá tinh chỉnh. Lối thoái lui của sổ dương xem §3.4.
- **Bậc `utility` (L1, đối xứng với phía ERR)**: giá trị `现行`/`待复核`/`已失效`; quy ước định lượng＝① `Revisit if` đã khớp ⇒ `已失效`; ② tỷ lệ khớp chất lượng thấp `low_quality_hit_count/max(hit_count,1) ≥ 0.5` và `hit_count ≥ 10` ⇒ `待复核`; ③ còn lại ⇒ `现行`. Nó giải quyết vấn đề "`Revisit if` là tuyên bố mất hiệu lực tự thuật (lúc viết chưa chắc chuẩn)" — `utility` là trạng thái hiện hành **có thể được `scripts/metrics_report.py` (M9-SUC tiêu chí ④) đọc**. Tồn kho không ghi lại, không bị coi là không tuân thủ; việc kiểm tra phía ghi của mục mới lấy tập khóa sẵn có của entry guard phía dự án làm chuẩn.
- **Hành động phán quyết thường lệ của Agent (thực thi tiêu chí ①)**: khi kết thúc/theo lô, với các mục "rà soát cuối quá hạn/không có rà soát cuối" hoặc `Revisit if` nghi đã kích hoạt, **từng mục** `Read` nguyên văn mục đơn để xét `Revisit if` đã khớp chưa — khớp thì đổi `utility` thành "已失效" ＋ append vào mục đơn đoạn `## 自动处置` (giữ giá trị cũ ＋ lý do ＋ cách hoàn tác; xóa đoạn là khôi phục). Chủ thể phán quyết＝**Agent tự đánh giá** (cấm treo vì "chờ người dùng xác nhận"); **cấm phán hàng loạt máy móc** — `Revisit if` là điều kiện ngôn ngữ tự nhiên, phải đọc nguyên văn từng mục.

### 3.2 Chấp nhận và xác định loại

- **Ba điều kiện chấp nhận (thỏa đủ mới được ghi, cấm ghi nhật ký lặt vặt)**: ① đã xác minh hiệu quả (có đầu ra lệnh/khẳng định/kết quả đọc lại) ② không hiển nhiên ③ tái sử dụng được.
- **Ba giá trị loại loại trừ lẫn nhau (cấm lưng chừng)**:

| Loại | Tín hiệu xác định | Ranh giới dễ nhầm (❌không thuộc loại này) |
|---|---|---|
| 环境型 | Kết luận phụ thuộc **ràng buộc môi trường chạy của máy này/dự án hiện tại** (đổi máy, đổi shell, đổi IDE, đổi đường dẫn là thay đổi) | Đổi môi trường vẫn đúng ⇒ 方法型; thuộc cách dùng của một công cụ nào đó ⇒ 工具型 |
| 工具型 | Kết luận phụ thuộc **hành vi của một công cụ/lệnh/hook cụ thể** (ngữ nghĩa, giới hạn, cách gọi của công cụ đó) | Thay bằng công cụ nào cũng đúng ⇒ 方法型; đổi máy mới thay đổi ⇒ 环境型 |
| 方法型 | Kết luận không liên quan máy lẫn công cụ, là **cách làm/quy trình có thể chuyển giao** | Phụ thuộc đặc tính công cụ ⇒ 工具型 |

### 3.3 Kích hoạt ghi và điểm tiêu thụ (nghĩa vụ đối xứng, cấm chỉ ghi không đọc)

- **Kích hoạt ghi (thỏa một trong các điều kiện là lập mục ngay, cấm dồn đến cuối phiên)**: ① tự kiểm khi kết thúc xuất hiện "thử sai rồi sửa" và cách sửa không hiển nhiên ② chính phương tiện xác minh được chứng thực hiệu quả và tái sử dụng được ③ nắm rõ một ràng buộc môi trường/công cụ. Sau khi lập mục phải **dựng lại chỉ mục trong cùng lô** (chạy lại `scripts/success_index_gen.py`, cấm tự thêm dòng chỉ mục thủ công) — chỉ ghi mục đơn mà không dựng chỉ mục＝đã ghi vào memory nhưng không truy cập được. **Kiểm tra trường cùng lô**: chạy `scripts/success_fields_check.py` (chỉ đọc, mã thoát 0=PASS), thực hiện cùng lô với việc lập mục (phía errors tương ứng là `scripts/err_fields_check.py`, quy ước hai sổ đối xứng).
- **Đối chiếu định tuyến**: dẫm lỗi → `errors/`; cách làm đã xác minh hiệu quả → `success/`; thiết luật/sở thích/môi trường → `project_memory.md`.
- **Điểm tiêu thụ**: ① **gọi lại tự động** — `errors_recall_guard.py` đi kèm kỹ năng đã hỗ trợ **gọi lại hai sổ** (`[ERR-RECALL]` / `[SUC-RECALL]`, ngân sách mỗi sổ 3 mục; một kênh gọi lại duy nhất, cấm lập hook nhắc nhở thứ hai); ② truy xuất chủ động — ở giai đoạn lập kế hoạch/chẩn đoán, truy xuất `success_index.md` theo từ khóa nhiệm vụ, khớp thì chỉ đọc mục đơn.
- **Khớp là rà soát (quy ước sổ dương)**: khi gọi lại/truy xuất khớp và nhiệm vụ lần này **thực sự áp dụng** cách làm đó — thành lập ⇒ tái sử dụng xuyên nhiệm vụ `Recurrence-Count` +1 (người xác nhận); mất hiệu lực / `Revisit if` đã kích hoạt ⇒ đổi ngay `utility` và để lại đoạn xử lý. Thời điểm ghi ưu tiên của `utility`＝lúc gọi dùng.

### 3.4 Lối nâng cấp (quy ước cố ý khác sổ phản, không được áp dụng lẫn)

- Tiêu chí＝`hit_count ≥ 3` và `Tasks ≥ 2` (do **tái sử dụng** thúc đẩy; mã thực `scripts/recurrence_promote.py` nhánh sổ dương, `--success-index` hoặc tự phát hiện `success_index.md`). Sổ phản xét **tái phát** (RC≥3), sổ dương xét **tái sử dụng** (hit≥3), ngưỡng hai sổ **không được áp dụng lẫn nhau** (mã thực `scripts/recurrence_promote.py::SUC_HIT_THRESHOLD`).
- **`Tasks` ở hai sổ cùng tên khác nghĩa**: sổ phản là số (số nhiệm vụ xuyên suốt), sổ dương có thể là **danh sách nhiệm vụ** (`Tasks: Plan/99, Plan/98`) — phân tích đã tích hợp cách sửa `ERR-235` (`scripts/recurrence_promote.py::to_int`: dạng số thì lấy số nguyên, dạng danh sách thì đếm số mục theo dấu phân cách); lấy thẳng số đầu tiên sẽ phân tích ngày thành năm, khiến `tasks≥2` bị **giá trị sai đánh trúng** (xanh giả, ca E2E P2 giữ được).
- **`hit_count` thiếu xử lý như 0** (cấm suy ra tái sử dụng từ việc thiếu); việc ghi khớp do hook gọi lại phía dự án đảm nhận (nếu nó tự ghi), phía kỹ năng bù ghi theo quy ước người xác nhận.
- Nâng cấp do Agent tự đánh giá phán quyết (cùng kỷ luật §2.11 + lối xử lý + điểm hoàn tác); **người dùng xác nhận chỉ bốn loại**: thao tác sản xuất / nới lỏng rào chắn an toàn / thay đổi tài sản cổng kiểm chấm điểm / thao tác phá hủy — cấm suy rộng "Agent tự đánh giá" thành "có thể tự sửa tài sản cổng kiểm".
- **Lối xử lý thoái lui**: khi ứng viên "không tái sử dụng/đã mất hiệu lực" của `scripts/metrics_report.py` M9-SUC được phán **không thoái lui**, phải append vào mục đơn SUC đó `## 退役处置（YYYY-MM-DD）` + `**处置：不退役**（理由：___）` ⇒ chỉ số đọc thấy là bỏ qua (xóa đoạn là khôi phục ứng viên, cùng hợp đồng hoàn tác, tắt tiếng đếm được); phán **thoái lui** ⇒ chuyển ra khỏi thư mục quét (khu lưu trữ sẵn có của dự án) và dựng lại chỉ mục. **Sổ dương cấm viện dẫn hình thức "khu lưu trữ chỉ mục `archive: true`"** (hình thức này sổ dương chưa cài đặt, dành riêng cho sổ phản).

### 3.5 Nghĩa vụ phản bồi chéo sổ (bù khoảng trống ERR→SUC)

- Khi lập mục đơn sổ phản, nếu "cách làm đúng" của nó đã đạt tiêu chí chấp nhận sổ dương (đã xác minh/không hiển nhiên/tái sử dụng được, thỏa cả ba) → **phải** đồng thời lập mục đơn sổ dương và **tham chiếu chéo mã số**; chỉ khi lời giải đúng phụ thuộc ngữ cảnh cụ thể của lỗi đó (đổi tình huống là không thành lập) mới được miễn lập, miễn lập **phải** ghi chú trong mục sổ phản "lời giải không lập thành mục riêng".
- Khi phán **không phản bồi** phải append vào mục đơn ERR đó `## 反哺处置（YYYY-MM-DD）` + `**处置：不反哺**（理由：___）` ⇒ `scripts/metrics_report.py` M10 về sau đọc thấy là bỏ qua (xóa đoạn là khôi phục ứng viên). Cùng một sự kiện có thể đồng thời khớp cả hai sổ.

## 4. Kỷ luật toàn cục

- **Kênh gọi lại duy nhất**: gọi lại hai sổ do một guard đảm nhận, cấm lập hook loại nhắc nhở thứ hai. **Miễn trừ**: cổng chất lượng chặn ở phía Pre (như kiểm tra chất lượng chặn trước khi ghi Plan) nhúng tiêu chí gọi lại thuộc **cổng kiểm** chứ không phải kênh nhắc nhở, không cấu thành kênh gọi lại thứ hai.
- **Kỷ luật thiết kế chỉ số**: bất kỳ chỉ số/cổng kiểm "liệt kê ứng viên" nào mới thêm đều phải tự kèm lối xử lý (tắt tiếng được, hoàn tác được), tắt tiếng phải đếm được; **chỉ số không có lối ra coi như chưa hoàn thành**.
- **Khử nhạy cảm và điều cấm**: cấm ghi mật khẩu / Token / API Key / thông tin xác thực / IP sản xuất / tên miền nội bộ; không xác nhận thì không ghi; cấm dùng lại xuyên dự án (mỗi dự án một sổ riêng).
- **Kỷ luật truy xuất chỉ đọc**: phiên chính dùng `Read` đọc mục đơn; mục mạnh mới thêm dùng `Write`; cấm đọc toàn bộ errors/ hoặc success/.
- **Ranh giới vai trò**: sổ này do Agent duy trì theo phương pháp này; nâng cấp lên nội dung quy tắc dự án, hoặc sửa tài sản cổng kiểm/chấm điểm, đều thuộc "bốn loại người dùng xác nhận" của dự án (thao tác sản xuất / nới lỏng rào chắn an toàn / thay đổi tài sản cổng kiểm chấm điểm / thao tác phá hủy), phía kỹ năng chỉ đưa ra **đề xuất và bằng chứng**.
