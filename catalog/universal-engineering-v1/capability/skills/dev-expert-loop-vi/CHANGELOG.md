# Nhật ký thay đổi (CHANGELOG)

Tệp này ghi lại các thay đổi công khai của dev-expert (Chuyên gia Lập trình.Skill); số phiên bản lấy frontmatter của `SKILL.md` làm nguồn duy nhất, các mục được sắp xếp theo thứ tự phiên bản giảm dần.

## 2.3.3 — 2026-12-03

### Tài liệu

- Tăng số phiên bản: không có thay đổi về hành vi, chỉ đồng bộ `SKILL.md` `metadata.version`, dòng phiên bản trong `README`/`FAQ` và mục này thành `2.3.3`.

## 2.3.2 — 2026-12-03

### Sửa lỗi

- Lưu vết ngoại lệ: fail-open tầng trên cùng của `cmd_hygiene_guard` / `measure_advisor` ghi ra stderr (kèm repr của ngoại lệ); khi trình kiểm tra `step_ref_guard` tự thất bại (`rc∉{0,1}`), báo cáo qua `additionalContext` thông báo "Lần này chưa kiểm tra (không phải đã đạt)" và ẩn danh đường dẫn theo `root`; `errors_dup_guard` chuyển sang dùng `ledger_common.read_stdin_payload`, thống nhất lưu vết khi phân tích cú pháp payload thất bại.
- Sức khỏe triển khai: `init_deploy` bổ sung smoke test thực thi sống — dùng payload rỗng chạy thật từng hook đã đăng ký (cwd tạm thời / `PROJECT_ROOT` / `AI_MEMORY_DIR`), nếu `rc≠0` hoặc quá thời gian thì kiểm tra tiền điều kiện thất bại ngay, không còn coi "tồn tại tệp = khả dụng".
- Giới hạn tài nguyên: `ledger_common` bổ sung `MAX_SOURCE_BYTES` (2MB) và `read_source_text`; 9 trình quét PostToolUse chuyển sang đi qua điểm vào này (vượt giới hạn hoặc đọc thất bại đều lưu vết bằng `note_skip`); `backup_on_write` bỏ qua sao lưu đối với tệp `>10MB` và ghi `[BACKUP-WARN]`.
- Bảo vệ đồng thời: thêm mới `acquire_lock`/`release_lock` (khóa sidecar trong thư mục tạm hệ thống, `O_CREAT|O_EXCL`, thu hồi khóa cũ sau 60s, hạ cấp không khóa khi thất bại), tích hợp vào xoay vòng `.bak`, ghi sổ ERR/SUC và lưu trữ nhật ký theo ngày.
- Phạm vi hoàn tác: phần mở rộng `.bak` bổ sung `.toml`/`.lock`/`.lockfile`/`.gradle`/`.kts`/`.mod`/`.sum`/`.properties` cùng `Pipfile`/`Gemfile`, bao phủ các danh sách phụ thuộc mà `dep_scan` cảnh báo.
- Chuẩn hóa trường xuyên host: `tool_input_of` quy về một điểm để ánh xạ `target_file`/`notebook_path`/`file` → `filePath`, `edits[]`/`code_edit` → `new_string`; tập hợp matcher bổ sung `MultiEdit`/`NotebookEdit`/`str_replace_editor`/`create_file`/`delete_file`/`edit_file` (`apply_patch` không có đường dẫn từng tệp nên vẫn chưa bao phủ).
- Tự kiểm tra: đầu dò của `selfcheck` tăng từ 3→6 (mẫu kết hợp, khóa đoạn mã `Edit`, `edits[]` của `MultiEdit`, phía lệnh).

### Tài liệu

- `README` bổ sung hai mục "Lưu vết chỉ ghi ra stderr" và "Biên độ bao phủ", cập nhật số lượng lưới hoàn tác từ 25→35, bổ sung khóa liên tiến trình và giới hạn 10MB; `FAQ` đồng bộ tiêu chuẩn đầu dò và dòng phiên bản.

## 2.3.1 — 2026-12-01

### Sửa lỗi

