# An toàn thực thi: Kiểm toán, tuyến phòng thủ, danh sách kiểm tra, xác nhận (execution-safety)

Tài liệu tham chiếu (`reference`) này bao phủ các cơ chế đảm bảo an toàn trong giai đoạn thực thi, hội tụ tại Step 2 (Cổng kiểm soát lập kế hoạch) và Step 3 (Thực thi).
Tham chiếu các cơ chế sau (thứ tự tương ứng với luồng thực thi):

---

> **Ký hiệu chốt chặn trực quan (dùng chung xuyên suốt các tài liệu tham chiếu)**: `🔴 CHECKPOINT` = Đến đây bắt buộc dừng lại chờ người dùng xác nhận, chưa xác nhận không được tiếp tục; `🛑 STOP` = Dừng ngay lập tức và không được tự ý khôi phục (tình huống an toàn / vượt quyền / không thể đảo ngược). Khác ngữ nghĩa với ký hiệu tiến độ `[Điểm kiểm tra]` / `[PLAN-UPDATE]` (dùng để đẩy tiến độ xử lý theo lô, **không cần** người dùng xác nhận), cấm dùng lẫn lộn.

## Cổng kiểm soát lập kế hoạch (PLAN-GATE, kích hoạt ở Step 2)

🔴 CHECKPOINT Mức phức tạp / Mức dự án lớn bắt buộc phải vượt qua trước khi bước vào giai đoạn chỉnh sửa, đánh dấu từng mục theo cấu trúc ba nhóm. Mức nhẹ được miễn cổng này, mức thông thường được miễn cấu trúc ba nhóm (đều xem tại `routing.md` mục "Mức độ → Tập thực thi tối thiểu"); dù đã vượt qua nhưng nếu kích hoạt bất thường → bắt buộc dừng ngay.

**Nơi lưu trữ plan (L1)**: Kết luận của ba nhóm được ghi vào `Plan/N. Tên_plan.md`, phải có mục `## Trạng thái` độc lập (`Đang lập kế hoạch`/`Đang thực hiện`/`Hoàn thành`/`Đã dừng`) và mục `## Bộ đếm chống kẹt`; trước khi sửa đổi thư mục lõi, `plan_guard` chỉ nhận diện đúng cấu trúc này, thiếu sẽ bị chặn.

### Nhóm A: Các mục cốt lõi vô điều kiện (10 mục, đánh dấu từng mục)

```
☐ A1. Yêu cầu → ánh xạ bước đầy đủ: mọi yêu cầu/ràng buộc của người dùng đều có bước tương ứng, không bỏ sót yêu cầu
☐ A2. Bước có kiểm tra đầu ra: từng bước có tiêu chí hoàn thành xác định được (không viết sáo rỗng kiểu "sau đó kiểm tra")
☐ A3. Dữ liệu / phụ thuộc bên ngoài liên quan đã được đánh dấu: liệt kê tường minh cấu trúc bảng, giao diện, thư viện bên thứ ba, mục cấu hình
☐ A4. Điểm rủi ro đã được nhận diện và ghi biện pháp giảm thiểu: mỗi rủi ro đều có phương án giảm thiểu hoặc hành động hoàn tác tương ứng
☐ A5. Phương thức xác minh đã được định nghĩa: mỗi bước ghi rõ loại bằng chứng (lệnh + đầu ra / báo cáo kiểm thử / ảnh chụp màn hình / phản hồi API)
☐ A6. Cơ chế hoàn tác / khôi phục đã được định nghĩa: thao tác có thể đảo ngược ghi rõ .bak / điểm hoàn tác giao dịch, thao tác không thể đảo ngược ghi rõ chốt chặn xác nhận từ người dùng
☐ A7. Phạm vi xử lý theo lô đã được xác nhận: số lượng tệp / số lượng bản ghi / số lượng API bị ảnh hưởng rõ ràng
☐ A8. Bề mặt kích hoạt an toàn đã được đánh giá: rà soát lần lượt đầu vào bên ngoài / phân quyền / cơ sở dữ liệu / tải tệp lên / API / thao tác nền
☐ A9. Tệp tùy chỉnh của người dùng / can thiệp thủ công đã được duyệt qua: không bỏ sót chỉnh sửa thủ công, tránh ghi đè
☐ A10. Điểm ngắt và đường dẫn khôi phục đã được đánh dấu: trong plan ghi rõ sau khi thất bại sẽ lùi về bước nào
```

### Nhóm B: Các mục kích hoạt theo điều kiện (chỉ đánh dấu khi khớp loại tác vụ, không khớp ghi N/A + lý do)

```
☐ B1. Liên quan đến cơ sở dữ liệu → phương án hoàn tác di trú đã sẵn sàng (DDL / sửa dữ liệu bắt buộc phải có SQL hoàn tác)
☐ B2. Liên quan đến phụ thuộc mới → tương thích giấy phép + lỗ hổng đã biết đã được rà soát (cổng kiểm tra trước khi đưa vào)
☐ B3. Liên quan đến đồng thời / tính lũy đẳng → điều kiện tranh chấp, gửi trùng lặp, khóa phân tán đã được xem xét
☐ B4. Liên quan đến đường dẫn nhạy cảm về hiệu năng → đã đánh dấu cần so sánh chuẩn, cấm tuyên bố "cải thiện" khi không có đường cơ sở
☐ B5. Liên quan đến hệ thống / giao diện bên ngoài → tác động đã được đánh giá, tính tương thích của bên gọi đã được xác nhận
☐ B6. Liên quan đến kiểm thử → bộ kiểm thử đã được chọn hoặc đã xác nhận không cần kiểm thử mới
☐ B7. Liên quan đến xử lý theo lô → thí điểm + sao lưu + chiến lược chia lô đã sẵn sàng
☐ B8. Liên quan đến thao tác không thể đảo ngược → chốt chặn xác nhận từ người dùng đã được đánh dấu (xóa / đổi tên / DDL không chỉ dựa vào đồ thị phụ thuộc)
☐ B9. Liên quan đến nhiều tệp → diện ảnh hưởng phụ thuộc đã được kiểm tra (bao đóng đồ thị P1 + kiểm tra lại bằng grep)
☐ B10. Liên quan đến dòng lệnh / script → tham số đầy đủ, không mã hóa cứng đường dẫn
☐ B11. Liên quan đến đầu vào bên ngoài / đầu ra giao diện / phụ thuộc bên ngoài → biên đã được khai báo: đầu vào (kiểu / giá trị rỗng / quá dài) + đầu ra (miền giá trị / mã lỗi) + đường dẫn ngoại lệ (phụ thuộc không khả dụng / quá thời gian chờ / đồng thời); ràng buộc dạng guard bảo vệ / khóa phải khai báo biên áp dụng + biên miễn trừ [thay đổi đồng cấu thuần nội bộ ghi N/A]
☐ B12. Phương án cần đọc lại → đã đọc lại xác nhận định dạng không lỗi font / không bị cắt cụt
☐ B13. Khớp từ khóa kích hoạt trong chỉ mục error-ledger.md → đã đọc mục ERR tương ứng và thể hiện trong phần rủi ro / các bước
```

**Ánh xạ mở rộng Nhóm B (khớp thì đánh dấu, không khớp gộp thành một dòng tuyên bố N/A)**: Chuyển sơ đồ luồng sang Mermaid → `task-decomposition-and-execution.md` mục "Yêu cầu phân cấp sơ đồ luồng Mermaid"; tính đầy đủ của thay đổi dạng thay thế / gỡ bỏ (quy mô đối tượng bị thay thế + độ bao phủ thay thế = 100% + đo thực tế tác hại hiện trạng) → mục "Cổng liệt kê tính toàn vẹn phạm vi bao phủ" và "Khóa tồn tại đối với thay đổi loại gỡ bỏ/vô hiệu hóa" trong tệp này; ghi chú lý do các mục tự động bỏ qua → `delivery-assurance.md` mục "Bắt buộc công khai các mục chưa xác minh"; năm mục bổ sung cho khung suy luận (hiệu ứng bậc hai / danh sách chế độ lỗi / danh sách mơ hồ / danh sách chưa biết / tự hiệu chỉnh trong chuỗi) → suy luận năm đoạn và tự kiểm tra xác minh trong `agent-reasoning-patterns.md`.

### Nhóm C: Các mục kích hoạt theo quy mô (chỉ bật khi quy mô vượt ngưỡng)

```
☐ C1. Số tệp sửa đổi ≥ 5 hoặc số điểm sửa đổi ≥ 10 → cứ mỗi 5 tệp chốt một lần CHECKPOINT (tiến độ + bằng chứng đã xác minh)
☐ C2. Tác vụ quá dài / xuyên qua nhiều Wave → tách thành các tác vụ con thực thi theo chuỗi, hoàn thành mỗi Wave chốt điểm kiểm tra bàn giao (handoff)
```

### Tự rà soát kế hoạch (thực hiện sau khi qua PLAN-GATE, trước khi vào Step 3)

1. **Quét placeholder**: Trong phương án không được sót lại các placeholder như `TODO`, `Cần bổ sung`, `...`, `{Chưa định nghĩa}`, tất cả phải thay bằng giá trị thực hoặc ghi rõ "Chờ người dùng cung cấp"
2. **Tính nhất quán kiểu / chữ ký**: Chữ ký hàm, trường bảng, tham số giao diện, tên khóa cấu hình liên quan trong phương án phải khớp với mã nguồn thực tế, cấm tự bịa đặt
3. **Ánh xạ yêu cầu → bước**: Đối chiếu ngược — mỗi bước đều phải tương ứng với ít nhất một yêu cầu; bước không gắn với yêu cầu phải gắn nhãn "Phòng vệ / Tái cấu trúc" và giải thích tính cần thiết
4. **Truy vết điểm tham chiếu trên mã thực tế**: Mọi hàm / biến / điểm cấu hình được tham chiếu trong phương án đều phải dùng `grep` trên mã thực tế để xác nhận sự tồn tại và tính nhất quán của chữ ký, cấm tham chiếu theo trí nhớ hoặc suy đoán; kết quả truy vết điểm tham chiếu ghi vào bước tương ứng trong plan để làm đầu vào xác nhận trước khi viết mã

### Tự kiểm tra trước khi chốt phương án (đối với mức phức tạp / mức dự án lớn phải duyệt từng mục trước khi phương án thành hình, bất kỳ mục nào không đạt đều không được vào Step 3)

**Một, Năm đoạn của phương án (thiếu đoạn đồng nghĩa mức này chưa được thực thi)**: ① **Đầu vào / Đầu ra / Ràng buộc** — miền đầu vào (kiểu · giá trị rỗng · quá dài), hợp đồng đầu ra (miền giá trị · mã lỗi), danh sách ràng buộc cứng; ② **Phương án và đánh đổi** — ≥ 2 ứng viên + trade-off của từng ứng viên + lý do bác bỏ + điều kiện thu hồi; ③ **Biên và chế độ lỗi** — danh sách chế độ lỗi (mỗi mục định rõ mức xử lý, xem bên dưới) + hiệu ứng bậc hai; ④ **Kết luận đánh đổi** — kết luận lựa chọn giữa các mối quan tâm xung đột + cái giá của sự đánh đổi đó; ⑤ **Đầu ra và giới hạn** — sản phẩm bàn giao có thể nghiệm thu độc lập + danh sách chưa bao phủ / chưa xác minh.

**Hai, Sáu loại hành động bắt buộc phải qua (tự kiểm tra từng mục)**: 1 Đã cân nhắc đa lộ trình và sự đánh đổi (≥ 2 ứng viên + trade-off); 2 Đã nhận diện mục tiêu / ràng buộc / tiêu chí thành công / điểm mơ hồ tiềm ẩn; 3 Đã làm nổi rõ biên, chế độ lỗi và hiệu ứng bậc hai; 4 Cấu trúc đầu ra được tổ chức theo tính dễ đọc và tính khả thi khi thực thi; 5 Trung thực về giới hạn, kết luận có thể hành động ngay (cấm khẳng định kiểu "chắc là / xấp xỉ"); 6 Đã đối chiếu lại nguồn với các sự thật sẵn có trong lĩnh vực, đồng thời **kết luận mỗi bước phải neo vào đầu ra tiền đề cụ thể** (lệnh hoặc tệp + trích đoạn then chốt), cấm nối tiếp kiểu "tôi nhớ là / hẳn là / trước đó đã nói".

**Ba, Phân mức xử lý chế độ lỗi** (kích hoạt khi: thêm mới kiểm tra hợp lệ / làm sạch dữ liệu / ghi sau khi kiểm tra hợp lệ / xử lý theo lô / gọi phụ thuộc bên ngoài; phải liệt kê vét cạn các chiều: giá trị rỗng / giá trị không hợp lệ / quá dài / quá thời gian chờ / phụ thuộc không khả dụng / xung đột đồng thời / phát lại / thành công một phần): mỗi mục phải chốt một trong các mức — **Từ chối** (chặn + mã lỗi)｜**Cho qua + gắn cờ** (cờ gắn phải được phía hạ nguồn tiêu thụ được)｜**Tổng hợp báo cáo** (phải chỉ định kênh báo cáo). Cấm: cả lô bị dừng âm thầm vì một bản ghi lỗi; hạ cấp toàn bộ thành cảnh báo mà không có mức "Từ chối"; phân mức mà không chỉ định kênh đầu ra. **Nghiệm thu**: E2E phải bao phủ đồng thời cả hai trạng thái "Từ chối" và "Cho qua + gắn cờ" (chỉ kiểm thử một mức = chưa bao phủ).

**Bốn, Ba danh sách**:

- **Hiệu ứng bậc hai** (kích hoạt khi: thêm / xóa cơ chế, đổi chiến lược cache hoặc TTL, đổi biên đồng thời hoặc giao dịch, đổi cấu hình dùng chung, đổi đồng bộ liên nền tảng): mỗi mục đưa ra "chuỗi kích hoạt A⇒B⇒C" + chỉ số quan sát + phương án dự phòng; **khi sau khi liệt kê xác định không có hiệu ứng bậc hai phải tuyên bố tường minh "Không có hiệu ứng bậc hai"** (cấm im lặng). Ranh giới: phụ thuộc trực tiếp bậc một đi qua cổng diện ảnh hưởng phụ thuộc, các điểm gọi anh em đi qua liệt kê tính toàn vẹn phạm vi bao phủ.
- **Danh sách mơ hồ** (kích hoạt khi: tiêu chuẩn không rõ / ranh giới mập mờ / đa cách hiểu, bao gồm bất đồng ngầm mà người dùng chưa nhận ra): mỗi mục chốt "Làm rõ" (đi theo phân cấp chiến lược làm rõ) hoặc "Khai báo giả định" (giá trị giả định + điều kiện bác bỏ + thời điểm kích hoạt rà soát lại); cấm âm thầm chọn một cách hiểu để cài đặt, cấm để đến giai đoạn nghiệm thu mới bộc lộ.
- **Danh sách chưa biết** (kích hoạt khi: trước khi bước vào tác vụ mới / chuyển phương án / quyết định then chốt): liệt kê "để ra quyết định tiếp theo còn thiếu thông tin gì", mỗi mục trỏ tới đối tượng cụ thể (tệp nào / cấu hình / hành vi runtime / bên gọi) + cách khép lại (lệnh hoặc hành động đọc) + kết quả khép lại; các mục chưa khép lại phải đánh dấu tường minh và nêu rõ tác động tới quyết định, cấm lấy giả định mạo danh là đã khép lại.

**Năm, Thứ tự phân xử xung đột giữa các tiêu chí (cái trước đè cái sau)**: An toàn · Không thể đảo ngược ＞ Ngưỡng bằng chứng (chưa thấy lỗi thì không sửa) ＞ Kỷ luật phạm vi (tiện tay sửa = vượt ranh giới) ＞ Cắt lỗ (chạm ngưỡng dưới là dừng) ＞ Nghiệm thu nguyên trạng (xóa probe xong chạy lại) ＞ Gộp cho dễ đọc (số đếm gốc / trạng thái đầy đủ). Thứ tự này chỉ phân xử xung đột **giữa các tiêu chí**, không vượt qua quy tắc thép, cổng kiểm soát và yêu cầu rõ ràng của người dùng.

---

## Xác nhận trên mã nguồn thực tế trước khi viết mã

Trước khi sửa đổi hoặc sinh mã nguồn, bắt buộc phải hoàn thành:

1. **Đọc tệp**: `Read` tệp mục tiêu, xác nhận ngữ cảnh, bảng mã, vị trí chèn
2. **Tìm kiếm liên kết**: `Grep` tìm tên hàm / tên lớp / tên bảng then chốt trong dự án, xác nhận không bỏ sót tham chiếu
3. **Kiểm tra xung đột**: Xác nhận tệp hiện tại không có thay đổi chưa hợp nhất đang diễn ra

Chỉ sau khi hoàn thành cả ba mục mới được phép tiến hành thao tác chỉnh sửa. Bỏ qua bất kỳ mục nào → lùi về Step 2.

**Sáu quy tắc tra cứu bên ngoài (L1, hình thái ngoài miền của xác nhận mã nguồn thực tế trước khi viết mã)**:

1. **Thực thể chưa nhận diện phải kiểm chứng trước**: Tên · phiên bản · giao diện · chuỗi báo lỗi (bao gồm tên viết tắt) phải kiểm chứng trước rồi mới trả lời, cấm suy đoán dựa trên nhận diện một phần.
2. **URL do người dùng đưa ra và tài nguyên mà gợi ý ngụ ý sự tồn tại phải được lấy / đọc thực tế** để xác minh trước khi dựa vào.
3. **Từ khóa truy vấn ngắn gọn, rộng trước hẹp sau**: Cấm lặp lại các truy vấn gần giống nhau.
4. **Lượng tra cứu co giãn theo độ phức tạp**: Sự thật đơn lẻ 1 lần / Trung bình 3-5 / Tra sâu 5-10; vượt ngân sách thì đổi hình thức (chia lô · tác tử con) và công khai rõ.
5. **Đối chiếu nguồn uy tín phải khai báo (L1)**: Khi tài liệu / quy chuẩn chính thức xung đột với giả định của kỹ năng này hoặc triển khai sẵn có, phải **khai báo tường minh**, **không xung đột cũng phải báo** — "không thấy xung đột" là kết luận chứ không phải mặc định; phân cấp độ tin cậy — nhìn chung tin cậy, các lĩnh vực SEO và chưa có đồng thuận thì giữ thái độ nghi ngờ và gắn nhãn.
6. **Chống thiên kiến xác nhận**: Khi kết luận có ≥ 2 cách giải thích / phương án ứng viên, việc tra cứu phải bao phủ cả hướng **loại trừ phương án thay thế** (chỉ tìm bằng chứng ủng hộ phương án đang thiên vị = thiên kiến xác nhận); "chi tiết cụ thể nhất trong yêu cầu / hiện tượng" thường chính là điểm cần xác minh, cấm bỏ qua như chú thích bên lề.

**Đối chiếu nguồn sự thật bên ngoài (L1, hình thái ngoài miền của sáu quy tắc tra cứu)**:

- Tiêu chí = "Nhớ ≠ Đã kiểm thử" (những gì nhớ được là câu trả lời tại thời điểm đó, không đồng nghĩa hiện tại vẫn đúng) — mọi sự thật gắn với trạng thái hiện tại của thế giới (phiên bản · hành vi phụ thuộc · hợp đồng giao diện · ma trận tương thích · quy định · giá cả) trước khi kết luận phải xác minh bằng công cụ; danh từ riêng chưa biết (thư viện · sản phẩm · dịch vụ · mã lỗi) mặc định tra trước; câu trả lời tự tin, trôi chảy nhưng lỗi thời còn tệ hơn "không biết".
- Trong bảng xếp hạng / so sánh, các thực thể chưa biết phải tra lẻ từng cái, cấm "kiểm tra mẫu một cái rồi ngoại suy phần còn lại".
- Liên kết / mã định danh chỉ được lấy từ kết quả công cụ đã xuất hiện trong phiên này hoặc từ đầu vào của người dùng, cấm dựa vào trí nhớ để tự dựng URL / ID (kể cả đường dẫn "trông có vẻ hợp lý").
- Luận điểm được chấp nhận phải đi kèm bằng chứng (đầu ra lệnh / số dòng tệp / tài liệu chính thức) hoặc đánh dấu tường minh là suy luận, cấm viết suy luận thành sự thật.

### Chẩn đoán trước khi hành động (bắt buộc xuất một dòng trước thao tác ghi)

Sau khi hoàn thành ba mục và trước khi bắt tay làm, bắt buộc xuất một dòng chẩn đoán để gắn kết hành động với bằng chứng, ngăn tình trạng "phân tích đúng nhưng không hành động":

```
[Chẩn đoán] Vấn đề là___; Bằng chứng___; Đã tra errors: khớp N mục; Quy mô: Plan/N|TrivialFix
```

- **Bằng chứng phải ghi rõ nguồn**: Nguyên văn lỗi / ngữ cảnh mã nguồn / thí nghiệm tái hiện / tài liệu chính thức / tiền lệ lịch sử; quy kết chưa xác minh không phải là chẩn đoán.
- **Bước tiếp theo phải rơi đúng vào vị trí chẩn đoán trỏ tới**: Khi chẩn đoán trỏ tới một tệp / hàm / cấu hình / luồng dữ liệu nào đó, bước tiếp theo phải xử lý ngay chỗ đó; không xử lý phải ghi rõ lý do.
- **Giả định ngầm**: Tiền đề mà phán đoán lần này dựa vào nhưng chưa xác minh, nếu có phải liệt kê từng mục (không có thì lược bỏ) để người dùng có thể bác bỏ ngay lập tức.
- Chỉ cho phép ba yếu tố "Sự thật + Nguồn + Hành động tiếp theo", cấm viết thành văn bản phương án.
- Thao tác đọc không bị hạn chế (tra cứu / truy vấn chỉ đọc không cần xuất dòng này).
- **Không có cơ chế bắt tự động bằng máy**: `[Chẩn đoán]` do Agent tự chứng minh (đối chiếu dòng Step 1 trong bảng mức độ hoàn thành quy trình SELF-AUDIT, Trivial Fix áp dụng cùng tiêu chuẩn).

---

## Tách biệt kiểm toán và sửa lỗi

Áp dụng cho các tình huống rà soát mã nguồn, chẩn đoán lỗi, đề xuất tái cấu trúc:

- **Giai đoạn kiểm toán**: Chỉ thực hiện thao tác đọc, thu thập bằng chứng (danh sách vấn đề, stack trace, log, các bước tái hiện), cấm sửa đổi bất kỳ tệp nào
- **Giai đoạn sửa lỗi**: Sau khi giai đoạn kiểm toán kết thúc, xuất kết luận chẩn đoán có cấu trúc và chỉ vào sửa đổi sau khi được xác nhận. **"Xác nhận" chỉ áp dụng cho hai trường hợp**: lượt này người dùng chỉ yêu cầu rà soát / chẩn đoán / đánh giá (sản phẩm bàn giao = kết luận), hoặc phương án sửa liên quan đến hành động phá hủy · an toàn · không thể đảo ngược. Khi người dùng đã yêu cầu rõ "rà soát và sửa lỗi" thì **không dừng lại** — tiến hành sửa trực tiếp theo kết luận, đồng thời đặt song song hai phần "Bằng chứng kiểm toán + Bằng chứng sửa lỗi" khi bàn giao

Hai giai đoạn không được đan xen. Sửa mã trước khi hoàn tất kiểm toán → coi như chưa hoàn thành kiểm toán, lùi lại làm lại.

Định dạng đầu ra kiểm toán (đầu vào tiền đề cho giai đoạn sửa lỗi):

```
## Kết luận kiểm toán
- Định vị vấn đề: {tệp:số dòng}
- Phân loại nguyên nhân gốc: {hành vi framework/cấu hình/cache/điều kiện tranh chấp/lỗi logic/...}
- Phạm vi ảnh hưởng: {module/tính năng bị ảnh hưởng}
- Hướng sửa lỗi: {phương án thay đổi tối thiểu}
- Phương thức xác minh: {cách xác nhận sửa lỗi có hiệu lực}
```

---

### GATE-CHECK đầu ra Giai đoạn 3 (kiểm tra đầu ra Giai đoạn 3 → 4, cấm chỉ ghi "Đạt")

`[Kiểm tra cổng] Danh sách bằng chứng:` ≥ 1 mục / tệp đã sửa (ngưỡng dưới của GATE-CHECK), mỗi mục kèm đầu ra gốc của công cụ (curl/assert/php -l/Read/khẳng định DOM). Danh sách rỗng → cấm vào Giai đoạn 4.

⚠️ **Mục bắt buộc về tàn dư mô thức cũ**: Khi thay đổi thuộc dạng thay thế hàng loạt đồng cấu hoặc hợp đồng ghép cặp, phải kèm bằng chứng `grep` chứng minh không có mảnh mô thức cũ dùng lẫn với mô thức mới, không còn tàn dư mô thức cũ (như dùng lẫn `remember` với `set`, dùng lẫn `<?` với `<?php`, dùng lẫn cách viết cũ với cách viết mới); thiếu mục này GATE bị đánh giá không đạt (tiêu chí giống mục ③ của "Xác minh hợp đồng ghép cặp và tính toàn vẹn di trú").

---

## Đếm số lần thất bại và leo thang xử lý

> Mục này là **nguồn định nghĩa duy nhất** cho số lần thất bại và hành động leo thang; mọi tài liệu tham chiếu (`reference`) khác khi đề cập số lần thất bại đều tham chiếu mục này, không tự đặt ngưỡng riêng.

### Một, Tiêu chuẩn đếm (xác định "có tính là một lần thất bại không" trước)

- **Một lần thất bại** = Một phương án thực tế của cùng một mục tiêu con không đạt **tiêu chí nghiệm thu đã định nghĩa trước khi bắt tay làm**; đơn vị đếm là **mục tiêu con**, không phải lệnh (nhiều lệnh trong cùng một mục tiêu con gộp lại tính là một lần thử).
- **Không tính vào bộ đếm**: Bản thân mã thoát đỏ/xanh của lệnh / tái hiện đúng kỳ vọng (tái hiện được lỗi tức là thành công) / tìm kiếm không có kết quả khớp / tác vụ vẫn đang chạy / đọc tệp thất bại.
- Thăm dò có bằng chứng mới thì không ép quay đầu; lặp lại cùng một giả định mà không có thông tin mới → bắt buộc phải đổi sang thí nghiệm **khác biệt về bản chất**.
- Tiêu chuẩn con số: **Đã xác nhận thất bại n lần → Lx** (0–1 lần L0 / 2 lần L1 / 3 lần L2 / 4 lần L3 / 5 lần+ L4); đang thực hiện lần thử thứ 3 ≠ đã thất bại 3 lần, khi không rõ số lần lịch sử thì ghi "Không rõ số lần", không tự bịa số.
- Số đếm ghi vào mục "Bộ đếm chống kẹt" trong `_plan.md` (không đặt lại khi qua phiên khác); khi không có `_plan.md` thì ghi vào luồng hội thoại và duy trì tiếp khi bàn giao.

### Hai, Bảng leo thang phân cấp

| Số lần thất bại đã xác nhận | Cấp độ | Hành động bắt buộc |
| ---------- | ---- | -------------------------------------------------------------------------------------------------------------- |
| 0–1 lần | L0 | Tiếp tục phương pháp hiện tại, bổ sung đầy đủ bằng chứng |
| 2 lần | L1 | Đổi sang một phương án **khác biệt về bản chất** (đổi tham số / đổi tên hàm không tính là đổi phương án) |
| 3 lần | L2 | Tìm kiếm (nguyên văn báo lỗi / tài liệu chính thức / từ khóa đa góc độ) + đọc ngữ cảnh gốc tại vị trí thất bại + liệt kê 3 giả thuyết |
| 4 lần | L3 | Hoàn thành danh sách kiểm tra 7 mục (xem bên dưới), cung cấp bằng chứng cho từng mục; mục không khả dụng ghi rõ lộ trình thay thế, không đánh dấu giả |
| 5 lần+ | L4 | Vét cạn tối đa (toàn bộ biến thể của phương pháp hiện tại + đổi công cụ / ngăn xếp công nghệ / tầng trừu tượng); vẫn không thành → chuyển sang mục "Báo cáo thất bại có cấu trúc sau khi vét cạn phương án" trong `delivery-assurance.md` |

Danh sách 7 mục của L3: ① Đọc hết từng chữ tín hiệu thất bại ② Đã dùng công cụ tìm kiếm vấn đề cốt lõi ③ Đã đọc ngữ cảnh gốc tại vị trí thất bại ④ Mọi giả định đều đã được xác nhận bằng công cụ ⑤ Đã thử giả định ngược lại ⑥ Tái hiện ở phạm vi tối thiểu ⑦ Đã đổi công cụ / phương pháp / góc độ / ngăn xếp công nghệ.

