# Vòng lặp khép kín cứng gỡ lỗi tận gốc (Root-Cause Debugging)

> **Định vị**: Chuyên mục này là **tầng kỷ luật vòng lặp khép kín cứng** của `bug-diagnosis`. `bug-diagnosis` phụ trách "định vị nguyên nhân gốc + đưa ra phương án sửa lỗi"; chuyên mục này phụ trách biến quy trình 「tái hiện lỗi trước → danh sách giả thuyết → chỉ sửa nguyên nhân gốc → xác minh hồi quy → lưu test vào repo」 thành vòng lặp khép kín không thể bỏ qua. Hai phần được nạp phối hợp: trước khi kết luận chẩn đoán đưa ra phương án, phải đi qua cổng kiểm soát xác định nguyên nhân gốc và vòng lặp khép kín của chuyên mục này.
> **Kích hoạt**: Sửa Bug, truy vết báo lỗi, tái hiện sự cố, lỗi hồi quy, định vị sự cố production, "tại sao X không hoạt động", `RCA`, `debug`. Mọi trường hợp bước vào quy trình chẩn đoán Bug đều tự động nạp chuyên mục này làm kỷ luật phối hợp.
> **Thiết luật**: **Chưa rõ nguyên nhân gốc thì không sửa**. Cấm vá triệu chứng (symptom patch), cấm kiểu "lần này không báo lỗi nữa là coi như sửa xong".

## Bước 1: Thu thập Triage (Bắt buộc trước mọi thao tác sửa lỗi)

Trước khi bắt tay vào làm, phải thu thập đầy đủ thông tin hiện trường; nếu thiếu mục then chốt (đặc biệt là điểm bắt đầu tái hiện / triệu chứng), hỏi thẳng người dùng, tuyệt đối không tự ý suy đoán:

```
## Triage

- **Symptom**: Hiện tượng người dùng mô tả, gói gọn trong một câu
- **Expected**: Trạng thái bình thường lẽ ra phải như thế nào
- **Điểm bắt đầu Repro**: Lệnh / đầu vào / URL / thao tác kích hoạt
- **Environment**: OS / runtime / phiên bản dependency liên quan (chỉ liệt kê những phần có thể liên quan đến Bug)
- **First seen**: Bắt đầu xuất hiện từ khi nào / liên quan đến những thay đổi gần đây nào
- **Severity**: Chặn luồng (blocker) / ảnh hưởng chức năng / lỗi hiển thị nhỏ
```

**Điểm kiểm tra Clean-tree**: Trước khi ghi tệp lần đầu, kiểm tra trạng thái vùng làm việc (dùng `git status --short` / `git branch --show-current` nếu có Git; bỏ qua bước này nếu dự án không dùng Git), xác định rõ nhánh hiện tại và các thay đổi chưa commit để tránh lẫn thay đổi không liên quan vào bản sửa lỗi.

## Bước 2: Chọn chế độ (Phân bổ mức đầu tư theo độ phức tạp)

| Chế độ | Kịch bản kích hoạt | Số lượng giả thuyết | Gắn log thăm dò (Instrumentation) | Phòng thủ theo chiều sâu | Đầu ra |
| ---- | -------- | -------- | ---- | -------- | ---- |
| quick | typo / off-by-one / một tệp một hàm / người dùng đã chỉ rõ dòng nghi ngờ | 1 giả thuyết là đủ | Không làm | Bỏ qua | Tóm tắt ngắn gọn |
| mặc định | Nhiều tệp / độ phức tạp trung bình / mô tả mơ hồ | 1-2 giả thuyết (ghi rõ độ tin cậy) | Tùy chọn | Bỏ qua | Báo cáo sửa lỗi tiêu chuẩn |
| deep | Chập chờn / ngẫu nhiên / heisenbug / race condition / liên hệ thống / sự cố production | **Bắt buộc 3-5 giả thuyết đa chiều** | **Bắt buộc** (tagged log) | Khuyến nghị mạnh | RCA đầy đủ + biện pháp phòng ngừa |

