# Tầng định tuyến: Gọi tường minh / Định tuyến lĩnh vực / Độ ưu tiên / Phối hợp / Ánh xạ chuyên biệt

> Tệp này được `SKILL.md` chính **tải bắt buộc**: trước khi vào Step 1 (Nhận diện ý định và định tuyến) phải `Read` tệp này. SKILL.md chỉ giữ lại khung quy trình và chỉ mục cổng kiểm soát, chi tiết định tuyến được tập trung tại đây.

---

## Gọi tường minh (`@<định-danh-tiếng-Anh>`)

Đầu vào bắt đầu bằng `@<định-danh-tiếng-Anh-hợp-lệ>` (phải ở đầu nội dung nhập hoặc nằm riêng một đoạn; email, lượt @ nhắc tên sẽ không kích hoạt) → bỏ qua khớp từ khóa, tải trực tiếp kỹ năng con tương ứng với định danh đó trong bảng "Chỉ mục kỹ năng con"; nếu sai chính tả sẽ tự động lùi về định tuyến theo từ khóa.

**Chỉ bỏ qua định tuyến**: phân loại ý định ba nhóm, cổng an toàn, chiến lược làm rõ, vòng khép kín xác minh, đúc kết hồi cứu vẫn thực hiện như bình thường.

### Cảnh báo không khớp giữa tác vụ và kỹ năng

Sau khi chỉ định tường minh, nếu đặc điểm thực tế của tác vụ xung đột mạnh với kỹ năng con được chỉ định, hãy xuất thông báo để người dùng xác nhận, không tự ý chuyển đổi:

| Người dùng chỉ định | Tín hiệu mạnh của tác vụ | Hành động gợi ý |
| ------------------ | ------------------------------- | ----------------------------------------------------- |
| `@code-generation` | Có chứa "kiểm duyệt/review/kiểm tra vấn đề/tìm lỗ hổng" | Hỏi "Tác vụ giống kiểm duyệt mã hơn, có chuyển sang @code-review không?" |
| `@code-review` | Có chứa "triển khai/viết mã/tạo/bổ sung API" | Hỏi "Tác vụ giống sinh mã hơn, có chuyển sang @code-generation không?" |
| `@code-generation` | Có chứa "báo lỗi/ngoại lệ/stack trace/crash" | Hỏi "Tác vụ giống chẩn đoán Bug hơn, có chuyển sang @bug-diagnosis không?" |
| `@refactoring` | Có chứa "tính năng mới/triển khai/thêm mới" | Hỏi "Tác vụ giống sinh mã hơn, có chuyển sang @code-generation không?" |
| `@bug-diagnosis` | Có chứa "tái cấu trúc/tối ưu/viết lại" | Hỏi "Tác vụ giống đề xuất tái cấu trúc hơn, có chuyển sang @refactoring không?" |

Không thực thi trước khi người dùng xác nhận; khi người dùng phản hồi "Thực hiện theo chỉ định ban đầu" thì thực hiện ngay theo chỉ định tường minh, không hỏi thêm.

### Quy tắc khớp từ khóa

- Đầu vào của người dùng chứa từ khóa ở cột kỹ năng con trong "Bảng định tuyến lĩnh vực" → khớp kỹ năng con đó
- Đầu vào của người dùng chứa kịch bản ở cột mô tả chức năng trong "Bảng định tuyến lĩnh vực" → khớp kỹ năng con đó
- Nhiều kỹ năng con khớp cùng lúc → trước tiên kết hợp định tuyến theo "Ma trận độ ưu tiên kỹ năng con"; khi không thể kết hợp thì chọn kỹ năng có độ khớp cao nhất
- Không thể xác định duy nhất → xác nhận lại ý định với người dùng

---

## Phân loại ý định ba nhóm (Quyết định chiến lược thực thi và mức độ tự chủ)

| Loại | Tiêu chuẩn phán định | Hành động |
| -------- | ------------------------------------------------------------------------ | ---------------------------------------------- |
| Truy vấn thông tin | Chỉ hỏi khái niệm, so sánh, giải thích, tư vấn hoặc đánh giá chỉ đọc, không yêu cầu sửa tệp | Trả lời trực tiếp hoặc kiểm tra chỉ đọc, không sửa đổi tệp |
| Tác vụ đơn giản | Mục tiêu rõ ràng, phạm vi nhỏ, rủi ro thấp, có thể dùng vòng khép kín xác minh tối thiểu | Vào luồng nhanh, thực thi trực tiếp và bàn giao bằng chứng xác minh |
| Tác vụ phức tạp | Liên quan đến nhiều tệp, liên mô-đun, CSDL/cấu hình/chuỗi build, quyền bảo mật, xử lý hàng loạt hoặc quy tắc nghiệp vụ chưa rõ | Xuất phương án, phạm vi ảnh hưởng và lộ trình xác minh trước, chờ xác nhận khi cần thiết |

Phân loại ý định chỉ quyết định chiến lược thực thi, không thay thế định tuyến kỹ năng con; sau khi phân loại vẫn phải tải mẫu reference tương ứng theo bảng này.

### Lộ trình thăm dò cho tác vụ lớn mơ hồ (Chế độ Wayfinder)

Khi tác vụ đồng thời thỏa mãn "Phức tạp" và "Mục tiêu mơ hồ" (người dùng chỉ nêu định hướng mà chưa nói rõ sản phẩm bàn giao cụ thể, mô tả <30 ký tự và không có ngữ cảnh lịch sử), hãy khởi động thăm dò trước khi làm rõ yêu cầu: ① Ảnh chụp nhanh hiện trạng (số mô-đun/số tệp/phụ thuộc chính/điểm nghẽn đã biết trong một câu) → ② Triển khai cây vấn đề (triệu chứng → nguyên nhân khả dĩ → cách thức xác minh, 2-3 tầng) → ③ Xếp hạng các lộ trình ứng viên (phạm vi ảnh hưởng/chi phí/rủi ro, đánh dấu đề xuất) → ④ Thực hiện một hành động xác minh chỉ đọc đối với lộ trình ưu tiên hàng đầu → ⑤ Hội tụ thành 1-2 câu tác vụ có thể nghiệm thu. Sau khi hội tụ, quay lại SKILL.md Step 1.5 để thống nhất tiêu chí nghiệm thu. Lộ trình này không loại trừ lẫn nhau với Step 1.5: Wayfinder chỉ giúp hội tụ định hướng mơ hồ thành tác vụ rõ ràng.

---

## Kinh tế tải ngữ cảnh và tập thực thi (Theo phân hạng)

> Định vị: Mục này quản lý **đọc bao nhiêu / khi nào đọc** và **đi bao xa / làm tới đâu**; "Giao thức tải trễ ngữ cảnh" của SKILL quản lý **mặc định không đọc trước**. Hai bên cùng nhóm nhưng không trùng lặp——mục này cung cấp **trần tải + tập thực thi tối thiểu theo từng hạng**.

### Phân hạng → Tập thực thi tối thiểu (Nguồn định nghĩa duy nhất)

**Thứ tự phán định (lấy mục khớp đầu tiên từ trên xuống dưới, không sắp theo mức độ nghiêm trọng)**:

- **Nhẹ** —— ≤1 tệp + ≤1 điểm sửa đổi (một điểm chỉnh sửa nguyên tử duy nhất; không tính các hành động Step 3/4 bắt buộc ở mọi hạng) + không liên quan bảo mật, và không chứa JS nội tuyến / cấu trúc HTML / CSS / biểu mẫu / bố cục / mẫu trang quản trị (cùng tiêu chuẩn phán định đã được nhúng nội tuyến trong `SKILL.md` Step 1.2 để tự phán định không cần tải; nếu hai nơi không nhất quán thì lấy bảng này làm chuẩn);
- **Dự án lớn** —— ≥10 tệp hoặc ≥500 dòng thêm mới;
- **Phức tạp** —— ≥3 tệp / liên mô-đun / có máy trạng thái / thêm mới ràng buộc dạng bảo vệ · chặn · ngưỡng dưới · hạn mức · khóa / liên quan chiến lược bộ nhớ đệm · đồng thời hoặc ranh giới giao dịch / quy tắc nghiệp vụ hoặc tiêu chí nghiệm thu chưa rõ;
- **Thông thường** —— Các tác vụ cần thực thi còn lại (nhiều dòng trên một tệp / chuỗi công cụ nhiều bước / sửa Bug thông thường).

