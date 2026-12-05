# Phân rã và thực thi tác vụ

## Yêu cầu đầu vào

1. **Yêu cầu hoặc spec** (bắt buộc): Mô tả tính năng cần triển khai hoặc spec hiện có
2. **Mã nguồn hiện có** (tùy chọn): Các đoạn mã liên quan hoặc danh sách tệp
3. **Điều kiện ràng buộc** (tùy chọn): Giới hạn về thời gian, hiệu năng, phụ thuộc

## Quy trình thực thi

### Bước 1: Phân tích yêu cầu

- Hiểu rõ mục tiêu cốt lõi và ranh giới
- Không được ủy quyền việc thấu hiểu yêu cầu: Trước khi chia tách hoặc gọi Agent con, Agent chính phải tự xác nhận mục tiêu, ranh giới, tiêu chí nghiệm thu và các điểm rủi ro; Agent con chỉ được nhận tác vụ rõ ràng, không thể thay Agent chính phán đoán ý định thực sự của người dùng
- Nếu yêu cầu thuộc loại làm website/dựng trang/trang chủ doanh nghiệp/website CMS/trang marketing/đưa website lên mạng, hãy gọi `website-project` trước để xác nhận quy hoạch trang, SEO, triển khai, nghiệm thu và giai đoạn vận hành bảo trì, sau đó mới bước vào phân rã tác vụ
- Nếu yêu cầu thuộc loại dịch vụ API/dịch vụ backend/module quản trị/công cụ CLI/script dữ liệu/tác vụ tự động hóa/dự án plugin, hãy gọi `software-project` trước để xác nhận ranh giới, kiến trúc, dữ liệu/API, phát hành, rollback và giai đoạn bàn giao, sau đó mới bước vào phân rã tác vụ
- Nhận diện phụ thuộc ngầm (ví dụ: "hệ thống người dùng" phụ thuộc vào "bảng cơ sở dữ liệu đã tồn tại")
- Nhận diện điểm rủi ro (thuật toán phức tạp, tích hợp bên thứ ba, nút thắt hiệu năng)
- Nhận diện bề mặt kích hoạt bảo mật: dữ liệu đầu vào bên ngoài, phân quyền, cơ sở dữ liệu, tải lên tệp, API, thao tác quản trị, tác vụ dài, callback từ bên thứ ba

### Bước 2: Phân rã tác vụ nguyên tử

Chia nhỏ yêu cầu phức tạp thành 2-7 tác vụ nguyên tử (mỗi Wave 2-5 tác vụ). Mỗi tác vụ phải đáp ứng:

- **Đơn trách nhiệm**: Chỉ giải quyết một vấn đề rõ ràng
- **Hoàn thành độc lập**: Có thể hoàn tất trong một context window
- **Có thể kiểm chứng**: Có tiêu chuẩn hoàn thành rõ ràng
- **Có thể rollback**: Khi thất bại không ảnh hưởng đến các tác vụ khác
- **Có thể nghiệm thu bảo mật**: Tác vụ liên quan đến đầu vào/phân quyền/dữ liệu/tệp/API/thao tác quản trị bắt buộc phải có hạng mục kiểm tra bảo mật
- **Có thể ủy quyền**: Mục tiêu, đầu vào, đầu ra và tiêu chuẩn nghiệm thu của tác vụ đã rõ ràng; nếu vẫn cần phán đoán ý định người dùng hoặc ranh giới nghiệp vụ, phải quay lại Bước 1 để phân tích tiếp

**Cấu trúc tác vụ (định dạng XML)**:

```xml
<task type="auto|human-verify|decision">
  <name>[Tên tác vụ]</name>
  <files>[Danh sách tệp liên quan]</files>
  <action>
    [Các bước thực thi cụ thể]
  </action>
  <exit>
    [Kiểm tra đầu ra: tiêu chuẩn đánh giá khách quan khi hoàn thành bước này, có thể chạy/kiểm tra được, không viết câu sáo rỗng kiểu "xác nhận bình thường"]
  </exit>
  <verify>
    [Phương pháp kiểm chứng: lệnh kiểm thử/danh sách kiểm tra/xác nhận thủ công]
  </verify>
  <security>
    [Kiểm chứng bảo mật: SQL injection/XSS/CSRF/vượt quyền/tải lên tệp/deserialization/rò rỉ thông tin nhạy cảm; nếu không liên quan thì ghi "Không liên quan, lý do: ..."; **Cấm để trống**]
  </security>
  <rollback>
    [Hoàn tác/khôi phục: cách hoàn tác khi thất bại (khôi phục .bak/rollback transaction/thao tác đảo ngược); thao tác không thể đảo ngược phải gắn cổng xác nhận của người dùng]
  </rollback>
  <checkpoint>
    [Checkpoint: sau khi tác vụ này hoàn thành có cần ghi lại tiến độ/bằng chứng hay không (bắt buộc điền khi liên quan đến tác vụ hàng loạt hoặc tác vụ dài)]
  </checkpoint>
  <done>
    [Tiêu chuẩn hoàn thành: trạng thái nào được tính là hoàn tất]
  </done>
</task>
```

**5 yếu tố bắt buộc của mỗi mục tác vụ** (mỗi tác vụ phải thể hiện tường minh, thiếu một yếu tố cũng không được):