- Căn chỉnh phiên bản: phát hành cùng đợt với `software-expert` 1.1.1 (nội dung chính giống 2.3.0).
- Mục "Tự tiến hóa miền chưa biết (DOMAIN-GAP)" trong `README.md` bổ sung giải thích: các nền tảng mini-app (như WeChat / Alipay / Douyin) đều đã có kỹ năng chính thức hoặc cộng đồng hoàn thiện, kỹ năng này không tạo tiêu chí chuyên biệt cho chúng, không đi theo tiến hóa mức B; khi khớp sẽ đi theo tuyên bố mức A và hướng dẫn dùng kỹ năng chính thức tương ứng, chỉ làm lớp dự phòng trên các tiêu chí kỹ thuật chung.
- Khử trùng lặp quy tắc (bổ sung): toàn văn `Cổng phản chứng (证伪门禁)` chỉ giữ lại tại `references/bug-diagnosis.md:215` (ví dụ là Bug phát hiện chu trình, ngữ nghĩa quy về đây), `references/code-review.md:258` đổi thành con trỏ kèm mô tả ngắn; ba dòng giá trị số "Số vòng lặp mặc định 3 / Số vòng tối đa an toàn 6 / Số điểm thay đổi mỗi vòng 3" tại `references/software-project.md:269-271` được gộp thành con trỏ trỏ tới mục "Số vòng và hội tụ" trong `delivery-assurance.md`, loại bỏ nguồn kép cho các giá trị số.
- Đơn giản hóa câu chữ của trình kiểm tra: các dòng báo lỗi `version` / `count-*` / `probe-miss` / `hooks` trong `scripts/selfcheck.py` bổ sung hướng dẫn "Cách sửa"; phần trong ngoặc của mức nhẹ tại `references/routing.md:60` được rút gọn thành "không tính các thao tác Step 3/4 bắt buộc ở mọi mức".
- Câu chữ chính văn: xóa bỏ các siêu mô tả tự quy chiếu ("Mẫu này không chép lại giá trị số", "Mục này không chép lại con số", "Tệp này không chép lại toàn văn", "tránh trôi dạt hai bản"), thống nhất đổi thành câu mệnh lệnh thực thi ("Thực hiện theo X" / "Tiêu chí xem X").

## 2.3.0 — 2026-12-01

### Sửa lỗi

- Tiêu chuẩn phân loại ba nhánh ý định: mục "Tác vụ đơn giản → Mức nhẹ" trong `SKILL.md` đổi thành "Tác vụ đơn giản → Luồng nhanh (＝ Mức nhẹ ＋ Mức thông thường)", `≤1 tệp + ≤1 bước` hạ xuống thành "Điều kiện tự phán đoán không cần tải để miễn đọc `routing.md`". Cách diễn đạt cũ xung đột với `references/routing.md:41` (Tác vụ đơn giản → Luồng nhanh) và `:67` (Luồng nhanh ＝ Mức nhẹ ＋ Mức thông thường), đồng thời đẩy các tác vụ đơn giản 1 tệp nhiều bước ra khỏi phép phân loại ba nhánh.
- Hiệu chỉnh tiêu chí mức nhẹ: tiêu chí `≤1 bước` trước đây là tập rỗng trong ngữ cảnh Step 0–6 (xác nhận mã thực tế ở Step 3 + bằng chứng ở Step 4 là bắt buộc cho mọi mức, bất kỳ tác vụ sửa tệp nào đều vượt quá 1 bước), đổi thành `≤1 điểm sửa đổi (một điểm chỉnh sửa nguyên tử đơn lẻ; không tính các thao tác bắt buộc của Step 3/4)`; đồng bộ giữa `SKILL.md:28` và `references/routing.md:60`.
- Chuẩn hóa front-matter: chuyển `version` / `author` từ tầng cao nhất vào trong `metadata` (tập khóa chuẩn chỉ cho phép name/description/license/allowed-tools/metadata/compatibility); phần đọc phiên bản của `scripts/selfcheck.py` hỗ trợ dạng thụt lề; loại bỏ lỗi FAIL `unexpected front-matter key(s)` của `skill_validate.py`.
- Khử trùng lặp quy tắc: đường cơ sở số vòng (3/6/3 cho một điểm ngắt) quy tụ về một nguồn duy nhất là mục "Số vòng và hội tụ" trong `delivery-assurance.md`, `SKILL.md:55`, `delivery-assurance.md:9,62`, `software-project.md:94` đổi thành con trỏ; 5 trường của báo cáo kết thúc lấy "Mẫu báo cáo kết thúc" trong `delivery-assurance.md` làm nơi lưu giữ duy nhất, `SKILL.md:55` đổi thành con trỏ; ba dòng miễn trừ mức thông thường chuyển vào `routing.md:72` rồi đổi `delivery-assurance.md:10` thành con trỏ; xóa bỏ lệnh cấm `.bak` bị trùng tại `delivery-assurance.md:219` (trùng với `:214` và `SKILL.md:54`); "Cắt tỉa theo mức" tách theo ngữ nghĩa thành "Cắt tỉa tổng kết" (`SKILL.md:58`) và "Cắt tỉa tự kiểm tra" (`delivery-assurance.md:10`).
- Bổ sung cổng kiểm soát phía lệnh (căn chỉnh theo mục 1, 2 phần §3 danh sách tương thích CodeBuddy 5.0): matcher của `backup_on_write` và `guard_dirs` bổ sung nhóm shell (như `Bash`/`PowerShell`), đồng thời thêm hàm phân tích chuỗi lệnh trong `ledger_common` (`shell_command` / `is_shell_write` / `shell_write_targets` / `shell_write_hit`).
  - `backup_on_write`: khi sự kiện loại lệnh không có `file_path`, trích xuất tệp đích theo chuỗi lệnh để sao lưu, khôi phục quy tắc "sửa tệp từ phía lệnh vẫn có `.bak`".
  - `guard_dirs`: sự kiện loại lệnh được phán đoán theo "động từ ghi/xóa + tên thư mục được bảo vệ", nếu khớp sẽ exit 2; lệnh chỉ đọc được cho qua, `hook-allow` có thể cho qua tường minh.