**Tín hiệu tự động nâng cấp chế độ** (trúng bất kỳ mục nào, chủ động đề xuất nâng lên deep và chờ người dùng xác nhận):
- Severity là blocker / có ảnh hưởng tài chính / làm hỏng dữ liệu
- First seen có chứa "chập chờn / ngẫu nhiên / xác suất ~N% / heisenbug"
- Triệu chứng xuyên service / xuyên process / xuyên thread / xuyên host
- Tái hiện không ổn định (flaky: chạy liên tiếp 3 lần nhưng số lần lỗi ít hơn 3)

## Bước 3: Danh sách giả thuyết (Hypothesis)

Bắt buộc liệt kê nhiều giả thuyết và loại trừ tường minh, **không được vừa nghĩ "tôi thấy là do X" đã bắt tay sửa ngay**. Các giả thuyết phải bao phủ đa chiều: logic mã nguồn / dữ liệu / đồng thời (concurrency) / môi trường / hiểu nhầm yêu cầu.

```
## Hypotheses
- H1: [Mô tả]  — Độ tin cậy H/M/L — Hành động loại trừ: [Xác minh tối thiểu]
- H2: [Mô tả]  — Độ tin cậy H/M/L — Hành động loại trừ: [Xác minh tối thiểu]
- H3: [Mô tả]  — Độ tin cậy H/M/L — Hành động loại trừ: [Xác minh tối thiểu]
```

Mỗi nguyên nhân gốc ứng viên phải khớp tối thiểu một loại bằng chứng xác minh (log/stack trace, test tái hiện, đường dẫn mã nguồn, đối chiếu môi trường/phiên bản, nguồn uy tín bên ngoài, bằng chứng thực thi); khi thiếu bằng chứng phải xuất ra "Nguyên nhân khả dĩ nhất + hành động cần xác minh", không được ghi thành nguyên nhân gốc đã xác nhận.

## Bước 4: Truy ngược (Backward Trace)

Xuất phát từ triệu chứng để truy **ngược lại**: đầu ra đúng lần cuối cùng nằm ở công đoạn nào? Điều gì đã xảy ra sau đó?

- Truy ngược lên thượng nguồn dọc theo chuỗi gọi hàm từ nhánh phát sinh lỗi, kiểm tra từng tầng xem điều kiện tiên quyết có thỏa mãn không
- Ghi lại biến đổi trạng thái của các biến then chốt, giải thích "vì sao lại rơi vào trạng thái bất hợp lệ này"
- Với lỗi liên quan đến duyệt đồ thị / phát hiện chu trình / máy trạng thái / phân giải dependency, phải dựng mô hình ngữ nghĩa chiều trước (chiều cạnh, chiều duyệt, chuyển đổi trạng thái có tách rời hay không) rồi mới kết luận, không được chỉ dựa vào việc "chạy thông rồi" để đánh giá bản sửa lỗi có hiệu lực

## Bước 5: Tái hiện bằng test thất bại (Red)

**Trước khi sửa bắt buộc phải có test thất bại** — đây là cổng kiểm soát cứng, không chế độ nào được phép bỏ qua:

1. Dựng đầu vào tối thiểu / test case tối thiểu sao cho test **tái hiện lỗi ổn định** (Red)
2. Khi tái hiện không ổn định (flaky), quay lại Bước 2 nâng lên chế độ deep, giải quyết tính tất định trước rồi mới đi tiếp
3. Test phải chứng minh được "Bug thực sự đã bị bắt" mới tính; chưa viết test, hoặc test đã pass ngay từ trước khi sửa → coi như chưa bắt đầu sửa lỗi

## Bước 6: Chỉ sửa nguyên nhân gốc (Surgical Fix)

- **Chỉ sửa đúng đường dẫn nguyên nhân gốc**, cấm kẹp thêm việc "tiện tay tối ưu" đoạn mã lân cận
- Nếu phát hiện cần refactor → **đề xuất riêng** để người dùng quyết định, không gộp vào trong quy trình này
- Cổng phân định Nguyên nhân gốc vs Bản vá (Patch):
  - Bản sửa lỗi có triệt tiêu **mọi đường dẫn kích hoạt cùng loại** không? Hay chỉ chặn triệu chứng với đầu vào hiện tại?
  - Nếu thay đổi chỉ nhằm mục đích "lần này không báo lỗi" (như thêm một câu `if (x) return`) mà không giải thích vì sao lại rơi vào trạng thái đó → đó là bản vá, bắt buộc phải truy tiếp nguyên nhân ở thượng nguồn
  - Mỗi khi phát hiện sửa theo kiểu vá víu, phải ghi rõ "vì sao lại rơi vào trạng thái bất hợp lệ này" cho đến khi truy ra được nguyên nhân thực sự hoặc gắn nhãn rõ ràng "Nguyên nhân gốc thượng nguồn chờ điều tra"
  - Khi dính rủi ro bản vá, phải ghi chú riêng mục 「Rủi ro bản vá」 + hành động điều tra tối thiểu ở thượng nguồn trong báo cáo