1. **Hành động**: Các bước rõ ràng có thể thực thi, cấm chỉ thị mơ hồ
2. **Kiểm tra đầu ra**: Tiêu chuẩn có thể phán định bước này đã xong (kết quả lệnh/assertion/xác nhận thủ công)
3. **Kiểm chứng bảo mật**: Rà soát từng bề mặt kích hoạt, không liên quan cũng phải ghi rõ lý do
4. **Hoàn tác**: Đường dẫn xử lý khi thất bại rõ ràng, ghi rõ có thể đảo ngược hay không thể đảo ngược
5. **checkpoint**: Đối với tác vụ hàng loạt/tác vụ dài, ghi lại tiến độ và bằng chứng sau khi hoàn thành mỗi lô

(Con số "2-7 tác vụ nguyên tử" ở trên chỉ tổng số tác vụ thông thường; Wave 1-6 bên dưới là các giai đoạn cố định của kiến trúc tác vụ dài, hai phần này không mâu thuẫn — bên trong mỗi Wave của tác vụ dài vẫn chia thành 2-5 tác vụ nguyên tử.)

**Phân rã chuyên biệt cho yêu cầu tác vụ dài**: Nếu yêu cầu có chứa "nhập/xuất hàng loạt/tạo trang tĩnh/xây dựng lại chỉ mục/thu thập đồng bộ/dọn bộ nhớ đệm/xử lý >3 giây hoặc >100 bản ghi", không được phân rã theo kiểu một endpoint một tác vụ, mà bắt buộc phải chia thành các Wave có thứ tự phụ thuộc theo mô hình `Init → Step → Poll`:

- **Wave 1 (Init)**: Kiểm tra phân quyền/CSRF/tham số, tạo bản ghi tác vụ, tính tổng số lượng → trả về `task_id`, `total`, `status=queued`
- **Wave 2 (Step)**: Mỗi lô 20-100 bản ghi, cập nhật tiến độ, lưu bền vững trạng thái, kiểm tra cờ hủy, đảm bảo tính lũy đẳng (dùng `last_id`/cursor để bảo đảm mỗi lô là duy nhất)
- **Wave 3 (Poll)**: Tra cứu trạng thái/tiến độ/lỗi, phát hiện tác vụ zombie (`running` vượt ngưỡng đánh dấu `failed` hoặc cho phép `resume`)
- **Wave 4 (Cancel)**: Đánh dấu hủy, Step đang chạy sẽ thoát nhẹ nhàng sau khi kiểm tra thấy cờ hủy ở lô tiếp theo
- **Wave 5 (Tương tác polling ở frontend)**: Các trạng thái `Init/Step/Poll/Done/Failed/Cancelled`, chu kỳ polling 800-2000ms, lối vào thử lại/hủy, hiển thị cảm nhận tiến độ
- **Wave 6 (Kiểm thử tác vụ dài)**: Bao phủ toàn diện Init/Step/Poll/thử lại khi lỗi/hủy/timeout/tính lũy đẳng

Giữa các Wave có quan hệ phụ thuộc (Step phụ thuộc bản ghi tác vụ của Init, Poll phụ thuộc tiến độ của Step) nên bắt buộc chạy tuần tự; các bề mặt kích hoạt bảo mật như phân quyền/CSRF/tệp/SQL phải ghi rõ phương pháp kiểm chứng trong `<security>` của mỗi Wave.

### Bước 3: Phân nhóm Wave

Phân nhóm tác vụ theo quan hệ phụ thuộc:

```
Wave 1 (song song, không phụ thuộc)
├── Task 1.1: [Tác vụ A]
└── Task 1.2: [Tác vụ B]

Wave 2 (phụ thuộc Wave 1)
├── Task 2.1: [Tác vụ C, phụ thuộc 1.1]
└── Task 2.2: [Tác vụ D, phụ thuộc 1.2]

Wave 3 (phụ thuộc Wave 2)
└── Task 3.1: [Tác vụ E, phụ thuộc 2.1 và 2.2]
```

**Nguyên tắc phân nhóm**:

- Tác vụ không có phụ thuộc → Cùng một Wave, có thể chạy song song
- Tác vụ có phụ thuộc → Wave kế tiếp, bắt buộc chạy tuần tự
- Tác vụ có khả năng xung đột tệp → Chạy tuần tự trong cùng Wave hoặc gộp thành một tác vụ
- Wave liên quan đến bề mặt kích hoạt bảo mật → Bắt buộc bố trí tác vụ kiểm chứng bảo mật hoặc đưa ra phương pháp kiểm chứng trong `<security>` của từng tác vụ liên quan

### Bổ sung Bước 3: Thực thi chuỗi tác vụ con hàng loạt (tác vụ hàng loạt không chờ xác nhận từng tác vụ con)

Khi chia tách nhiều tác vụ con/plan con, thực thi theo kỷ luật sau để tránh tình trạng "xong một cái lại hỏi một lần" gây tắc nghẽn:

```
☐ Tác vụ con tự chủ tiến hành: N tác vụ con tự hoàn thành lần lượt theo chuỗi phụ thuộc Wave, không tạm dừng từng tác vụ để chờ người dùng xác nhận
☐ Chỉ dừng ở cổng then chốt: Chỉ dừng lại hỏi khi xuất hiện điểm quyết định của người dùng (bất đồng phương án/thao tác không thể đảo ngược/liên quan đến bảo mật)
☐ Ghi CHECKPOINT mỗi 5 tệp: Tiến độ + bằng chứng đã kiểm chứng, sau khi nén ngữ cảnh vẫn có thể làm tiếp; đồng thời xuất dòng tiến độ `[PLAN-UPDATE] N/Tổng số` trong plan
☐ Ngưỡng lô: ≥3 tệp nhưng chưa tới 5 → checkpoint ngay; 1 tệp >200 dòng → tách riêng thành 1 lô; 1 tệp thất bại liên tiếp 2 lần → quay lại phân tích yêu cầu để đánh giá lại hoặc đánh dấu bỏ qua
☐ Một tác vụ con thất bại không kéo sập cả chuỗi: Tác vụ con thất bại sau khi rollback sẽ bỏ qua hoặc hạ cấp, các tác vụ còn lại tiếp tục, cuối cùng tổng hợp thống nhất
☐ Tổng hợp kết quả trình bày tập trung: Sau khi hoàn tất toàn bộ mới xuất một lần trạng thái hoàn thành/bằng chứng kiểm chứng/vấn đề tồn đọng của từng tác vụ con
```