- Matcher của `hooks.capture-draft.json` bổ sung `PowerShell`, thống nhất tiêu chuẩn với mục script tương ứng trong cấu hình chính.
- Bảng nền tảng trong `README.md` ở dòng CodeBuddy CN bổ sung tên công cụ 5.0 (`Write`/`Edit` + `PowerShell` phía lệnh).

## 2.2.8 — 2026-12-01

### Sửa lỗi

- Khả năng quan sát xử lý ngoại lệ: `ledger_common.read_stdin_payload` khi phân tích cú pháp payload thất bại sẽ thống nhất ghi một dòng ra stderr (`note_failopen`), bao phủ toàn bộ điểm gọi; trước đó 22/23 bên gọi bỏ qua `err` ⇒ không thể phân biệt giữa chưa kiểm tra và kiểm tra đạt.
- `err_entry_guard` loại bỏ phần lưu vết cục bộ bị trùng khi payload lỗi (chuyển sang xuất từ một nguồn duy nhất ở tầng dùng chung).
- `ledger_judge.to_int`: khi không rỗng nhưng phân tích thất bại sẽ ghi cảnh báo ra stderr, không còn âm thầm tính là 0 (gây ảnh hưởng đến việc phán đoán ngưỡng `Recurrence-Count` / `hit_count`).
- `err_id_dup_check`: các mục không đọc được được tính vào câu khẳng định `readable entries`, không còn âm thầm `continue` để bỏ qua.

## 2.2.7 — 2026-12-01

### Sửa lỗi

- Tương thích tên công cụ: `allowed-tools` của `SKILL.md` đổi `Task` thành tên hiện hành của bản 5.0 là `Agent`; các tên `read_file` / `search_content` / `search_file` / `write_to_file` trong chính văn `SKILL.md` và `references/` thống nhất đổi thành `Read` / `Grep` / `Glob` / `Write`; thông báo gợi nhớ của `hooks/errors_recall_guard.py` đồng bộ đổi tên theo. Cách viết hợp tập mới-cũ của matcher giữ nguyên.

## 2.2.6 — 2026-11-28

### Sửa lỗi