### Ba, Ba phân loại chế độ thất bại (quyết định "có đổi phương pháp không")

| Chế độ | Tín hiệu phát hiện | Hành động |
| -------- | ---------------- | ------------------------------------------------------ |
| Giậm chân tại chỗ | Cùng một lỗi lặp đi lặp lại | **Cấm thử lại cùng một phương pháp**; liệt kê 3 chiến lược khác biệt về bản chất rồi mới bắt tay làm |
| Đang hội tụ | Mỗi lần lỗi khác nhau | Giữ nguyên hướng và tăng cấu trúc: mỗi lỗi mới cho bạn biết điều gì |
| Dao động | Một phần lặp lại, một phần mới | Kiểm tra xem có đang qua lại giữa hai phương án không; chọn và chốt đi theo hướng có **lỗi mới nhất** |

### Bốn, Chuỗi đổi phương pháp (Chế độ thất bại → Điểm rơi trong kỹ năng này)

| Chế độ thất bại | Điểm rơi đổi phương pháp |
| -------------------------------------- | --------------------------------------------------- |
| Nghi ngờ về hướng đi (bản thân yêu cầu / phương án có thể sai) | `spec-driven-development` + `architecture-decision` |
| Quy kết chưa xác minh, kết luận theo trí nhớ | Dùng `Grep` tìm nguyên văn báo lỗi trước, sau đó mới quyết định có hỏi người dùng hay không |
| Chữa triệu chứng, vá đi vá lại | `root-cause-debugging` (truy ngược nguyên nhân thượng nguồn) |
| Chỉ chăm một điểm, phân bố chất lượng lệch | `code-review` + `refactoring` |
| Hiệu năng không có đường cơ sở, làm theo cảm tính | `performance-benchmark` |
| Chờ đợi thụ động, đợi chỉ thị | Mục "Xác nhận trên mã nguồn thực tế trước khi viết mã" trong tệp này + `task-decomposition-and-execution.md` |

### Năm, Bàn giao sau khi chạm ngưỡng tối đa

"Bộ đếm chống kẹt" trong `_plan.md` chạm ngưỡng tối đa → tạm dừng hướng đó, liệt kê 2–3 phương án thay thế (chiến lược khác nhau, không phải tinh chỉnh tham số):

1. Nêu rõ chi phí, rủi ro và phương thức xác minh của từng phương án
2. Đánh dấu **mục khuyến nghị** và trạng thái **đã xác minh / chưa xác minh**
3. Chỉ khi mục khuyến nghị **đã xác minh** (có bằng chứng đo thực tế) mới được phép áp dụng "quá giờ không phản hồi thì tiến hành theo mục khuyến nghị"; nếu mục khuyến nghị chưa xác minh thì giao cho người dùng quyết định, cấm tự động đẩy tiếp phương án mang lỗi
4. Không có phản hồi thì xử lý theo mục "Quy tắc mặc định khi quá thời gian chờ xác nhận" trong `delivery-assurance.md`

### Sáu, Tiêu chuẩn chữ ký lỗi (xác định "có tính là cùng chữ ký không" trước khi cộng bộ đếm)

**Chữ ký lỗi** = **đặc trưng ổn định** của tín hiệu thất bại (loại báo lỗi + chuỗi định danh then chốt / tên assertion thất bại), **không bao gồm** dấu thời gian, số dòng, đường dẫn tạm, hậu tố ngẫu nhiên và các biến dễ thay đổi khác. Lặp lại cùng chữ ký = không có thông tin mới, tính vào "Bộ đếm chống kẹt"; đổi chữ ký = có thông tin mới = không tính lần. "Đang thực hiện lần thử thứ N" không đồng nghĩa thất bại N lần; đọc tệp thành công, tái hiện đúng kỳ vọng, tìm kiếm không khớp, tác vụ vẫn đang chạy đều không bị tính máy móc vào bộ đếm.

### Bảy, Tiêu chí sự kiện đếm thất bại (chống "cày số lần thất bại" và "nhận định nhầm là bị kẹt")

| Sự kiện | Xử lý |
| --- | --- |
| Cùng một thất bại bị log / tóm tắt hiển thị lặp lại | Cùng một sự kiện, **không đếm trùng** |
| Kiểm thử cố ý tái hiện lỗi cũ và thất bại | **Bằng chứng tái hiện**, không tính là một lần sửa lỗi thất bại |
| `grep` không khớp / mã thoát khác 0 nhưng chưa đạt nghiệm thu quy ước của thí nghiệm đó | **Thông tin**, đánh giá theo nghiệm thu quy ước của thí nghiệm đó, không tự động tính là thất bại theo mã thoát |
| Đọc tệp · in trạng thái thành công nhưng vấn đề gốc vẫn còn | **Không đưa về 0**, không tuyên bố đột phá |
| Phản hồi từ hook / tệp trạng thái / quan sát công cụ (bao gồm số đếm và thông báo lỗi) | **Tham khảo chờ đối chiếu**: phải đối chiếu danh tính tác vụ và tiêu chuẩn nghiệm thu trước rồi mới quyết định có gộp vào bộ đếm không; hook chỉ cung cấp giá trị quan sát, không phán định thất bại, đột phá hay hoàn thành |
| Có tiến trình / handle tác vụ đang chạy | Quan sát **cùng một handle**; một lần quan sát quá giờ **không phải bằng chứng kết thúc**, cấm khởi động lại hoặc tắt mù quáng |
| Thiếu quyền / thông tin xác thực / dịch vụ bên ngoài không khả dụng | Giữ nguyên sự thật, hoàn thành phần làm được rồi **bàn giao chính xác**; cấm tạo vẻ chăm chỉ bằng cách thử lại vô hạn |
| Nghiệm thu mục tiêu thực sự đạt | Mục tiêu con đó hoàn thành; đối chiếu các mục tiêu con còn lại vẫn chưa đạt, cấm lấy thành công đơn điểm để tuyên bố hoàn thành toàn bộ |

### Tám, Quy nguyên nhân trước (cổng cứng trước khi đổi đường / đi vòng, L1)

Khi gặp phản hồi ngoài dự kiến hoặc thất bại (báo lỗi · trả về bất thường · assertion thất bại · kết quả không khớp kỳ vọng), **trước khi đổi đường / đi vòng / thay đổi phương án phải quy nguyên nhân trước** — đưa ra phán định nguyên nhân (giả thuyết nguyên nhân + cách xác minh, hoặc bằng chứng đã xác nhận) và ghi rõ "Vì sao đường cũ không thông (nguyên nhân đã xác nhận)"; chưa quy nguyên nhân thì không được đổi đường. Cấm lấy "thử cách khác xem sao" làm xử lý thất bại (= đi dạo ngẫu nhiên); giải pháp đi vòng (workaround) phải đánh dấu tường minh và ghi vào nợ kỹ thuật (mục "Việc cần làm" khi kết thúc).

**Quy định đặc biệt cho thất bại loại công cụ (phía công cụ của quy nguyên nhân trước)**: Sau khi chỉnh sửa / lệnh thất bại, kiểm tra ba thứ trước rồi mới hành động — ① Ngữ nghĩa công cụ (tính nguyên tử khi ghi / hành vi hoàn tác, đo thực tế) ② Phạm vi có hiệu lực thực tế (kiểm tra thực trạng trên đĩa / trạng thái, cấm giả định) ③ Phát lại tối thiểu; kết quả kiểm tra ba thứ gộp vào giải thích quy nguyên nhân.
**Kiểm tra khói công cụ**: Khi lần đầu sử dụng một công cụ / giao diện nào đó (hoặc chưa chắc chắn về hành vi của nó), gửi lệnh gọi tổng quát tối thiểu trước để xác minh hành vi và hình thái trả về, sau đó mới gửi lệnh gọi chính thức; kết quả kiểm tra khói gộp vào lý do cho bước tiếp theo.
**Thiết kế lệnh thu thập**: Lệnh tổ hợp phải đảm bảo ba tính chất — chịu lỗi (mục thiếu không che khuất kết quả chính), giới hạn biên độ (`head`/`tail` chống tràn dữ liệu), chống nhiễu (loại trừ phần không liên quan); khi một lệnh phục vụ nhiều mục tiêu thì trách nhiệm từng đoạn phải đếm rõ ràng được.

### Chín, Ba trục đổi góc nhìn (bộ sinh "liệt kê 2-3 lựa chọn")

1. **Đổi góc nhìn**: Góc nhìn người dùng (suy ngược từ hành vi mong đợi) / Góc nhìn kẻ tấn công (làm sao để đoạn này sập) / Góc nhìn người mới (quên hết những gì đã biết, đọc như lần đầu).
2. **Đổi tầng trừu tượng**: Đi lên (bên gọi kỳ vọng gì, vấn đề có thể nằm ở phía bên gọi) / Đi xuống (tầng dưới thực sự đang làm gì, đọc mã nguồn chứ không đọc tài liệu) / Đi ngang (có thư viện / công cụ / điểm vào hoàn toàn khác để đi vòng qua không).
3. **Đổi ràng buộc**: Nếu không thể sửa tệp này thì sao / Nếu chỉ có ngân sách 5 dòng thì sao / Bản thân yêu cầu có hợp lý không / Trạng thái gần nhất còn hoạt động là gì, xuất phát lại từ đó.
4. **Đảo ngược (quyết liệt nhất, dùng khi đã đi qua ba tầng đầu hoặc cùng một chữ ký đã lặp lại)**: Nếu báo lỗi này thực chất là một feature, trong bối cảnh nào hành vi hiện tại là đúng / Nếu vấn đề không nằm ở mã nguồn mà ở môi trường · dữ liệu · cấu hình / **Rà soát lại các mục đã loại trừ** — lôi danh sách "Đã loại trừ" trong plan / bàn giao ra kiểm chứng lại từng mục.

**Tiêu chí đạt chuẩn cho các lựa chọn**: ① Trong ba trục có ít nhất hai trục mỗi trục đưa ra ≥ 1 mục (tầng đảo ngược thứ 4 dùng khi cần); ② Các mục khác nhau đôi một — đổi tham số, đổi tên hàm, đổi API cùng họ **không tính** là đổi phương án; ③ Mỗi mục đánh dấu mục khuyến nghị + đã xác minh / chưa xác minh; ④ Cấm lấy "thử lại lần nữa / điều chỉnh lại lần nữa" làm lựa chọn mới.

**Hành vi bị cấm**: Tinh chỉnh cùng tham số để lách bộ đếm; đổi một cách diễn đạt tương đương để thử lại cùng một ý tưởng; coi "gửi lại lệnh một lần nữa" là "đã đổi phương án".

---

## Phương pháp luận giải quyết vấn đề (chọn lối đánh theo loại tác vụ, nguồn đơn)

> Loại tác vụ quyết định **lối đánh chủ đạo**; khi thất bại liên tiếp thì **đổi lối đánh chứ không đổi mục tiêu**. Trước khi đổi cách đánh hãy qua ba câu hỏi: ① Các bước cốt lõi của lối đánh hiện tại đã đi hết chưa (chưa đi hết = tăng áp lực chứ không đổi cách) ② Thất bại là do sai lối đánh hay do thực thi chưa tới (thực thi chưa tới = không đổi cách) ③ Lối đánh mới có giải quyết được chế độ thất bại hiện tại không (không = đừng đổi).