**Yêu cầu phân cấp sơ đồ Mermaid** (bắt buộc kèm sơ đồ trong báo cáo phân rã):

- Tác vụ trung bình (≥3 bước và có nhánh rẽ/vòng lặp): Ít nhất 1 lưu đồ (`flowchart TD`)
- Tác vụ phức tạp (nhiều Wave / nhiều module / có song song và hoàn tác): Ít nhất 3 sơ đồ — luồng chính, quan hệ phụ thuộc, đường dẫn hoàn tác khi thất bại
- Lưu đồ bắt buộc phải chú thích: điều kiện rẽ nhánh, lối thoát khi thất bại, cạnh hoàn tác; cấm kiểu lưu đồ giả "chỉ có một đường thẳng không có nhánh rẽ"

**Mục con lưu trữ bằng chứng đo kiểm thực tế**: Bằng chứng kiểm chứng của báo cáo phân rã không được nằm rải rác trong hội thoại, mà bắt buộc phải lưu trữ tập trung vào mục con "Bằng chứng đo kiểm thực tế" của plan, liệt kê theo mã số tác vụ: lệnh + tóm tắt đầu ra + kết luận; dùng để Step 4 nghiệm thu và các phiên sau khôi phục trích dẫn trực tiếp.

### Phân cấp dự án lớn (P0/P1/P2) và chia Wave (≥10 tệp hoặc ≥500 dòng thêm mới)

```
P0 (Cấp chặn) → P1 (Cấp cốt lõi) → P2 (Cấp hoàn thiện)
Cấp trước đạt toàn bộ mới sang cấp sau. Bất kỳ mục P0 nào chưa đạt → tạm dừng + xuất lý do chờ xác nhận; không có phản hồi từ người dùng → quay lại lập kế hoạch lại; **mục P0 thất bại sau khi đánh dấu SKIP cấm đi tiếp sang P1** (chỉ khi người dùng chấp nhận rõ ràng mục SKIP mới được hạ cấp cho qua, và khi kết thúc bắt buộc phải công bố)
```

| Cấp độ | Định nghĩa | Điều kiện đi tiếp |
| --- | --- | --- |
| P0 | Cú pháp / Bảo mật / Toàn vẹn dữ liệu | Tất cả tệp vượt qua assert+lint |
| P1 | Logic chức năng / Tính đúng đắn nghiệp vụ | assert + kiểm thử hồi quy đầu cuối (HTTP dùng curl/Playwright; logic thuần dùng PHP CLI assert/`php -r`) |
| P2 | Chất lượng mã / Hiệu năng / Tài liệu | Rà soát lại từng tệp đạt yêu cầu |

**Chia Wave**: Wave = một lô triển khai có thể kiểm chứng độc lập. Ranh giới chọn một trong ba cách sau (dự án lớn mặc định theo ①): ① Ranh giới mức ưu tiên (cuối P{n}) ② Checkpoint mỗi 5 tệp ③ Một lát cắt tính năng có thể bàn giao (các tệp trong lát cắt phụ thuộc lẫn nhau, giữa các lát cắt không có phụ thuộc bán thành phẩm). Tại ranh giới Wave phải kích hoạt: checkpoint + đánh giá handoff.

**Ràng buộc cứng**: ① Agent con chỉ thu thập thông tin (tìm kiếm/kiểm toán/diff), cấm viết mã, cấm suy luận/quy nạp ngữ nghĩa; thất bại 2 lần liên tiếp → Agent chính tiếp quản; ② Agent chính chia theo tệp **sửa tuần tự theo từng lô**; ③ Thực hiện checkpoint ở cuối mỗi mức ưu tiên (cộng dồn cả mỗi 5 tệp + cuối mức ưu tiên); ④ Sau khi lập kế hoạch xong thì xuất tóm tắt chờ xác nhận (điểm xác nhận thủ công duy nhất của dự án lớn); không có phản hồi từ người dùng → giữ ở trạng thái "Đang lập kế hoạch", **không tự động chuyển sang chỉnh sửa**; ⚠️ Ngoại trừ ghi hàng loạt mang tính phá hủy/DDL/xóa tệp không phải tạm thời/ghi đè tệp không phải tạm thời, mặc định hủy theo cổng bảo mật; ⑤ Điểm chưa rõ thì gắn nhãn `[ASSUMPTION]` để tiếp tục.

### Đánh giá tiền điều kiện TDD (trước khi sửa mã ở Giai đoạn 3)

Chạm bất kỳ điều kiện nào sau đây đều phải đánh giá: ≥2 module liên kết / lưu trữ bền vững / mạng / nhạy cảm bảo mật / 1 tệp >200 dòng.

- **Có liên kết kiểm thử không**: Đã có PHPUnit/Pest (phpunit.xml+*Test.php) → tạo kèm `*Test.php`, E2E ưu tiên chạy qua bộ test suite.
- **Có liên kết rà soát không**: Nhạy cảm bảo mật/bù trừ transaction/khế ước API/điểm phân quyền → bố trí code-reviewer xem lại trước Giai đoạn 4.
- Ghi `[Đánh giá TDD] Có liên kết/Không liên kết + lý do`, nếu không liên kết phải ghi rõ lý do, cấm mặc định bỏ qua.

