# Quản lý bộ nhớ dự án -- Tích lũy bộ nhớ dự án xuyên phiên

## Yêu cầu đầu vào

1. **Loại ghi chép** (bắt buộc): Tổng kết session / Ghi chép quyết định / Tích lũy quy chuẩn / Danh sách vấn đề đã biết / Bàn giao đổi máy / Khôi phục bộ nhớ
2. **Chi tiết nội dung** (bắt buộc): Thông tin cụ thể cần ghi lại
3. **Định danh dự án** (tùy chọn): Tên dự án hoặc mã định danh

## Vị trí lưu trữ tệp bộ nhớ

Việc tích lũy và khôi phục bộ nhớ tuân thủ nguyên tắc "**bộ nhớ dự án đi theo dự án, tùy chọn người dùng đi theo người dùng**": bộ nhớ L3/L2/L1 được lưu trong thư mục `.ai-memory/` dưới thư mục gốc dự án (di chuyển theo dự án, có thể chia sẻ trong nhóm), bộ nhớ cấp người dùng L4 được lưu trong thư mục chính của người dùng (tái sử dụng xuyên dự án). **Nghiêm cấm hardcode bất kỳ đường dẫn tuyệt đối nào**, đảm bảo dùng được xuyên IDE (Trae CN / Trae / Marvis / VSCode và các IDE khác).

### Giao thức dò tìm thư mục gốc đường dẫn

Trước khi ghi hoặc đọc bộ nhớ lần đầu, LLM phải dò tìm hai thư mục gốc theo chuỗi thứ tự ưu tiên sau:

#### `{PROJECT_ROOT}` Thư mục gốc dự án (dùng cho bộ nhớ L3/L2/L1)

| Độ ưu tiên | Nguồn dò tìm | Ngữ cảnh áp dụng | Ví dụ |
| ------ | ----------------------------- | -------------------------------------- | -------------------------------- |
| 1 | Biến môi trường `PROJECT_ROOT` | Người dùng chỉ định tường minh, dùng chung xuyên IDE | `set PROJECT_ROOT=D:\my-project` |
| 2 | Thư mục gốc kho Git | Dự án đã được đưa vào quản lý bằng Git | `git rev-parse --show-toplevel` |
| 3 | Thư mục gốc workspace hiện tại của IDE | Thư mục dự án đang mở trong IDE | Đường dẫn workspace / cwd |
| 4 | Hỏi người dùng và ghi vào `PROJECT_ROOT` | Khi các mục trên đều không khớp, bắt buộc phải hỏi, không được tự ý suy đoán | Ghi vào biến môi trường sau khi người dùng xác nhận |

#### `{USER_PROFILE}` Thư mục chính người dùng (dùng cho bộ nhớ L4)

| Độ ưu tiên | Nguồn dò tìm | Ngữ cảnh áp dụng | Ví dụ |
| ------ | ----------------------- | ------------------------ | ----------------------------------------------- |
| 1 | Biến môi trường `USER_PROFILE` | Người dùng chỉ định tường minh | `set USER_PROFILE=C:\Users\username` |
| 2 | Thư mục chính người dùng của hệ thống | Ngữ cảnh mặc định, tự động nhận diện đa nền tảng | Windows: `%USERPROFILE%` / macOS/Linux: `$HOME` |
| 3 | Hỏi người dùng | Khi các mục trên đều không khớp, bắt buộc phải hỏi | Ghi vào biến môi trường sau khi người dùng xác nhận |

### Đường dẫn tương đối của tệp bộ nhớ

Sau khi dò tìm được thư mục gốc, 4 tầng tệp bộ nhớ được tổ chức theo các đường dẫn sau:

| Tầng | Đường dẫn | Mục đích | Đi theo |
| --------- | ------------------------------------------------------------------------ | ------------------------------- | ---- |
| L4 Cấp người dùng | `{USER_PROFILE}/.ai-memory/user_profile.md` | Tùy chọn người dùng xuyên dự án, tech stack, điều cấm kỵ | Người dùng |
| L3 Cấp dự án | `{PROJECT_ROOT}/.ai-memory/project_memory.md` | Quy tắc dự án, ràng buộc, quy ước, bài học | Dự án |
| L3 Cấp bàn giao | `{PROJECT_ROOT}/.ai-memory/handoff.md` | Bàn giao tác vụ chưa hoàn thành khi đổi máy/đổi IDE | Dự án |
| L2 Cấp phiên | `{PROJECT_ROOT}/.ai-memory/{YYYYMMDD}/session_memory_{session-id}.jsonl` | Tác vụ/TODO/tệp liên quan của một phiên đơn lẻ | Dự án |
| L1 Cấp công việc | `{PROJECT_ROOT}/.ai-memory/{YYYYMMDD}/daily.md` | Nhật ký thao tác từng mục trong ngày (append-only) | Dự án |
| L1 Cấp hội thoại | `{PROJECT_ROOT}/.ai-memory/{YYYYMMDD}/topics.md` | Tóm tắt chủ đề phiên trong ngày | Dự án |

**Phân giải biến đường dẫn**:

- `{PROJECT_ROOT}`: Lấy động theo giao thức dò tìm nêu trên, cấm hardcode
- `{USER_PROFILE}`: Lấy động theo giao thức dò tìm nêu trên, cấm hardcode
- `{YYYYMMDD}`: Ngày hiện tại, khi thư mục chưa tồn tại sẽ do hệ thống bộ nhớ tự động tạo
- `{session-id}`: Định danh phiên, định dạng là `YYYYMMDD-HHmm` (dấu thời gian cục bộ khi phiên này lần đầu đi vào Step 1, chính xác đến phút). **Quy ước tạo/lưu trữ duy nhất lấy theo mục "Quy tắc tạo định danh (id) session_memory" trong `references/execution-safety.md`**: ghi vào dòng `session-id: {YYYYMMDD-HHmm}` ở đầu tệp `daily.md` trong ngày làm nguồn chân lý, phiên mới đọc dòng này trước rồi mới định vị `session_memory_{session-id}.jsonl`.

### Ví dụ cấu trúc thư mục `.ai-memory/`

```
{PROJECT_ROOT}/
├── .ai-memory/                          # 项目记忆根目录（跟随项目）
│   ├── project_memory.md                # L3 项目级：规则、约束、教训
│   ├── handoff.md                       # L3 交接级：未完成任务恢复点
│   ├── 20260705/                        # L2/L1 按日期组织
│   │   ├── topics.md                    # L1 当日会话主题摘要
│   │   ├── daily.md                     # L1 当日逐条操作日志（append-only）
│   │   ├── session_memory_20260813-1430.jsonl # L2 单次会话记录（id=YYYYMMDD-HHmm）
│   │   └── session_memory_20260813-1510.jsonl
│   └── 20260706/
│       └── ...
├── .gitignore                           # 建议 .ai-memory/daily/ 加入忽略
└── ...（项目其他文件）
```

### Chiến lược kiểm soát phiên bản