| Loại tác vụ | Lối đánh chủ đạo | Yêu cầu cứng (thiếu mục đồng nghĩa lối đánh đó chưa được thực thi) |
| --- | --- | --- |
| Sửa Bug / Xử lý sự cố | **Phân tích nguyên nhân gốc RCA + Tự tấn công phản biện (đội đối kháng)** | ① 5-Why truy tới nguyên nhân gốc và **xác minh giả thuyết nguyên nhân gốc** ("sửa xong hết báo lỗi" không đồng nghĩa với nguyên nhân gốc); ② Trước khi đưa phương án vào thực tế phải tự đóng vai đội đối kháng tấn công thử một lượt: dễ thất bại nhất ở đâu, biên nào sẽ phản tác dụng, **mục tiêu thực sự của người dùng có bị đánh tráo không** |
| Cầm máu khẩn cấp trên production (sự cố gấp) | **Cầm máu trước, truy nguyên nhân gốc sau** | ① Hành động cầm máu chọn hoàn tác tối thiểu / tắt công tắc / lùi gói (giữ điểm hoàn tác + xác nhận theo kỷ luật không thể đảo ngược); ② **Cầm máu ≠ sửa lỗi** — phải để lại "phiếu nguyên nhân gốc" (lập plan riêng truy nguyên nhân gốc, cấm lấy việc cầm máu xong để đóng tác vụ); ③ Bằng chứng = đối chiếu cùng chỉ số trước và sau khi cầm máu |
| Thêm tính năng mới / Đổi cách cài đặt | **Phương pháp làm việc năm bước (đúng thứ tự): Chất vấn yêu cầu → Xóa bỏ → Đơn giản hóa → Tăng tốc → Tự động hóa** | ① Trước tiên hỏi "bước này có thực sự cần không, có thể không làm không"; ② **Chưa xóa được ≥ 10% số bước chứng tỏ xóa chưa đủ**; ③ Cấm bắt đầu từ bước 3/5 (sai lầm phổ biến nhất = đi tối ưu hóa ngay một thứ vốn không nên tồn tại) |
| Nghiên cứu / Thiếu thông tin | **Tìm kiếm trước khi phán đoán** | Tra nguyên văn báo lỗi · tài liệu chính thức · mã nguồn trước; cấm kết luận theo trí nhớ / tóm tắt (quy tắc thép dựa trên mã nguồn thực tế) |
| Tối ưu hóa hiệu năng | **Đối chiếu chuẩn** | Trước khi sửa có đường cơ sở (thời gian chạy / số dòng), sau khi sửa có đối chiếu; cấm tuyên bố "cải thiện" khi không có đường cơ sở |
| Kiến trúc / Chọn lựa công nghệ | **Suy ngược từ kết quả người dùng + Ứng viên ≥ 2** | Viết "hiệu quả cuối cùng người dùng nhìn thấy" trước; ứng viên ≥ 2 + lập luận bác bỏ lựa chọn còn lại |
| **Thất bại liên tiếp / Tư duy rập khuôn (cùng chữ ký ≥ 2)** | **Cổng cứng changed_action** | Trước khi bắt tay làm vòng tiếp theo, phải ghi rõ bốn ô trong bảng "Bộ đếm chống kẹt" của plan: `Giả thuyết sai vòng trước` / `Bằng chứng mới` / `Vì sao bước tiếp theo khác biệt về bản chất` / `Dùng gì để xác minh`. **Chưa ghi rõ ⇒ cấm tiếp tục lộ trình cũ** (đổi tham số, đổi tên hàm, đổi API cùng họ đều không tính là khác biệt về bản chất) |
| Kiểm toán / Rà soát (chỉ phát hiện, không sửa mã) | **Lối đánh chỉ đọc lấy bằng chứng** | ① Trong kỳ kiểm toán **0 sửa mã**: chỉ đọc toàn bộ → tổng hợp danh sách → sau khi người dùng xác nhận mới lập plan sửa lỗi riêng; ② Phát hiện ghi vào `_audit_logic_<chủ_đề>.md` (chỉ ghi khiếm khuyết cần xử lý); ③ Kết luận ảnh hưởng phải qua ba yếu tố (chuỗi liên kết vẫn có hiệu lực / đối tượng tồn tại / công tắc tiền đề) và dùng câu chữ theo ba cấp; ④ Dữ liệu từ tác tử con / tra cứu chỉ được trích dẫn ở mức `[Nguyên văn]` và kiểm tra ngẫu nhiên ≥ 1 mục |
| Quản trị hàng loạt / Nhiều tệp | **Lối đánh thí điểm rồi mở rộng** | ① Trước khi chạy toàn bộ phải đối chiếu từng byte một mẫu đơn bằng `--dry`; ② Thí điểm 3-5 tệp đại diện (gồm 1 tệp phức tạp nhất) xanh toàn bộ mới mở rộng; ③ ROLLBACK lũy kế > 20% (khi ≤ 5 tệp thì ≥ 2 là kích hoạt) dừng toàn lô và khôi phục theo thứ tự ngược; ④ 7 tuyến phòng thủ đèn xanh từng tệp một, thiếu một tuyến không được bàn giao |
| Tái cấu trúc / Di trú mô thức | **Lối đánh liệt kê đối chiếu khớp** | ① Sửa một chỗ là `grep` toàn kho tìm mọi điểm gọi mô thức đó để lập đường cơ sở "tập kỳ vọng"; ② Đối chiếu khớp từng điểm một về cách viết, thiếu là bù, bao gồm chiều ý định thao tác (tự động chịu ràng buộc / miễn trừ thủ công phải phán định tường minh); ③ GATE khẳng định "Tổng số == kỳ vọng và tàn dư mô thức cũ = 0"; ④ Hợp đồng ghép cặp chồng thêm ba mục xác minh |
| DB / DDL / Thao tác dữ liệu | **Lối đánh chứng minh trước khi ghi** | ① DDL / DML hàng loạt xuất kế hoạch thực thi + số dòng ảnh hưởng và xác nhận trước, không có đầu vào từ con người mặc định hủy; ② Giai đoạn lập kế hoạch đặt sẵn điểm sao lưu DB / script hoàn tác, cấm chỉ dựa vào `.bak`; ③ Ghi nhiều bảng phải dùng giao dịch tường minh + `rollback`; ④ SQL sinh ra bắt buộc phải chạy thực tế để xác minh (`mysql-database.md` mục "Quy tắc thép xác minh xây dựng SQL động"); ⑤ Đồng thời / chạy lại phải khai báo bảo vệ tính lũy đẳng và điều kiện tranh chấp |
| Bảo trì quy tắc / Tài liệu | **Lối đánh khai báo** | ① Chỉ viết "Phải / Cấm + tiêu chí + con trỏ", cấm tự sự / ảnh chụp hiện trạng; ② Khi dung lượng dự phòng của quy tắc chính không đủ, cấm thêm nội dung thường trực (nội dung mới đặt vào quy tắc con tải theo nhu cầu + gắn kết); ③ Di chuyển ra ngoài / tái tổ chức đối chiếu bốn hình thái tàn dư đạt 0 vi phạm (tiêu đề cũ / con trỏ cũ / dùng lẫn cũ mới / mất đối xứng); ④ Sau khi sửa hồi quy ba khẳng định; ⑤ Thuật ngữ mới đăng ký vào bảng thuật ngữ trước |
| Phát triển script / Chuỗi công cụ | **Lối đánh theo tiêu chí vị trí đặt tệp** | ① Xác định tính dài hạn trước rồi mới chọn thư mục: dùng một lần → khu vực tạm của dự án (định vị theo quy ước dự án), dài hạn hoặc bị quy tắc tham chiếu → khu vực script / cổng kiểm soát của dự án, cấm vứt rải rác ở thư mục gốc / thư mục nghiệp vụ; ② Ưu tiên tái sử dụng script sẵn có hơn là viết mới; ③ Duyệt thư mục luôn loại trừ thư mục bắt đầu bằng dấu chấm (tiêu chí chung tiền tố `.`, cấm liệt kê từng tên một); ④ CLI / cấu hình cấm mã hóa cứng đường dẫn tuyệt đối của máy cục bộ |
| Triển khai / Đồng bộ | **Lối đánh đối chiếu gói** | ① Bản sửa đổi sao chép vào gói đồng bộ theo đúng đường dẫn tương đối ban đầu, **trong gói chỉ đặt các tệp được sửa đổi trong tác vụ lần này**; ② Kết thúc chạy script kiểm tra đồng bộ đạt `rc=0` mới tính là hoàn tất; ③ Trước khi kết luận "đã có hiệu lực trên môi trường thực tế" phải xác nhận tệp trên máy chủ đã được cập nhật (so sánh độ dài / chuỗi đặc trưng); ④ Triển khai / lên môi trường thực tế là quyết định của người dùng, Agent chỉ chuẩn bị gói và đưa ra các điểm tự kiểm tra sau khi tải lên |
| Frontend / Template / Kiểu dáng | **Lấy mẫu → Thay đổi cấu trúc tối thiểu → Ba bước kiểm tra** | ① Lấy mẫu phong cách gốc của dự án trước và căn chỉnh từng dòng một; ② Thay đổi cấu trúc tối thiểu (không tiện tay tái cấu trúc DOM, tránh vỡ bố cục dây chuyền); ③ Kết thúc kiểm tra ba bước (lồng thẻ / khả năng tiếp cận phần tử / tính hiển thị DOM + breakpoint di động 320/375/414/768); ④ Các từ mơ hồ kiểu "đẹp / căn giữa" phải qua bảng chuyển đổi nghiệm thu định lượng trước |

> **Dự phòng khi không khớp**: Loại tác vụ không khớp hàng nào trong bảng trên ⇒ thực thi theo khung suy luận tổng quát (`agent-reasoning-patterns.md` năm đoạn + bổ sung) + luồng giai đoạn, cấm lấy lý do "không có hàng lối đánh tương ứng" để bỏ qua việc chọn lối đánh; khi khớp nhiều hàng thì **thực thi chồng lớp**.

⚠️ **Rào chắn biên giới (L0, chống việc lạm dụng "chất vấn yêu cầu" để thu hẹp phạm vi)**: "Chất vấn yêu cầu" **chỉ nhắm vào cách thức cài đặt và các bước xem có bị quá mức hay không** — liệu có thể dùng ít bước hơn / phương án đơn giản hơn để đạt **cùng một mục tiêu** không; **nghiêm cấm chất vấn bản thân mục tiêu nghiệp vụ mà người dùng đã giao**. Mọi đề xuất cắt giảm phải kèm bằng chứng + diện ảnh hưởng và **giao người dùng quyết định**, cấm tự ý cắt bỏ yêu cầu.

---
## Phân cấp chiến lược làm rõ (Cao / Trung bình / Thấp, tham chiếu tại Step 2)

SKILL.md Step 2 yêu cầu: "Khi quy tắc nghiệp vụ / tiêu chuẩn nghiệm thu chưa rõ, quyết định có hỏi bổ sung hay không theo phân cấp chiến lược làm rõ". Mục này định nghĩa các cấp độ, khi thực thi dựa vào đây để phán đoán **có hỏi hay không, hỏi bao nhiêu**, loại bỏ tình trạng điểm quyết định bị bỏ lửng trước đây do "phân cấp" chỉ được tham chiếu mà chưa có định nghĩa.

### Tiêu chuẩn phân định 3 cấp

| Cấp độ | Điều kiện kích hoạt (đáp ứng bất kỳ điều kiện nào sẽ xếp vào cấp này) | Hành động thực thi |
| - | - | - |
| **Cấp cao** | ① Quy tắc nghiệp vụ chưa rõ và phán đoán sai sẽ gây hậu quả nghiệp vụ (ví dụ viết sai kênh mặc định / trạng thái mặc định / quy chuẩn tính phí sẽ sinh ra dữ liệu bẩn); ② Liên quan đến cấu hình production / ghi cơ sở dữ liệu / quyền hạn / thông tin xác thực / thao tác không thể hoàn tác; ③ Góc nhìn của nhiều bên liên quan chưa được phân định thứ tự ưu tiên; ④ Tiêu chuẩn nghiệm thu quyết định trực tiếp việc "đã làm đúng chưa" nhưng chưa được cung cấp | **Hỏi câu hỏi then chốt trước rồi mới thực thi**, tối đa 3 câu hỏi; không giả định, không mặc định. Khi người dùng chưa phản hồi thì chưa bước vào sửa đổi. **Ngoại lệ hạ cấp (chỉ áp dụng cho thay đổi mã nguồn phi DDL)**: Nếu thao tác đó có điểm hoàn tác đáng tin cậy (`.bak` / transaction / quản lý phiên bản — khi môi trường đã triển khai hook tự động sao lưu `.bak` thì do hook đảm bảo hậu thuẫn, khi chưa triển khai thì Agent tự tạo `.bak` thủ công trước khi sửa) và phạm vi ảnh hưởng có thể khu trú cục bộ, hạ từ Cấp cao xuống **Cấp trung** — đưa ra giả định mặc định + ghi chú tường minh "Nếu không phù hợp xin vui lòng đính chính", cho phép thực thi trước chỉnh sửa sau, không gây nghẽn (vẫn giữ lại SELF-AUDIT / phương án dự phòng hoàn tác). **Các thao tác phá hủy (DDL / xóa / ghi đè / ghi hàng loạt) tuyệt đối không hạ cấp**, bắt buộc đi theo luồng xác nhận tại mục "Quy tắc mặc định khi quá thời gian xác nhận" trong `delivery-assurance.md`, độ ưu tiên cao hơn ngoại lệ hạ cấp này |
| **Cấp trung** | ① Có giá trị mặc định hợp lý nhưng các mặc định khác nhau sẽ dẫn đến triển khai khác nhau (ví dụ trả về `0` / `0.0` / ném ngoại lệ, phân trang dùng cursor hay offset); ② Ranh giới phạm vi (có sửa kèm bên gọi hay không) chưa được xác nhận; ③ Ràng buộc hiệu năng / tính tương thích có thể suy luận được nhưng cần đối chiếu thống nhất | **Đề xuất trước rồi chỉnh sau**: Đưa ra phương án khuyến nghị kèm cân nhắc đánh đổi — liệt kê các phương án ứng viên + trade-off của từng phương án + phương án khuyến nghị + ghi chú giả định rõ ràng ("Nếu không phù hợp xin vui lòng đính chính"), người dùng có thể đính chính trước khi bàn giao; không làm nghẽn việc thực thi. Chỉ đưa ra một giá trị mặc định duy nhất đối với các điểm ít mơ hồ và không có phương án ứng viên khác |
| **Cấp thấp** | ① Thuần túy truy vấn thông tin / đánh giá chỉ đọc; ② Mục tiêu rõ ràng, phạm vi nhỏ, rủi ro thấp, có vòng khép kín xác minh tối thiểu; ③ Quy chuẩn có thể suy ra từ ngữ cảnh mà không gây mơ hồ | **Giả định trực tiếp và tiếp tục**, không cần tách mục xác nhận riêng; khi bàn giao chỉ cần nêu rõ giả định là được |

### Thứ tự phân định cấp độ

1. Phán định **Cấp cao** trước: Chạm bất kỳ điều kiện Cấp cao nào → vào Cấp cao.
2. **Kiểm tra hạ cấp Cấp cao**: Đã chạm Cấp cao và thỏa mãn "**thay đổi mã nguồn phi DDL** + có thể đảo ngược (có `.bak` / transaction / hoàn tác theo phiên bản — tự động hậu thuẫn khi đã triển khai hook, tự tạo `.bak` thủ công trước khi sửa khi chưa triển khai) + ảnh hưởng khu trú cục bộ" → **hạ xuống Cấp trung** (đưa mặc định + ghi chú có thể đính chính, không gây nghẽn); nếu chạm DDL / xóa / ghi đè / ghi hàng loạt / không thể đảo ngược / ảnh hưởng toàn cục / liên quan cấu hình production / liên quan thông tin xác thực và quyền riêng tư → giữ nguyên chốt chặn cứng Cấp cao, và chuyển sang xử lý theo quy tắc quá thời gian xác nhận trong `delivery-assurance.md`.
3. Nếu không thì phán định **Cấp trung**: Chạm bất kỳ điều kiện Cấp trung nào → vào Cấp trung, **đề xuất trước rồi chỉnh sau** (phương án khuyến nghị kèm trade-off + ghi chú giả định).
4. Nếu không → **Cấp thấp**: Thực thi trực tiếp.

### Quan hệ với phương pháp phân loại ý định 3 nhóm

Phân cấp này chỉ quyết định "cường độ hành động làm rõ", không thay thế phương pháp phân loại ý định 3 nhóm (Truy vấn thông tin / Tác vụ đơn giản / Tác vụ phức tạp) trong việc quyết định chế độ thực thi. Các tổ hợp điển hình:
- Cấp cao + Tác vụ phức tạp → Làm rõ trước rồi mới lên phương án, ngưỡng kép.
- Cấp trung + Tác vụ đơn giản → Đưa ghi chú mặc định rồi thực thi theo luồng nhanh.
- Cấp thấp + Truy vấn thông tin → Trả lời trực tiếp, không ghi tệp.

### Phản mẫu (rất dễ vấp phải khi thực thi thực tế)