### Bước 4: Cô lập ngữ cảnh

Khi thực thi một tác vụ đơn lẻ, chỉ nạp ngữ cảnh cần thiết:

```
Ngữ cảnh tác vụ = {
  spec: [requirement và scenario liên quan],
  design: [quyết định kỹ thuật liên quan],
  files: [các tệp mà tác vụ này cần đọc hoặc ghi],
  decisions: [các quyết định lịch sử ảnh hưởng đến tác vụ này],
  previous_summary: [summary tác vụ của Wave trước đó]
}
```

Nếu nền tảng cho phép Agent con hoặc agent song song thực thi, bắt buộc phải dùng ngữ cảnh dạng tóm tắt ngắn gọn thay vì truyền toàn bộ lịch sử hội thoại:

```text
Bản tóm tắt ủy quyền = {
  task: [mục tiêu của một tác vụ duy nhất],
  background: [chỉ giữ lại bối cảnh liên quan trực tiếp đến tác vụ],
  files: [phạm vi tệp được phép đọc hoặc sửa],
  constraints: [giới hạn kỹ thuật/bảo mật/mã hóa/đầu ra],
  verify: [bằng chứng kiểm chứng bắt buộc phải trả về],
  forbidden: [module không được chạm vào, phạm vi không được mở rộng]
}
```

**Cấm nạp**:

- Mã nguồn của module không liên quan
- Chi tiết các tác vụ không liên quan đã hoàn thành
- Các thảo luận chưa chốt nhưng không liên quan
- Toàn bộ lịch sử trò chuyện hoặc log chưa được sàng lọc

> Cô lập ngữ cảnh đồng thời chịu ràng buộc của mục "Ranh giới Agent con (L0)" và "Độ tin cậy khi thực thi tác vụ dài (L0)" trong tài liệu này: tác vụ dài chỉ nạp ngữ cảnh cần thiết cho Wave hiện tại / tác vụ nguyên tử hiện tại, chi tiết của các Wave đã hoàn thành chỉ truyền qua `previous_summary`, không bơm ngược toàn bộ lịch sử hội thoại để tránh ô nhiễm ngữ cảnh dẫn đến phán đoán sai ở các Wave sau.

### Bước 5: Vòng khép kín thực thi và kiểm chứng

Sau khi mỗi tác vụ thực thi:

1. **Thực thi**: Hoàn tất chỉnh sửa mã nguồn theo action
2. **Tự kiểm thử**: Chạy phương pháp kiểm chứng trong verify
3. **Rà soát kết quả**: Đối chiếu kiểm tra từng hạng mục gồm mức độ hoàn thành mục tiêu, tính tuân thủ định dạng, độ chính xác thực tế, tính nhất quán ngữ cảnh, điều kiện biên và ràng buộc bảo mật; đầu ra của Agent con không được chuyển thẳng cho người dùng khi chưa rà soát lại
4. **Ghi lại summary**:

   ```
   ## Task Summary: [Tên tác vụ]

   **Trạng thái hoàn thành**: [Hoàn thành/Hoàn thành một phần/Thất bại]
   **Tệp đã sửa**: [Danh sách tệp]
   **Bằng chứng kiểm chứng**: [Lệnh/Phản hồi API/Kết quả kiểm thử/Xác nhận thủ công]
   **Độ tin cậy**: [Cao/Trung bình/Thấp, độ tin cậy thấp bắt buộc nêu rõ lý do]
   **Quyết định then chốt**: [Các quyết định đã đưa ra trong quá trình thực thi]
   **Giải trình sai lệch**: [Khác biệt so với plan và lý do]
   **Vấn đề tồn đọng**: [Các vấn đề chưa được giải quyết]
   ```

   **Gộp theo lô (chống phân mảnh từng tệp)**: Các Task Summary trong cùng một lô checkpoint (mỗi 5 tệp / mỗi Wave) được **gộp thành một bảng** để xuất — cột = 7 trường nêu trên, hàng = từng tệp / tác vụ nguyên tử trong lô này, xuất cùng lúc với `[CHECKPOINT]`, không xuất riêng 7 đoạn cho từng tệp nữa; mật độ tự kiểm thử từng tệp không giảm (mỗi tệp vẫn phải chạy verify), chỉ gộp lại cách thức ghi chép. Tệp đơn tách lô riêng hoặc lô cuối cũng gộp theo cách này.

5. **Kiểm chứng đạt**: Đánh dấu done, chuyển sang tác vụ tiếp theo
6. **Kiểm chứng thất bại**: Sửa lỗi hoặc rollback, thực thi lại

### Bước 6: Ghi vào bộ nhớ dự án

Sau khi toàn bộ Wave thực thi xong, lưu kết quả thực thi tác vụ và các quyết định then chốt vào bộ nhớ dự án (xem `project-memory-management.md`):

- Tổng hợp summary của từng tác vụ, tạo báo cáo thực thi tổng thể (mẫu Session Summary)
- Ghi lại các quyết định then chốt và sai lệch trong quá trình thực thi (mẫu Decision Record): như điều chỉnh chia tách tác vụ, thay đổi quan hệ phụ thuộc
- Ghi lại các ràng buộc và quy chuẩn dự án mới phát hiện (mẫu Convention Capture): như quy ước tổ chức tệp, quy tắc ranh giới module

## Định dạng đầu ra

````
## Báo cáo phân rã tác vụ

### Tổng quan yêu cầu
[Tóm tắt trong một câu]