- `precheck_on_write` / `errors_dup_guard` / `errors_recall_guard`: khóa nội dung đổi sang dạng hợp tập (bổ sung `new_string` / `newText` và các khóa tương ứng), sửa lỗi "khi host nhóm Edit chỉ cung cấp `new_string` thì không lấy được nội dung ⇒ toàn bộ tầng kiểm tra trước khi ghi âm thầm cho qua".
- `plan_quality_guard`: sửa đổi từng đoạn được phán đoán theo "toàn văn sau khi hợp nhất" (nếu định vị được `old_string` thì thay thế, nếu không thì lấy nội dung hiện tại trên đĩa), sửa lỗi "đánh dấu hoàn thành một bước / sửa một dòng nội dung bị phán đoán nhầm là thiếu mục cốt lõi"; khi tệp đích không tồn tại sẽ không còn báo "thiếu mục cốt lõi" gây hiểu nhầm nguyên nhân thực.
- `err_entry_guard`: miền giá trị của `type` / `category` / `quality` / `utility` và "ba cột dạng thất bại quyết định" đổi thành "tạo mới kiểm tra toàn bộ, chỉnh sửa chỉ kiểm tra các khóa có trong đoạn sửa đổi lần này", sửa lỗi kẹt cứng khiến các mục tồn đọng (như `category: 其他` không có chú thích trong ngoặc) bị từ chối ngay cả khi chỉ sửa chính văn.
- `plan_guard`: tên thư mục `Plan` / `plan` không phân biệt chữ hoa chữ thường (sửa lỗi cổng kiểm soát âm thầm mất hiệu lực trên ổ đĩa phân biệt hoa thường); thông báo chặn đổi sang chỉ rõ thư mục thực tế và số lượng kế hoạch, không còn chỉ đưa câu chữ chung chung.
- `hooks.json`: 4 matcher loại lệnh bổ sung thêm `PowerShell`, khôi phục khả năng kích hoạt `cmd_hygiene_guard` / `capture_learning` / `step_ref_guard` / `measure_advisor` trên host Windows.

### Tài liệu và đóng gói

- 45 tệp `.py` trong `hooks/` và `scripts/` được bổ sung phần đầu bản quyền / giấy phép (`SPDX-License-Identifier: GPL-3.0-or-later`), phần thân mã và ký tự kết thúc dòng không thay đổi.
- Bảng nền tảng trong `README.md` bổ sung dòng "Nhóm Windows PowerShell" và bổ sung `PowerShell` vào ví dụ hợp tập; `references/routing.md` bổ sung điều khoản ranh giới giữa `plan_guard` và miễn trừ theo mức (miễn trừ theo mức chỉ miễn cho ba kho).

### Sửa lỗi sau phúc thẩm (tái hiện kiểm chứng thực tế sau khi rà soát chỉ đọc đa tác tử)

- `init_deploy.py`: danh sách sao chép của `--copy-to-project` bổ sung các phụ thuộc lúc chạy (`ledger_common.py` / `step_ref_check.py`) — trước đó chỉ sao chép 28 script đã đăng ký nên toàn bộ bản triển khai đều gặp `ModuleNotFoundError`, trong khi `verify_config` chỉ kiểm tra sự tồn tại ⇒ kiểm tra vẫn báo đạt (xanh giả).
- `plan_quality_guard`: phán đoán thiếu mục chuyển sang phân tích cấu trúc tiêu đề, sửa lỗi "chỉ cần viết một câu 'cần chứa ## Mục tiêu / ## Các bước / ## Phương thức xác minh' trong chính văn là plan vỏ rỗng có thể vượt cổng".
- `cms_risk_check`: tách bỏ chú thích khối chuyển sang đi qua một nguồn duy nhất `ledger_common.strip_block_comments`, sửa lỗi "mã ví dụ đã được chú thích hóa (như `include($_GET['page'])`) bị báo cáo là rủi ro cao của CMS".
- `success_entry_guard`: kiểm tra miền giá trị căn chỉnh đồng bộ với `err_entry_guard` (tạo mới kiểm tra toàn bộ, chỉnh sửa chỉ kiểm tra các khóa có trong đoạn sửa đổi lần này; miễn trừ kiểm tra chiếm dụng mã số khi tự chỉnh sửa chính mục đó), sửa lỗi các mục SUC tồn đọng bị kẹt cứng.
- `precheck_on_write`: thông báo tàn dư gỡ lỗi đổi sang trả về tên hàm (trước đó trả về mã nguồn regex `var_\s*dump\s*\(`); `capture_learning` loại bỏ báo động giả do chuỗi con `assert` trần (đổi thành `AssertionError`); khóa nội dung của `errors_dup_guard` / `errors_recall_guard` bổ sung `text` / `newText` / `fileText`.
- Tiêu chuẩn tài liệu: cập nhật số phần mở rộng SQL (13→14) và số quy tắc Java (6→7) trong `FAQ.md`; `README.md` / `FAQ.md` không còn ghi cứng số đoạn đầu ra của selfcheck (liệt kê đầy đủ `docs`/`version`/`hooks`/`silent`/`probe`/`contract`); ngưỡng thành quả trong `SKILL.md` đổi sang trỏ về nguồn chân lý `error-ledger.md`, không còn nhúng nội tuyến đơn điều kiện.