## Bước 7: Xác minh và hồi quy (Xác nhận Green → Red)

**Chu trình ba bước Red→Green→Red** là ngưỡng nghiệm thu cứng:

1. **Green**: Sau khi sửa, test mới pass và toàn bộ test sẵn có đều xanh
2. **Xác nhận Red**: Tạm thời hoàn nguyên bản sửa lỗi (hoặc checkout phiên bản trước khi sửa) rồi chạy lại test thất bại đó, xác nhận nó **chắc chắn thất bại** — chứng minh test thực sự bắt được Bug này
3. **Lưu test hồi quy vào repo**: Test thất bại **bắt buộc phải được giữ lại trong kho mã nguồn** làm test hồi quy, không được xóa hay comment lại

## Bước 8: Phòng thủ theo chiều sâu và tổng kết rút kinh nghiệm

- **Phòng thủ theo chiều sâu** (bắt buộc ở chế độ deep): Không chỉ sửa điểm kích hoạt hiện tại, mà còn bổ sung lớp bảo vệ ở các tầng liền kề (kiểm tra đầu vào / tầng trung gian / đầu ra) để ngăn các đường dẫn cùng loại rơi vào trạng thái bất hợp lệ lần nữa
- **Tra cứu sổ lỗi đối chiếu mẫu**: Khi thời gian điều tra ≥ 40 phút, tra chỉ mục `error-ledger.md` trước để đối chiếu mẫu theo hình thái phán đoán sai; hố mới vấp phải bắt buộc ghi vào sổ này (ERR-ID + điểm phán đoán sai / tiêu chí phán đoán đúng / điểm mù)
- **Quét tổng quát lỗi tương tự**: Sau khi sửa nguyên nhân gốc, dùng `Grep` quét các đường dẫn kích hoạt cùng loại, **xuất danh sách vấn đề tương tự (chỉ báo cáo, không tự ý mở rộng sửa lan)**; việc sửa lan sang module khác phải được người dùng xác nhận trước (căn chỉnh theo mục vùng cấm thực thi trong README: cấm sửa lan sang module khác)
- **Đúc kết**: Sau khi sửa xong, bổ sung vào `daily.md` theo quy ước Step 0 「Ghi ngay sau khi viết」 của SKILL.md và cập nhật bộ nhớ dự án theo Step 6

## Kỷ luật phương pháp điều tra (L1)