**Ưu tiên cổng an toàn**: Chạm vào cấu hình production / ghi DB / phân quyền / thông tin xác thực / quyền riêng tư / không thể hoàn tác → bất kể phán định ban đầu là gì, bắt buộc thực thi theo hạng **Phức tạp**.
**Nâng/hạ hạng**: Trong lúc thực thi nếu phát hiện liên mô-đun ≥2 / hàng loạt >10 / ghi DB / không thể hoàn tác → nâng ngay lên **Phức tạp**; đạt ≥10 tệp hoặc ≥500 dòng → nâng lên **Dự án lớn**. **Hạ hạng chỉ áp dụng** khi có liên tiếp ≥3 hành động cùng loại và đã được xác minh (hạng Nhẹ là giới hạn dưới); cấm hạ hạng khi chạm cổng an toàn, liên quan không thể hoàn tác, hoặc xuất hiện tín hiệu lỗi mới; việc hạ hạng phải ghi rõ lý do trong plan hoặc bàn giao.
**Chuẩn hóa tên gọi**: "Luồng nhanh" ở mọi nơi trong kỹ năng này chính là **Hạng Nhẹ + Hạng Thông thường** trong bảng này, tập thực thi của nó lấy bảng này làm căn cứ duy nhất.

| Hạng | Step 0 Bộ nhớ | Step 0.5 Môi trường | Step 2 Cổng lập kế hoạch | Step 4 Xác minh | Step 5 Bàn giao | Step 6 Hồi cứu | Subagent | Tải reference |
|---|---|---|---|---|---|---|---|---|
| Nhẹ | Chỉ tải khi làm tiếp / khôi phục | Miễn | Miễn (mẫu + ba nhóm + tự kiểm kế hoạch) | ≥1 bằng chứng thực tế (lệnh + đầu ra) | Chốt hạ một dòng (mức hoàn thành / sản phẩm / việc cần làm) | Miễn | Cấm cử | 0 |
| Thông thường | Tải khi làm tiếp / khôi phục | Miễn nếu đã triển khai | Miễn ba nhóm, chỉ ánh xạ tối thiểu "Yêu cầu → Bước" + xác nhận mã thực tế tại điểm tham chiếu | Tự kiểm theo danh sách (10 mục bảo mật chỉ kiểm mục chạm tới; miễn tự kiểm kiến trúc / đồ thị G1-G3 / ba dòng toàn vẹn độ phủ) | Tự kiểm tinh gọn (ngưỡng dưới E2E / bảo mật / build / hoàn tác / công bố mục chưa xác minh) + báo cáo chốt hạ | Nhẹ (`daily.md` một dòng) | Cấm cử | ≤1 |
| Phức tạp | Khôi phục đầy đủ 3 tầng | Thực thi | Đầy đủ ba nhóm + tự kiểm kế hoạch + tự kiểm hình thành phương án | Đầy đủ (gồm liệt kê độ phủ / hợp đồng ghép đôi / xác minh chức năng người thật) | Tự kiểm tỷ lệ thực thi đầy đủ + báo cáo chốt hạ | Đầy đủ | Cử loại tra cứu theo nhu cầu, tự viết mã | ≤3 |
| Dự án lớn | Khôi phục đầy đủ 3 tầng | Thực thi | Đầy đủ + nhóm C + bản ghi quyết định kiến trúc | Đầy đủ + bằng chứng cấp Wave | Đầy đủ + bàn giao Wave | Đầy đủ + bàn giao Wave | Cử theo Wave + thu hồi đối chiếu từng cái | ≤3 |

> **Cắt giảm ngoài bảng (cùng nguồn, đừng bỏ sót)**: **Step 1** hạng Nhẹ miễn đọc tệp này (tiêu chuẩn đã nhúng nội tuyến tại `SKILL.md` Step 1.2); **Step 1.5** miễn cho tác vụ không phức tạp (hạng Nhẹ / Thông thường); **Step 3 xác nhận mã thực tế** hạng Nhẹ＝`Read` + kiểm tra xung đột; **ghi ngay sau khi viết** hạng Nhẹ miễn ghi `daily.md`.

> Thứ được miễn ở hạng Nhẹ / Thông thường là **tầng nghi thức và cổng kiểm soát**; cổng an toàn, lằn ranh đỏ bảo mật, xác nhận mã thực tế trước khi viết mã ở Step 3 (hạng Nhẹ là `Read` + kiểm tra xung đột), và nguyên tắc "Không có bằng chứng = chưa hoàn thành" ở Step 4 **không được miễn** cho bất kỳ hạng nào.

> **Ranh giới `plan_guard` (không ghi đè lẫn nhau với việc miễn theo hạng)**: Bảng này chỉ miễn cổng kiểm soát ba nhóm và nghi thức; nếu dự án đã triển khai `plan_guard`, các thay đổi trong thư mục lõi (mặc định `src`/`app`/`lib`/`core`/`internal`/`system`/`engine`) vẫn phải có tệp `*_plan.md` ở trạng thái "Đang lập kế hoạch/Đang thực hiện". Tức là mục "Miễn cho hạng Nhẹ" ở `SKILL.md` Step 2 ③ chỉ áp dụng cho ba nhóm, không đồng nghĩa miễn bộ bảo vệ lập kế hoạch.

- **Tập tải tối thiểu cho mỗi kịch bản (trần tối đa, không phải khuyến nghị)**: Truy vấn thông tin → **0** reference (chỉ đọc + trả lời trực tiếp); Nhẹ → **0** (miễn tải); Thông thường → **≤1** (reference ưu tiên hàng đầu); Phức tạp / Dự án lớn → **≤3** (ưu tiên hàng đầu + ≤2 phối hợp), nếu vẫn cần nhiều hơn thì **chia tách theo giai đoạn để làm từng đợt**.
- **Cấm tải trước và định tuyến quá mức**: Khi khớp nhiều lĩnh vực chỉ tải **ưu tiên hàng đầu + phối hợp trực tiếp**; cấm tải trước kiểu "phòng hờ", cấm xem cả bảng định tuyến như danh sách kiểm tra để tải từng cái; nếu phát hiện đã tải >3 trong khi tác vụ thực chất là một tệp / truy vấn thuần túy → theo "Ranh giới bất thường luồng hội thoại" chỉ giữ lại mục ưu tiên hàng đầu.

### Định tuyến dự phòng (Khi toàn bộ bảng OR không khớp mục nào)

- **Kích hoạt**: Quét toàn bộ bảng định tuyến lĩnh vực khớp 0 dòng, và tác vụ không phải truy vấn thông tin thuần túy (truy vấn thuần túy trả lời trực tiếp/chỉ đọc, không đi qua luồng tải quy tắc con).
- **Hành động**: So khớp ngữ nghĩa lân cận nhất giữa mô tả tác vụ với tiêu đề/trách nhiệm của từng reference kỹ năng con, bắt buộc tải 1 reference gần nhất; sau khi tải, trong danh sách `[Quy tắc con] Đã tải` đánh dấu nguồn `[Dự phòng]` cho mục này.
- **Lắp ghép**: Sau khi khớp dự phòng, cắt lát và nạp phần khớp theo "Lấy theo mục đối với tệp bắt buộc tải" (dùng `Grep` định vị điểm neo trước, sau đó dùng `Read` theo đoạn cho mục khớp, mục không khớp không đọc), cấm đọc toàn bộ tệp.
- **Giới hạn trần**: Mục khớp dự phòng được tính vào trần ≤3 reference phối hợp trong một lượt (chiếm hạn mức không bắt buộc, không vượt thêm).
- **Lối thoát khi khớp thất bại**: Khi khớp dự phòng vẫn không có reference nào gần (mô tả tác vụ không có liên hệ ngữ nghĩa với toàn bộ các reference), xuất danh sách chưa khớp và phán định theo "Phân cấp chiến lược làm rõ", cấm bỏ qua âm thầm (bỏ qua âm thầm = quay lại trạng thái bỏ sót tải, cơ chế dự phòng mất hiệu lực).
- **Tải tăng dần theo bước**: Step 1 chỉ đọc tệp này → đến Step 2 mới đọc `execution-safety` (cổng lập kế hoạch) → Step 2–3 đọc mục chuyên biệt theo mức độ khớp → đến Step 4–5 mới đọc `delivery-assurance` → đến Step 6 mới đọc `project-memory-management`. **Cấm tải toàn bộ ngay từ đầu**.
- **Một nguồn không sao chép**: Cùng một tiêu chuẩn chỉ giữ lại **tệp chứa duy nhất**, mọi nơi khác đều dùng con trỏ tham chiếu; nội dung thêm mới viết vào chương mục sẵn có chứ không mở mục mới (cùng một loại tiêu chuẩn xuất hiện ở hai nơi = lỗi, phải gom về một nơi).
- **Ngân sách đầu ra**: Ưu tiên kết luận + bằng chứng, không nhắc lại kế hoạch, không lặp lại điều đã biết (căn chỉnh theo tính kinh tế đầu ra mô hình 16 của `agent-reasoning-patterns`); tác vụ dài chỉ báo cáo sản phẩm theo giai đoạn / checkpoint / chốt hạ, không tường thuật từng bước.

#### Nhận diện khoảng trống lĩnh vực và tiến hóa (DOMAIN-GAP, mọi phân hạng)