## 2.2.2 — 2026-11-20

### Sửa lỗi

- Trôi dạt mô tả phiên bản: mục bảo trì trong `README.md` không còn sao chép số phiên bản (trước đó ghi cứng `2.2.0`, không nhất quán với frontmatter), đổi thành "lấy frontmatter làm chuẩn".
- Tiêu chuẩn số lượng: `README.md` nêu rõ 31 tệp `.py` trong thư mục `hooks/` ＝ 28 hook đã đăng ký + trình cài đặt + thư viện dùng chung + trình kiểm tra, tránh bị hiểu nhầm là mâu thuẫn với "28 hook".
- Tính thời điểm của ảnh chụp nhanh: đường cơ sở tự đánh giá chất lượng đổi từ "hiện tại 93/100" sang ảnh chụp nhanh tại thời điểm kèm ngày tháng.

### Bổ sung

- `selfcheck.py` bổ sung quét `version-drift`: bất kỳ chuỗi `x.y.z` nào trong README/FAQ/SKILL khác với phiên bản gói đều sẽ báo ra số dòng (CHANGELOG chỉ kiểm tra mục mới nhất).
- `selfcheck.py` bổ sung đầu dò `probe`: khởi tạo tệp tạm chứa tàn dư gỡ lỗi / `SELECT *` / mật khẩu mã hóa cứng, xác minh hook tương ứng thực sự khớp trúng; payload rỗng và payload dị dạng bắt buộc phải exit 0. Dùng để phát hiện tình trạng "đã cài nhưng bị âm thầm cho qua".
- `README.md` bổ sung bảng "Các tính năng mặc định chưa kích hoạt" (hooks / đồ thị tri thức / kiểm tra số bước / tự tiến hóa miền / bộ nhớ), ghi rõ cách bật và tác động khi chưa bật.

## 2.2.1 — 2026-11-20

### Bổ sung

- `scripts/selfcheck.py`: một câu lệnh đối chiếu "số hook / số kỹ năng con / số references / phiên bản ở ba nơi" và so sánh với tuyên bố trong tài liệu; đồng thời liệt kê các mục âm thầm cho qua của hook khi thiếu phụ thuộc (chỉ đọc, không kết nối vào lúc chạy).

### Cải tiến

- Khả năng đối chiếu tài liệu: `README.md`, `FAQ.md` bổ sung dòng phiên bản, cùng nguồn với `SKILL.md`; tiêu chuẩn con số lấy `scripts/hooks.json`, bảng kỹ năng con và thư mục `references/` làm nguồn chân lý.
- Minh họa kịch bản ít gặp: `README.md` bổ sung hai ví dụ hoàn chỉnh "Phát triển thứ cấp CMS (tương thích PHP8)" và "Làm tiếp xuyên phiên" (đầu vào / đường dẫn / đầu ra / tiêu chí).
- Tính minh bạch xử lý ngoại lệ: việc âm thầm cho qua không còn chỉ viết trong tài liệu thiết kế, `selfcheck.py` sẽ liệt kê các mục cụ thể và trạng thái phụ thuộc.
- Chi phí vận hành: mục "Làm quen trong 3 phút" của `README.md` bổ sung gợi ý mức nhẹ, các tác vụ đơn giản có thể bỏ qua tường minh các quy trình nặng.

## 2.2.0 — 2026-11-20

- Nhật ký thay đổi được thiết lập từ phiên bản này làm đường cơ sở ghi chép; các thay đổi lịch sử trước đó không truy vết từng mục.