| Đường dẫn | Có commit lên Git không | Lý do |
| --------------------------------------- | ------------ | ------------------------------------------ |
| `.ai-memory/project_memory.md` | ✅ Commit | Quy tắc và quy ước dự án, chia sẻ trong nhóm, truy vết phiên bản |
| `.ai-memory/handoff.md` | ✅ Commit | Khôi phục tác vụ chưa hoàn thành khi đổi máy tính/đổi IDE |
| `.ai-memory/{YYYYMMDD}/topics.md` | ❌ Bỏ qua | Tóm tắt phiên trong ngày, chứa ngữ cảnh cá nhân, không chia sẻ trong nhóm |
| `.ai-memory/{YYYYMMDD}/daily.md` | ❌ Bỏ qua | Nhật ký thao tác từng mục trong ngày, chứa ngữ cảnh cá nhân, không chia sẻ trong nhóm |
| `.ai-memory/{YYYYMMDD}/session_*.jsonl` | ❌ Bỏ qua | Chi tiết phiên đơn lẻ, chứa ngữ cảnh cá nhân, không chia sẻ trong nhóm |
| `{USER_PROFILE}/.ai-memory/` | Không áp dụng | Thư mục chính của người dùng, không nằm trong kho dự án |

**Khuyến nghị thêm vào `.gitignore`**:

```
.ai-memory/*/
!.ai-memory/project_memory.md
!.ai-memory/handoff.md
```

### Quy tắc thực thi dò tìm

Khi thực thi lần đầu, xuất ra quá trình dò tìm: `[MEMORY-PROBE] PROJECT_ROOT: Độ ưu tiên X→Khớp/Không khớp; USER_PROFILE: Độ ưu tiên X→Khớp/Không khớp`. Sau khi khớp thì lưu cache cho phiên hiện tại. Khi các độ ưu tiên 1-3 đều không khớp, cấm tự ý tạo thư mục, bắt buộc phải hỏi người dùng: `Không tìm thấy thư mục gốc dự án, vui lòng chỉ định đường dẫn PROJECT_ROOT (ví dụ: D:\my-project)`.

### Quy tắc ghi