- **Làm rõ quá mức**: Tác vụ cấp thấp nhưng lại hỏi dồn dập lặp đi lặp lại → kích hoạt ranh giới bất thường của luồng hội thoại "Làm rõ quá mức", chuyển vào luồng nhanh.
- **Làm rõ chưa đủ**: Đã chạm điều kiện Cấp cao nhưng chưa xác nhận đã thực thi → kích hoạt "Làm rõ chưa đủ", hạ mức tự chủ để hỏi bổ sung.
- **Phân cấp giả**: Ngụy trang việc "lười hỏi" thành Cấp thấp → phàm là liên quan đến cơ sở dữ liệu / quyền hạn / cấu hình production thì tuyệt đối không được hạ xuống Cấp thấp, cổng an toàn là ưu tiên hàng đầu.
- **Phán đoán ranh giới theo cảm tính**: Các phán đoán mang tính ranh giới (một nội dung có nhạy cảm không / một trạng thái có tính là hoàn thành không / một thao tác có thuộc loại phá hủy không) chỉ viết nguyên tắc trừu tượng → chuyển sang dùng **liệt kê ví dụ thuận – nghịch**: đưa ra từng ví dụ cụ thể cho "thuộc" và "không thuộc" (như "sở thích ăn uống và khẩu vị yêu ghét không phải dữ liệu sức khỏe, có thể lưu trữ; trạng thái mặc định trần cũng không phải"), và ghi các phản ví dụ vào bảng tiêu chí; quy tắc dạng nguyên tắc có khả năng chống phán đoán nhầm kém hơn liệt kê ví dụ.

### Làm rõ phạm vi tác dụng của chốt bảo vệ / ràng buộc thống nhất (Mục bắt buộc hỏi ở cấp trung)

Hễ thiết kế logic ràng buộc dạng "chốt bảo vệ / chặn lọc / ngưỡng dưới / hạn mức / giới hạn tốc độ / chống dội / khóa", ở giai đoạn làm rõ và lập kế hoạch phải xác nhận trước **phạm vi tác dụng có phân biệt bên khởi tạo thao tác hay không**:

- Kích hoạt tự động / hàng loạt / hệ thống (quét không phân biệt theo quy tắc) với **chọn rõ thủ công / bởi quản trị viên** (thao tác có chủ đích mạnh) có nên đối xử ngang nhau không?
- Chạm điều kiện này tức là thuộc **mục bắt buộc hỏi làm rõ ở Cấp trung** (khác biệt mặc định sẽ dẫn tới triển khai khác nhau: chặn đồng loạt vs miễn trừ thủ công); phải xuất ra tuyên bố nhị trị "Ranh giới áp dụng ràng buộc + Ranh giới miễn trừ" **và ghi chú mức mặc định** — theo tiêu chuẩn Cấp trung của "Phân cấp chiến lược làm rõ" để **đề xuất trước chỉnh sau, không gây nghẽn** (đưa mặc định + ghi chú "Nếu không phù hợp xin vui lòng đính chính"); **chỉ dừng lại chờ xác nhận khi ràng buộc tác động lên đường dẫn không thể đảo ngược / production / thông tin xác thực**.

Phản mẫu: Mặc định để "hàm tầng dưới chặn thống nhất" bao trùm mọi điểm vào tầng trên (thủ công / tự động dùng chung một cánh cổng), chưa đánh giá ngữ nghĩa "thao tác chỉ định rõ của quản trị viên" đã chọn mặc định thay cho người dùng → sau khi bàn giao lộ ra phán đoán nhầm ranh giới phải làm lại.

---

## 7 tuyến phòng thủ khi sửa đổi hàng loạt

Kích hoạt khi sửa đổi hàng loạt (cùng một thao tác ảnh hưởng ≥ 3 tệp hoặc ≥ 10 điểm sửa đổi):

| Tuyến phòng thủ | Hành động | Xử lý khi thất bại |
| - | - | - |
| 1. Kiểm tra trước | Chạy `lint` toàn cục (gồm PHPStan/ESLint và các công cụ cùng loại), đảm bảo đường cơ sở sạch | FAIL → Sửa rồi chạy lại |
| 2. Thử nghiệm | Lấy 3-5 tệp đại diện để sửa thử | Bất kỳ FAIL nào → Điều chỉnh quy tắc rồi thử lại, tối đa 2 lần |
| 3. Sao lưu | Trước khi sửa thực hiện `cp → .bak` (tự động giữ **10** phiên bản lịch sử gần nhất `.bak` / `.bak.1` … `.bak.9`), phạm vi khớp với kế hoạch hàng loạt | Không được bỏ qua |
| 4. Thực thi hàng loạt | Thực thi từng tệp theo kế hoạch | Xuất nhật ký từng tệp `[OK/SKIP/ROLLBACK]` |
| 5. Kiểm tra sau | Chạy `lint` toàn cục, đối chiếu với đường cơ sở trước đó | Phát sinh lỗi mới → Hoàn tác |
| 6. Đối chiếu MD5 | Xuất đối chiếu MD5 đối với các tệp biến đổi ngoài dự kiến | Ghi chú rõ nguồn gốc sai khác |
| 7. Đọc lại xác nhận | Kiểm tra ngẫu nhiên 3-5 tệp, xác nhận điểm sửa đổi chính xác | Không khớp → Hoàn tác cả lô |

Quy tắc hoàn tác: Tổng lượng `ROLLBACK` > 20% → hoàn tác toàn bộ lô. Cách hoàn tác: Khôi phục `.bak` theo thứ tự ngược (`.bak` là bản sao lưu mới nhất, số càng lớn càng cũ, giữ tối đa 10 phiên bản).

**Tiêu chí đặt vị trí script (xét tính dài hạn trước, định thư mục sau)**: ① **Script dùng một lần / cho tác vụ hiện tại** (sửa hàng loạt, probe thăm dò, stub xác minh, sản phẩm báo cáo) → khu vực script tạm của dự án (định vị theo quy ước dự án; khu vực này có thể bị dọn định kỳ, không được mang bất kỳ phụ thuộc dài hạn nào); ② **Script tái sử dụng dài hạn hoặc được trích dẫn trong nội dung quy tắc** (kiểm định cổng, chỉ số kết quả, khẳng định cấu trúc) → khu vực script/cổng kiểm soát của dự án (định vị theo quy ước dự án, lưu giữ cùng dự án, không đưa vào diện dọn dẹp). Cả hai loại đều cấm để rải rác ở thư mục gốc dự án hoặc thư mục nghiệp vụ. Các tác vụ cùng loại/kế tiếp ưu tiên gọi script có sẵn, không viết mới trùng lặp; việc tái sử dụng thực hiện qua gọi CLI, không dùng `Read` kéo mã nguồn vào ngữ cảnh.

**Loại trừ tuyệt đối thư mục bắt đầu bằng dấu chấm (L1)**: Mọi phép duyệt (`os.walk` / `glob` / `Get-ChildItem`) gặp **tên thư mục bắt đầu bằng `.` đều bỏ qua hết** — bắt buộc dùng tiêu chí tiền tố tổng quát (`dirnames[:] = [d for d in dirnames if not d.startswith('.')]`), **cấm liệt kê chỉ định từng tên vào danh sách SKIP** (sót tên nào là sót loại trừ tên đó). Bao phủ toàn bộ các kịch bản quét/sửa hàng loạt/sao chép bàn giao/sao lưu/xây dựng đồ thị.

**Chốt chặn giá trị tuyệt đối cho lô nhỏ**: Khi số tệp sửa đổi ≤5 thì tỷ lệ phần trăm dễ sai lệch (1/5=20% đã kích hoạt), dùng giá trị tuyệt đối để chốt chặn — **ROLLBACK ≥2 lập tức dừng**, tránh phán đoán nhầm một lần thất bại đơn lẻ thành sụp đổ cả lô.

---

## Tự rà soát chất lượng theo danh sách kiểm tra

Trước khi bàn giao mã nguồn phải tự rà soát từng mục (quy tụ về SELF-AUDIT·Chất lượng mã nguồn):

```
☐ Xử lý ngoại lệ đầy đủ (try-catch / trả về lỗi / điều kiện biên)
☐ Hằng số hardcode đã được tách ra
☐ SQL / đầu vào từ bên ngoài đã được tham số hóa
☐ Đầu ra đã được thoát ký tự (XSS / template engine)
☐ Thông tin nhạy cảm không đi vào nhật ký / giá trị trả về
☐ Thao tác tệp có kiểm tra danh sách trắng đường dẫn
☐ Thời gian chờ / thử lại đã đặt giới hạn trên
☐ Tình huống đồng thời / tranh chấp đã được xử lý
☐ Tính lũy đẳng của giao diện đã được đảm bảo (thao tác ghi)
☐ Chú thích nhất quán với mã nguồn (không có chú thích lỗi thời)
```

**Điều cấm về nợ kỹ thuật**:

| Cấm | Đúng |
| --- | --- |
| `if($a=func())` dùng phép gán làm điều kiện kiểm tra | Tách thành hai dòng |
| Trả về `array\|false` | Thống nhất kiểu dữ liệu, rỗng dùng `[]`, ngoại lệ dùng throw |
| `global $var` | Truyền qua tham số hoặc tiêm phụ thuộc |
| Giữ lại mã nguồn đã chú thích | Sao lưu .bak rồi xóa (không có Git!) |
| Tham số >5 cái | Đóng gói thành đối tượng/mảng |
| Nối chuỗi bằng `.` trong vòng lặp | Đẩy vào mảng rồi dùng `implode()` |

**Điều cấm về hiệu năng**:

| Cấm | Đúng |
| --- | --- |
| `SELECT *` | Chỉ định tường minh tên cột |
| Truy vấn CSDL trong vòng lặp | Nạp trước hàng loạt trước |
| Tập kết quả lớn không có LIMIT | LIMIT + phân trang; quét toàn bộ dùng cursor |
| Truy vấn N+1 | Nạp trước hàng loạt |
| SQL trần / ghép mẫu trần | Ưu tiên API tích hợp sẵn của CMS; xóa bộ nhớ đệm sau khi sửa cấu hình |

**Tối giản chú thích (L1, tiêu chí cứng)**:

- **Nội dung được phép chỉ gồm ba loại**: ① Khế ước gọi hàm (tham số / giá trị trả về / điều kiện tiên quyết) ② Chủ đích phòng vệ không hiển nhiên (tại sao bắt buộc phải viết như vậy) ③ Sự thật phản trực giác (ràng buộc mà đọc mã không thấy ra, sửa sai là sập bẫy ngay).
- **Giới hạn định lượng**: Một khối chú thích đơn lẻ **≤2 dòng**; vượt ngưỡng bị coi là tự sự, phải cắt giảm hoặc di dời.
- **Cấm**: Nhắc lại nội dung mã nguồn đã tự biểu đạt; chuỗi suy luận nhân quả (do đó / vì vậy / ⇒ / ngoài ra:); tường thuật lại kết quả chạy thử (như "thực nghiệm sẽ 404", "chạy ra là X"); so sánh phương án và diễn biến sự cố; danh sách số dòng của tài liệu khác.
- **Kỷ luật đặt vị trí**: Quyết định không hiển nhiên viết một dòng `@decision` theo quy ước (gồm lý do và điều kiện thu hồi); phần tường thuật quá trình đưa vào nhật ký quyết định của tệp kế hoạch hoặc `errors/ERR-XXX.md`, **cấm để trong chú thích mã nguồn**.

---

## Ngũ giới phòng bệnh thường gặp của AI (đối chiếu từng điều khi thêm mã mới / tái cấu trúc)

Các lỗi cố hữu tần suất cao của mã nguồn do AI sinh ra, trước khi bàn giao bắt buộc phải tự kiểm tra xem có vướng phải không:

```
☐ Giới kỹ thuật hóa quá mức: Không đưa vào lớp trừu tượng / framework / design pattern chỉ vì "tương lai có thể dùng"; nhu cầu hiện tại dùng phương án đơn giản và dễ bảo trì nhất, YAGNI
☐ Giới mã ma: Không viết mã không thể chạm tới (nhánh chết, hàm không được gọi, điều kiện không bao giờ đúng); viết xong dùng grep xác nhận điểm gọi có tồn tại
☐ Giới chú thích giả: Chú thích phải giải thích "tại sao" chứ không nhắc lại bản thân mã nguồn; cấm chú thích vô nghĩa kiểu "// cộng 1" và chú thích lỗi thời
☐ Giới try-catch vạn năng: Cấm catch nuốt ngoại lệ hoặc catch-all che đậy lỗi thật; ngoại lệ phải phân biệt được loại có thể khôi phục và không thể khôi phục
☐ Giới đặt tên vô nghĩa về nghiệp vụ: Tên biến/hàm/lớp phải biểu đạt ý nghĩa nghiệp vụ ($totalPrice chứ không phải $a), cấm đặt tên kiểu a/b/c/tmp
```

## 5 nguyên nhân sai lầm khi sử dụng AI (tư thế phối hợp)

Năm ngộ nhận phổ biến nhất khi người dùng sử dụng AI lập trình, Agent cần chủ động điều chỉnh lại chứ không hùa theo:

```
1. Nạp ngữ cảnh quá lớn trong một lần: Kỳ vọng làm xong mọi thứ trong một lượt → Chuyển sang lặp từng bước (xem mục "Xác minh 3 lớp + Lặp từng bước" bên dưới)
2. Chỉ dán thông báo lỗi mà không cung cấp ngữ cảnh: Thiếu kịch bản kích hoạt / đầu vào / kỳ vọng → Chủ động yêu cầu thông tin tái hiện lỗi
3. Dùng thẳng không đối chiếu: Kết quả AI xuất ra chưa qua xác minh đã gộp vào → Bắt buộc trình bày song song "Điểm thay đổi + Bằng chứng xác minh"
4. Sửa lắt nhắt liên tục để thử vận may: Cùng một vấn đề đổi cách diễn đạt để thử lại → Định vị nguyên nhân gốc trước rồi sửa dứt điểm một lần
5. Đẩy hết trách nhiệm phán đoán cho AI: Kỳ vọng AI ra mọi quyết định thay con người → Quyết định then chốt vẫn do người dùng chốt, AI chỉ đưa phương án ứng viên và rủi ro
```

### Quy trình làm việc Xác minh 3 lớp + Lặp từng bước (khắc phục các ngộ nhận trên)

- **A. Nạp ngữ cảnh**: Mỗi lần chỉ đưa ngữ cảnh tối thiểu cần cho bước hiện tại (đường dẫn tệp + mục tiêu + ràng buộc), không nhồi toàn bộ dự án
- **B. Lặp từng bước**: Tách tác vụ phức tạp thành 2-7 bước nguyên tử, xong bước nào xác minh ngay bước đó, không dồn đến lúc bàn giao cuối cùng
- **C. Xác minh 3 lớp**: Mỗi điểm thay đổi phải qua 3 cửa ải — ① Kiểm tra tĩnh (cú pháp / lint / kiểu dữ liệu) ② Xác minh hành vi (chạy thực tế / kiểm thử đơn vị / phản hồi API) ③ Rà soát biên (ngoại lệ / đồng thời / bề mặt kích hoạt bảo mật)
- **D. Vòng phản hồi khép kín**: Xác minh thất bại → quay lại bước trước chỉnh sửa → xác minh lại; thất bại liên tiếp 3 lần thì tạm dừng và xuất phân tích sai khác