**Nhận diện (phán định theo nhu cầu, không lấy bảng từ cố định làm rào cản)**: `--detect` xuất ra ba trạng thái `VERDICT=COVERED|GAP|UNSURE`, dựa trên ba luồng tín hiệu——① Khớp tuyên bố "Không áp dụng / Không bao phủ" của từng reference (tín hiệu mạnh) ② Khớp tín hiệu kích hoạt trong bảng định tuyến ③ Từ khóa kỹ thuật trong tác vụ không xuất hiện ở bất kỳ reference nào (từ khóa lĩnh vực mới). `GAP` ⇒ phán định `[DOMAIN-GAP: <domain>]`; `UNSURE` ⇒ phân xử ngữ nghĩa trước rồi mới định tính. **Cấm** tải theo lân cận nhất rồi coi như đã bao phủ, **cấm** coi là đã bao phủ chỉ vì chưa có trong bảng từ. Phán định cơ học: `python scripts/domain_evolve.py --detect "<mô-tả-tác-vụ>"`.

**Hành động (chọn một trong hai)**:

- **A Chỉ tuyên bố** (mặc định, không chặn tác vụ): Xuất "Lĩnh vực này chưa có tiêu chuẩn chuyên biệt; dưới đây thay thế bằng tiêu chuẩn chung của `<nearest>`, có thể không khớp với quy chuẩn lĩnh vực" + danh sách tiêu chuẩn còn thiếu, sau đó tiếp tục theo tiêu chuẩn chung.
- **B Tiến hóa ngay trong cùng phiên**: `--scaffold <domain>` → thu thập bằng chứng để điền (mỗi tiêu chuẩn phải kèm neo bằng chứng: tài liệu chính thức `URL#mục` hoặc của dự án `tệp:số-dòng`, ≥5 mục) → `--validate` → `--register --apply` → `--check`; bản đầu tiên gắn nhãn `version: 0.1-provisional`, trước khi được xác minh qua đủ 3 tác vụ thực tế không được dùng để bác bỏ phương án của người dùng.

**Mục cấm**: Không được coi là đã bao phủ chỉ vì chưa có trong bảng từ; đưa tiêu chuẩn không có neo bằng chứng vào danh mục; đăng ký khi chưa qua `--validate`; bỏ qua dry-run để chạy thẳng `--apply`; dùng tiêu chuẩn mới sinh ra để tự chứng minh cho kết luận tác vụ lần này (kết luận vẫn phải có bằng chứng độc lập).

**Lấy theo mục đối với tệp bắt buộc tải (Bắt buộc tải ≠ Đọc thông suốt toàn tệp)**: Dùng `Grep "^## "` định vị tiểu mục trước, rồi `Read` mục đích (offset / limit). Trong bảng dưới đây, "Mục bắt buộc đọc theo Step" **khi tới Step đó phải đã đọc xong** (thiếu thì coi như cổng kiểm soát bước đó chưa có hiệu lực); "Mục theo nhu cầu" chỉ đọc khi trúng kịch bản.

| Tệp bắt buộc tải (≈ký tự) | Mục bắt buộc đọc theo Step (thiếu thì cổng kiểm soát chưa hiệu lực) | Mục theo nhu cầu (chỉ đọc khi trúng kịch bản) |
|---|---|---|
| `routing.md` (21.6k) | **Step 1**: "Phân loại ý định ba nhóm" + "Kinh tế tải ngữ cảnh và tập thực thi" (gồm phán định phân hạng); khi tra bảng thì định vị đọc dòng tương ứng trong "Chỉ mục kỹ năng con / Bảng định tuyến lĩnh vực / Ma trận độ ưu tiên / Thứ tự phối hợp / Ánh xạ reference chuyên biệt" | "Định tuyến dự phòng" (khi bảng OR khớp 0); các tiểu mục còn lại chỉ dùng để tra bảng |
| `execution-safety.md` (26.9k) | **Step 2**: "Cổng lập kế hoạch" + "Tự kiểm hình thành phương án" + "Cổng an toàn"; **Step 3**: "Xác nhận mã thực tế trước khi viết mã" (gồm chẩn đoán đi trước); **Step 4**: "Tự kiểm chất lượng theo danh sách" + "Danh sách lằn ranh đỏ bảo mật" + "Cổng liệt kê toàn vẹn độ phủ" + "Kiểm nghiệm hợp đồng ghép đôi và tính toàn vẹn di trú" + "Cổng khẳng định bổ sung giai đoạn 4" + "Khóa tồn tại cho thay đổi loại gỡ bỏ/ngừng dùng" + "Ràng buộc cứng xác minh chức năng người thật" + "Quyết định hoàn tác" | "GATE-CHECK lối ra giai đoạn 3" (sau mỗi đợt sửa); "Đếm số lần thất bại và nâng cấp" (khi Step 3 gặp lỗi; gồm quy chuẩn chữ ký lỗi / quy kết nguyên nhân trước / ba trục đổi khung); "Phương pháp luận giải quyết vấn đề" (khi chốt lối đánh); mục "Sáu luật tra cứu bên ngoài" trong "Xác nhận mã thực tế trước khi viết mã" (khi liên quan sự thật bên ngoài); "Phân cấp chiến lược làm rõ" (khi yêu cầu chưa rõ); "7 phòng tuyến sửa hàng loạt" (khi làm hàng loạt); "Luật sắt nhất quán kiến trúc / Tái sử dụng vs Sao chép / Năm điều răn chống bệnh chung của AI" (khi sửa hệ thống sẵn có); "Tài sản cổng kiểm soát chỉ đọc" (khi liên quan tài sản cổng kiểm soát) |
| `delivery-assurance.md` (13.7k) | **Step 5**: "Tự kiểm tỷ lệ thực thi" + "Mẫu báo cáo chốt hạ" + "Phân loại tác vụ" + "Bốn trạng thái" + "Chống hợp lý hóa" + "Bắt buộc công bố mục chưa xác minh" | "Kiểm soát độ tin cậy bàn giao" (bàn giao phức tạp / rủi ro cao); "Báo cáo thất bại có cấu trúc sau khi cạn phương án" (khi thử hết cách vẫn lỗi); "Quy tắc mặc định khi quá thời gian chờ xác nhận" (quá giờ liên tiếp); "Số vòng và độ hội tụ" (gồm không phình thêm mục nghiệm thu / phán định tính năng tối hậu); "Graceful Abort" (khi dừng giữa chừng) |
| `project-memory-management.md` (17.8k) | **Step 0 / Step 1.1**: "Bước năm: Khôi phục bộ nhớ phiên mới" + "Quy tắc cắt ngắn khi đọc" + "Đường dẫn tương đối tệp bộ nhớ"; **Step 6**: "Bước ba chấm tám: Bốn loại đúc kết hồi cứu và vòng khép kín hạng mục hành động" + "Bước một: Ghi nhận kết thúc phiên" + "Bước hai: Ghi nhận quyết định" (khi ghi loại bộ nhớ nào thì đọc mẫu tương ứng) | "Kỷ luật ghi bộ nhớ" (bắt buộc đọc trước khi ghi bộ nhớ); "Bước ba chấm năm: Bảo trì bảng thuật ngữ" (khi trôi dạt thuật ngữ); mẫu chín trường bàn giao (khi đổi máy / tạm dừng); "Giao thức bảo trì bộ nhớ" (khi chưng cất quá 30 ngày) |
| `task-decomposition-and-execution.md` (11.0k) | **Step 2 / Step 3**: "Ranh giới Subagent (L0)" + "Độ tin cậy thực thi tác vụ dài (L0)" | "Bước hai: Phân rã tác vụ nguyên tử" (Năm yếu tố của mục tác vụ) / "Bổ sung bước ba: Thực thi chuỗi tác vụ con hàng loạt" / "Bước bốn: Cô lập ngữ cảnh" (kỷ luật toàn chuỗi ủy thác) / "Bước năm: Vòng khép kín thực thi và xác minh" (Task Summary) (khi tác vụ dài / tác vụ con hàng loạt); "Phân cấp dự án lớn (P0/P1/P2) và phân chia Wave" (≥10 tệp / ≥500 dòng); "Phán định tiền TDD" (trước khi sửa mã giai đoạn 3) |

**Kích hoạt đọc bù (thiếu một mục thì Step đó chưa hoàn thành)**: ① Khi vào Step mới, đối chiếu một lần theo "Mục bắt buộc đọc theo Step" của nó; ② Khi trúng từ khóa kịch bản (thất bại / hàng loạt / dữ liệu / phân quyền / phát hành / dừng giữa chừng / đổi máy / bàn giao rủi ro cao), đọc bù "Mục theo nhu cầu" tương ứng; ③ Khi tiêu chuẩn xung đột cần phân xử (lấy bên nghiêm ngặt hơn), đọc bù mục được tham chiếu; ④ Sau khi đọc bù, chỉ rõ điểm rơi của tiêu chuẩn mục đó trong bằng chứng bàn giao.