- Sau khi dò tìm được thư mục gốc, trước khi ghi phải xác nhận thư mục `.ai-memory/` tồn tại; nếu chưa tồn tại thì tạo trước
- Việc ghi bắt buộc phải dùng mã hóa UTF-8 không BOM, cấm sử dụng `Set-Content` / `Out-File` của PowerShell
- L1/L2 mỗi ngày một thư mục, L3 mỗi dự án một tệp, L4 mỗi người dùng một tệp
- Dấu phân cách đường dẫn và ký tự xuống dòng theo hệ thống hiện tại (Windows `\` + `\r\n`, macOS/Linux `/` + `\n`), và giữ nhất quán với các tệp hiện có

### Quy tắc ghi tức thì (Ghi ngay sau khi viết)

`daily.md` áp dụng chế độ **append-only**, sau mỗi lần hoàn thành thao tác thực chất sẽ **nối thêm ngay lập tức**, không cần qua xác nhận của người dùng, không chờ đến khi kết thúc phiên. Điều kiện kích hoạt ghi, định dạng ghi và vị trí chạy xem mục "Ghi ngay sau khi viết" tại Step 0 của SKILL.md.

**Quy tắc triển khai**:

1. Trước mỗi lần nối thêm chỉ đọc 20 dòng cuối của `daily.md` để xác nhận các bản ghi đã có (tránh đọc toàn bộ gây lãng phí ngữ cảnh), sau đó append trực tiếp
2. Ghi bằng mã hóa UTF-8 không BOM, ký tự xuống dòng Windows `\r\n`
3. Nếu `daily.md` chưa tồn tại, tạo tệp mới có tiêu đề đầu `# 工作日志 - [YYYY-MM-DD]` trước rồi mới nối thêm
4. Nhiều chỉnh sửa tệp trong cùng một bản ghi được gộp vào một dòng mục của `daily.md`, không tách dòng
5. Khi nội dung `daily.md` vượt quá 8000 ký tự, Agent cần hiển thị nhắc nhở tinh gọn tại Step 6, đề xuất người dùng chưng cất các bản ghi cũ vào `project_memory.md`

### Quy tắc đọc

- Khi bắt đầu phiên mới, đọc theo chiến lược nạp ba tầng ở mục "Khôi phục bộ nhớ"
- Không được đọc trước toàn bộ bộ nhớ, phải nạp theo nhu cầu dựa trên mức độ liên quan đến tác vụ hiện tại
- Tổng ngân sách token kiểm soát trong phạm vi 1000, khi vượt quá thì ưu tiên loại bỏ bản ghi cũ nhất
- Khi đọc thất bại không làm nghẽn luồng, đi vào nhận diện ý định bình thường

## Quy trình thực thi

### Bước 1: Ghi chép kết thúc phiên (Session Summary)

Khi kết thúc phiên, tạo bản summary có cấu trúc:

```markdown
## Session Summary

**日期**: [YYYY-MM-DD]
**会话目标**: [本次会话原计划完成什么]

### 已完成

- [任务1]: [简要说明] → [相关文件]
- [任务2]: [简要说明] → [相关文件]

### 关键决策

- **决策**: [决策内容]
  - **上下文**: [为什么做这个决策]
  - **影响**: [影响哪些后续工作]

### 遗留问题 / Blockers

- [问题1]: [描述] → [下一步行动]

### 下一步计划

1. [下一步任务]
2. [下一步任务]

### 规范更新

- [新发现的项目规范]
```

> Các mục bắt buộc của mẫu không được thiếu mục nào. Toàn văn Session Summary được ghi vào `{PROJECT_ROOT}/.ai-memory/{YYYYMMDD}/session_memory_{session-id}.jsonl`; đồng thời ghi vào `{PROJECT_ROOT}/.ai-memory/{YYYYMMDD}/topics.md` "Tóm tắt chủ đề 5 trường" (Dự án / Giai đoạn hiện tại / Tác vụ đang hoạt động / Phiên trước / Trạng thái bàn giao, định dạng xem Bước 5 Layer 1) để phiên mới khôi phục nhanh, **không ghi toàn văn**.

### Bước 2: Ghi chép quyết định (Decision Record)

Ghi lại khi có quyết định kỹ thuật quan trọng:

```markdown
## Decision Record: [决策名称]

**日期**: [YYYY-MM-DD]
**问题**: [需要解决什么问题]

### 选项分析

| 选项    | 优势 | 劣势 | 复杂度   |
| ------- | ---- | ---- | -------- |
| [选项A] | ...  | ...  | 低/中/高 |
| [选项B] | ...  | ...  | 低/中/高 |

### 决策

**选择**: [最终选项]
**理由**: [为什么选这个]
**Trade-offs**: [接受了什么代价]

### 影响范围

- [影响的模块/文件]
- [需要同步更新的文档]

### 撤销条件

[什么情况下可以重新考虑这个决策]
```

> Các mục bắt buộc của mẫu không được thiếu mục nào. Vị trí ghi: mục Decision Record trong `{PROJECT_ROOT}/.ai-memory/project_memory.md`

### Bổ sung Bước 2: Quyết định neo tại mã nguồn (chú thích @decision)

Bài viết dài Decision Record mang tải lý do "tại sao", nhưng dựa vào ý thức tự giác ghi của agent nên độ phủ thấp và tách rời khỏi mã nguồn (xem "Quy ước chú thích @decision" của `project-knowledge-graph`). Cơ chế bổ sung: viết chú thích `@decision` ngay **tại vị trí mã nguồn** (như chỗ hack / anti-pattern / cấu trúc phi tiêu chuẩn / phụ thuộc đi vòng), được `build_graph.py` trích xuất thành điểm neo `decisions` của đồ thị; khi tra cứu đồ thị xuyên phiên sẽ thấy ngay "mã trông như thế nào + tại sao viết như vậy", đồng thời tốn 0 token LLM, tự động tích lũy theo mã nguồn, không phụ thuộc vào việc agent có tự ghi hay không.

- **Khi nào viết**: Khi sửa mã gặp quyết định không hiển nhiên (lựa chọn công nghệ / đánh đổi tương thích / hack đi vòng / giữ lại anti-pattern), **tiện tay thêm một dòng `@decision <ID> <lý do>` ngay tại mã nguồn** (nhẹ nhàng, vốn dĩ là để cho người đọc).
- **Cách viết**: `// @decision DEC-1 为何选A：兼容性约束放弃B（详见 Decision Record: 决策名）` (tức `// @decision DEC-1 Tại sao chọn A: từ bỏ B do ràng buộc tương thích (xem chi tiết tại Decision Record: Tên quyết định)`); ID trùng tên hoặc tương ứng với Decision Record.
- **Bổ trợ cho Decision Record**: `@decision` là điểm neo tại mã nguồn (nhẹ, đi theo mã nguồn, tự động trích xuất); Decision Record là bài viết dài (nặng, gồm phân tích phương án/điều kiện thu hồi/phạm vi ảnh hưởng). Chú thích dẫn tên Decision Record, mục "Tệp ảnh hưởng" của Decision Record tham chiếu ngược lại `@decision DEC-1`, tham chiếu chéo nhưng không trùng lặp.
- **Không thay thế**: `@decision` chỉ ghi tóm tắt điểm neo, bài viết dài và điều kiện thu hồi của quyết định phức tạp **vẫn bắt buộc** phải ghi vào Decision Record, không được chỉ viết chú thích.

### Bước 3: Tích lũy quy chuẩn (Convention Capture)

Ghi lại khi phát hiện quy chuẩn đặc thù của dự án:

```markdown
## Project Convention: [规范名称]

**类型**: [编码规范/命名规范/架构约束/工具配置]
**适用范围**: [哪些模块/文件适用]

### 规范内容

[具体规则]

### 示例

**正确**:
`[代码示例]`

**错误**:
`[代码示例]`

### 发现来源

[哪次会话/哪个任务中发现]
```

> Các mục bắt buộc của mẫu không được thiếu mục nào.

### Bước 3.5: Duy trì bảng thuật ngữ (Glossary)

Khi trong hội thoại xuất hiện hiện tượng trôi dạt thuật ngữ miền (cùng một khái niệm được gọi bằng nhiều tên khác nhau, hoặc các khái niệm khác nhau bị gộp dưới cùng một tên), hãy ghi vào bảng thuật ngữ cấp dự án.

**Điều kiện kích hoạt**:

- Cùng một khái niệm trong phiên này bị gọi bằng ≥ 2 tên gọi khác nhau
- Thuật ngữ xuất hiện trong mã nguồn không nhất quán với thuật ngữ trong tài liệu yêu cầu
- Khi gọi xuyên module đã sử dụng cách đặt tên khác nhau cho cùng một khái niệm
- Người dùng đã đính chính cách hiểu của Agent đối với một thuật ngữ nào đó

**Định dạng ghi chép**:

```markdown
## Glossary Entry: [术语名称]

**规范名称**: [唯一推荐名称]
**别名/变体**: [同义但不推荐的名称列表]
**定义**: [一句话定义]
**适用范围**: [哪些模块/文件使用此术语]
**禁止使用**: [明确不应使用的名称]
**来源**: [需求文档/用户口头约定/行业标准]
```

**Vị trí ghi**: Nối thêm vào mục Glossary của `{PROJECT_ROOT}/.ai-memory/project_memory.md` (tạo mục này khi ghi lần đầu).

**Quy tắc sử dụng**:

- Trong quá trình sinh mã và thảo luận sau này, Agent bắt buộc phải sử dụng tên chuẩn trong bảng thuật ngữ
- Khi phát hiện bảng thuật ngữ không nhất quán với cách dùng hiện tại, lấy bảng thuật ngữ làm chuẩn và nhắc nhở người dùng
- Khi phiên mới nạp project_memory.md ở Step 1.1, mục Glossary được nạp cùng với các Section Headers

**Đơn nguồn bảng thuật ngữ và quy chuẩn hóa bí danh (L1)**:

- **Định vị đơn nguồn**: Bảng thuật ngữ là nguồn định nghĩa duy nhất cho các thuật ngữ do dự án tự đặt; **hiệu lực ràng buộc** của thuật ngữ đến từ quy tắc con/quy chuẩn mang nó, bảng thuật ngữ chỉ cung cấp định nghĩa và quy chuẩn hóa bí danh; khi cách diễn đạt xung đột, lấy tệp mang ràng buộc làm chuẩn.
- **Cấm một khái niệm nhiều tên gọi**: Khi phát hiện tên khác nhau (ví dụ "hợp đồng ghép cặp" và "hợp đồng đối xứng"), phải đăng ký vào bảng thuật ngữ và chọn một làm tên chuẩn, phần nội dung chính thống nhất dùng tên chuẩn; khi ý nghĩa thay đổi thì **thêm dòng mới** (append-only), cấm ghi đè dòng lịch sử, dòng cũ đánh dấu `Đã ngừng dùng → xem <Tên chuẩn>`.
- **Định nghĩa phải có thể kiểm chứng bác bỏ**: Chỉ viết "phải/cấm + hành vi hoặc ranh giới", cấm kể lể và thuật lại diễn biến sự cố.
- **Kỷ luật đăng ký**: Thuật ngữ mới trước khi lần đầu đi vào văn bản thường trực (tệp quy tắc/nội dung quy chuẩn) phải được đăng ký trước; mã số dùng một lần trong phiên không đăng ký (ý nghĩa lấy theo plan/tài liệu kiểm toán của kỳ hiện tại).
- **Phân công với sổ lỗi**: Bảng thuật ngữ là nơi chứa định nghĩa thuật ngữ quy trình làm việc, cấm ghi kinh nghiệm vấp lỗi/tùy chọn người dùng/sự thật môi trường vào đây (vấp lỗi → `{Gốc bộ nhớ}/errors/`, quy tắc thép/tùy chọn/môi trường → `project_memory.md`, chi tiết → nhật ký ngày).

### Bước 3.6: Danh sách vấn đề đã biết (Known Issues)

Khi phát hiện mẫu Bug mới, bẫy tương thích, rủi ro phụ thuộc bên thứ ba, ghi vào mục "Lessons Learned" trong `{PROJECT_ROOT}/.ai-memory/project_memory.md`:

```markdown
## Known Issue: [问题名称]

**发现日期**: [YYYY-MM-DD]
**问题类型**: [Bug模式 / 兼容性陷阱 / 依赖风险 / 性能反模式 / 安全漏洞]
**严重度**: [致命 / 严重 / 一般 / 提示]

### 现象

[具体表现，含错误信息或日志片段]

### 根因

[根本原因分析]

### 规避方案

[具体的代码层面规避措施]

### 相关文件

- [文件路径:行号]

### 状态

[未修复 / 已修复 / 已规避 / 待验证]
```

> Các mục bắt buộc của mẫu không được thiếu mục nào.

### Bước 3.7: Phân tầng tài sản tri thức (Có thể chia sẻ / Nội bộ / Nhạy cảm)

Nội dung bộ nhớ được phân tầng theo **phạm vi hiển thị**, tránh rò rỉ thông tin nội bộ hoặc để tri thức có thể tái sử dụng bị chôn vùi:

| Tầng | Nội dung | Nơi lưu trữ | Phán định |
| - | - | - | - |
| Có thể chia sẻ | Quy chuẩn, quy ước, bẫy phổ biến, quyết định kiến trúc (không chứa định danh nội bộ) | Bộ nhớ dự án, có thể commit cùng kho mã | Phát hành ra ngoài không có rủi ro |
| Nội bộ | Chi tiết quy tắc nghiệp vụ, tô-pô hệ thống, người phụ trách module | Bộ nhớ dự án (**không đưa vào kho công khai**) | Chứa thông tin cấu trúc nội bộ |
| Nhạy cảm | Thông tin xác thực, khóa bí mật, IP production, tài khoản, thông tin cá nhân | **Cấm ghi vào bộ nhớ dự án** (chỉ ghi "lưu ở đâu, lấy như thế nào") | Chạm phải là từ chối ghi |

- Trước khi ghi, tự hỏi mỗi mục nội dung một câu: "Mục này đưa vào kho công khai có rủi ro không?" Nếu có → hạ tầng hoặc viết lại.
- Khi tái sử dụng xuyên dự án (đổi máy / đổi nhóm) chỉ mang theo **tầng có thể chia sẻ**; tầng nội bộ đi theo dự án, tầng nhạy cảm không di chuyển.
- Nhất quán với điều cấm kỵ của `error-ledger.md`: sổ lỗi cũng cấm ghi thông tin thuộc nhóm thông tin xác thực.

### Bước 3.8: Tích lũy tổng kết 4 loại và khép kín hạng mục hành động (Chốt tại Step 6)

Giai đoạn ghi bộ nhớ kết thúc tích lũy theo 4 loại, mỗi loại nối thêm một tiểu mục độc lập (ánh xạ với các bước trước của tệp này: Session Summary → Bước 1, Decision Record → Bước 2, Convention Capture → Bước 3, Vấn đề đã biết → Bước 3.6; **tiêu chuẩn phán định của 4 loại lấy mục này làm điểm chốt**):

1. **Session Summary**: Tác vụ này đã làm gì/sửa gì/kiểm chứng gì (gọn trong một màn hình)
2. **Decision Record**: Quyết định then chốt + lý do + phương án dự phòng (lựa chọn công nghệ/đánh đổi giải pháp)
3. **Convention Capture**: Quy ước dự án/tùy chọn người dùng được phát hiện hoặc xác nhận trong tác vụ này
4. **Vấn đề đã biết**: Bug tồn đọng/giới hạn đã biết/hạng mục chưa kiểm chứng (gồm nguyên nhân và bước tiếp theo)
   - **Khép kín hạng mục hành động (bắt buộc cấp P1)**: Điều kiện kích hoạt = ảnh hưởng production (trắng màn hình/sai dữ liệu/gián đoạn nghiệp vụ), làm lại, rollback, hoặc tắc nghẽn ảnh hưởng đến tác vụ tiếp theo → phải bổ sung bảng con hạng mục hành động `| # | Hạng mục hành động | Người phụ trách | Hạn chót | Trạng thái | Tiêu chuẩn đóng |` (giá trị người phụ trách: Người dùng / Agent chính). **Còn tồn tại hạng mục hành động chưa đóng → tác vụ đó không được đánh dấu "Đã hoàn thành"**, và phải liệt kê tường minh trong mục "Việc cần làm" của báo cáo kết thúc. Không phải cấp P1 thì chỉ ghi "Vấn đề đã biết", không lập bảng hạng mục hành động.
   - **Tiêu chuẩn bằng chứng tích lũy**: Mỗi kết luận trong 4 tiểu mục phải trỏ tới được đối tượng có thể truy xuất lại trong tác vụ này (số dòng bằng chứng thực đo / đầu ra lệnh / tệp:số dòng / ID mục bộ nhớ) ⇒ **không trỏ tới được tức là tích lũy rỗng, phải bổ sung bằng chứng hoặc xóa mục đó**; có đủ tiêu đề không đồng nghĩa nội dung hợp lệ, không được lấy số lượng tiểu mục để lấp chỗ trống.

**Đo lường kết quả (G1, kết thúc tác vụ dài/theo lô)**: Tác vụ dài (≥10 tệp/≥3 Wave) và khi kết thúc lô chạy tổng hợp chỉ số — skill tích hợp sẵn `scripts/metrics_report.py` (M1 Tỷ lệ hội tụ kế hoạch / M2 Tỷ lệ tái phát ERR / M3 Tỷ lệ đầy đủ trường ERR / M4 Tỷ lệ bao phủ tiêu thụ SUC / M5 Tỷ lệ đầy đủ trường SUC / M6 Tỷ trọng nhóm dự phòng / M7 Tỷ trọng nhóm lớn nhất / M9 Có thể di chuyển lưu trữ / M9-SUC Ứng viên giải nghệ / M10 Phản hồi chéo giữa các sổ / R1 Ứng viên thăng cấp, chỉ đọc, mã thoát 0; nếu không có script chỉ số thì tổng hợp thủ công theo tổng kết 4 loại). Bốn hạng mục tối thiểu bắt buộc đối soát — M1 Tỷ lệ hội tụ kế hoạch (plan đã hoàn thành / plan có thể phân tích trạng thái), M2 Tỷ lệ tái phát ERR (tỷ trọng `Recurrence-Count>=2`), M3 Tỷ lệ đầy đủ trường ERR (tỷ trọng đủ cả ba trường `类型`+`Recurrence-Count`+`Tasks`), R1 Đánh giá lưu trữ (kiểm tra ngưỡng quy tắc). **Kỷ luật định nghĩa số liệu**: Mỗi chỉ số bắt buộc phải báo cáo đồng thời mẫu số và số lượng mẫu; nếu định nghĩa không đo được (mẫu số = 0) tuyệt đối không xuất tỷ lệ. **Ràng buộc mục đích sử dụng**: Chỉ số chỉ dùng để định vị điểm nghẽn, cấm dùng cho đánh giá hiệu suất cá nhân; các chỉ số dạng ứng viên (R1/M9-SUC/M10) chỉ sinh ứng viên, quyền phán quyết thuộc về Agent tự đánh giá + đầu ra xử lý (tiêu chuẩn xem `error-ledger.md` §2.11/§3.4).

### Bước 4: Bàn giao đổi máy/đổi IDE (Handoff Protocol)

Khi tác vụ chưa hoàn thành và người dùng chuẩn bị đóng IDE, chuyển máy tính, chuyển IDE hoặc tạm dừng thời gian dài, bắt buộc phải tạo điểm bàn giao có thể di chuyển. Điểm bàn giao được ghi vào `{PROJECT_ROOT}/.ai-memory/handoff.md`, và nhắc người dùng commit hoặc đồng bộ cùng mã nguồn. `handoff.md` chỉ ghi ngữ cảnh tối thiểu cần thiết để khôi phục công việc, không ghi tài khoản, khóa bí mật, chi tiết trò chuyện cá nhân hoặc đường dẫn cache tạm thời của IDE.

```markdown
## Handoff Checkpoint

**更新时间**: [YYYY-MM-DD HH:mm]
**当前目标**: [用户原始需求的核心交付物]
**当前阶段**: [需求/设计/实现/验证/交付]
**完成度**: [按已验证主线数计算的百分比]

### 已完成

- [已完成项]: [验证证据] -> [相关文件]

### 未完成

- [未完成项]: [下一步动作] -> [相关文件]

### 关键决策

- [决策]: [理由 / 影响范围 / 撤销条件]

### 恢复入口

- **首读文件**: [恢复时优先读取的文件]
- **关键命令**: [lint/test/build/启动命令]
- **验证路径**: [继续前必须跑的验证]

### 阻塞项

- [阻塞原因]: 需 [角色] 提供 [具体输入]
```

**Phiên bản tinh gọn 4 trường (ranh giới Wave / ghi ra đĩa mỗi 5 tác vụ nguyên tử; Hạng mục đã hoàn thành/Tệp liên quan/Hạng mục chưa hoàn thành/Hạng mục tắc nghẽn, lược bỏ căn chỉnh mục tiêu; nối thêm vào khối Checkpoint của tệp trạng thái tác vụ)**:

```markdown
## 交接

- **已完成项**（带验证证据）：
- **相关文件**（精确路径 + 行号）：
- **未完成项**（下一步 + 入口）：
- **阻塞项**（决策点）：
```

- 4 trường là **tập con tinh gọn** của 9 trường phía trên: tiếp tục làm tần suất cao cấp Wave thì dùng nó (tiết kiệm độ dài, nối thêm theo checkpoint), còn bàn giao đầy đủ khi đổi máy / đổi IDE / xuyên phiên thì dùng 9 trường; cả hai tương thích và không ghi đè lẫn nhau, có thể nối thêm vào cùng một khối Checkpoint.
- Bổ trợ với ảnh chụp nén ngữ cảnh: ảnh chụp nén quản lý "tính tức thời khi nén" (tệp hiện tại / điểm kẹt), còn 4 trường bàn giao quản lý "tiếp tục làm cấp Wave".

**Điều kiện kích hoạt ghi**:

- Người dùng nói rõ "tạm dừng/lần sau làm tiếp/đổi máy tính/đóng IDE/lát nữa làm tiếp"
- Lượt này tồn tại tác vụ tuyến chính chưa hoàn thành, và đã phát sinh chỉnh sửa tệp hoặc quyết định then chốt
- Tác vụ phụ thuộc vào trạng thái môi trường cục bộ, lệnh chạy, kết quả kiểm chứng hoặc xác nhận thủ công
- Khi phát triển cộng tác đa IDE, bất kỳ thay đổi ngữ cảnh nào ảnh hưởng đến người thực thi tiếp theo

**Quy tắc đồng bộ**:

1. Trước khi ghi `handoff.md`, đọc nội dung hiện có trước, giữ lại các hạng mục chưa hoàn thành còn hiệu lực, xóa các hạng mục đã được kiểm chứng hoàn thành.
2. `handoff.md` bắt buộc phải được đưa vào Git hoặc kho lưu trữ chia sẻ để đồng bộ cùng `.ai-memory/project_memory.md`.
3. Khi khôi phục trên máy tính mới, thực thi `[MEMORY-PROBE]` trước, sau đó đọc `handoff.md`, `project_memory.md` và các tệp liên quan đến tác vụ hiện tại.
4. Sau khi khôi phục, nếu phát hiện trạng thái mã nguồn không nhất quán với `handoff.md`, lấy tệp thực tế trong workspace và kết quả kiểm thử làm chuẩn, đồng thời cập nhật điểm bàn giao.
5. Sau khi tác vụ hoàn thành, xóa sạch hoặc viết lại `handoff.md` thành "Không có hạng mục bàn giao chưa hoàn thành", tránh tác vụ cũ làm nhiễm bẩn phiên mới.

> Các mục bắt buộc của mẫu không được thiếu mục nào. Vị trí ghi: `{PROJECT_ROOT}/.ai-memory/handoff.md`, và không chứa giá trị nhạy cảm.
### Bước 5: Khôi phục ký ức phiên mới (Progressive Disclosure)

Khi bắt đầu phiên mới, nạp ký ức theo ba tầng:

**Layer 1: Metadata (~50 tokens)**

```
项目: [名称]
当前阶段: [阶段]
活跃任务: [任务名]
上次会话: [日期]
交接状态: [无 / 存在 handoff.md 未完成项]
```

**Layer 2: Body (~200 tokens)**

```
## 上次Session Summary
[最近一次的summary核心内容]

## Handoff Checkpoint
[handoff.md 中与当前任务相关的未完成项]

## 活跃决策
- [与当前任务相关的决策]
```

**Layer 3: References (nạp theo nhu cầu, ~500 tokens each)**

```
## 相关决策记录
[与当前任务相关的完整决策记录]

## 相关规范
[与当前任务相关的项目规范]
```

**Chiến lược nạp**:

1. Luôn nạp Layer 1
2. Nếu tồn tại `handoff.md` và có hạng mục chưa hoàn thành, ưu tiên nạp Handoff Checkpoint liên quan đến tác vụ hiện tại
3. Nếu tác vụ hiện tại tiếp nối từ phiên trước, nạp Layer 2
4. Nếu liên quan đến quyết định lịch sử hoặc quy chuẩn, nạp Layer 3 theo nhu cầu
5. Kiểm soát tổng ngân sách token trong phạm vi 1000 để tránh context rot

> Khi tệp nguồn ký ức không tồn tại, không chặn luồng xử lý, tiếp tục bước nhận diện ý định như bình thường.

## Nguyên tắc quản trị ký ức

Ký ức được tổ chức theo bốn tầng L1 (cấp hội thoại) / L2 (cấp phiên) / L3 (cấp dự án) / L4 (cấp người dùng) (tương ứng với các đường dẫn trong bảng trên). Thông tin chưa kiểm chứng chỉ giữ ở L1, không được lắng đọng thành L3; đường dẫn tạm thời chỉ ảnh hưởng đến lượt hiện tại không được ghi vào L4; khi sở thích người dùng ở L4 xung đột với ràng buộc dự án ở L3, ưu tiên tuân thủ ràng buộc dự án cụ thể hơn và có mức rủi ro cao hơn.

Ký ức mặc định được áp dụng âm thầm — sở thích dài hạn của người dùng, đường dẫn cố định của dự án, ràng buộc kỹ thuật đã kiểm chứng, bước tiếp theo đã xác nhận ở lượt trước có thể sử dụng âm thầm; khi ký ức xung đột với yêu cầu hiện tại, có khả năng đã lỗi thời, hoặc ảnh hưởng đến phạm vi sửa đổi tệp hay phán đoán bàn giao thì phải nêu rõ tường minh.

Thông tin nhạy cảm (sức khỏe/tài chính/danh tính/thông tin xác thực/khóa bí mật) không được trích dẫn trong ngữ cảnh không liên quan, không được ghi vào quy chuẩn thông thường. Ngoại lệ trong kịch bản phát triển: có thể ghi "vị trí và cách truy cập", không ghi "giá trị".

Khi ký ức phình to/xung đột/thiếu minh bạch, hội tụ theo thời gian, độ mạnh bằng chứng và mức độ rủi ro, quy tắc cũ gắn nhãn hết hạn. Các chế độ lỗi căn chỉnh theo mục 「Biên ngoại lệ luồng hội thoại」 trong tệp SKILL.md chính.

## Kỷ luật ghi ký ức

**Bảng điều kiện kích hoạt (khi nào bắt buộc phải ghi)**:

| Kích hoạt | Hành động |
| --- | --- |
| Hoàn thành công việc thực chất (dựng trang web/sửa bug/báo cáo/tái cấu trúc/lựa chọn công nghệ) | Ghi nhật ký daily |
| Người dùng thông báo quy ước/sở thích/nguyên tắc bất di bất dịch | Ghi vào mục sở thích người dùng/nguyên tắc bất di bất dịch trong `project_memory.md` |
| Bẫy mới/lỗi lặp lại | Ghi `{记忆根}/errors/<年>/<月>/ERR-XXX.md` (gồm front-matter) + chạy lại trình tạo chỉ mục (xem `error-ledger.md`) |
| Phiên bị nén/chuyển giai đoạn tác vụ dài | Duy trì mục `## Điểm gián đoạn` trong plan |
| Khi hoàn thành tác vụ sửa/xử lý mục "chưa quyết định/chờ phán quyết" trong project_memory.md | **Đối soát và cập nhật** mục tương ứng (đánh dấu đã xử lý + vị trí lưu kết quả), tránh phiên mới nạp kết luận lỗi thời |
| Tra cứu thông tin thuần túy/xã giao/trạng thái trung gian tạm thời | Không ghi |

- **Thu thập phân cấp sự kiện (P1–P4)**: Lọc theo mức độ ưu tiên trước khi ghi — P1 (tác vụ đang thực hiện/quyết định chưa chốt/nguyên nhân gốc rễ lỗi) bắt buộc ghi; P2 (tóm tắt thay đổi đã hoàn thành) cân nhắc ghi; P3 (trạng thái trung gian/xã giao) không ghi; P4 (dữ liệu tạm thời có thể tính lại bất cứ lúc nào) cấm ghi.
- **Chưng cất cuốn chiếu nhật ký (chống phình to)**: Khi nhật ký sang tháng mới và nội dung đã ổn định, phải chưng cất vào `project_memory.md` (gộp và khử trùng lặp theo chủ đề, mỗi mục ≤ 3 dòng) rồi xóa nhật ký cũ; việc chưng cất phải hoàn tất trước khi lưu trữ cơ học (nếu dự án có hook lưu trữ thì tự động lưu trữ, chỉ di chuyển không xóa).
- **Khử nhạy cảm thông tin trước khi lưu bền vững**: token/secret/mật khẩu và các thông tin tương tự phải được che thành `[REDACTED]`; nhất quán với lằn ranh đỏ bảo mật, cấm lưu dạng văn bản thuần trong ký ức bền vững.
- **Phân tầng quyền hạn ký ức**: ① Kỷ luật/quy ước phối hợp và nguyên tắc bất di bất dịch của dự án → `project_memory.md` (chỉ giới hạn ở những mục **đã được người dùng xác nhận**); ② "Sở thích/thói quen" do AI suy diễn từ một hội thoại đơn lẻ thuộc dạng suy đoán → **cấm ghi trực tiếp**, tạm lưu trong nhật ký và đánh dấu "Chờ xác nhận: ___", chỉ được nâng cấp sau khi người dùng xác nhận; ③ **Cấm đưa kết luận chưa kiểm chứng vào ký ức dài hạn**: các suy luận thuộc diện `chưa kiểm chứng` hoặc kết luận chờ rà soát lại chỉ được lưu ở nhật ký/plan và phải gắn nhãn `unverified`; ④ Thứ tự ưu tiên: append-only > ghi đè; trường có cấu trúc > văn xuôi tự do; ký ức có bằng chứng > ký ức tự nhận.
- **Quy thuộc điểm lưu duy nhất (cấm ghi một sự thật ở hai nơi)**: Kỷ luật phối hợp/nguyên tắc bất di bất dịch của dự án → `project_memory.md`; cách làm đã kiểm chứng → `{记忆根}/success/`; bẫy mới → `{记忆根}/errors/`; quá trình · bằng chứng · việc cần làm → nhật ký. **Cấm** ghi kết luận đầu ra của tác vụ vào `project_memory.md` (nhóm suy đoán phải qua xác nhận của người dùng trước). **Cấm ghi đường dẫn vùng script tạm thời (định vị theo quy ước dự án, có thể bị dọn dẹp) làm căn cứ dài hạn vào ký ức** — script/đường cơ sở dài hạn chỉ nằm trong vùng script/cổng kiểm soát của dự án (định vị theo quy ước dự án, lưu giữ cùng dự án).
- **Điểm lưu vật lý của ký ức (L0)**: Ký ức dự án nhất loạt đặt tại thư mục gốc ký ức **bên trong workspace** (mặc định `{PROJECT_ROOT}/.ai-memory/`; khi dự án đã thiết lập `AI_MEMORY_DIR` hoặc có sẵn thư mục ký ức thì lấy thư mục đó làm nguồn thẩm quyền duy nhất); **cấm ghi vào bất kỳ đường dẫn nào ngoài workspace — phán định theo "bề mặt ghi", không phụ thuộc vào công cụ sử dụng** (bao gồm cả thư mục ký ức cấp hệ thống của IDE); khối ký ức phía IDE do nền tảng chèn vào **chỉ đóng vai trò manh mối "có thể có việc này", cấm đọc/ghi trực tiếp theo đường dẫn của nó**, mà phải quay về thư mục gốc ký ức trong workspace để định vị rồi mới đọc; khi nội dung hai bên xung đột thì lấy workspace làm chuẩn.
- **Mục được bảo vệ (cấm nén/cấm di dời ra ngoài)**: Các mục được gắn nhãn "Cấm nén rút gọn" trong `project_memory.md` (hoặc chỉ mục ký ức dự án) không được cắt bớt, viết tắt hay thu gọn, và **bắt buộc phải giữ ở đầu tệp** (nền tảng chèn vào sẽ cắt cụt ở phần cuối, phần đầu chắc chắn được giữ lại).
- **Tiêu chí chỉnh sửa ký ức (L1)**: Chỉ chỉnh sửa khi lượt trao đổi **làm thay đổi nội dung mà tệp cần truyền đạt** (đính chính/thay thế/thêm dòng thực sự mới); cấm viết lại chỉ vì câu chữ, bố cục, giọng văn hay tính đầy đủ; trường mô tả chỉ sửa khi "sai hoặc gây hiểu nhầm" ("chưa đầy đủ" không cấu thành ngưỡng để sửa).
- **Tiêu chí xóa ký ức (L1)**: Xóa = **xóa nguyên dòng, cấm viết lại theo kiểu làm mềm**; khi xóa một sự thật phải **xóa kèm theo các dòng chỉ được suy diễn từ sự thật đó**; **cấm chủ động xóa** (dọn dẹp/khử trùng lặp/"trông có vẻ lỗi thời" đều không cấu thành lý do, chỉ thực hiện khi người dùng yêu cầu rõ ràng).
- **Tiêu chí áp dụng ký ức (L1)**: Ký ức được trích dẫn phải có khả năng **làm thay đổi thực chất câu trả lời**; cấm nhắc đến chỉ để phô bày ký ức, cấm bình luận siêu dữ liệu (kiểu quy nguồn "theo ký ức/tôi nhớ là"), hãy trả lời thẳng.
- **Tồn tại sẵn tức là đã ghi (L1)**: Sự thật được nhắc lại/diễn đạt lại/đã hàm chứa trong nội dung hiện có **không phải chất liệu mới**; chất liệu mới = sự thật còn thiếu/đính chính/thay thế.
- **Định mức cấp độ khẳng định (L1)**: Đề cập một lần chỉ được lưu trữ theo mức "từng nhắc một lần", cấm nâng cấp khái quát hóa ("từng làm X" ≠ "ưa thích loại X").
- **Kiểm thử tầm nhìn thời gian (L1)**: Tiêu chí lưu trữ = "một tháng sau, trong một chủ đề khác vẫn còn đúng và đáng đọc chứ"; câu chữ chọn cách diễn đạt bền vững theo thời gian.

### Quy tắc cắt ngưỡng khi đọc

Được gọi từ Step 0 / Step 1.1 khi khôi phục phiên mới, nhằm kiểm soát lượng nạp mỗi lần và tránh tràn ngữ cảnh:

| Tệp | Ngưỡng | Hành động đọc |
| ------------------- | ----------- | ------------------------------------------------- |
| `daily.md` | ≤ 8000 ký tự | Đọc toàn bộ |
| `daily.md` | > 8000 ký tự | Đọc 120 dòng cuối (thao tác mới nhất) và hiển thị nhắc nhở tinh gọn |
| `project_memory.md` | ≤ 8000 ký tự | Đọc toàn bộ |
| `project_memory.md` | > 8000 ký tự | Đọc cấu trúc mục lục + mục Decision Record trước, phần còn lại nạp theo nhu cầu |

Thứ tự ưu tiên cắt ngưỡng của chiến lược ba tầng ở Step 1.1: khi tổng token > 1000, ưu tiên loại bỏ Layer 3 (references), giữ lại Layer 1 (topics) và Layer 2 (session_memory) + điểm kiểm tra handoff.

### Giao thức bảo trì ký ức

#### Chu kỳ chưng cất 30 ngày

Mọi thư mục nhật ký `{YYYYMMDD}/` quá 30 ngày phải được chưng cất nội dung `daily.md` vào `project_memory.md` trong cửa sổ bảo trì tiếp theo:

1. **Thời điểm chưng cất**: Kiểm tra khi tổng kết ở Step 6; nếu tồn tại thư mục nhật ký > 30 ngày chưa xử lý thì kích hoạt chưng cất
2. **Quy tắc chưng cất**:
   - Trích xuất các quyết định then chốt trong `daily.md` → ghi vào mục Decision Record của `project_memory.md`
   - Trích xuất mẫu Bug/cạm bẫy mới phát hiện → ghi vào mục Known Issues của `project_memory.md`
   - Trích xuất quy ước/sở thích của dự án → ghi vào mục Project Convention của `project_memory.md`
   - Dòng nhật ký thao tác thuần túy không chưng cất, loại bỏ trực tiếp
3. **Quy tắc dọn dẹp**: Sau khi chưng cất xong, xóa thư mục `{YYYYMMDD}/` đó cùng các tệp `daily.md`, `topics.md` và toàn bộ `session_*.jsonl` bên trong
4. **Chống xung đột**: Nếu bản ghi trong `daily.md` xung đột với mục hiện có trong `project_memory.md`, nối thêm mục đính chính và ghi chú ngày nguồn, không ghi đè bản ghi gốc

#### Ngưỡng tinh gọn daily.md

| Ngưỡng | Hành động |
| ------------ | -------------------------------------------------------------- |
| ≤ 8000 ký tự | Nối thêm bình thường, không cần xử lý |
| > 8000 ký tự | Ở Step 6 hiển thị nhắc nhở tinh gọn, hỏi người dùng có chưng cất các bản ghi cũ trong ngày hay không |
| > 12000 ký tự | Tinh gọn bắt buộc: giữ lại 30 bản ghi gần nhất, phần còn lại chưng cất vào `project_memory.md` |

#### Vòng đời tạo tác công việc (Plan / Sổ lỗi / Đồ thị / Sản phẩm sinh ra)

Tạo tác và ký ức đều thuộc nhóm "trạng thái workspace có thể phình to vô hạn", được quản trị theo cùng thời điểm kiểm tra định kỳ (tổng kết Step 6):

| Tạo tác | Vị trí mặc định | Ngưỡng lưu trữ / dọn dẹp | Hành động |
| --- | --- | --- | --- |
| Kế hoạch `*_plan.md` | `Plan/` | Trạng thái "Đã hoàn thành" và > 30 ngày, hoặc trong thư mục có ≥ 50 tệp | Chuyển vào `Plan/archive/{年}/`; giữ lại `## Trạng thái` và dòng bằng chứng kiểm chứng |
| Kiểm toán `_audit_logic.md` | `Plan/` | Tất cả mục đã được xử lý (chuyển thành plan hoặc đánh dấu "Không sửa") | Lưu trữ cùng cơ chế với kế hoạch |
| Sổ lỗi `ERR-*.md` | `.ai-memory/errors/` | Một mục ≥ 30 / chỉ mục > 50 dòng → rà soát lưu trữ; kiểm tra lần cuối > 12 tháng và `Recurrence-Count=1` → chuyển sang `errors_archive/` | Xem `error-ledger.md` |
| Đồ thị tri thức | `.ai-memory/knowledge-graph/` | Hash mã nguồn thay đổi → dựng lại gia tăng; > 7 ngày chưa cập nhật → dựng lại toàn bộ | Sau khi dựng lại, kiểm tra đủ bộ ba `graph/meta/symbols` |
| Sản phẩm sinh ra (`hooks.installed.json` / `*.pyc` / đầu ra build) | Cùng thư mục với mã nguồn | **Bất kỳ lúc nào** | Cấm đưa vào kho mã nguồn và gói phát hành; khai báo `.gitignore` + quét dọn trước khi bàn giao |
| Bàn giao `handoff.md` | `.ai-memory/` | Wave / lô đã hoàn thành và được làm tiếp | Gộp vào `daily.md` trong ngày rồi xóa trống các mục (giữ lại tệp) |
| Thư mục nhật ký `{YYYYMMDD}/` | `.ai-memory/` | > 30 ngày | Chưng cất vào `project_memory.md` rồi xóa thư mục |

**Nguyên tắc bất di bất dịch**:

1. **Tách biệt sản phẩm sinh ra khỏi mã nguồn** — sản phẩm đặt trong vùng loại trừ `.gitignore` và được quét trước khi bàn giao; "có mặt trong thư mục" không đồng nghĩa với "có thể bàn giao".
2. **Lưu trữ chỉ di chuyển, không xóa** — lưu trữ chỉ thay đổi vị trí chứ không xóa nội dung (nhất quán với `errors_archive/` của `error-ledger.md`).
3. **Ngưỡng có thể ghi đè** — dự án có thể khai báo ngưỡng riêng trong mục Conventions của ký ức; sau khi khai báo sẽ lấy ngưỡng của dự án làm chuẩn.

#### Vòng đời ký ức ba tầng

```
daily.md（逐条操作日志）
  ↓ 会话结束
session_memory_{id}.jsonl（会话总结）+ topics.md（主题摘要）
  ↓ >30 天
project_memory.md（长期精选项目记忆）
  ↓ 跨项目
user_profile.md（用户级偏好，手动提炼）
```

## Định dạng đầu ra

Mẫu của từng loại ký ức đã được định nghĩa trong quy trình thực thi (Bước 1/2/3/3.5/4/5); khi xuất ra, điền theo mẫu tương ứng. Toàn bộ ký ức được ghi vào đường dẫn tương ứng trong `{PROJECT_ROOT}/.ai-memory/` hoặc `{USER_PROFILE}/.ai-memory/` (xem bảng "Đường dẫn tương đối của tệp ký ức").

## Tiêu chuẩn chất lượng

- Session Summary được tạo ngay khi kết thúc phiên, bao gồm mục tiêu phiên/đã hoàn thành/quyết định then chốt/vấn đề tồn đọng/bước tiếp theo
- Decision Record bắt buộc phải có "Điều kiện thu hồi", tránh cố định hóa quá sớm
- Convention Capture bắt buộc phải có ví dụ đúng/sai, không thể chỉ có mô tả bằng chữ
- Handoff Checkpoint bắt buộc phải giúp máy tính mới khôi phục được luồng chính hiện tại mà không phụ thuộc vào phiên IDE cũ
- Khôi phục ký ức ưu tiên nạp nội dung liên quan nhất đến tác vụ hiện tại, tổng token ≤ 1000
- Ký ức mặc định được áp dụng âm thầm, khi ảnh hưởng đến ranh giới bàn giao thì nêu rõ căn cứ một cách tường minh
- Ký ức nhạy cảm được cô lập theo ngữ cảnh, trong kịch bản phát triển có thể ghi vị trí nhưng không ghi giá trị
- Ghi ký ức phân tầng theo L1-L4, không được gây nhiễm chéo tầng

## Cơ chế lùi về dự phòng khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu lùi về |
| ------------------------- | ---------------------------- | -------------------------------------------- |
| Bước 1 Session Summary | Thông tin phiên không đầy đủ hoặc bị gián đoạn nhiều lần | Tạo bộ khung dựa trên thông tin hiện có, gắn nhãn "Thông tin có thể chưa đầy đủ" |
| Bước 2 Decision Record | Thông tin phương án quyết định không đủ | Ghi lại các phương án đã biết, gắn nhãn "Cần bổ sung" |
| Bước 3 Convention Capture | Nguồn quy chuẩn không rõ ràng hoặc khó chắt lọc ví dụ đúng/sai | Chỉ ghi nội dung quy chuẩn, gắn nhãn "Ví dụ cần bổ sung" |
| Bước 4 Handoff | Thông tin bàn giao không đầy đủ hoặc thiếu kiểm chứng | Giữ lại mục tiêu hiện tại, hạng mục chưa hoàn thành, tệp đọc đầu tiên và các điểm tắc nghẽn |
| Bước 5 Khôi phục ký ức | Nạp Layer vượt ngân sách token | Ưu tiên loại bỏ Layer 3, giữ lại Layer 1+2 và handoff |
| Nhiễm ký ức nhạy cảm | Thông tin nhạy cảm bị ghi vào bản tóm tắt thông thường | Cô lập ngay lập tức, chỉ giữ lại mô tả rủi ro cần thiết cho tác vụ |
| Ký ức phình to | Nạp lượng lớn lịch sử giá trị thấp | Thực hiện tinh gọn ký ức, chỉ giữ lại mục tiêu/quyết định/ràng buộc/điểm tắc nghẽn còn hiệu lực |
| Xung đột ký ức | Nhiều quy chuẩn loại trừ lẫn nhau | Phán quyết theo thời gian/độ mạnh bằng chứng/mức độ rủi ro, quy tắc cũ gắn nhãn hết hạn |

> Quy chuẩn số lần thử lại thống nhất xem mục 「Đường cơ sở thử lại khi thất bại」 trong `delivery-assurance.md`, bảng này chỉ liệt kê các hạng mục khác biệt (mục tiêu lùi về / lộ trình leo thang).

## Giao thức nạp trễ ngữ cảnh

Mặc định chỉ đọc tệp đầu vào, tệp mục tiêu hiện tại và các tệp được tham chiếu trực tiếp. Tài liệu liên mô-đun, ký ức lịch sử, kho reference hoặc thư mục bên ngoài bắt buộc phải được kích hoạt bởi chỉ định rõ ràng của người dùng, tham chiếu trong mã, bằng chứng lỗi, kiểm chứng thất bại hoặc phụ thuộc của tác vụ hiện tại, nhằm tránh làm ô nhiễm ngữ cảnh.

---

## Reference liên quan

- **spec-driven-development** (Phát triển theo Spec) — ghi lại các quyết định spec và design vào ký ức dự án
- **software-project** (Tổng kiểm soát dự án phần mềm) — ghi lại ranh giới dự án chung, kiến trúc, phát hành và bàn giao vào ký ức dự án
- **website-project** (Tổng kiểm soát dự án website) — ghi lại cấu hình trang web, đường dẫn triển khai, tài liệu bàn giao và danh mục vận hành vào ký ức dự án
- **task-decomposition-and-execution** (Phân rã và thực thi tác vụ) — ghi lại task summary vào ký ức dự án
- **tech-selection** (Lựa chọn công nghệ) — tự động ghi lại quyết định lựa chọn vào ký ức dự án
- **code-generation** (Sinh mã) — nạp quy chuẩn dự án trước khi lập trình, ghi lại quy chuẩn mới phát hiện sau khi lập trình