1. **Đơn yếu tố**: Với bài toán đa yếu tố, **mỗi lần chỉ thay đổi một yếu tố**, tách bạch 「yếu tố tương quan」 với 「yếu tố dẫn động thực sự」 (sự cố trên môi trường thực tế cần cầm máu trước rồi mới định vị, đây là ngoại lệ).
2. **Độ nhạy bằng không**: Khi chiều tham số không có phản hồi ⇒ cấm tiếp tục tăng mức, phải đổi hướng hoặc **đổi thuật toán**, cấm chỉ tinh chỉnh tham số.
3. **Đổi hình thái thu thập dữ liệu**: Khi hình thái nguồn thông tin không phù hợp thì **đổi "hình thái thu thập" chứ không đổi mục tiêu** (đổi điểm vào / đổi hình thái hiển thị / đổi nguồn mirror).
4. **Cắt lỗ (Stop-loss)**: Khi chạm ngưỡng dưới có thể định lượng về quan sát / độ chính xác / thống kê thì **kết luận tường minh "dừng tại đây"** kèm căn cứ, cấm tiếp cận vô tận (khi bản thân tiêu chí phán đoán đáng ngờ thì kiểm chứng tiêu chí trước).
5. **Rải rác vs Theo cụm**: Trong nhiều lần chạy, lỗi xuất hiện rải rác → mang tính xác suất / môi trường; lỗi liên tiếp thành cụm (nổ thành chuỗi) → cơ chế mang tính hệ thống, cấm xử lý như lỗi ngẫu nhiên (không áp dụng cho dữ liệu chỉ chạy một lần).
6. **Nhìn hình dạng thay vì nhìn đơn điểm**: Hình dạng phân bố lỗi/sai số theo chuỗi thời gian hoặc theo chiều dữ liệu được xét trước khi quy kết tại một điểm đơn lẻ — hai đầu gần bằng không, ở giữa nhô lên = sai số tương quan mang tính hệ thống; phân bố đều = ngẫu nhiên (không áp dụng cho kết quả vô hướng không có hình dạng để quan sát).
7. **Phản chứng theo bậc độ lớn**: Nếu bậc độ lớn nhiễu động cần thiết để giả thuyết đứng vững vượt quá phạm vi hợp lý về vật lý/nghiệp vụ ⇒ loại trừ thẳng giả thuyết đó (khi bản thân ràng buộc chưa chắc chắn thì đo ràng buộc trước rồi mới phản chứng).
8. **Nhận diện tương quan giả**: Sự phân cụm / tương quan có thể bị chi phối bởi lô (batch), lấy mẫu hoặc trùng hợp ngẫu nhiên; cấm đánh đồng tương quan với nhân quả, phải tách yếu tố lô ra rồi mới quy kết nguyên nhân (khi cỡ mẫu quá nhỏ không đủ lực thống kê, kết luận "trùng hợp" cũng phải ghi chú rõ).
9. **Bất thường đồng nghĩa với cần giải thích**: Các hiện tượng bất thường như lỗi đáng ra phải báo lại không báo, hoặc báo lỗi không đáng báo, bắt buộc phải biến thể định vị để giải thích rõ ranh giới trước rồi mới tiếp tục; cấm vừa mang theo bất thường chưa được giải thích vừa đi tiếp (không áp dụng cho khác biệt môi trường đã biết rõ nguyên nhân).

## Mẫu đầu ra (Báo cáo sửa lỗi)

```
## Báo cáo sửa lỗi

**Triệu chứng**: [Một câu]
**Nguyên nhân gốc**: [Nguyên nhân gốc đã xác nhận + vì sao rơi vào trạng thái đó]
**Bằng chứng**: [Đầu ra Red của test thất bại / log / đường dẫn tái hiện]
**Bản sửa lỗi**: [Tệp:Số dòng + mô tả thay đổi; ghi rõ có chỉ tác động đường dẫn nguyên nhân gốc hay không]
**Xác minh**:
- [x] Red: Test thất bại tái hiện lỗi trước khi sửa (kèm đầu ra)
- [x] Green: Test pass sau khi sửa
- [x] Xác nhận Red: Sau khi hoàn nguyên bản sửa, test thất bại trở lại
- [x] Test hồi quy đã lưu vào repo: [Tệp test:Tên test case]
**Rủi ro bản vá**: [Không / Có, xem giải thích]
**Giới hạn đã biết**: [Liệt kê tường minh các hạng mục không thể xác minh]
```

## Lùi bước khi thất bại

| Loại thất bại | Hành động |
| -------- | ---- |
| Tái hiện không ổn định (flaky) | Nâng lên deep, giải quyết tính tất định trước rồi mới tiếp tục |
| Sau khi sửa vẫn còn lỗi | Quay lại Bước 4 truy ngược lại từ đầu, không thử lặp lại cùng một cách sửa |
| Toàn bộ giả thuyết đều bị loại trừ | Mở rộng chiều giả thuyết (dữ liệu / đồng thời / môi trường), hoặc hỏi bổ sung thông tin hiện trường từ người dùng |
| Bộ đếm thất bại chạm trần cấp độ | Xác định cấp độ và hành động theo mục 「Bộ đếm thất bại và leo thang」 trong `execution-safety.md` (gồm phân loại 3 dạng thất bại / chuỗi đổi phương pháp); khi chạm trần, liệt kê 2-3 phương án thay thế để người dùng chọn |