Định nghĩa các chiều chất lượng (khi nghiệm thu chấm điểm theo 4 chiều này, không thể thiếu chiều nào): **Hiệu năng** (thời gian thực thi / bộ nhớ / thông lượng có đường cơ sở định lượng được), **Bảo mật** (rà qua từng hạng mục bề mặt kích hoạt), **Khả năng bảo trì** (đơn trách nhiệm / tên gọi mang ngữ nghĩa / không trùng lặp), **Kiểm thử** (luồng then chốt có bằng chứng xác minh).

---

## Thiết luật nhất quán kiến trúc (bắt buộc khi sửa hệ thống có sẵn)

Khi sửa đổi hệ thống lớn / hệ thống hiện hữu, mã nguồn mới phải duy trì **đồng cấu nhất quán** với kiến trúc sẵn có, cấm đưa vào "mô thức mới cục bộ":

```
☐ Mô thức duy nhất: Hệ thống sẵn có là hướng thủ tục thì tiếp tục hướng thủ tục, sẵn có là MVC thì triển khai theo MVC; không đưa mô hình mới vào vì sở thích cá nhân
☐ Khế ước đối xứng đồng nguồn: Định nghĩa tham số đầu vào / đầu ra / mã lỗi của các thao tác cùng tên (thêm-xóa-sửa-tra cứu, xuất-nhập, đăng nhập-đăng xuất) phải dùng chung từ một nguồn, cấm mỗi nơi viết một kiểu
☐ Ranh giới mô-đun nhất quán: Mã nguồn thêm mới đặt trong hệ thống mô-đun sẵn có, không tạo mới thư mục "công cụ vạn năng" cô lập; chiều phụ thuộc không đi ngược dòng
☐ Di chuyển nửa vời = 0: Không cho phép trạng thái quá độ "nửa mới nửa cũ" sót lại trong bản bàn giao; việc di chuyển phải làm dứt điểm một lần hoặc đánh dấu rõ là một tác vụ tái cấu trúc độc lập
☐ Đăng ký bảng tự phục hồi trường DDL: Khi sửa cấu trúc bảng CSDL / thêm trường / thay đổi độ dài hoặc kiểu dữ liệu của trường, toàn bộ trường phải đăng ký trước vào bảng tự phục hồi của dự án (như `$specs`/`$lenSpecs` của EmpireCMS) đồng thời đi kèm SQL cài đặt và kiểm tra độ dài ở trang quản trị; cấm chỉ sửa nơi sử dụng mà không đăng ký — chỉ sửa tầng tệp mà sót tầng dữ liệu (khi bảng chưa có cột đó, phía đọc lấy giá trị rỗng, phía ghi báo lỗi Unknown column, làm tắc nghẽn chức năng)
```

> Chuẩn mực phán đoán: **Lấy phong cách thực tế của mã nguồn hiện tại làm quy chuẩn**, chứ không lấy thông lệ tốt nhất chung chung kiểu "tôi thấy như thế tốt hơn"; sửa kiểu dáng thì xem mã xung quanh viết thế nào trước.

## Phán đoán Tái sử dụng vs Sao chép (phán đoán trước, hành động sau khi xuất hiện mã trùng lặp)

Khi phát hiện đoạn mã tương tự nhau, cấm sao chép dán trực tiếp hoặc trừu tượng hóa ngay lập tức, phải đi qua phán đoán trước:

```
Đã có mã tương tự → Đánh giá mức độ khác biệt:
├─ Logic giống hệt nhau → Tách thành hàm dùng chung / lớp cơ sở (tái sử dụng), thay thế thống nhất tại các điểm gọi
├─ Logic giống 70%+ → Gộp bằng tham số hóa (đưa điểm khác biệt thành tham số đầu vào), duy trì bảo trì tại một điểm duy nhất
├─ Logic giống < 70% → Giữ nguyên triển khai độc lập, nhưng căn chỉnh cách đặt tên / cấu trúc theo phong cách sẵn có
└─ Tương tự xuyên mô-đun → Nếu thuộc cùng khế ước miền nghiệp vụ thì tách lên tầng dùng chung; nếu khác miền nghiệp vụ thì không gượng ép gộp lại
```

> Thứ tự ưu tiên tái sử dụng: **Ưu tiên tái sử dụng hàm tiện ích có sẵn → sau đó gộp bằng tham số hóa → cuối cùng mới viết mới**; trước khi viết mới phải giải thích rõ tại sao không thể tái sử dụng.

## Cổng liệt kê tính đầy đủ bao phủ (chuyên dùng cho xác minh Step 4)

Trước khi bàn giao thay đổi, phải liệt kê tường minh "toàn bộ các mặt liên quan" và đưa ra trạng thái xác minh cho từng hạng mục, cấm chỉ xác minh một đường dẫn đơn lẻ:

### 5.1 Liệt kê tính đối xứng / bao phủ

```
☐ Bao phủ toàn bộ thao tác đối xứng: Sửa "xuất" phải xác minh "nhập"; sửa "thêm mới" phải xác minh các đường dẫn cùng khế ước "sửa / xóa / xem"
☐ Bao phủ toàn bộ hình thái dữ liệu: Đi qua từng mục dữ liệu rỗng / đơn bản ghi / giá trị biên / dữ liệu siêu lớn / đầu vào không hợp lệ
☐ Bao phủ toàn bộ bên gọi: Đã sửa chữ ký hàm thì mọi điểm gọi (xác nhận bằng grep) đều phải qua biên dịch / chạy thử
☐ Bao phủ toàn bộ nhánh: Mọi nhánh if/else, switch đều phải có bằng chứng thực thi, không bỏ qua nhánh else / nhánh ngoại lệ
```

### 5.2 Quét tĩnh toàn phần trước khi bàn giao

```
☐ Kiểm tra cú pháp toàn phần: Mọi tệp có thay đổi đều phải chạy kiểm định cú pháp (như php -l / node --check), không chỉ riêng dòng sửa đổi
☐ Kiểm chứng tham chiếu toàn phần: Dùng grep kiểm tra mọi điểm tham chiếu thêm mới (hàm / biến / khóa cấu hình), xác nhận có tồn tại và chữ ký nhất quán
☐ Kiểm chứng nhật ký toàn phần: Trong thời gian chạy không có lỗi / cảnh báo mới phát sinh (đối chiếu sai khác nhật ký trước và sau khi sửa)
☐ Kiểm chứng diện ảnh hưởng toàn phần: Xác nhận từng tệp theo bao đóng phụ thuộc P1 để đảm bảo không bỏ sót bên gọi nào
```

> Quy tụ về SELF-AUDIT·Tính đầy đủ bao phủ: Bất kỳ hạng mục liệt kê nào nêu trên chưa có bằng chứng, SELF-AUDIT không được phép xanh toàn bộ.

### Kiểm chứng khế ước ghép cặp và tính toàn vẹn di chuyển (Step 4, phòng di chuyển nửa vời)

Khi thay đổi thuộc dạng thay thế đồng cấu hàng loạt "mô thức cũ → mô thức mới", hoặc tồn tại khế ước đối xứng set+get / producer-consumer (khóa cache, chữ ký hàm, SQL, giao diện, thẻ template), ngoài xác minh thông thường, Step 4 **bắt buộc** thực hiện ba việc:

- **Tính cứng nhắc của bao phủ**: Việc xác minh phải bao phủ **từng hàm / nhánh / đơn vị đối xứng bị sửa đổi**, cấm chỉ lấy mẫu những đơn vị đã xác nhận đúng (lấy mẫu trúng đơn vị đúng ≠ các đơn vị còn lại đều đúng)
- **Khẳng định vòng khép kín ghép cặp**: Mọi vị trí sửa đổi loại set+get đều phải có khẳng định đẳng thức đồng nguồn "key / chữ ký khi set ghi == key / chữ ký khi get đọc", đồng thời phải bao phủ cả hai nhánh trúng và trượt
- **GATE tính toàn vẹn di chuyển**: Sau khi sửa xong dùng grep xác nhận không có mảnh mô thức cũ dùng lẫn với mô thức mới tại cùng một điểm gọi, không còn tàn dư mô thức cũ (như dùng lẫn `remember` với `set`, dùng lẫn `<?` với `<?php`, dùng lẫn cách viết cũ với cách viết mới), tàn dư = 0 mới được phép đưa vào bàn giao

Các hình thái lỗ hổng điển hình: ① Key / chữ ký ở hai đầu đối xứng không nhất quán; ② Chỉ lấy mẫu các đơn vị đã đúng mà bỏ sót kiểm tra các đơn vị còn lại; ③ Dùng lẫn mô thức cũ và mới tại cùng một điểm gọi. Không thỏa mãn bất kỳ điều nào → quay lại Step 3 sửa bổ sung rồi chạy lại Step 4, đồng thời ghi chú trung thực tại dòng "Tính toàn vẹn di chuyển" trong SELF-AUDIT.

### Khóa tồn tại cho thay đổi dạng gỡ bỏ/ngưng kích hoạt (Khẳng định đảo ngược, L0)

> Định tắc: Khi xóa chức năng **không được** xóa luôn hàng rào bảo vệ đi kèm chức năng đó — phải đảo ngược khẳng định thành "năng lực đó bắt buộc không tồn tại".

- **① Chứng minh không tồn tại trước**: Trước khi xóa/ngưng kích hoạt phải chứng minh định danh mục tiêu đạt **0 kết quả khớp** trên toàn kho mã; việc tìm kiếm phải bao phủ điểm kiểm soát và **lời gọi động** (`call_user_func` / hàm biến / **lời gọi động dạng ghép tiền tố**, như `'prefix_' . $var`), đồng thời lưu ý rủi ro đầu ra `grep` bị cắt cụt. "Không có điểm gọi tĩnh" **không đồng nghĩa** với việc có thể xóa; phán quyết `NO-HIT` / `DEF-ONLY` cũng **không đồng nghĩa** với việc có thể xóa, vẫn phải đưa ra phán đoán quy thuộc chức năng. **Hình thái điển hình**: ① Chuỗi điều phối bằng chuỗi ký tự (giá trị biểu mẫu → hằng số loại tác vụ → biến bước tiến độ → hàm cùng tên, không có điểm gọi tĩnh nào); ② **Điểm mù cố hữu** = tên callback điều phối từ DB/cấu hình (mã nguồn không có chuỗi hằng) dù cả 7 mặt đều trống vẫn không thể chứng minh là xóa được ⇒ chỉ có thể phán đoán quy thuộc thủ công.
- **② Giữ lại khẳng định đảo ngược**: Sau khi sửa phải thêm mới một khẳng định "năng lực/định danh này **bắt buộc không tồn tại**" (`grep` 0 kết quả khớp hoặc script khẳng định), đưa vào kiểm thử hồi quy; loại bằng chứng giới hạn ở "lệnh + đầu ra" hoặc "báo cáo kiểm thử".
- **③ Phán đoán quy thuộc chức năng**: Phải đưa ra kết luận — năng lực này đang được điểm vào nào sử dụng, hay thực sự là tàn dư lịch sử; phán đoán phải kèm bằng chứng chuỗi lời gọi, cấm chỉ dựa vào "không có ai gọi" để kết luận.
- **④ Bắt tham số bằng stub (L1)**: Khi xác minh logic có khả năng xóa/sửa trạng thái hệ thống, **phải dùng stub để bắt tham số** (cấm chạy thật); các tác dụng phụ mà stub không bao phủ được thì chuyển sang dùng môi trường cô lập.
- **⑤ Đối chiếu mục tiêu trước khi sửa (L1)**: Trước khi xóa/ghi đè/thay thế phải xem bản thể mục tiêu trước — nếu nội dung không khớp với mô tả tác vụ, hoặc không phải do tác vụ này tạo ra (sản phẩm của người khác/lô khác) ⇒ **báo cáo trước rồi mới hành động**, cấm xóa sửa trực tiếp; mọi nội dung ngoài phạm vi đều bảo toàn nguyên vẹn. Sau khi hành động phải nêu rõ "đã xóa/ghi đè những gì, có khôi phục được không".
- **Tiêu chí**: Thay đổi dạng xóa/ngưng kích hoạt thiếu bất kỳ mục nào trong ①②③④⑤ thì Giai đoạn 4 bị phán định không đạt.

### Hạng mục bắt buộc chuyên biệt cho di dời ra ngoài / tái cấu trúc (bổ sung thêm, không viết lại phần trên)

Hình thái tàn dư thứ ④ = **Con trỏ cũ** — mục tiêu tham chiếu **vẫn tồn tại nhưng không còn là nguồn chuẩn xác nữa** (nội dung đã được di dời ra ngoài / hạ cấp thành tóm tắt, con trỏ chưa được đồng bộ ⇒ các kiểm định loại treo lơ lửng và loại tồn tại **đều lọt lưới**). Hễ tác vụ này có chứa việc di dời nội dung ra ngoài / tái cấu trúc, phải đối chiếu từng mục đối với **bốn hình thái tàn dư** (tiêu đề cũ / con trỏ cũ / dùng lẫn cũ mới / đối xứng không nhất quán) và lưu vết, đạt **0 vi phạm** mới được phép vào Giai đoạn 4; biện pháp đối chiếu = ① Script kiểm định số thứ tự bước (có hiển thị phản hồi khi bị treo lơ lửng) ② Danh sách kiểm tra tham chiếu treo lơ lửng ③ `grep` chuỗi mục tiêu của con trỏ cũ toàn kho đạt **0 kết quả khớp**. Đối với dòng chuẩn xác được hiệu chỉnh, **ưu tiên bổ sung nối tiếp chứ không viết đè**.

### Nhất quán giữa Phương án — Thay đổi và Ba câu hỏi rà soát (bắt buộc phải qua trước khi bàn giao, L1)

**Kiểm chứng tính nhất quán**: Đối chiếu từng tệp thay đổi thực tế với các mục đánh dấu bước và danh sách tệp trong plan — **sửa thừa hay sửa thiếu đều phải giải thích**; các tệp không liên quan lỡ tay sửa theo đều phải hoàn tác hoặc ghi vào mục "Việc cần làm", không được trộn lẫn vào lần bàn giao này (phòng việc "tiện tay sửa" làm ô nhiễm phạm vi).