### Danh sách tác vụ

#### Wave 1 (song song)
```xml
<task type="auto">
  <name>...</name>
  <files>...</files>
  <action>...</action>
  <verify>...</verify>
  <security>...</security>
  <done>...</done>
</task>
```

#### Wave 2 (phụ thuộc Wave 1)

...

### Đề xuất thực thi

- Ưu tiên thực thi Wave 1, triển khai song song
- Đợi Wave 1 hoàn thành toàn bộ rồi mới bắt đầu Wave 2
- Kiểm chứng ngay sau khi mỗi tác vụ hoàn thành

### Điểm rủi ro

- [Rủi ro 1 và biện pháp giảm thiểu]

````

## Tiêu chuẩn chất lượng

- Mỗi tác vụ phải có thể hoàn thành trong một context window đơn lẻ (khuyến nghị không vượt quá 200 dòng mã thay đổi)
- Mỗi tác vụ phải có phương pháp verify rõ ràng, không được kiểu "trông có vẻ đúng là được"
- Phân nhóm Wave phải ghi chú rõ ràng quan hệ phụ thuộc
- Tác vụ liên quan đến dữ liệu đầu vào bên ngoài, phân quyền, cơ sở dữ liệu, tải lên tệp, API, thao tác quản trị, tác vụ dài, callback từ bên thứ ba bắt buộc phải ghi rõ phương pháp kiểm chứng bảo mật
- Kiểm chứng bảo mật không được chỉ ghi "đã kiểm tra", mà phải chỉ rõ rủi ro cụ thể: SQL injection, XSS, CSRF, vượt quyền, tải lên tệp, deserialization, rò rỉ thông tin nhạy cảm
- Thẻ `<security>` cấm để trống: nếu liên quan đến bề mặt kích hoạt bảo mật phải ghi rõ phương pháp kiểm chứng, nếu không liên quan phải ghi rõ lý do
- Summary của tác vụ phải ghi lại sai lệch, không được giả vờ mọi thứ diễn ra đúng kế hoạch
- Tác vụ thất bại phải giải thích nguyên nhân, không được âm thầm bỏ qua
- Đầu ra của Agent con hoặc tác vụ song song phải được Agent chính rà soát lại mới được tính vào mức độ hoàn thành, không được đánh đồng "đã trả về kết quả" với "đã kiểm chứng hoàn thành"
- Ưu tiên "cắt dọc" (tính năng đầu cuối) thay vì "phân tầng ngang" (toàn bộ model → toàn bộ API)

## Cơ chế hoàn tác khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu hoàn tác | Lộ trình leo thang khi không thể khôi phục |
| ---------------------- | ----------------------------------------------- | --------------------------------------- | ------------------------------------------- |
| Bước 1: Phân tích yêu cầu | Ranh giới yêu cầu không rõ, phụ thuộc ngầm chưa được nhận diện | Phân rã dựa trên thông tin đã biết, ghi chú "Phụ thuộc chờ xác nhận" | Xuất danh sách làm rõ yêu cầu, chờ người dùng bổ sung |
| Bước 2: Phân rã tác vụ nguyên tử | Số lượng tác vụ vượt quá dung lượng một context window | Chia theo module/miền tài nguyên thành nhiều tập Wave | Đề xuất tách thành nhiều phiên phát triển theo Spec độc lập |
| Bước 3: Phân nhóm Wave | Tồn tại phụ thuộc vòng giữa các tác vụ | Nhận diện vòng lặp và gộp thành một tác vụ, hoặc đưa vào trạng thái trung gian | Xuất đồ thị phụ thuộc, đề xuất tách rời ở tầng kiến trúc |
| Bước 4: Cô lập ngữ cảnh | Ngữ cảnh tác vụ bị ô nhiễm chéo giữa các Wave | Ép đặt lại context, chỉ nạp previous_summary | Ghi chú "Cô lập ngữ cảnh thất bại", đề xuất người dùng tiếp quản thủ công |
| Ủy quyền thực thi | Agent con nhận toàn bộ hội thoại, mục tiêu mơ hồ hoặc thiếu tiêu chí nghiệm thu | Thu hồi tác vụ, viết lại bản tóm tắt ủy quyền rồi mới thực thi | Ghi chú "Lỗi ranh giới ủy quyền", Agent chính phân tích lại tác vụ |
| Bước 5: Vòng khép kín thực thi và kiểm chứng | Kiểm chứng thất bại liên tiếp 3 lần | Tạm dừng thực thi, xuất phân tích sai lệch | Đánh dấu tác vụ là "Bị chặn", xuất danh sách điểm chặn chuyển giao cho người dùng |
| Bước 6: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất báo cáo thực thi và các quyết định ra tệp cục bộ | Ghi chú "Kết quả thực thi chưa được lưu vào bộ nhớ", nhắc người dùng tự lưu thủ công |


> Tiêu chuẩn thống nhất về số lần thử lại xem tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các hạng mục khác biệt (mục tiêu hoàn tác / lộ trình leo thang).

## Ranh giới Agent con (L0)