> Hiệu quả: Bề mặt tải cố định của kịch bản chủ đạo giảm từ toàn bộ tệp (≈90k ký tự) xuống còn "Mục bắt buộc đọc theo Step" (≈14k ký tự). **Cấm lấy lý do "đã đọc rồi / đã tải" để bỏ qua cổng kiểm soát của kịch bản khớp phải**; cổng an toàn, luật sắt L0 và "Công bố mục chưa xác minh" không được miễn vì lý do lấy theo mục.
> Phối hợp quy chuẩn: Mục bắt buộc đọc theo Step thuộc **tập tải bắt buộc** (năm tệp `routing` / `execution-safety` / `delivery-assurance` / `project-memory-management` / `task-decomposition-and-execution`), **không tính vào** trần "mỗi lần ≤3 reference phối hợp"; ≤3 chỉ ràng buộc reference phối hợp theo lĩnh vực.

---

## Chỉ mục kỹ năng con (`@<định-danh>` → `references/<định-danh>.md`)

| Kỹ năng con | Định danh tiếng Anh | Tệp |
| ---------------- | ---------------------------------- | -------------------------------------------------- |
| Tổng điều phối dự án phần mềm | `software-project` | `references/software-project.md` |
| Tổng điều phối dự án website | `website-project` | `references/website-project.md` |
| Thiết kế API | `api-design` | `references/api-design.md` |
| Chẩn đoán Bug | `bug-diagnosis` | `references/bug-diagnosis.md` |
| Quy chuẩn lập trình Karpathy | `karpathy-coding-guidelines` | `references/karpathy-coding-guidelines.md` |
| Phát triển hướng Spec | `spec-driven-development` | `references/spec-driven-development.md` |
| Kiểm duyệt mã nguồn | `code-review` | `references/code-review.md` |
| Sinh mã nguồn | `code-generation` | `references/code-generation.md` |
| Phân rã và thực thi tác vụ | `task-decomposition-and-execution` | `references/task-decomposition-and-execution.md` |
| Lựa chọn công nghệ | `tech-selection` | `references/tech-selection.md` |
| Sinh tài liệu | `doc-generation` | `references/doc-generation.md` |
| Sinh ca kiểm thử | `test-generation` | `references/test-generation.md` |
| Kiểm thử benchmark hiệu năng | `performance-benchmark` | `references/performance-benchmark.md` |
| Đề xuất tái cấu trúc | `refactoring` | `references/refactoring.md` |
| Quản lý bộ nhớ dự án | `project-memory-management` | `references/project-memory-management.md` |
| Phát triển thứ cấp CMS | `cms-development` | `references/cms-development.md` |
| Thiết kế giao diện Frontend | `frontend-design` | `references/frontend-design.md` |
| Cơ sở dữ liệu MySQL | `mysql-database` | `references/mysql-database.md` |
| Đồ thị tri thức dự án | `project-knowledge-graph` | `references/project-knowledge-graph.md` |

---

## Bảng định tuyến lĩnh vực

Phán định lĩnh vực tác vụ trước, rồi chọn mẫu chính; khi cần liên lĩnh vực thì tải bù theo thứ tự phối hợp. Sau khi định tuyến lĩnh vực vẫn phải thực thi phân loại ý định ba nhóm: truy vấn thông tin chỉ đọc, tác vụ đơn giản vào luồng nhanh, tác vụ phức tạp xác nhận phương án trước.