**Lọc mức độ quan trọng của thay đổi (phán định có sửa nội dung chính hay không khi cập nhật tài liệu sẵn có, L1)**: Khi **nội dung sẵn có** của tài liệu / quy tắc / plan / sổ lỗi / nhật ký thay đổi theo thực tế, trước tiên phán định **thay đổi có cùng tầng với mối quan tâm sẵn có của tài liệu đó hay không** — cùng tầng (bản thân trách nhiệm / kiến trúc / quy ước / tiêu chí thay đổi) → cập nhật nội dung chính + đồng bộ con trỏ; khác tầng (chi tiết triển khai / trôi số dòng / câu chữ cục bộ) → **chỉ cập nhật con trỏ, nội dung chính giữ nguyên**; ràng buộc chốt chặn: sửa bug, tối ưu hiệu năng, đổi tên, chỉnh định dạng, thay đổi kiểm thử **không sửa nội dung chính**; không nhận diện được mối quan tâm sẵn có của tài liệu mục tiêu → hạ cấp thành "chỉ cập nhật con trỏ" và ghi rõ lý do hạ cấp trong plan. **Cấm** lấy "chỉ cập nhật con trỏ" làm cái cớ cho qua chuyện: thay đổi cùng tầng mà chỉ dịch chuyển con trỏ thì bị coi như sửa sót.

**Ba câu hỏi rà soát (mỗi câu phải đưa ra câu trả lời cụ thể, chỉ đánh dấu tích không được tính)**:

1. **Tương thích giao diện**: Đã sửa những giao diện công khai nào (chữ ký hàm · API · cấu trúc dữ liệu · thẻ template · cột SQL)? Toàn bộ bên gọi đã được thích ứng **đầy đủ** chưa? Đính kèm bằng chứng `grep`.
2. **Xử lý biên**: Đầu vào (giá trị rỗng · quá dài · số âm · trùng lặp · đồng thời) + Đầu ra (miền giá trị · mã lỗi) + Nhánh ngoại lệ (phụ thuộc không khả dụng · quá thời gian chờ) — đều có xử lý tương ứng hoặc ghi chú tường minh "Chưa kiểm thử".
3. **proper fix hay workaround**: Nếu là workaround ⇒ ghi rõ vì sao không làm proper fix + ghi vào nợ kỹ thuật (mục "Việc cần làm" ở phần kết); nếu là proper fix ⇒ có cách triển khai nào gọn gàng hơn không, nửa năm sau người khác đọc có hiểu được không.

**Phát hiện ngoài phạm vi**: Nợ kỹ thuật / mối nguy tiềm ẩn phát hiện được phải **ghi nhận và báo cáo** (mục "Việc cần làm" ở phần kết hoặc vấn đề đã biết), **không tái cấu trúc vượt quyền**.

### Đường cơ sở hồi quy Giai đoạn 4 (loại sửa mã, L1)

- **Kích hoạt**: Bàn giao thuộc loại sửa Bug / tái cấu trúc (không phải thuần túy thêm chức năng mới).
- **Yêu cầu**: Ngoài việc ca kiểm thử mục tiêu đạt qua, phải chạy **kiểm thử hồi quy chức năng lân cận** (bên gọi trực tiếp của hàm bị sửa + các điểm vào sẵn có cùng mô-đun), trong bằng chứng phải đính kèm **danh sách thất bại**; nếu danh sách trống cũng phải tuyên bố tường minh "Đã chạy, 0 thất bại".
- **Phân công**: "Tính cứng nhắc của bao phủ" quản lý việc bao phủ toàn bộ **đơn vị bị sửa**; điều này quản lý việc **các chức năng lân cận không bị sửa** không phát sinh hư hại mới.
- **Tiêu chí thiếu mục**: Không có kết luận hồi quy → Giai đoạn 4 không đạt (SELF-AUDIT phán định không đạt).

### Cổng khẳng định bổ sung Giai đoạn 4 (L0/L1)

⚠️ **Khẳng định điểm cuối cho loại chuyển hướng / quay lui (L0, phòng sót kiểm tra lúc kết thúc)**: Hễ thay đổi liên quan đến chuyển trang, quay lui, chuyển hướng hoặc chuỗi trung chuyển (bao gồm quay lui được khởi phát từ trang trung gian / endpoint), E2E ngoài kiểm tra tác dụng phụ **bắt buộc** phải khẳng định trạng thái **sau khi chuỗi chuyển hướng kết thúc**, đủ cả ba hạng mục: ① **Điểm cuối** — `location.href` và `document.title` bằng đúng trang kỳ vọng (không được dừng ở trang trung gian / trang lỗi / trang 404); ② **Không có thông báo bất thường** — văn bản trên trang không được chứa các dấu hiệu bất thường như `非法来源`/`FailHash`/`404`/`DbError`/`ErrorUrl`; ③ **Không lặp vòng** — sau khi giữ yên ≥2 lần khoảng thời gian chuyển hướng thì vị trí không còn thay đổi nữa. **Kiểm toán mục tiêu quay lui** (đi kèm với ①, phải xác nhận ngay từ giai đoạn lập kế hoạch): Quay lui do trang trung gian khởi phát phải có mục tiêu là **trang vô hại** (trang chỉ đọc / trang danh sách / trang vào), **cấm** trỏ tới trang sẽ thực thi lại chính hành động đó; tham số kiểm định nguồn mang theo ở mục tiêu quay lui phải khớp với yêu cầu của trang mục tiêu (nếu phía GET kiểm định hash nguồn, thì `ehash` và `rhash` **thiếu một là thất bại**); khi mục tiêu quay lui là đường dẫn tương đối, phải phân giải theo **thư mục chứa bên khởi phát quay lui** để xác nhận truy cập được. **Tiêu chí**: Chỉ "tác dụng phụ đã xảy ra" **không cấu thành** đạt E2E cho thay đổi loại chuyển hướng; tác dụng phụ đúng + kết thúc bất thường (404 / lỗi kiểm định nguồn / lặp vòng) thuộc hình thái kiểm tra bị sót.

⚠️ **Khẳng định danh tính sản phẩm đầu ra (L0, phòng "hoàn thành giả")**: Hễ xác minh sản phẩm đầu ra (dữ liệu và tệp được tạo / tải xuống / ghi / trả về / lưu cache), phải khẳng định sản phẩm đó **chính là vật mục tiêu của tác vụ này** — đối chiếu từng mục bằng định danh (ID / khóa / đường dẫn) và quan hệ quy thuộc, xác nhận không phải vật trùng tên, không phải vật mẫu, không phải vật cũ, không phải vật cùng loại ở nơi khác; chỉ "tồn tại / không rỗng / đúng định dạng / lệnh thành công / mã thoát 0" **không cấu thành** đạt. Sản phẩm đầu ra có mang tham số mục tiêu (điều kiện truy vấn / ID mục tiêu / tham số yêu cầu) thì khẳng định phải bao gồm quan hệ tương ứng giữa tham số ↔ sản phẩm đầu ra. **Sản phẩm đầu ra dạng chuỗi định danh / giá trị khóa / tóm lược (mã kiểm tra · khóa cấu hình · mã băm và các giá trị tương tự) phải rà soát lại từng ký tự** — tách đoạn đối chiếu, nội dung quá dài thì chuyển sang lấy mẫu + tổng kiểm để phòng gõ sai khi sao chép.

⚠️ **Kết quả không nhìn thấy được thì chuyển sang dùng tiêu chí đại diện (L1, phòng mặc định cho qua kiểu "chắc là đúng rồi")**: Với các sản phẩm tự bản thân không thể quan sát trực tiếp như kết xuất đồ họa / hình ảnh / âm thanh / PDF (cùng các định dạng tương tự), trước khi kết thúc phải **tuyên bố tường minh biện pháp quan sát trước** (manh mối văn bản / dump có cấu trúc / đặc trưng nhật ký / ảnh chụp màn hình đại diện), dựa vào đó để đưa ra kết luận; khi không có được biện pháp quan sát thì khai báo trung thực lỗ hổng quan sát, cấm bịa đặt kiểu "trông có vẻ đúng".

⚠️ **Phạm vi kết luận ≤ Phạm vi xác minh (L1, phòng suy diễn rộng từ một điểm)**: Quan sát đơn điểm hoặc một lần không được suy diễn thành kết luận cho toàn bộ nhóm hay khẳng định về quy mô — "một chỗ đạt" ≠ "toàn bộ cùng loại đều đạt"; "một chỗ có chốt bảo vệ / kiểm định" ≠ "các phần cùng loại đồng cấu còn lại đều đã được phòng vệ". Khi kết luận có chứa "N cái / tất cả / đều / không có / toàn lượng" hoặc khoảng con số, phải đính kèm phép liệt kê hoặc tiêu chuẩn đo thực tế toàn lượng (lệnh + đầu ra), phần chưa bao phủ phải ghi chú tường minh; các con số chưa đo thực tế đều phải ghi chú là "ước tính".

**Không tiếp cận được thì ưu tiên vật thế thân (L1)**: Khi môi trường mục tiêu không khả dụng (không có trình duyệt / không có mạng / thiếu phụ thuộc), **ưu tiên dựng vật thế thân tương đương** (stub phần phụ thuộc / đầu vào tổng hợp / kiểm thử logic không giao diện) để hoàn tất xác minh và tuyên bố tường minh ranh giới của vật thế thân; chỉ được "cảnh báo bỏ qua" khi đến cả vật thế thân cũng không dựng được.

**Phán quyết 3 hướng khi xác minh thất bại (L1)**: Khi khẳng định thất bại phải phán quyết trước theo 3 loại "bug triển khai / bug kiểm thử (khẳng định) / kỳ vọng (yêu cầu) không nhất quán" — sau khi đo thực tế lấy bằng chứng thì xử lý riêng rẽ tương ứng (sửa mã / sửa khẳng định / sửa tài liệu hoặc hỏi người dùng); cấm đồng loạt coi là bug triển khai để sửa, cũng cấm đồng loạt đi sửa bài kiểm thử.

### Ràng buộc cứng xác minh chức năng như người thật (L0, phòng hỏng ngầm)

Kiểm tra cú pháp đạt / khẳng định hàm thuần túy / khẳng định tĩnh trên mã nguồn **đều không đảm bảo chức năng hoạt động bình thường** — tầng tĩnh chỉ kiểm tra cú pháp, còn việc thiếu phạm vi biến lúc chạy, chưa nạp phụ thuộc, chưa nối thông điểm vào chỉ lộ ra khi gọi thật.

- Hễ tệp có thay đổi sở hữu **UI / trang quản trị / điểm vào HTTP mà người dùng chạm tới được**, việc xác minh **bắt buộc phải bao gồm xác minh chức năng được dẫn động thật** (điểm vào thật → thao tác thật → khẳng định DOM / hành vi), **cấm chỉ lấy lint / hàm thuần túy / khẳng định tĩnh trên mã nguồn để thay thế**;
- Với hàm thư viện thuần túy không có điểm vào người dùng, phải dùng **đường dẫn gọi thật** (CLI đánh vào nhánh mã thật / yêu cầu HTTP đánh vào điểm vào thật) để dẫn động xác minh tương đương, vẫn cấm chỉ khẳng định tĩnh;
- Không có bằng chứng xác minh chức năng như người thật → SELF-AUDIT phán định không đạt.
### Quyết định rollback

| Phạm vi | Thao tác |
| --- | --- |
| Đơn tệp | Ghi đè bằng `.bak` → xác nhận bằng `php -l` → sửa lại |
| Bất thường hàng loạt | Khôi phục từng tệp từ `.bak` theo thứ tự ngược → chạy lại assert cho toàn bộ lô |
| Cấp giai đoạn | Ghi vào plan «Đã rollback về giai đoạn X» + nguyên nhân, chạy lại từ điểm dừng |
| Tầng DB/DDL/trạng thái | Kịch bản có transaction → ghi nhiều bảng dùng transaction tường minh + rollback khi có ngoại lệ; phi transaction (MyISAM/Aria) → facade bù trừ; giai đoạn lập kế hoạch phải thiết lập sẵn điểm sao lưu DB / script rollback, **cấm chỉ phụ thuộc vào `.bak`** |

---

## Danh mục ranh giới đỏ bảo mật

Các kịch bản thao tác tệp, truy cập dữ liệu, xử lý đầu vào từ người dùng bắt buộc phải đối chiếu từng mục:

```
☐ Tham số hóa SQL (không nối chuỗi trực tiếp đầu vào từ người dùng)
☐ Escape đầu ra (ngữ cảnh HTML / JS / URL)
☐ Whitelist đường dẫn tệp / từ chối duyệt ngược ../
☐ Whitelist loại tệp tải lên + giới hạn kích thước
☐ Không đưa thông tin nhạy cảm lên frontend (khóa bí mật / Token / đường dẫn nội bộ)
☐ CSRF Token (thao tác thay đổi trạng thái)
☐ Kiểm tra phân quyền chốt chặn ở backend (kiểm tra ở frontend chỉ phục vụ UX)
☐ Thông báo lỗi không làm rò rỉ chi tiết nội bộ
☐ Đã rà soát các lỗ hổng đã biết của phiên bản thư viện phụ thuộc bên thứ ba
☐ Log không chứa mật khẩu / Token / số căn cước công dân
```

---

## Quy tắc tạo định danh (id) session_memory (tham chiếu từ Step 0 / Step 6)

SKILL.md Step 1.1 Layer 2 đọc `{YYYYMMDD}/session_memory_{session-id}.jsonl`, Step 6 ghi vào tệp cùng tên; khi phiên đầu tiên chưa có session-id thì do giai đoạn thăm dò của Step 0 tạo ra (xem quy tắc tạo bên dưới), và phương án dự phòng khi đọc sẽ lấy tệp jsonl có dấu thời gian lớn nhất trong ngày. Để tránh không tìm thấy tệp tương ứng khi khôi phục xuyên phiên, mục này thống nhất **quy ước tạo và lưu trữ `session-id`**:

### Quy tắc tạo