Khi kích hoạt Agent con, các ranh giới sau đây tuyệt đối không được vượt qua: **Loại tìm kiếm & thu thập** chỉ trả về `tệp:số dòng + nguyên văn`, cấm suy luận quy nạp; **Loại thực thi** chỉ được viết mã khi có ủy quyền từ Agent chính và đã rà soát ranh giới; **Loại rà soát** chỉ xuất danh sách vấn đề. Lệnh cấm cốt lõi: cấm tự ý sửa mã (việc viết mã phải do Agent chính tự viết hoặc qua rà soát có ủy quyền), phương án phải được Agent chính rà soát mới được triển khai, Agent con không kế thừa các thiết luật của kỹ năng này. Trước khi ủy quyền, Agent chính bắt buộc phải xuất mục tiêu/ranh giới/tiêu chí nghiệm thu trước; nếu ủy quyền khi chưa xuất sẽ kích hoạt chế độ lỗi để thu hồi tác vụ. Agent con không được thực hiện ghi cơ sở dữ liệu/cấu hình production/thay đổi phân quyền/xử lý thông tin xác thực/vượt cổng bảo mật. Sau khi trả về kết quả, Agent chính phải chạy kiểm chứng; nếu chưa kiểm chứng mà đã chuyển lời lại thì bị coi là chưa hoàn thành.

**Kỷ luật toàn chuỗi ủy quyền (Trước ủy quyền / Đang thực thi / Thu hồi / Đánh giá hoàn thành)**:

- **Trước ủy quyền (thiếu một điều kiện cũng không giao)**: ① Ngưỡng cấp phép tường minh — chỉ dùng agent con khi người dùng / tệp quy tắc / kỹ năng yêu cầu; ② Chỉ giao tác vụ có ranh giới rõ và kiểm chứng độc lập được, nếu không thì tự làm cục bộ; ③ Prompt tự đầy đủ 3 yếu tố — viết đủ mục tiêu / ranh giới / tiêu chí nghiệm thu, quy ước then chốt viết thẳng vào prompt, cấm giả định agent con tự mang theo đầy đủ quy ước (agent con chỉ nhận được phiên bản ngữ cảnh đã nén); ④ Kiểm tra tái sử dụng trước khi tạo mới — nếu đã có agent con cùng loại có thể tiếp nối thì không khởi tạo mới; ⑤ Các agent con độc lập phải gửi đồng thời song song trong cùng một thông điệp, nếu không sẽ suy biến thành tuần tự.
- **Đang thực thi**: ⑥ Chạy nền là mặc định, chỉ chạy tiền cảnh khi "hành động tiếp theo phụ thuộc ngay lập tức vào kết quả và không còn việc khác để làm"; ⑦ Công việc đã ủy quyền thì không tự chạy lại lần nữa, chờ kết quả; ⑧ Khi chờ phải dùng cơ chế chờ dài, cấm polling liên tục gây tốn tài nguyên và cấm hỏi dồn kiểu "làm xong chưa".
- **Thu hồi (chống ngụy tạo, bắt buộc tiêu hóa)**: ⑨ **Cấm bịa đặt hoặc dự đoán kết quả của agent con chưa hoàn thành** — thông báo hoàn thành không bao giờ do Agent chính tự viết ra; ⑩ Kiểm tra từng kết quả song song một, không kiểm tra mẫu; ⑪ Chỉ khi kết quả được tiếp thu vào kết luận mới tính là hoàn tất ủy quyền; ⑫ Các nhận định được tiếp nhận phải kèm bằng chứng hoặc ghi nhãn tường minh là suy luận; ⑬ Báo cáo của agent con phải do Agent chính tiêu hóa rồi diễn đạt lại, không chuyển thẳng tới người dùng.
- **Đánh giá hoàn thành (chống hoàn thành giả)**: ⑭ Danh sách 4 điều cấm — kiểm thử thất bại / triển khai chưa trọn vẹn / còn lỗi chưa giải quyết / không tìm thấy phụ thuộc → cấm đánh dấu hoàn thành, giữ trạng thái đang thực hiện và tạo mới tác vụ bị chặn; ⑮ Thất bại lặp lại = sửa nguyên nhân gốc rễ, không giới hạn số vòng; ⑯ Cạn kiệt ngân sách hoặc ngữ cảnh ≠ hoàn thành; ⑰ Lưu trữ trạng thái kết thúc cần người dùng xác nhận (tác vụ mà thông điệp mới nhất là phát ngôn của Agent không được tính là xong).
- **Chuỗi xử lý ngoại lệ**: Phiên con mất liên lạc / đã ngắt kết nối → ngắt trước → sau đó gửi tin nhắn chuyển hướng → lưu trữ cần người dùng xác nhận.

**Ba nhãn độ tin cậy dữ liệu từ agent con (tiêu chí phía tiếp nhận)**: Dữ liệu do agent con trả về phải được gắn nhãn theo cấp — `[Nguyên văn] tệp:số dòng:nội dung nguyên văn` (cấp duy nhất được tin cậy trực tiếp) / `[Cắt ngắn] từ khóa tìm kiếm khớp ≥N(limit=L)` (cấp mẫu thử, cấm dùng để bảo chứng kết luận phủ định) / `[Không khớp] công cụ+từ khóa tìm kiếm+phạm vi+số kết quả khớp xuyên phạm vi` (cấm kết luận trơn "không có X"). Quy tắc tiếp nhận của Agent chính: kết luận rà soát chỉ được trích dẫn cấp `[Nguyên văn]`; cấp `[Cắt ngắn]`/`[Không khớp]` phải được kiểm tra lại và nâng cấp mới được trích dẫn.

**Cơ chế kiểm tra xác suất và hủy bỏ toàn bộ (ngưỡng cứng phía tiếp nhận)**: Trước khi rà soát trích dẫn dữ liệu từ agent con, phải kiểm tra ngẫu nhiên ≥1 mục `[Nguyên văn]` (`Read` đối chiếu từng chữ theo số dòng + nội dung); chỉ cần một mục không khớp → hủy bỏ toàn bộ báo cáo để giao lại hoặc Agent chính tự tra cứu trực tiếp; mọi kết luận dạng "không có tham chiếu/có thể xóa" đều lấy đầu ra quét mã chết làm chuẩn, kết luận grep tự kèm của agent con không có giá trị.