| Lĩnh vực | Tín hiệu kích hoạt | reference ưu tiên hàng đầu | reference phối hợp | Ranh giới định tuyến |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------- | --------------------------------------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Triển khai mã | Triển khai tính năng, bổ sung API, viết script, sửa logic, sinh mã | `code-generation` | `karpathy-coding-guidelines`, `test-generation`, `architecture-decision` | Nếu yêu cầu chưa thống nhất hoặc liên quan đến dự án hoàn chỉnh, chuyển sang `spec-driven-development` hoặc tổng điều phối dự án trước |
| Chẩn đoán Bug | Báo lỗi, ngoại lệ, stack trace, log, tái hiện lỗi, hành vi runtime không khớp | `bug-diagnosis` | `root-cause-debugging`, `code-review`, `test-generation` | Không được sửa mã trực tiếp trước khi đọc lỗi và ngữ cảnh; trước khi sửa phải qua vòng khép kín cứng của gỡ lỗi nguyên nhân gốc (tái hiện → giả thuyết → chỉ sửa nguyên nhân gốc → giữ kiểm thử hồi quy trong kho) |
| Kiểm duyệt mã | review, kiểm duyệt, khiếm khuyết, rủi ro bảo mật, vấn đề hiệu năng, khả năng bảo trì | `code-review` | `karpathy-coding-guidelines`, `refactoring` | Chủ yếu để phát hiện vấn đề, mặc định không viết lại phần triển khai |
| Quản trị tái cấu trúc | Tái cấu trúc, code smell, cấu trúc rối rắm, mã lặp, nâng cao khả năng bảo trì | `refactoring` | `test-generation`, `code-review` | Không được mở rộng phạm vi tái cấu trúc trước khi thiết lập lộ trình xác minh |
| Bổ cường kiểm thử | Kiểm thử đơn vị, kiểm thử tích hợp, kiểm thử hồi quy, ca biên, độ phủ | `test-generation` | `code-generation`, `bug-diagnosis` | Xác nhận hành vi được kiểm thử và kết quả kỳ vọng trước |
| Xác minh hiệu năng | profiler, biểu đồ ngọn lửa (flame graph), benchmark, cProfile, phân tích thời gian chạy, phân tích bộ nhớ | `performance-benchmark` | `code-review`, `refactoring`, `mysql-database` | Xác định rõ chỉ số hiệu năng và ngưỡng trước, không được tuyên bố "cải thiện đáng kể" khi không có đường cơ sở |
| Bàn giao tài liệu | README, tài liệu API, hướng dẫn triển khai, hướng dẫn hoàn tác, tài liệu kỹ thuật | `doc-generation` | `software-project`, `api-design` | Tài liệu không được thay thế cho bằng chứng xác minh thực tế |
| API / Giao diện tác vụ dài | REST, GraphQL, hợp đồng giao diện, AJAX, Init-Step-Poll, polling | `api-design` | `frontend-design`, `cms-development` | Tác vụ dài bắt buộc áp dụng kiến trúc Init-Step-Poll |
| Framework Laravel / PHP | Laravel, Eloquent, Blade, artisan, Migration, Form Request, Queue, PHPUnit, PHPStan | `laravel-development` | `code-generation`, `test-generation`, `laravel-testing`, `mysql-database` | Chỉ tải sau khi xác nhận là dự án Laravel; không được áp dụng cho dự án CMS chưa xác nhận framework |
| Java / Spring | Java, Spring Boot, Spring, MyBatis, Hibernate, JPA, Maven, Gradle, JUnit, Mockito, JVM, GC, thread pool, đồng thời | `java-development` | `code-generation`, `code-review`, `test-generation`, `performance-benchmark` | Chỉ tải sau khi xác nhận là dự án Java; các tính năng Java 17/21 phải xác nhận hỗ trợ phiên bản runtime trước |
| JavaScript | JavaScript, JS, ES6, ES module, CommonJS, quy chuẩn phong cách JS, kiểm tra mã JS, sửa ký tự toàn giác, JS nội tuyến PHP, window.open, thuộc tính sự kiện onclick | `javascript-development` | `code-generation`, `code-review`, `bug-diagnosis`, `api-design`, `software-project` | Chỉ tải sau khi xác nhận là dự án JS; dự án TypeScript do hệ thống kiểu của nó đảm nhận ràng buộc; phiên bản Node.js cần >= 15 (khuyên dùng 18+); khi JS viết nội tuyến trong tệp PHP phải đi thêm ba bước kiểm tra bắt buộc của "CMS / JS nội tuyến PHP" (ghép cặp dấu ngoặc kép / chốt đuôi features không rỗng cho window.open / kiểm tra Node toàn kho hàng loạt) |
| CMS / PHP | CMS, EmpireCMS, WordPress, ThinkPHP, tương thích PHP8, plugin, template | `cms-development` | `mysql-database`, `bug-diagnosis`, `code-generation` | Cấm sinh mã đặc thù framework trước khi xác nhận loại CMS |
| MySQL / Cơ sở dữ liệu | Cấu trúc bảng, SQL, chỉ mục, giao dịch, truy vấn chậm, EXPLAIN, di trú, hoàn tác | `mysql-database` | `cms-development`, `software-project` | Thao tác ghi bắt buộc phải xác nhận phạm vi ảnh hưởng và lộ trình hoàn tác trước |
| Frontend / Thị giác | UI, UX, trang web, responsive, thương hiệu, Banner, biểu tượng, xác minh trình duyệt | `frontend-design` | `code-generation`, `website-project`, `design-critique` | Xuất ràng buộc thiết kế trước, rồi mới vào triển khai |
| Đánh giá thiết kế | Đánh giá, critique, chấm điểm thiết kế, đánh giá heuristic, tải nhận thức, văn bản giao diện, UX writing, kiểm toán khả năng sử dụng, rà soát thiết kế, giúp tôi bắt lỗi | `frontend-design` | `design-critique`, `code-review` | Đánh giá là hoạt động chỉ đọc, xuất danh sách vấn đề phân cấp (P0-P3) trước, mặc định không viết lại thiết kế; khi còn P0/P1 chưa giải quyết không được tuyên bố "thiết kế đạt" |
| Tổng điều phối dự án | Tính năng hoàn chỉnh, bàn giao dự án, lên sàn, phát hành, vận hành, giám sát, kiểm tra định kỳ | `software-project` hoặc `website-project` | `task-decomposition-and-execution`, `doc-generation`, `production-readiness` | Chốt ranh giới, nghiệm thu và hoàn tác phát hành trước, rồi mới phân rã tác vụ |
| Bộ nhớ dự án | Bộ nhớ dự án, khôi phục ngữ cảnh, ghi nhận quyết định, đúc kết quy chuẩn, tiếp tục lượt trước | `project-memory-management` | reference của tác vụ chính hiện tại | Bộ nhớ dự án chỉ hỗ trợ tác vụ chính, không thay thế bàn giao tác vụ chính |
| Mô hình hóa miền | Hướng miền (DDD), mô hình hóa miền, bối cảnh giới hạn, aggregate root, sự kiện miền, ngôn ngữ thống nhất, tầng chống tham nhũng, mô hình hóa quy tắc nghiệp vụ phức tạp, cô lập hệ thống cũ | `domain-driven-design` | `software-project`, `spec-driven-development`, `architecture-decision` | Chỉ tải cho hệ thống nghiệp vụ phức tạp (nhiều miền con/thuật ngữ đa nghĩa/liên bối cảnh); script CRUD/trang marketing không tải để tránh thiết kế quá mức |
| Hệ thống phân tán | Giao dịch phân tán, CAP, tính nhất quán, Saga, TCC, 2PC, nhất quán cuối cùng, tính lũy đẳng, khóa phân tán, hướng thông điệp, hướng sự kiện, giao dịch liên dịch vụ | `distributed-systems` | `code-generation`, `architecture-decision`, `api-design` | Chỉ tải cho kịch bản liên dịch vụ/liên CSDL/hướng thông điệp; CRUD một máy một CSDL không tải để tránh thiết kế quá mức |
| Gỡ lỗi nguyên nhân gốc | Sửa bug, truy tìm báo lỗi, tái hiện vấn đề, thất bại hồi quy, RCA, debug, định vị sự cố production, "tại sao X không hoạt động" | `bug-diagnosis` | `root-cause-debugging`, `test-generation` | Tái hiện thất bại trước rồi mới sửa nguyên nhân gốc; sửa lỗi không có kiểm thử thất bại thì không khép kín; cấm vá triệu chứng |
| Điều hướng giai đoạn | Bước tiếp theo nên làm gì, hiện tại đang ở bước nào, giúp tôi nối lại, từ yêu cầu đến bàn giao, chạy trọn một lượt, sau khi lỗi nên quay lại bước nào | `dev-navigation` | `task-decomposition-and-execution`, `project-memory-management` | Chỉ chỉ đường không làm thay: không viết mã, không tạo artifact, không gọi kích hoạt kỹ năng con khác |
| Hồi cứu sự cố / SLO | Hồi cứu sự cố, lỗi trên môi trường thật, incident, SLO, ngân sách lỗi, error budget, tính khả dụng, ngưỡng cảnh báo, tốc độ đốt (burn rate) | `incident-review` | `root-cause-debugging`, `architecture-decision` | Hồi cứu không đổ lỗi; hồi cứu chưa chốt hạng mục hành động coi như chưa hoàn thành; SLO là quyết định nghiệp vụ |
| Mô hình hóa mối đe dọa / Chuỗi cung ứng | Mô hình hóa mối đe dọa, STRIDE, thiết kế bảo mật, bề mặt tấn công, kiểm toán phụ thuộc, an toàn chuỗi cung ứng, SBOM, npm audit, composer audit, rà soát thư viện bên thứ ba, đưa vào phụ thuộc, thêm phụ thuộc, phụ thuộc mới, cài gói, cài đặt gói xxx, đưa vào thư viện xxx | `threat-modeling` | `code-review`, `cms-development`, `mysql-database` | Mô hình hóa mối đe dọa là hoạt động thiết kế; rà soát trước khi đưa vào phụ thuộc; mối đe dọa rủi ro cao chưa giảm thiểu bắt buộc phải công bố tường minh |
| Sẵn sàng production / Phát hành | Kiểm tra trước khi lên sàn, sẵn sàng production, PRR, phát hành từng phần (gray release), canary, phát hành chia đợt, cổng phát hành, phương án hoàn tác | `production-readiness` | `incident-review`, `performance-benchmark`, `threat-modeling` | Không có phương án hoàn tác thì không lên sàn; chưa qua PRR không được cưỡng ép phát hành; phát hành tiệm tiến là lộ trình mặc định khi phát hành production |
| Chiến lược kỹ thuật / Tiến hóa | Lộ trình công nghệ, quy hoạch kỹ thuật, nợ kỹ thuật, sổ cái nợ kỹ thuật, nhịp độ trả nợ, nền tảng hóa, trung đài, thời điểm trừu tượng hóa, ngừng hỗ trợ, hạ tuyến, deprecated, cửa sổ tương thích, tiến hóa phiên bản | `technical-strategy` | `architecture-decision`, `engineering-metrics`, `tech-influence`, `project-memory-management` | Chỉ xuất tiêu chuẩn phán định và biểu mẫu; quyết định chiến lược cấp tổ chức và điều phối nguồn lực không thuộc phạm vi; "Bước tiếp theo" nếu không viết ra được điều kiện khởi động thì chuyển vào mục "Rõ ràng không làm" |
| Ảnh hưởng kỹ thuật / Đánh giá | RFC, đánh giá phương án kỹ thuật, đánh giá kiến trúc, tài liệu đánh giá, tiêu chuẩn kỹ thuật, quy chuẩn kỹ thuật, dự thảo quy chuẩn, thống nhất phương án, phương án liên nhóm, ý kiến đánh giá | `tech-influence` | `architecture-decision`, `ai-coding-governance`, `doc-generation`, `production-readiness` | Chỉ tạo vật phẩm mang nội dung (tài liệu) và hành động quy trình đánh giá; tài liệu thiếu "Phương án thay thế + Lộ trình hoàn tác" không được gửi đi đánh giá; không thay thế quyết định tổ chức |
| Đo lường hiệu suất / Chi phí | Hiệu suất nghiên cứu phát triển, DORA, chu kỳ bàn giao, tần suất triển khai, tỷ lệ thay đổi thất bại, MTTR, định lượng nợ kỹ thuật, dung lượng, chi phí, ROI, đầu tư thu hồi, kỳ hoàn vốn | `engineering-metrics` | `technical-strategy`, `performance-benchmark`, `incident-review`, `production-readiness` | Chỉ số chỉ dùng để định vị điểm nghẽn, cấm dùng để đánh giá hiệu suất cá nhân; phân công với SLO / đường cơ sở hiệu năng không tính trùng lặp; quy chuẩn đo chưa rõ thì không đưa ra con số |
| Đồ thị tri thức dự án / Phạm vi ảnh hưởng phụ thuộc | Thay đổi liên mô-đun, tiếp nhận dự án lạ, phân tích phụ thuộc, phạm vi ảnh hưởng, vẽ đồ thị phụ thuộc, quan hệ mô-đun, ai phụ thuộc vào ai | `project-knowledge-graph` | `task-decomposition-and-execution`, `code-review` | Đồ thị **chỉ là bộ tăng tốc**: không được bỏ qua bước kiểm tra lại bằng grep trước khi ra tay (G1/G2'/G3); tác vụ đơn giản / một tệp không tải |
| Lựa chọn công nghệ | Lựa chọn công nghệ, chọn giải pháp, tech stack, chọn framework, dùng framework nào, dùng thư viện nào, so sánh lựa chọn phương án | `tech-selection` | `architecture-decision`, `threat-modeling` | Chỉ đưa ra ứng viên và tiêu chuẩn đánh đổi; liên quan đến việc đưa vào phụ thuộc mới phải qua rà soát trước khi đưa vào của mô hình hóa mối đe dọa trước |
| Kiểm toán / Cải tạo thiết kế | Cải tạo trang sẵn có, kiểm toán UI, rà soát thiết kế, căn chỉnh bố cục, bóc tách trang (web scraping), phúc tra responsive | `design-audit` | `frontend-design`, `design-critique` | Kiểm toán thu thập bằng chứng trước rồi mới sửa theo đợt; chưa thu thập bằng chứng không được sửa thẳng style; khi chỉ đánh giá không viết lại thì đi theo `design-critique` |
| An toàn ứng dụng LLM | LLM, ứng dụng mô hình lớn, tiêm nhiễm prompt (prompt injection), RAG, vượt quyền gọi công cụ, đưa ứng dụng AI lên sàn | `llm-application-security` | `threat-modeling`, `code-review` | Chỉ tải cho ứng dụng có chứa LLM; an toàn hệ thống thông thường vẫn đi theo `threat-modeling` |
| Quản trị lập trình AI | Quy chuẩn lập trình AI, ranh giới cộng tác Agent, quy tắc AI của kho mã, cộng tác đa Agent, kiểm toán sản phẩm AI | `ai-coding-governance` | `code-readability-for-agents`, `code-review` | Chỉ định ra ranh giới hành vi và yêu cầu xác minh, không thay thế `code-review` |
| Khả năng đọc mã hướng Agent | Đặt tên tự giải thích, điểm vào ngữ cảnh, đơn trách nhiệm tệp, khả năng bảo trì bởi AI, dễ đọc cho Agent | `code-readability-for-agents` | `code-generation`, `code-review` | Chỉ tải cho kho mã có tần suất cộng tác AI cao; khả năng đọc thông thường đi theo `code-review` |
| Căn chỉnh phong cách mã / Phát triển thứ cấp | căn chỉnh phong cách, thống nhất phong cách mã, đặt tên không nhất quán, phong cách phát triển thứ cấp, phong cách template plugin, sao chép theo phong cách gốc | `style-alignment` | `code-generation`, `cms-development` | Bắt buộc lấy mẫu dự án gốc trước khi phát triển thứ cấp / sửa template; chỉ lùi về mặc định của kỹ năng khi không có tệp tham chiếu và phải ghi chú |

> Cột phối hợp là danh sách liệt kê ví dụ: thực tế mỗi lượt chỉ tải theo nguyên tắc "Ưu tiên hàng đầu + ≤2 phối hợp" lấy các mục liên quan nhất đến tác vụ hiện tại, cấm tải toàn bộ theo bảng (xem giới hạn tối đa tại "Kinh tế học tải và tập thực thi").

---

## Ma trận ưu tiên kỹ năng con

Khi đầu vào của người dùng khớp đồng thời nhiều kỹ năng con, định tuyến theo thứ tự ưu tiên sau:

| Tình huống | Kỹ năng con ưu tiên | Lý do |
| ------------------------------------------------------ | -------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| "Làm website/dựng trang/trang chủ doanh nghiệp/landing page" | Tổng điều phối dự án website | Dự án website cần bao phủ khởi tạo dự án, quy hoạch site, SEO, triển khai, nghiệm thu và vận hành trước khi phân rã thực thi |
| "Dịch vụ API/dịch vụ backend/công cụ CLI/script dữ liệu/dự án plugin/tính năng hoàn chỉnh" | Tổng điều phối dự án phần mềm | Dự án hoàn chỉnh không phải website cần bao phủ ranh giới, kiến trúc, xác minh, phát hành và bàn giao trước khi phân rã thực thi |
| "Xem giúp tôi đoạn mã này có vấn đề gì" | Đánh giá mã nguồn | Đánh giá tổng quát ưu tiên hơn tái cấu trúc chuyên biệt |
| "Đoạn mã này có mùi xấu/code smell" | Đề xuất tái cấu trúc | Từ khóa chuyên biệt kích hoạt kỹ năng chuyên biệt |
| "Sửa giúp tôi Bug này" | Chẩn đoán Bug | Ý định sửa lỗi rõ ràng ưu tiên hơn đánh giá |
| "Viết giúp tôi đoạn mã" + nhắc tới kiểm thử | Sinh mã nguồn | Sinh mã chính trước, rồi sinh kiểm thử (phối hợp Sinh mã nguồn → Sinh ca kiểm thử) |
| "Thiết kế API" + nhắc tới chọn công nghệ | Lựa chọn công nghệ | Chọn công nghệ trước khi thiết kế (phối hợp Lựa chọn công nghệ → Thiết kế API) |
| "Tái cấu trúc" + nhắc tới kiểm thử | Đề xuất tái cấu trúc | Tái cấu trúc trước, rồi bổ sung kiểm thử (phối hợp Đề xuất tái cấu trúc → Sinh ca kiểm thử) |
| "Viết tài liệu" + nhắc tới API | Sinh tài liệu | Tài liệu tổng quát ưu tiên hơn, phần chuyên biệt về API do Thiết kế API phối hợp |
| Bất kỳ kỹ năng con nào + "ghi lại quyết định" | Kỹ năng con hiện tại + Quản lý bộ nhớ dự án | Tác vụ chính ưu tiên, ghi nhớ là bước phụ trợ |
| "Phát triển thứ cấp CMS" + "viết mã" | Phát triển thứ cấp CMS + Sinh mã nguồn | Quy chuẩn CMS ưu tiên hàng đầu, sinh mã tuân thủ tầng truy cập dữ liệu và lằn ranh đỏ bảo mật của CMS |
| "EmpireCMS/WordPress" + "báo lỗi" | Chẩn đoán Bug | Từ khóa CMS khi kích hoạt Chẩn đoán Bug sẽ tự động tải các mẫu Bug phổ biến của CMS |
| "PHP" + "đánh giá mã nguồn" | Đánh giá mã nguồn + Phát triển thứ cấp CMS | Khi đánh giá mã PHP tự động bổ sung danh sách kiểm tra bảo mật CMS |
| "Laravel/Eloquent/Blade/artisan" + "viết mã/sửa tính năng" | Sinh mã nguồn + Tài liệu chuyên biệt Laravel | Quy ước framework Laravel ưu tiên hàng đầu, tải theo nhu cầu `laravel-development` |
| "Laravel/PHPUnit/Pest/Feature Test" + "kiểm thử" | Sinh ca kiểm thử + Tài liệu kiểm thử Laravel | Kiểm thử Laravel ưu tiên dùng Feature Test, Factory, Facade fake và assertion cơ sở dữ liệu |
| "Java/Spring Boot/MyBatis/JPA" + "viết mã/sửa tính năng" | Sinh mã nguồn + Tài liệu chuyên biệt Java | Quy tắc phân tầng, giao dịch, truy cập dữ liệu và xử lý ngoại lệ của Java/Spring ưu tiên hàng đầu, tải theo nhu cầu `java-development` |
| "Java/JVM/GC/thread pool/đồng thời" + "hiệu năng/tinh chỉnh" | Kiểm thử chuẩn hiệu năng + Tài liệu chuyên biệt Java | Vấn đề JVM và đồng thời bắt buộc thu thập bằng chứng về thời gian thực thi, GC, thread, heap hoặc connection pool trước |
| "Java/JUnit/Mockito/Spring Boot Test" + "kiểm thử" | Sinh ca kiểm thử + Tài liệu kiểm thử Java | Kiểm thử Java ưu tiên phân biệt unit test, slice test, integration test và test double cho phụ thuộc ngoài, tải theo nhu cầu `java-testing` |
| "JavaScript/ES6" + "viết mã/sửa tính năng" | Sinh mã nguồn + Tài liệu chuyên biệt JS | Quy tắc kiến trúc JS, hệ thống module, kiểm tra cú pháp JS ưu tiên hàng đầu, tải theo nhu cầu `javascript-development` |
| "JavaScript" + "đánh giá/kiểm tra/review" | Đánh giá mã nguồn + Tài liệu chuyên biệt JS | Khi đánh giá mã JS tự động tải quy chuẩn phong cách mã JS và quy trình kiểm tra chất lượng mã |
| "Kiểm tra mã JS/ký tự toàn giác/kiểm tra cú pháp/kiểm tra tương thích" | Tài liệu chuyên biệt JS | Tải quy trình 4 bước kiểm tra chất lượng mã (Kiểm tra phiên bản Node.js → Kiểm tra cú pháp → Sửa lỗi → Xác minh) |
| "MySQL/cơ sở dữ liệu/SQL/chỉ mục/truy vấn chậm/EXPLAIN" | Cơ sở dữ liệu MySQL | Cấu trúc dữ liệu, bảo mật SQL và vấn đề hiệu năng ưu tiên đi theo mẫu chuyên biệt cơ sở dữ liệu |
| "Tối ưu mã/tối ưu hiệu năng/tối ưu kiến trúc/N+1/cache/bất đồng bộ/nút cổ chai hiệu năng" | Kiểm thử chuẩn hiệu năng + Đánh giá mã nguồn | Quét tĩnh theo phản mẫu hiệu năng để định vị điểm nghi ngờ trước, sau đó dùng benchmark/profile/EXPLAIN để xác minh |
| "PHP/CMS" + "cơ sở dữ liệu/SQL" | Phát triển thứ cấp CMS + Cơ sở dữ liệu MySQL | Xác nhận tầng truy cập và tiền tố bảng của CMS trước, sau đó mới thiết kế SQL/chỉ mục/migration |
| "Triển khai/phát hành/lên production/rollback/vận hành/giám sát/cảnh báo/kiểm tra định kỳ" | Tổng điều phối dự án phần mềm + Sinh tài liệu + Sẵn sàng production (Phát hành/Rollback) | Yêu cầu thuộc nhóm phát hành vận hành bắt buộc xuất các bước phát hành, phương án rollback, chỉ số quan sát, cảnh báo và danh sách kiểm tra định kỳ; trước khi lên production phải qua PRR, phát hành đi theo lộ trình tăng dần (`production-readiness`) |
| "Frontend/trang/UI" + "thiết kế" | Thiết kế Frontend | Thị giác, tương tác, responsive và khả năng truy cập ưu tiên hơn việc viết mã trực tiếp |
| "Thương hiệu/Banner/biểu tượng/ảnh mạng xã hội" | Thiết kế Frontend | Yêu cầu tài sản thị giác do Thiết kế Frontend xuất đặc tả, phong cách, kích thước và tiêu chí nghiệm thu |
| "Thiết kế Frontend" + "viết mã" | Thiết kế Frontend + Sinh mã nguồn | Định nghĩa cấu trúc trang/trạng thái component/responsive trước, sau đó mới sinh mã triển khai |
| "Frontend/trang/UI" + "thẩm định/chấm điểm/bắt lỗi" | Thiết kế Frontend + Chuyên đề thẩm định thiết kế | Trang phức tạp/luồng trọng yếu đi qua 10 thấu kính + bảng điểm heuristic + kiểm toán tải nhận thức trước, xuất danh sách vấn đề phân cấp (`design-critique`) |
| "Nội dung giao diện/chữ trên nút/UX writing/nội dung trạng thái trống" | Thiết kế Frontend + Chuyên đề thẩm định thiết kế | Quy chuẩn nội dung UX ưu tiên hàng đầu: động từ hóa nút bấm, cấu trúc lỗi 3 bước, trạng thái trống có CTA, thuật ngữ nhất quán toàn trang (`design-critique` phần 3) |
| "Template CMS" + "thiết kế trang" | Thiết kế Frontend + Phát triển thứ cấp CMS | Ràng buộc đồng thời triển khai thị giác, biến template, thoát ký tự đầu ra và chiến lược cache |
| "Bảo mật Frontend/XSS/CSRF/CSP" | Thiết kế Frontend | Sản phẩm frontend bắt buộc vượt qua kiểm tra lằn ranh đỏ bảo mật: thoát ký tự đầu ra, Token, thông tin nhạy cảm không đưa vào frontend, quyền hạn API do backend chốt chặn |
| "spec/đồng bộ yêu cầu/đặc tả yêu cầu" | Phát triển hướng Spec | Trước khi lập trình bắt buộc đồng bộ đặc tả yêu cầu, sinh Scenario và tiêu chí nghiệm thu |
| "Phân rã tác vụ/thực thi theo Wave" | Phân rã và thực thi tác vụ | Yêu cầu phức tạp nên tách thành các tác vụ nguyên tử nhóm theo Wave, tránh vượt giới hạn trong một lần thực thi |
| "Karpathy/triết lý lập trình/ưu tiên tối giản" | Quy chuẩn lập trình Karpathy | Triết lý lập trình ưu tiên hơn triển khai cụ thể — suy nghĩ trước khi viết mã, tối giản trước khi toàn diện |
| "profiler/biểu đồ ngọn lửa/benchmark/cProfile/phân tích thời gian/phân tích bộ nhớ" | Kiểm thử chuẩn hiệu năng | Xác minh hiệu năng định lượng ưu tiên hơn suy đoán tĩnh của đánh giá mã nguồn |
| "review" + "hiệu năng" | Đánh giá mã nguồn + Kiểm thử chuẩn hiệu năng | Đánh giá tĩnh để phát hiện điểm nghi ngờ trước, sau đó dùng benchmark để xác minh định lượng |
| "Tái cấu trúc" + "chuẩn đối chiếu/so sánh" | Đề xuất tái cấu trúc + Kiểm thử chuẩn hiệu năng | Chạy baseline trước khi tái cấu trúc, chạy đối chiếu sau khi tái cấu trúc, lượng hóa lợi ích |
| "AJAX chống treo/Init-Step-Poll/tác vụ dài/polling" | Thiết kế API + Thiết kế Frontend + Phát triển thứ cấp CMS | Tác vụ dài bắt buộc định nghĩa hợp đồng giao diện Init/Step/Poll trước, sau đó mới triển khai polling ở frontend và xử lý theo lô ở CMS |
| "Thay đổi liên module/tái cấu trúc/đánh giá/tiếp nhận dự án lạ" + "phụ thuộc/phạm vi ảnh hưởng" | Đồ thị tri thức dự án + Kỹ năng con hiện tại | Tác vụ phức tạp (≥3 tệp) tra bao đóng phụ thuộc trên đồ thị trước (tiền điều kiện lập kế hoạch P1 Step2), trước khi sửa mã tra phạm vi ảnh hưởng ngược dòng (P2 Step3); đồ thị chỉ đóng vai trò bộ tăng tốc, trước khi động tay phải đối chiếu lại bằng grep (cổng cứng G1/G2'/G3) |
| "Sửa bug/truy vết báo lỗi" + yêu cầu xử lý triệt để | Chẩn đoán Bug + Vòng khép kín cứng gỡ lỗi nguyên nhân gốc | Tái hiện lỗi thất bại → danh sách giả thuyết → chỉ sửa nguyên nhân gốc → lưu test hồi quy vào kho, cấm vá triệu chứng (`root-cause-debugging`) |
| "Bước tiếp theo nên làm gì/hiện đang ở bước nào/xâu chuỗi giúp tôi" | Điều hướng giai đoạn | Chỉ xuất kết quả phát hiện giai đoạn và đề xuất bước tiếp theo, không viết mã không tạo artifact (`dev-navigation`) |
| "Hồi cứu sự cố/sự cố production/hồi cứu" | Hồi cứu sự cố + Vòng khép kín cứng gỡ lỗi nguyên nhân gốc | Dòng thời gian → tác động → nguyên nhân gốc → vòng khép kín hạng mục hành động, không đổ lỗi; chưa chốt hạng mục hành động coi như chưa hoàn thành (`incident-review`) |
| "SLO/ngân sách lỗi/tính sẵn sàng/ngưỡng cảnh báo" | Hồi cứu sự cố (phần SLO) | SLI thu thập được → quyết định nghiệp vụ SLO → quản trị ngân sách lỗi → cảnh báo tốc độ đốt ngân sách (`incident-review`) |
| "Mô hình hóa mối đe dọa/thiết kế bảo mật/STRIDE/bề mặt tấn công" | Mô hình hóa mối đe dọa | Vẽ DFD xác định ranh giới tin cậy → rà từng loại STRIDE → đưa giảm thiểu vào mã → công khai rõ các rủi ro cao chưa được giảm thiểu (`threat-modeling`) |
| "Kiểm toán phụ thuộc/chuỗi cung ứng/SBOM/đánh giá thư viện bên thứ ba" | Mô hình hóa mối đe dọa (phần chuỗi cung ứng) | Cổng kiểm duyệt trước khi đưa vào → khóa lockfile → audit định kỳ → đối chiếu SBOM và chữ ký (`threat-modeling`) |
| "Đưa phụ thuộc vào/thêm phụ thuộc/phụ thuộc mới/cài gói/cài đặt gói xxx/tích hợp thư viện xxx" | Mô hình hóa mối đe dọa (phần chuỗi cung ứng) | Qua cổng kiểm duyệt trước khi đưa vào (tác giả/mức độ duy trì/giấy phép/lỗ hổng đã biết) rồi mới cài, khóa lockfile (`threat-modeling`) |
| "Kiểm tra trước khi lên production/sẵn sàng production/PRR" | Đánh giá sẵn sàng production | Kiểm tra sáu chiều: khả năng quan sát/độ tin cậy/dung lượng/bảo mật/dữ liệu/quy trình; có hạng mục chặn thì không phát hành (`production-readiness`) |
| "Phát hành xám/canary/phát hành theo đợt/rollback" | Sẵn sàng production (phần phát hành tăng dần) | Canary/phát hành xám làm lộ trình mặc định → cổng tăng lưu lượng → viết sẵn điều kiện rollback → quan sát sau phát hành (`production-readiness`) |
| "Nợ kỹ thuật/nhịp độ trả nợ/khi nào trả nợ/nền tảng hóa/có nên trừu tượng hóa không" | Chiến lược kỹ thuật + Quyết định kiến trúc | Ghi sổ cái trước (kèm lãi suất) → sắp xếp theo hạn mức 20% → nền tảng hóa chỉ làm khi thỏa mãn đồng thời ba điều kiện; xác minh hồi quy sau khi trả nợ (`technical-strategy`) |
| "Viết RFC/thẩm định phương án kỹ thuật/tài liệu thẩm định/dự thảo quy chuẩn kỹ thuật" | Phương tiện ảnh hưởng kỹ thuật + Quyết định kiến trúc | RFC bảy phần (gồm phương án thay thế và rollback) + 8 câu hỏi bắt buộc trước khi thẩm định; thiếu phần 4/6 không được gửi thẩm định (`tech-influence`) |
| "Hiệu năng R&D/DORA/chu kỳ bàn giao/tỷ lệ thay đổi thất bại/MTTR/chi phí/ROI" | Đo lường hiệu năng | Đủ bốn chỉ số và ghi rõ mẫu số; chỉ số chỉ dùng để định vị nút cổ chai, cấm dùng cho đánh giá hiệu suất cá nhân (`engineering-metrics`) |

**Quy tắc loại trừ lẫn nhau**:

- Đánh giá mã nguồn vs Đề xuất tái cấu trúc: người dùng nói "vấn đề/khiếm khuyết/lỗ hổng" → Đánh giá mã nguồn; người dùng nói "mùi xấu/code smell/tái cấu trúc" → Đề xuất tái cấu trúc
- Chẩn đoán Bug vs Đánh giá mã nguồn: người dùng nói "báo lỗi/Bug/crash" → Chẩn đoán Bug; người dùng nói "đánh giá/kiểm tra/review" → Đánh giá mã nguồn
- Sinh mã nguồn vs Đề xuất tái cấu trúc: người dùng nói "triển khai/viết/sinh" → Sinh mã nguồn; người dùng nói "tái cấu trúc/tối ưu/sửa" → Đề xuất tái cấu trúc

---

## Quy tắc thứ tự phối hợp

- Dự án website: Tổng điều phối dự án website → Phát triển hướng Spec → Phân rã và thực thi tác vụ → Thiết kế Frontend/Phát triển thứ cấp CMS/Thiết kế API → Sinh mã nguồn → Đánh giá mã nguồn → Sinh ca kiểm thử → Sinh tài liệu → Quản lý bộ nhớ dự án
- Dự án phần mềm tổng quát: Tổng điều phối dự án phần mềm → Phát triển hướng Spec → Lựa chọn công nghệ/Thiết kế API/Cơ sở dữ liệu MySQL/Phát triển thứ cấp CMS → Phân rã và thực thi tác vụ → Sinh mã nguồn → Đánh giá mã nguồn → Sinh ca kiểm thử → Sinh tài liệu/Hướng dẫn triển khai vận hành → Quản lý bộ nhớ dự án
- Yêu cầu → Triển khai: Phát triển hướng Spec → Phân rã và thực thi tác vụ → Sinh mã nguồn → Đánh giá mã nguồn → Kiểm thử chuẩn hiệu năng → Sinh ca kiểm thử → Sinh tài liệu
- Trang → Triển khai: Thiết kế Frontend → Sinh mã nguồn → Đánh giá mã nguồn → Kiểm thử chuẩn hiệu năng → Sinh ca kiểm thử → Sinh tài liệu
- Thiết kế → Thẩm định: Thiết kế Frontend → Thẩm định thiết kế (10 thấu kính + bảng điểm heuristic + kiểm toán tải nhận thức + kiểm tra nội dung UX) → Sinh mã nguồn → Đánh giá mã nguồn
- Trang CMS → Triển khai: Phát triển thứ cấp CMS → Thiết kế Frontend (gồm xác minh trên trình duyệt) → Sinh mã nguồn → Đánh giá mã nguồn → Sinh ca kiểm thử
- Tính năng Laravel → Triển khai: Tài liệu chuyên biệt Laravel → Sinh mã nguồn/Thiết kế API/Cơ sở dữ liệu MySQL → Đánh giá mã nguồn → Sinh ca kiểm thử + Tài liệu kiểm thử Laravel → Sinh tài liệu
- Tính năng Java → Triển khai: Tài liệu chuyên biệt Java → Sinh mã nguồn/Thiết kế API/Cơ sở dữ liệu MySQL → Đánh giá mã nguồn → Sinh ca kiểm thử → Kiểm thử chuẩn hiệu năng/Sinh tài liệu
- Tính năng JS → Triển khai: Tài liệu chuyên biệt JS → Sinh mã nguồn/Thiết kế API → Đánh giá mã nguồn → Sinh ca kiểm thử → Sinh tài liệu
- Chất lượng mã JS → Xác minh: Tài liệu chuyên biệt JS (quy trình kiểm tra chất lượng mã) → Đánh giá mã nguồn → Sinh mã nguồn (sửa lỗi) → Tài liệu chuyên biệt JS (xác minh)
- Tối ưu mã → Xác minh: Đánh giá mã nguồn (phản mẫu hiệu năng) → Kiểm thử chuẩn hiệu năng (L0/L1/L2) → Cơ sở dữ liệu MySQL/Đề xuất tái cấu trúc → Sinh ca kiểm thử → Quản lý bộ nhớ dự án
- Quản trị → Đúc kết: Chẩn đoán Bug/Đề xuất tái cấu trúc → Đánh giá mã nguồn → Quy chuẩn lập trình Karpathy → Quản lý bộ nhớ dự án
- Sửa Bug → Vòng khép kín: Chẩn đoán Bug → Vòng khép kín cứng gỡ lỗi nguyên nhân gốc (tái hiện → giả thuyết → chỉ sửa nguyên nhân gốc → lưu test hồi quy vào kho) → Quản lý bộ nhớ dự án
- Sự cố → Quản trị: Hồi cứu sự cố → Vòng khép kín cứng gỡ lỗi nguyên nhân gốc → Sẵn sàng production (hồi cứu rollback/cổng kiểm soát) → Quản lý bộ nhớ dự án
- Thiết kế → Bảo mật: Phát triển hướng Spec/Thiết kế API → Mô hình hóa mối đe dọa → Đánh giá mã nguồn → Sinh mã nguồn → Sinh ca kiểm thử
- Phát hành → Bàn giao: Sẵn sàng production (PRR) → Phát hành tăng dần (canary/phát hành xám) → Hồi cứu sự cố (quan sát sau phát hành) → Quản lý bộ nhớ dự án
- Chiến lược → Tiến hóa: `technical-strategy` (lộ trình/sổ cái nợ kỹ thuật) → `tech-influence` (RFC truyền tải thông báo và giai đoạn chuyển đổi) → Sẵn sàng production (loại bỏ tính năng cũ đi theo lộ trình tăng dần) → Quản lý bộ nhớ dự án
- Hiệu năng → Quản trị: `engineering-metrics` (DORA + lãi suất nợ) → `technical-strategy` (sắp xếp ưu tiên và hạn mức 20%) → Quyết định kiến trúc (cân nhắc phương án trả nợ) → Quản lý bộ nhớ dự án
- Phương án → Thẩm định: Quyết định kiến trúc → `tech-influence` (RFC bảy phần) → Mô hình hóa mối đe dọa/Chuẩn hiệu năng (bằng chứng phạm vi ảnh hưởng) → Sẵn sàng production → Quản lý bộ nhớ dự án
- Dự án lạ → Nắm bắt tổng thể: Đồ thị tri thức dự án (P1 cấp toàn bộ bao đóng phụ thuộc cho plan) → Phân rã và thực thi tác vụ → Đánh giá mã nguồn → Quản lý bộ nhớ dự án

---

## Ánh xạ reference chuyên biệt

Các reference chuyên biệt sau đây chỉ đóng vai trò tài liệu phối hợp theo lĩnh vực được tải theo nhu cầu, **không đưa vào chỉ mục gọi tường minh `@định-danh-tiếng-Anh` và không tính vào tổng số kỹ năng con**. Khi định tuyến lĩnh vực khớp các định danh này, đọc đúng đường dẫn tệp thực tế theo bảng dưới, cấm tự suy đoán dựa trên định danh trần.

| reference chuyên biệt | Tệp |
| ------------------------ | ---------------------------------------- |
| `laravel-development` | `references/laravel-development.md` |
| `laravel-testing` | `references/laravel-testing.md` |
| `java-development` | `references/java-development.md` |
| `java-testing` | `references/java-testing.md` |
| `design-audit` | `references/design-audit.md` |
| `javascript-development` | `references/javascript-development.md` |
| `execution-safety` | `references/execution-safety.md` |
| `delivery-assurance` | `references/delivery-assurance.md` |
| `error-ledger` | `references/error-ledger.md` |
| `style-alignment` | `references/style-alignment.md` |
| `architecture-decision` | `references/architecture-decision.md` |
| `domain-driven-design` | `references/domain-driven-design.md` |
| `distributed-systems` | `references/distributed-systems.md` |
| `root-cause-debugging` | `references/root-cause-debugging.md` |
| `design-critique` | `references/design-critique.md` |
| `dev-navigation` | `references/dev-navigation.md` |
| `incident-review` | `references/incident-review.md` |
| `threat-modeling` | `references/threat-modeling.md` |
| `production-readiness` | `references/production-readiness.md` |
| `ai-coding-governance` | `references/ai-coding-governance.md` |
| `code-readability-for-agents` | `references/code-readability-for-agents.md` |
| `llm-application-security` | `references/llm-application-security.md` |
| `technical-strategy` | `references/technical-strategy.md` |
| `tech-influence` | `references/tech-influence.md` |
| `engineering-metrics` | `references/engineering-metrics.md` |
| `agent-reasoning-patterns` | `references/agent-reasoning-patterns.md` |

> Mục cuối bảng `agent-reasoning-patterns` thuộc giao thức suy luận (không thuộc reference chuyên biệt), tổng cộng có 25 mục chuyên biệt; khớp cách tính "25 reference chuyên biệt" trong README.