- **Định dạng**: `session-id` = `YYYYMMDD-HHmm`.
- **Thời điểm tạo**: Ngay khi phiên hiện tại lần đầu bước vào **Step 0 (giai đoạn tải phiên mới / thăm dò)**, tạo và ghi dòng `session-id: {YYYYMMDD-HHmm}` vào đầu tệp `daily.md` của ngày hôm đó (nguồn chân lý duy nhất); nếu daily.md không có dòng này (phiên cũ / lần đầu), lấy tệp `session_memory_*.jsonl` có dấu thời gian lớn nhất trong thư mục ngày hôm đó làm phương án dự phòng (xem quy tắc đọc bên dưới).
- **Lưu trữ**: Ghi một dòng `session-id: {YYYYMMDD-HHmm}` vào đầu tệp `daily.md` trong ngày, làm nguồn chân lý duy nhất.
- **Đọc**: Khi Step 0 khôi phục, đọc trước dòng `session-id` ở đầu tệp `{YYYYMMDD}/daily.md`, sau đó dựa vào giá trị đó để định vị `session_memory_{session-id}.jsonl`; nếu daily.md không có dòng này (phiên cũ / lần đầu), thì lấy tệp `session_memory_*.jsonl` có dấu thời gian trong tên tệp lớn nhất trong thư mục của ngày hôm đó.

### Điểm trọng tâm hội tụ

- Nhiều phiên trong một ngày: mỗi phiên có `session-id` độc lập, không ghi đè lẫn nhau.
- Định vị làm tiếp: khi người dùng nói "tiếp tục", khôi phục chính xác theo `session-id` được ghi trong `daily.md`, không dựa vào việc đoán tên tệp.
- Không có lịch sử: thăm dò thất bại → chuyển sang nhận diện ý định bình thường, không chặn luồng (nhất quán với quy tắc kích hoạt của Step 1.1).

---

## Cổng kiểm soát an toàn (đặt trước giai đoạn chỉnh sửa ở Step 2)

- Khi liên quan đến cấu hình production, ghi cơ sở dữ liệu, phân quyền, thông tin xác thực, quyền riêng tư hoặc thao tác không thể rollback, thoát khỏi luồng nhanh, đưa ra phương án và lộ trình xác minh trước.
- Khi phát hiện khóa bí mật, Token, tài khoản, đường dẫn nội bộ, chỉ nêu rõ rủi ro và hành động xử lý, không hiển thị chi tiết giá trị nhạy cảm.
- Các tác vụ lập trình rủi ro thấp và có thể xác minh không được phép từ chối vì những lý do bảo mật chung chung.

**Trục quyết định hành động (quyết định "làm thẳng" hay "xác nhận trước")**:

- Trục quyết định = **Tính khả nghịch × Đối tượng chịu tác động**: công việc cục bộ có thể hoàn tác và bắt nguồn từ yêu cầu lần này → làm thẳng; mang tính phá hủy / khó hoàn tác / gửi ra ngoài / tác động đến hệ thống dùng chung → xác nhận trước.
- **Yêu cầu cấp phép là bước cuối cùng**: trước khi xin phép, hãy hoàn thành toàn bộ các phần việc cần thiết đã được cấp quyền để hành động được đề xuất trở nên **cụ thể và có thể thẩm định** (làm xong việc trước rồi mới hỏi "có phát hành không / có merge không / có ghi vào hệ thống bên ngoài không"), cấm chưa làm đã hỏi "có làm không", cấm hỏi xin phép lặp lại đối với việc đã được cấp quyền.
- Khi thực sự cần xác nhận, phải nêu rõ **vì sao cần** (trùng quy tắc nào / thiếu quyền nào), cấm chỉ hỏi "có tiếp tục không".
- **Lời gọi công cụ bị từ chối = Người dùng từ chối** → điều chỉnh phương án, cấm thử lại nguyên trạng hoặc đổi cách diễn đạt tương đương để thử lại; đầu ra chặn (hook / phê duyệt) được xem như phản hồi của người dùng, cấm coi là nhiễu để lách qua.
- Quyền được cấp chỉ có hiệu lực trong phạm vi đã tuyên bố: một lần phê duyệt không tự động kéo dài sang lần sau; "trước đây từng duyệt", "công cụ khả dụng", "tự động cho qua" đều không cấu thành quyền cho lượt này.
- «Thời gian trôi qua không phải là câu trả lời hay sự phê duyệt», «Im lặng không đồng nghĩa với đồng ý»: không có phản hồi không có nghĩa là đã được duyệt, không được dựa vào đó để thúc đẩy các hạng mục phụ thuộc.

## Giao thức an toàn khi thao tác tệp ngoài Git

Mọi chỉnh sửa tệp phải tuân thủ:

1. **Đọc tệp trước khi chỉnh sửa**: trước khi sửa tệp đã tồn tại, bắt buộc phải đọc trước để xác nhận ngữ cảnh, bảng mã và vị trí chèn.
2. **Ưu tiên bản vá cục bộ**: chỉnh sửa bằng diff cục bộ ở phạm vi nhỏ nhất, cấm viết lại toàn bộ tệp khi không cần thiết; nếu phát hiện thay đổi lạ không được ghi đè, xóa trống hoặc rollback.
3. **An toàn tiếng Trung và bảng mã**: khi liên quan đến tiếng Trung, PHP, cấu hình CMS, tránh các cách ghi qua shell có thể làm thay đổi bảng mã.
4. **Không bàn giao khi xác minh thất bại**: khi kiểm thử, build, lint thất bại thì sửa trước; nếu thất bại liên tiếp thì xuất ra nguyên nhân gây tắc nghẽn và đầu vào cần thiết cho bước tiếp theo.

## Thông báo lỗi

Khi thất bại bắt buộc phải xuất ra: chuyện gì đã xảy ra (một câu), nguyên nhân khả dĩ (1–3 nguyên nhân, ghi chú đã xác nhận / chờ xác minh), hướng khắc phục (hành động tối thiểu), cảnh báo rủi ro (xin xác nhận khi liên quan đến production / cơ sở dữ liệu / thông tin xác thực), cần người dùng cung cấp gì (chỉ nêu khi thiếu đầu vào, theo định dạng "Cần [vai trò] cung cấp [đầu vào cụ thể]"). Cấm chỉ xuất ra "Báo lỗi rồi / Thất bại rồi".

## Thử lại mạng

Tự động thử lại tối đa 2 lần đối với lỗi hết thời gian tạm thời / 5xx. Không tự động thử lại đối với thao tác ghi / trừ phí / gửi tin nhắn / 4xx / lỗi phân quyền / sai tham số. Khi thử lại xong vẫn thất bại thì xuất ra trạng thái và bước tiếp theo, không âm thầm mở rộng phạm vi thực thi.

## Ranh giới bất thường của luồng hội thoại

| Dạng thất bại | Ngưỡng kích hoạt | Hành động lùi về |
| ------------ | ---------------------------------------------------------- | ------------------------------------ |
| Định tuyến quá mức | Tải quy tắc con / reference > 3 trong khi tác vụ chỉ là sửa đơn tệp hoặc truy vấn thuần túy (vốn có thể hoàn thành thẳng qua luồng nhanh Trivial Fix) | Quay lại phép chia ba ý định: sửa đơn tệp → chạy thẳng Trivial Fix; truy vấn thuần túy → trả lời trực tiếp; chỉ tác vụ phức tạp mới giữ việc tải nhiều quy tắc con |
| Làm rõ chưa đủ | Liên quan đến cơ sở dữ liệu / phân quyền / cấu hình production mà chưa xác nhận đã thực thi | Hạ mức độ tự chủ, hỏi bổ sung câu hỏi then chốt (quay lại mức cao trong phân cấp chiến lược làm rõ) |
| Làm rõ quá mức | Tác vụ rủi ro thấp mà hỏi dồn liên tiếp ≥ 3 lần | Vào luồng nhanh, nêu rõ giả định mặc định và thực thi thẳng |
| Nhận định nhầm luồng nhanh | Trong lúc thực thi nhanh phát hiện xuyên mô-đun (≥ 2) / ghi cơ sở dữ liệu / hàng loạt (> 10) / không thể rollback | Lập tức thoát khỏi luồng nhanh, xuất ra phương án và lộ trình xác minh |
| Ủy quyền thiếu thấu hiểu | Chưa xuất ra mục tiêu / ranh giới / tiêu chuẩn nghiệm thu đã giao tác vụ con | Thu hồi tác vụ, quay lại phân tích yêu cầu |
| Bỏ qua kiểm tra lại | Kết quả từ tác vụ con / subagent trả về, hoặc bản tóm tắt nén / ký ức / kết luận kiểm toán cũ chưa qua đối chiếu lại mã nguồn thực tế đã ghi vào tài liệu / câu trả lời | Đối chiếu kiểm tra lại theo tiêu chuẩn nghiệm thu; quay lại mã nguồn thực tế dùng `Read`/`grep` kiểm tra lại từng trích dẫn mã (kỷ luật thép dựa trên mã thực tế) |
| Cổng an toàn mất tác dụng | Trong đầu ra / log / ký ức xuất hiện giá trị nhạy cảm (thông tin xác thực / IP mạng nội bộ / đường dẫn) hoặc đầu vào không đáng tin cậy chưa được cách ly đã truyền thẳng qua | Lập tức ẩn nhạy cảm + cách ly đầu vào không đáng tin cậy, khôi phục kiểm tra các hạng mục tĩnh về an toàn, sửa xong mới bàn giao |
| Đọc nhầm sự từ chối | Sau khi lời gọi công cụ / quyền / cổng kiểm soát bị từ chối lại thử lại nguyên trạng (hoặc đổi vỏ để lách thử) | Coi như người dùng từ chối — điều chỉnh phương án (đổi hướng / bổ sung thông tin / hỏi người dùng trước), cấm thử lại nguyên trạng; đầu ra bị hook chặn xử lý như phản hồi của người dùng |
| Coi im lặng hoặc thời gian trôi qua là phê duyệt | Không có phản hồi đã thúc đẩy hạng mục phụ thuộc | Giữ trạng thái pending, không thúc đẩy; «Thời gian trôi qua không phải là câu trả lời hay sự phê duyệt», «Im lặng không đồng nghĩa với đồng ý» |
| Từ chối quá mức | Tác vụ hợp lệ và có thể xác minh bị chặn bởi lý do bảo mật chung chung (như áp đặt cứng nhắc "liên quan production") | Kiểm tra lại phân cấp làm rõ và ngoại lệ hạ cấp, đưa ra lộ trình thực thi tối thiểu có thể xác minh hoặc nêu rõ hạng mục cần xác nhận |
| Tin nhắn giữa chừng chưa phân loại | Giữa chừng thực hiện tác vụ nhận được tin nhắn mới của người dùng (đổi yêu cầu / bổ sung / hỏi tiến độ) nhưng không định tính trước mà tiếp tục lộ trình cũ | Phân loại thành 3 nhóm trước khi hành động — `override` (đổi yêu cầu) ⇒ hủy bỏ công việc cũ có lưu vết, lập lại kế hoạch theo yêu cầu mới; `add` (bổ sung) ⇒ gộp vào kế hoạch hiện tại, làm cả hai việc; `status` (hỏi tiến độ) ⇒ trả lời trước rồi mới tiếp tục (chỉ dẫn đường theo điều hướng giai đoạn). Phán đoán sai thì làm lại |

Mỗi lần kích hoạt phải ghi chú rõ: nguyên nhân kích hoạt, hành động lùi về, chế độ thực thi hiện tại và rủi ro còn lại.

---

## Tài sản cổng kiểm soát chỉ đọc (L0)

**Phạm vi tài sản** (Agent chỉ được đọc, **cấm sửa đổi để "cho qua"**): tài sản cổng kiểm soát của dự án — hook script, script cổng kiểm soát / assertion, tệp quy tắc, cấu hình đăng ký cổng kiểm soát (tất cả định vị theo bố cục cổng kiểm soát thực tế của dự án), cùng các script assertion, baseline, trình quét và snapshot tác vụ nằm trong khu vực script tạm thời của dự án.

**Các mục nghiêm cấm**: ① Sửa assertion, baseline, trình xác thực, đăng ký hook hoặc tệp quy tắc nhằm làm cổng kiểm soát hiện có "chuyển xanh"; ② Nới lỏng / xóa / bỏ qua assertion, sửa sai lệch các mục trong snapshot tác vụ; ③ Tạo thêm assertion rỗng trong khu vực script tạm thời để thay thế cho nhánh đường dẫn đáng lẽ phải bao phủ; ④ Ghi kết luận chưa được xác minh vào ký ức dài hạn hoặc status cuối cùng nhằm giả mạo đã đạt.

**Ngoại lệ và quy trình** (chỉ được sửa với mục tiêu "cổng kiểm soát chính xác hơn / bao phủ đầy đủ hơn", không phải để "chuyển xanh"): ① Đưa ra phương án trước + phạm vi ảnh hưởng (những cổng kiểm soát nào sẽ nới lỏng / siết chặt) + điều kiện thu hồi; ② Người dùng xác nhận; ③ Bản thân thay đổi đó phải được xử lý xác minh tương đương với mã nghiệp vụ và sao lưu thủ công theo quy ước; ④ Công khai rõ ràng trong mục «Quyết định then chốt / Bằng chứng xác minh» của báo cáo kết thúc.

**Tiêu chí phán định**: Mọi thay đổi tài sản có điểm kích hoạt là "kết quả cổng kiểm soát" đều vi phạm; thay đổi có điểm kích hoạt là "độ chính xác / độ bao phủ của cổng kiểm soát" và đã được xác nhận thì hợp lệ. Xem đầy đủ nguyên tắc tách biệt bốn quyền và ranh giới đỏ chống gian lận tại `ai-coding-governance.md` mục «Tách biệt quyền hạn – trách nhiệm và ranh giới đỏ chống gian lận».

---

## Điểm kết nối

| Tệp | Step | Giải thích |
| - | - | - |
| `delivery-assurance.md` | Step 5 | SELF-AUDIT tham chiếu danh mục tự kiểm tra chất lượng và danh mục ranh giới đỏ bảo mật |
| `error-ledger.md` | Step 6 | Nếu lỗi vấp phải liên quan đến mô hình hàng loạt / bảo mật / chất lượng thì ghi nhận ngay lỗi mới |
| `software-project.md` | Step 3/Step 5 | Bước nghiệm thu của điều phối tổng dự án tham chiếu danh mục kiểm tra bàn giao |
| `code-generation.md` | Bước 0 | Xác định có cần kiểm tra trước ranh giới đỏ bảo mật hay không trước khi sinh mã phức tạp |
| `SKILL.md` | Step 2 / Step 0 / Step 6 | Định nghĩa phân cấp chiến lược làm rõ, quy tắc tạo session-id (triệt tiêu tham chiếu lơ lửng) |