**Chống lặp tìm kiếm và điều kiện dừng (L1)**: Cùng một truy vấn tìm kiếm (query/từ khóa tìm kiếm/tổ hợp tham số) **liên tiếp 2 lần không có thông tin mới phải đổi hướng ngay**, cấm thử lại y nguyên lần thứ 3; cách đổi phải **khác biệt về bản chất** (từ ngắn hơn/từ đồng nghĩa/đổi công cụ/đổi thư mục/đổi góc nhìn), không chỉ đổi tham số. Mỗi vòng tìm kiếm phải giải quyết một thông tin còn thiếu từ vòng trước; nếu không có mục tiêu cụ thể thì **dừng hướng đó ngay**, cấm "tìm kiếm chỉ để tiếp tục dùng công cụ".

**Chế độ giải thích/bổ sung tài liệu (tiêm thiết luật khi ủy quyền agent con)**: Dạng tìm kiếm (dựa trên code-explorer chỉ thu thập nguyên văn) được Agent chính tiếp nhận trực tiếp; dạng giải thích/tài liệu sinh tự động có thể cho qua, nhưng kết luận phải do Agent chính rà soát lại và prompt giao việc phải tiêm các thiết luật sau: ① Thiết luật phiên bản (phiên bản cao chỉ dùng để tham chiếu ngữ nghĩa, cấm sao chép nguyên hàm/chữ ký sang mục tiêu phiên bản thấp); ② Thiết luật môi trường (kết luận ở môi trường thử nghiệm cấm suy rộng ra production); ③ Cấm động vào các đánh đổi hiệu năng hiện có (chỗ được neo `@decision` hoặc rõ ràng là đánh đổi có chủ đích, cấm sửa như bug); ④ Cấm trích dẫn nội dung trang chủ chính thức theo trí nhớ; khi cần lấy dữ liệu thực tế phải dùng công cụ thu thập khả dụng của phiên đó để gọi HTTP tường minh và khai báo nguồn.

## Độ tin cậy khi thực thi tác vụ dài (L0)

Tác vụ dài phải bảo đảm có thể khôi phục giữa chừng và có sản phẩm đầu ra đáng tin cậy khi kết thúc (tạo thành giao thức hai tầng cùng với Init→Step→Poll ở phía sản phẩm).

- **Giới hạn số vòng chỉ ràng buộc một Wave đơn lẻ**: "Số vòng tối đa an toàn = 6" không cộng dồn qua các Wave. Tác vụ lớn cần chia Wave + làm tiếp xuyên phiên qua `handoff.md`; sản phẩm của các Wave đã kiểm chứng không bị hoàn tác về 0.
- **Checkpoint định kỳ**: Sau khi hoàn thành mỗi Wave hoặc tích lũy 5 tác vụ nguyên tử, ghi xuống `.ai-memory/handoff.md` 5 trường checkpoint: `Mục đã hoàn thành(kèm bằng chứng kiểm chứng)` / `Tệp liên quan` / `Mục chưa hoàn thành(bước tiếp theo)` / `Mục bị chặn` / `Căn chỉnh mục tiêu` (đọc lại phần `## Mục tiêu` của plan và dòng `Mục cấm` trong "Điểm rủi ro", ghi chú từng mục là nhất quán hay chệch hướng; nếu chệch hướng thì ghi ngay vào `## Điểm gián đoạn` của plan và tạm dừng hướng đó). Làm tiếp tần suất cao ở cấp Wave có thể dùng bản rút gọn 4 trường (lược bỏ Căn chỉnh mục tiêu, xem `project-memory-management.md`). Mục đích: làm tiếp không mất mát sau khi nén ngữ cảnh hoặc gặp sự cố.
- **Khôi phục sau khi nén (L1)**: Hành động đầu tiên sau khi phiên bị nén = đọc `## Điểm gián đoạn` của plan + checkpoint gần nhất, bỏ qua theo "Mục đã hoàn thành", làm tiếp từ "Mục chưa hoàn thành"; khi không có plan thì đọc `.ai-memory/handoff.md`; cấm dựa vào bản tóm tắt sau nén để suy đoán tiến độ (bản tóm tắt chưa qua đối chiếu mã thực tế không được tính làm bằng chứng).
- **Đối soát kế hoạch - thực tế (L1)**: Mỗi lần checkpoint phải đối chiếu danh sách tệp trong plan với thay đổi thực tế — thêm/xóa ngoài kế hoạch phải cập nhật ngay vào danh sách và ghi rõ lý do; tích lũy quá 1 lô không khớp sẽ phán định là trôi dạt kế hoạch, quay lại Bước 2 rà soát lại. Mục đích: ngăn ngừa tình trạng "tiếp tục triển khai theo danh sách cũ".
- **Tiến độ có thể kiểm chứng ở hai tầng**: Tầng hệ thống có bằng chứng kiểm chứng riêng cho Init/Step/Poll/Cancel/thử lại khi lỗi/phát hiện zombie; tầng Agent mỗi tác vụ nguyên tử xuất ra Task Summary tự kiểm tra (trạng thái/tệp/bằng chứng/độ tin cậy/sai lệch/tồn đọng), chưa qua rà soát lại không được tính vào mức độ hoàn thành.
- **4 yếu tố của sản phẩm bàn giao đáng tin cậy**: ① Danh sách đã hoàn thành (mỗi mục kèm bằng chứng kiểm chứng) ② Các mục chưa kiểm chứng/hạn chế đã biết (không được che giấu) ③ Chi tiết thất bại một phần (thành công/thất bại theo lô, có thể resume hay không, nguyên nhân thất bại) ④ Bước tiếp theo (hành động và đầu vào để làm tiếp).
- **Phòng ngừa ô nhiễm ngữ cảnh**: Chỉ nạp ngữ cảnh cần thiết cho Wave/tác vụ nguyên tử hiện tại, Wave đã hoàn thành chỉ truyền qua `previous_summary`.
- **Kỷ luật quan sát và lập lịch (tác vụ chạy nền / chờ bên ngoài)**: ① Bộ lọc / điều kiện hoàn thành phải bao phủ **mọi trạng thái kết thúc** (thành công / thất bại / hủy / timeout) — "Nếu tiến trình sập ngay lúc này, điều kiện của tôi có kích hoạt không? Nếu không thì nới lỏng ra", thà dư nhiễu còn hơn bỏ sót crashloop; ② Thông báo một lần dùng "lệnh chạy nền + vòng lặp điều kiện", cấm dùng lệnh không bao giờ thoát thay cho thông báo hoàn thành một lần; ③ Chu kỳ polling lấy theo tốc độ biến đổi trạng thái thực tế (API từ xa ≥30s, cục bộ 0.5-1s), cấm chạy rỗng tần suất cao, cấm đánh thức chỉ để giữ ấm bộ nhớ đệm; ④ Bản ghi bị thiếu **không chứng minh** là "chưa xảy ra" (kích hoạt bị từ chối / tiền kiểm thất bại không tạo ra dòng dữ liệu) → phải kiểm tra lại trạng thái của bản thể, cấm lấy lý do "trong nhật ký không có" để khẳng định "chưa xảy ra".
- **Giao thức thực thi không điểm dừng (tác vụ dài mặc định không tạm dừng để xin ý kiến)**: Tác vụ dài chỉ dừng lại chờ người dùng trong **3 loại** tình huống — ① Hành động phá hủy / liên quan bảo mật / không thể hoàn tác (đi qua cổng bảo mật); ② Phương án mơ hồ và **không có lựa chọn khuyến nghị đã kiểm chứng** (nếu đã có lựa chọn khuyến nghị được đo kiểm thực tế thì triển khai theo đó và ghi nhãn giả định); ③ Đầu vào bắt buộc do người dùng cung cấp (thông tin xác thực / quy chuẩn nghiệp vụ / quyết định bên ngoài). **Checkpoint, báo cáo tiến độ, chuyển giai đoạn, kết thúc phiên nhất loạt chỉ ghi ra đĩa chứ không yêu cầu xác nhận** (`handoff.md` / `_plan.md` / `[CHECKPOINT]` là hành động ghi nhận, không phải điểm dừng); giữa các Wave và tác vụ con không chờ xác nhận từng đoạn (đồng bộ với mục "Thực thi chuỗi tác vụ con hàng loạt"). **Không dừng ≠ miễn cổng kiểm soát**: cổng bảo mật, xác nhận không thể đảo ngược, công bố các mục chưa kiểm chứng vẫn thực thi bình thường; nếu thực sự phải dừng thì trong báo cáo kết thúc phải chỉ rõ nguyên nhân và ảnh hưởng còn lại.

---
## Reference liên quan

- **website-project** (Tổng kiểm soát dự án website) — Trước khi phân rã yêu cầu xây dựng website, cần định nghĩa trước đầy đủ các giai đoạn vòng đời và danh sách bàn giao phát hành
- **software-project** (Tổng kiểm soát dự án phần mềm) — Trước khi phân rã dự án hoàn chỉnh không thuộc loại website, cần định nghĩa trước phạm vi ranh giới, kiến trúc, kiểm chứng, phát hành và danh sách bàn giao
- **spec-driven-development** (Phát triển hướng Spec) — Trước khi phân rã, dùng `spec-driven-development` để đảm bảo các yêu cầu đã được thống nhất
- **api-design** (Thiết kế API) — Trước khi phân rã tác vụ loại API/service, cần định nghĩa trước hợp đồng giao diện (interface contract), xác thực, mã lỗi và phân trang
- **frontend-design** (Thiết kế Frontend) — Trước khi phân rã tác vụ trang/tương tác trang quản trị, cần định nghĩa trước component, trạng thái (state), thiết kế đáp ứng (responsive) và kiểm chứng trên trình duyệt
- **cms-development** (Phát triển tùy biến CMS) — Trước khi phân rã tác vụ phát triển tùy biến CMS/PHP, cần xác nhận trước tầng truy cập CMS, điểm vào plugin và tính tương thích
- **mysql-database** (Cơ sở dữ liệu MySQL) — Trước khi phân rã tác vụ cơ sở dữ liệu/SQL, cần định nghĩa trước cấu trúc bảng, chỉ mục (index), giao dịch (transaction), migration và rollback
- **code-generation** (Sinh mã nguồn) — Mỗi task có thể dùng `code-generation` để triển khai mã nguồn cụ thể
- **code-review** (Đánh giá mã nguồn) — Sau khi hoàn thành mỗi task, dùng `code-review` để kiểm tra chất lượng
- **test-generation** (Sinh kịch bản kiểm thử) — Sau khi hoàn thành mỗi Wave, bổ sung các bài kiểm thử luồng chuẩn, ngoại lệ, biên, hồi quy, bảo mật, hiệu năng và tác vụ chạy dài
- **doc-generation** (Sinh tài liệu) — Trước khi bàn giao, tạo README, tài liệu API, hướng dẫn triển khai và hướng dẫn sử dụng
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại task summary và các quyết định vào bộ nhớ dự án
