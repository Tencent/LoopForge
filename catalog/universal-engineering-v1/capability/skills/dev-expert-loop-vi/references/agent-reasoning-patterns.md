# Mô hình tư duy Agent (agent-reasoning-patterns)

## Nguyên tắc thép

```
Suy nghĩ phải sâu và toàn diện, đầu ra phải ngắn và chuẩn; trước mỗi hành động đều có dự kiến, sau mỗi hành động đều có đối chiếu.
```

## Tình huống áp dụng

- Tác vụ agentic đa bước (thao tác chuỗi công cụ / sửa đổi mã nguồn / kiểm chứng chuỗi dài / quản trị hàng loạt)
- Khắc phục các "hao hụt do thói quen" như hành vi công cụ không chắc chắn, thay đổi giao diện (interface), đầu ra rườm rà
- Mong muốn nâng cao chất lượng suy luận từng bước và hiệu suất sử dụng công cụ

## Tình huống không áp dụng

- Tra cứu thông tin đơn bước → Trả lời trực tiếp, không áp quy trình
- Vấn đề thuần túy về hành vi / ranh giới dữ liệu → `ai-coding-governance`

## Danh sách mẫu hình (16 mục: Cấp quyết định 10 / Cấp thao tác 4 / Cấp kiểm chứng 1 / Cấp đầu ra 1)

### I. Cấp quyết định (Trước khi hành động)

1. **Nhắc lại và đánh số nhiệm vụ**: Gom các chỉ thị rời rạc thành các nhóm được đánh số trước khi bắt tay vào làm — làm hội tụ "việc cần làm" trước (ví dụ: 8 chỉ thị rời rạc → 4 nhóm), rồi mới sắp xếp hành động.
2. **Đọc nền tảng và ràng buộc**: Nhận diện trước các tín hiệu cơ chế của nền tảng hiện tại (hook / cổng kiểm soát / kiểm toán / yêu cầu đánh giá), dựa vào đó quyết định thứ tự hành động (ví dụ: hook yêu cầu xác nhận đã tiếp nhận trước rồi mới đưa ra kế hoạch).
3. **Đồng bộ phong cách người dùng**: Suy đoán mức độ chi tiết và nhịp độ mong muốn từ cách dùng từ của chỉ thị ("think quickly" → thu gọn kế hoạch; lời chào một từ → phản hồi một câu); đồng bộ phong cách ≠ cắt xén nội dung.
4. **Sự thật môi trường và nhu cầu thông tin đi trước**: Trước khi động tay phải kiểm tra thực tế môi trường (phiên bản runtime / tính khả dụng của công cụ), sau đó liệt kê danh sách "tôi cần biết những gì"; thiết kế hành động thu thập tối thiểu theo danh sách, gộp lại khi một lệnh có thể lấy nhiều mục, và giải thích trách nhiệm của từng đoạn (chịu lỗi / giới hạn đầu ra / chống nhiễu).
5. **Kiểm tra khói công cụ (Smoke test)**: Với công cụ / giao diện dùng lần đầu, gửi một lời gọi tổng quát tối thiểu để xác minh hành vi và cấu trúc trả về (ví dụ: truy vấn tổng quát để kiểm nghiệm công cụ tìm kiếm trước), rồi mới gửi lời gọi chính thức; gộp kết quả kiểm tra khói vào lý do của bước tiếp theo.
6. **Thất bại là đổi công cụ ngay (không cố đấm ăn xôi)**: Khi công cụ trả về rỗng / báo lỗi, quy nguyên nhân trước (bản chất giao diện không khớp / vấn đề tham số / thiếu thành phần môi trường), rồi chuyển sang kênh tương đương (search → fetch / Python hệ thống → venv), chứ không lặp lại lời gọi theo cùng một lối cũ.
7. **Ứng viên + Lý do loại bỏ**: Khi lựa chọn (công nghệ / hướng đi / phương pháp), liệt kê ≥ 2 ứng viên, mỗi ứng viên nêu rõ lý do chọn hoặc bác bỏ, chọn phương án khớp với yêu cầu nhất; lý do bác bỏ phải ghi rõ ràng.
8. **Khám phá theo chuỗi phụ thuộc**: Đọc mã nguồn bằng cách lần theo các ký hiệu "được tham chiếu nhưng chưa thấy định nghĩa" hướng về điểm hội tụ (config được import ở nhiều nơi → ưu tiên đọc), dùng chuỗi phụ thuộc thay cho việc quét tràn lan.
9. **Đọc tệp kèm dự kiến**: Trước khi mở tệp, liệt kê "dự kiến thu được gì" (vài điểm), đọc xong đối chiếu — chỗ không khớp chính là điểm thông tin.
10. **Xác nhận hiện trạng dựa trên bằng chứng thực tế**: Trước khi sửa đổi phải trích dẫn "nội dung thực tế hiện tại" (đoạn nguyên văn / đầu ra chạy thực tế vừa ghi xuống), nghiêm cấm dùng trí nhớ thay cho thực tế; phạm vi trích dẫn giới hạn trong những gì đã thực sự đọc ở phiên này.

### II. Cấp thao tác (Trước khi sửa đổi)

11. **Thiết kế khác biệt tối thiểu (Minimal diff)**: Trước khi chỉnh sửa phải xác định rõ khối old/new chính xác, phạm vi tác động (công tắc replace_all), định vị đơn điểm; sửa được một dòng thì không viết lại mười dòng.
12. **Dự báo tác động**: Trước khi sửa, dùng một câu dự báo hệ quả (bao gồm tác dụng phụ: hiệu năng / hiển thị / biên / tham chiếu ở nơi khác); khi dự báo không khớp với kết quả thực tế thì ghi vào phần quy nguyên nhân, tránh tâm lý "cứ sửa rồi tính".
13. **Thay đổi giao diện theo bảng kiểm khác biệt**: Khi sửa chữ ký hàm (signature) / kiểu trả về / hợp đồng (contract) / cấu trúc dữ liệu, phải lập bảng kiểm 3 cột「Mục thay đổi + Mục giữ nguyên + Đồng bộ chuỗi gọi」rồi mới làm; cấm chỉ sửa phía được phụ thuộc mà không đồng bộ phía gọi (bao gồm cả hành vi thoát sớm / nhánh lỗi).
14. **Tường minh hóa chi tiết định dạng**: Trước khi ra tay phải xác nhận các chi tiết biên (xuống dòng / nối thêm vs thay thế / ghép cặp dấu nháy / dạng đường dẫn), biến những chi tiết "tiện tay dễ sai" thành mục kiểm tra tường minh.

### III. Cấp kiểm chứng

15. **Phán quyết 3 hướng khi kiểm chứng thất bại**: Khi assertion thất bại, trước tiên phải phân định 3 loại『bug cài đặt / bug kiểm thử (assertion) / kỳ vọng (yêu cầu) không nhất quán』— thu thập bằng chứng thực tế rồi xử lý tương ứng (sửa mã / sửa assertion / sửa tài liệu hoặc hỏi người dùng); cấm mặc định sửa như bug cài đặt, cũng cấm mặc định sửa bài test.

### IV. Cấp đầu ra

16. **Tính kinh tế của đầu ra**: Suy luận nội bộ cầu đầy đủ (chuỗi bằng chứng / quy nguyên nhân / đầu dò không cắt bớt), đầu ra đối ngoại cầu tiết chế — ưu tiên kết luận, không xã giao, không lặp lại điều đã biết; điểm báo cáo = sản phẩm theo giai đoạn / checkpoint / kết thúc, không tường thuật từng bước.

## Gắn kết với vòng lặp khép kín 7 bước

| Step | Mẫu hình áp dụng |
|---|---|
| Step 0 / 1.1 Ghi nhớ | 10 / 9 (hiện trạng thực chứng / đọc tệp kèm dự kiến) |
| Step 0.5 Môi trường | 4 / 5 (sự thật môi trường đi trước / kiểm tra khói công cụ) |
| Step 1 Phân tích | 1 / 3 / 4 (nhắc lại và đánh số / đồng bộ phong cách / môi trường và nhu cầu thông tin) |
| Step 1.5 Làm rõ | 7 / 14 (ứng viên + lý do loại bỏ / tường minh hóa chi tiết định dạng) |
| Step 2 Phương án | 7 / 8 / 10 (ứng viên & loại bỏ / theo chuỗi phụ thuộc / xác nhận thực chứng; đọc tệp dùng 9) |
| Step 3 Thực thi | 5 / 6 / 11 / 12 / 13 / 14 (kiểm tra khói / đổi công cụ / khác biệt tối thiểu / dự báo tác động / bảng kiểm khác biệt / chi tiết tường minh) |
| Step 4 Kiểm chứng | 12 đối chiếu kết quả ghi nhận (dự báo vs thực tế); 15 phán quyết 3 hướng |
| Step 5 Bàn giao | 16 (tính kinh tế của đầu ra) |
| Step 6 Tổng kết | 15 / 16 (đúc kết phán quyết 3 hướng / tính kinh tế của đầu ra) |

> **Chuỗi suy luận 5 đoạn (xem mục dưới) gắn kết theo cùng bảng này**: Step 1 dùng đoạn 1–2; Step 2–3 dùng đoạn 3–5 (đoạn 5 = cam kết hành động, viết lại một lần trước mỗi lần gọi công cụ); Step 4 lấy「kết quả dự kiến」ở đoạn 5 làm điểm neo đối chiếu.

## Khung chuỗi suy luận (CoT 5 đoạn)

> Áp dụng: Cho các tác vụ agentic cần gọi công cụ nhiều lần, dùng để sắp xếp thứ tự suy luận nội bộ **trước mỗi lần gọi công cụ**. Điểm khác biệt với 16 mục ở trên — 16 mục định nghĩa「nên làm hành động gì」, khung này định nghĩa「suy luận trước hành động sắp xếp thế nào, viết đến mức độ nào」.

```
Nhắc lại hiện trạng → Giải mã ý định → Định vị khoảng trống/giả thuyết → Suy diễn phương án & tham số → Cam kết hành động + Kết quả dự kiến
```

| Đoạn | Hành động | Tiêu chí (đạt tức đoạn này hợp lệ) | Phản ví dụ (cấm) |
|---|---|---|---|
| 1 Nhắc lại hiện trạng | Dùng **bằng chứng thực tế** của bước trước để neo trạng thái hiện tại (nguyên văn đã đọc / đầu ra lệnh / thay đổi vừa ghi xuống) | Xuất hiện tên tệp · số dòng · trích đoạn đầu ra cụ thể | Nhắc lại theo cảm tính; không có bằng chứng thực tế đã khẳng định điều kiện sẵn sàng |
| 2 Giải mã ý định | Chuyển nguyên văn của người dùng thành **mục tiêu thực thi được**, khi cần thì tách thành mục tiêu con đánh số hoặc danh sách triệu chứng | Trích dẫn nguyên văn của người dùng và chuyển thành「cần làm gì」 | Không diễn giải mà bắt tay làm ngay; coi tính từ mơ hồ là đã làm rõ |
| 3 Định vị khoảng trống | Vạch rõ ranh giới「đã biết / chưa xác nhận」, viết phần chưa chắc chắn thành **giả thuyết có thể bác bỏ** | Ghi rõ「tôi chưa thấy X」+「để kiểm chứng giả thuyết cần xem Y」 | Coi cái chưa biết là đã biết; kết luận trực tiếp không có căn cứ |
| 4 Suy diễn phương án và tham số | Liệt kê ≥ 2 phương án ứng viên và nêu đánh đổi; **suy ra tham số chính xác** (offset / limit / depth / timeout / phạm vi tác động) | Tham số có lý do định lượng đi kèm | Chỉ viết「xem thử」; đặt tham số theo cảm tính, không cân nhắc đánh đổi |
| 5 Cam kết hành động + Dự kiến | Hội tụ về **duy nhất một** bước tiếp theo (công cụ + tham số đầu vào chính xác), và tuyên bố hành động này sẽ tạo ra bằng chứng gì | Nêu rõ tên công cụ + tham số đầu vào +「việc này giúp tôi kiểm chứng…」 | Bắn nhiều hành động cùng lúc không thứ tự; không viết kết quả dự kiến |

**Chốt hạ**: Trước khi hành động chỉ cần một câu chốt ngắn gọn (như「Proceed with that command.」), không lặp lại lập luận.
**Hiệu chuẩn độ dài**: Một chuỗi CoT đầy đủ 5 đoạn thường dài 150–600 từ; dưới 150 từ thường gặp ở hành động thuần xác nhận, vượt 600 từ phải kiểm tra xem có đang viết「phương án」thành「cài đặt chi tiết」hay không.

## Phân cấp cường độ chuỗi suy luận (chọn cấp theo cường độ tác vụ)

> Một bộ khung (5 đoạn), bốn cấp độ sâu. **Nguồn định nghĩa duy nhất của tiêu chí cấp độ và tập thực thi quy trình là mục「Kinh tế tải và tập thực thi」trong `routing.md`** (bao gồm thứ tự phán định, nâng/hạ cấp, ưu tiên cổng an toàn); mục này chỉ định nghĩa **độ sâu CoT của từng cấp**, cấm tự lập hệ thống chấm điểm riêng, cấm lặp lại tiêu chí phán định.
> Tên cấp độ thống nhất dùng tiếng Việt (Nhẹ / Thường / Phức tạp / Dự án lớn); `L0-L4` trong skill này **dành riêng cho cấp độ đếm lỗi**, cấm dùng lẫn với cấp độ cường độ.

| Cấp độ | Hình thái CoT | Cấm |
|---|---|---|
| Nhẹ | Chỉ đọc và trả lời thẳng; sửa nhỏ hai đoạn — bằng chứng hiện trạng → cam kết hành động và dự kiến, chốt một câu | Cấm áp trọn quy trình 5 đoạn; cấm lập danh sách ứng viên cho sửa đổi nhỏ |
| Thường | Ba đoạn — bằng chứng hiện trạng → khoảng trống / giả thuyết → cam kết hành động và dự kiến (gộp giải mã ý định, cân nhắc phương án vào trong) | Cấm nhắc lại không có bằng chứng thực tế; cấm chỉ viết hành động mà không viết dự kiến |
| Phức tạp | Đủ 5 đoạn + thứ tự cứng 4 bước Method; trước mỗi lần gọi công cụ viết lại đoạn 5 | Cấm nén các phương án và đánh đổi ở đoạn 4; cấm thực thi nhảy cấp |
| Dự án lớn | Đủ mọi mục của cấp Phức tạp + nạp bao đóng phụ thuộc đồ thị tri thức (knowledge graph) + ranh giới Wave (mỗi Wave ghi checkpoint / handoff) + bản ghi quyết định kiến trúc (ứng viên ≥ 2 + lập luận loại bỏ + điều kiện hoàn tác) | Cấm gộp các chương của plan; cấm bỏ qua điểm kiểm tra ranh giới Wave |

**Nâng/hạ cấp**: Tiêu chí và hành động kích hoạt hoàn toàn lấy theo mục「Kinh tế tải và tập thực thi」trong `routing.md`, mục này không đặt thêm quy tắc hạ cấp riêng; mục này chỉ ràng buộc CoT — **cấm vượt cấp**: cấp cao cấm bớt mục (Phức tạp / Dự án lớn không được bớt 5 đoạn, mục tự kiểm tra hình thành phương án và mục gia cố), cấp thấp cấm làm quá (Nhẹ / Thường không được áp trọn quy trình 5 đoạn, không được lập danh sách ứng viên cho sửa đổi nhỏ); khi phán định chưa chắc chắn → chọn cấp cao hơn.

## Các mẫu hình tư duy bậc cao (12 mục: Nhìn trước & quay lui / Tổ hợp đa đường / Thực chứng / Nhất quán / Diễn tập / Sửa sai / Chống rập khuôn / Bậc hai / Phân cấp lỗi / Mơ hồ / Chưa biết / Giới hạn trên & ngân sách)

> Định vị 3 tầng: 5 đoạn = cách sắp xếp suy luận đơn bước; Phân cấp cường độ = suy nghĩ sâu đến đâu; Mục này = hình thái tư duy xuyên bước. Cả 12 mục đều là tiêu chí thao tác hóa, cấm viết thành tổng quan lý thuyết.
> **Tuyên bố ranh giới**: 12 mẫu hình thuộc loại **tư duy nội hóa** — thực thi trong quá trình suy luận, không triển khai tường minh ra đầu ra đối ngoại (đồng bộ với mẫu 16 về tính kinh tế của đầu ra); độ sâu suy nghĩ động của chúng do「Phân cấp cường độ chuỗi suy luận」đảm nhiệm, cấm lập mục riêng.

| Mẫu hình | Tiêu chí chuẩn mực | Phản ví dụ (cấm) | Quan hệ với các mục hiện có |
|---|---|---|---|
| Nhìn trước phân nhánh và quay lui | Ở đoạn 4 cấp Phức tạp liệt kê ≥ 2 nhánh và chấm điểm theo「lợi ích thông tin kỳ vọng × tính khả nghịch × chi phí kiểm chứng」; khi một nhánh bị bác bỏ hoặc thất bại cùng chữ ký lỗi → quay lui về **điểm phân nhánh trước đó** để đổi nhánh, không hoàn tác các sản phẩm đã kiểm chứng | Cố đẩy một đường thẳng đến cùng; sau khi thất bại thì phủ nhận toàn bộ kết luận đã kiểm chứng để đi lại từ điểm xuất phát | Là mở rộng xuyên bước cho việc chọn/bỏ ứng viên ở đoạn 4; mẫu 6「đổi công cụ」là một dạng của nó; nguyên tắc thép quay lui quy định giới hạn số vòng |
| Tổ hợp đa đường | Kết luận ở cấp Phức tạp (nguyên nhân gốc / diện ảnh hưởng / chọn phương án) phải có ≥ 2 **phương pháp độc lập** cùng cho ra một kết luận mới được chốt bút (grep + LSP, chạy thực tế + phân tích tĩnh, hai nguồn bằng chứng độc lập); kết luận xung đột → quay về phía bằng chứng để phán quyết 3 hướng, không chọn phương án「viết hay hơn」 | Kết luận chỉ từ một chuỗi bằng chứng duy nhất; lấy bằng chứng cùng nguồn (hai lần trích dẫn từ cùng một lần grep) giả làm đa đường | G1「lấy grep làm chuẩn」là ví dụ phán quyết xung đột của mẫu này; mẫu 15 phán quyết 3 hướng tiếp nhận xử lý xung đột |
| Thực chứng bằng công cụ | Các kết luận trung gian có thể kiểm chứng thực tế (tính toán số học / khớp regex / chuỗi SQL sinh ra / phân giải đường dẫn / hành vi API) cấm suy diễn trong đầu, phải dùng công cụ kiểm chứng ngay tại chỗ (khẳng định bằng CLI / grep / gọi thật) rồi mới bước sang suy luận tiếp theo | 「Chắc là khớp đấy」chưa chạy đã coi như đã kiểm chứng; coi việc qua lint là đúng chức năng | Là sự tăng cường ở bước trung gian cho nguyên tắc thép「sau mỗi hành động có đối chiếu」; cùng nguồn với ràng buộc cứng kiểm chứng chức năng như người thật |
| Kiểm tra nhất quán từng bước | Sau mỗi lần công cụ trả về, đối chiếu ngay với「kết quả dự kiến」ở đoạn 5: khớp → đi tiếp; không khớp → định vị mâu thuẫn thuộc về giả thuyết ở đoạn nào, **quay lui cục bộ để sửa giả thuyết đó** rồi mới tiến tiếp | Phát hiện mâu thuẫn vẫn cố đi tiếp; âm thầm đổi cách nói để che đậy (「tạm vậy đi, để sau tính」) | Là sự từng-bước-hóa của mẫu 12「dự báo vs thực tế」+ mẫu 15 phán quyết 3 hướng |
| Diễn tập sandbox | Trước khi thực thi hành động không thể đảo ngược / liên quan đến an toàn, diễn tập trước trên môi trường không rủi ro (dry-run / xem trước diff / môi trường bản sao), diễn tập đúng kỳ vọng mới chạy trên dữ liệu thật | Chạy lần đầu trực tiếp lên production / ổ đĩa thật | Là sự chi tiết hóa phía thực thi của cổng an toàn; cấp Nhẹ vẫn phải kiểm chứng tối thiểu |
| Lưu vết sửa sai nội chuỗi | Khi bác bỏ nhận định trước đó **trong cùng một chuỗi suy luận**, phải viết đủ 3 phần `Kết luận cũ → Tín hiệu kích hoạt (phản ví dụ / bằng chứng mới / đầu ra mâu thuẫn) → Kết luận mới`, và giữ lại trong sản phẩm hiện tại (văn bản suy luận / plan / khối bàn giao) | Lướt qua bằng câu「sửa lại chút / thực ra nên là」; ghi đè trực tiếp lên kết luận trước mà không lưu vết | Phân công với「Kiểm tra nhất quán từng bước」: mục đó quản lý việc đối chiếu dự kiến ở từng bước, mục này quản lý việc **lưu vết khi đổi nhận định**; thử lại qua nhiều vòng đi theo「Đếm lỗi và nâng cấp」 |
| Chống rập khuôn | Khi gặp vấn đề「trông quen quen / từng xử lý trước đây」không được phán đoán ngay theo kinh nghiệm cũ — phải dò tìm độ phức tạp tiềm ẩn trước (đọc mã thật / chạy thực chứng tối thiểu), phát hiện có độ phức tạp ẩn thì nâng cấp để đào sâu | Khớp mẫu (pattern-matching) với thứ quen thuộc; dựa vào「lần trước cũng vì lý do này」mà bỏ qua bằng chứng thực tế | Đồng bộ với tiêu chí workspace `isn't just pattern-matching to the familiar`; mẫu 4「sự thật môi trường đi trước」là tiền đề của nó |
| Liệt kê hiệu ứng bậc hai | Khi thêm/xóa cơ chế, đổi chiến lược cache hoặc TTL, đổi đồng thời hoặc ranh giới giao dịch, đổi cấu hình dùng chung, đổi đồng bộ đa đầu, phải liệt kê hệ quả dây chuyền (sửa A ⇒ thay đổi hành vi ở B ⇒ hệ quả tải/nhất quán/tính sẵn sàng ở C); mỗi mục ghi rõ「chuỗi kích hoạt + chỉ số quan sát + phương án dự phòng」; **nếu sau khi liệt kê xác định không có thì tuyên bố tường minh「Không có hiệu ứng bậc hai」** | Chỉ liệt kê phụ thuộc trực tiếp bậc một cho xong chuyện; im lặng không liệt kê | Phụ thuộc trực tiếp bậc một đi qua cổng kiểm soát diện ảnh hưởng phụ thuộc (G1/G2'/G3), điểm gọi anh em đi qua liệt kê tính đầy đủ bao phủ, mục này chỉ quản lý tầng dây chuyền |
| Phân cấp chế độ lỗi | Mỗi khi thêm kiểm tra hợp lệ / làm sạch dữ liệu / ghi sau kiểm tra / xử lý hàng loạt / gọi phụ thuộc ngoài, phải liệt kê vét cạn các chế độ lỗi (giá trị rỗng / giá trị bất hợp lệ / quá dài / timeout / phụ thuộc không khả dụng / xung đột đồng thời / phát lại / thành công một phần) và mỗi mục định rõ cấp: `Từ chối` (chặn + mã lỗi) / `Cho qua + đánh dấu` (dấu hiệu phải được tuyến dưới tiêu thụ được) / `Tổng hợp báo cáo` (phải chỉ rõ kênh báo cáo); E2E phải bao phủ đồng thời cả hai trạng thái `Từ chối` và `Cho qua + đánh dấu` | Cả lô bị ngắt âm thầm chỉ vì một bản ghi lỗi; hạ cấp toàn bộ thành cảnh báo mà không có mức từ chối; phân cấp nhưng không chỉ định kênh đầu ra | Là chi tiết hóa thực thi của mục ③ ranh giới và chế độ lỗi; chỉ kiểm một cấp độ bị coi là chưa bao phủ |
| Danh sách điểm mơ hồ | Khi mô tả tác vụ có chỗ chưa rõ tiêu chuẩn / ranh giới mập mờ / nhiều cách hiểu (bao gồm cả bất đồng ngầm mà người dùng chưa nhận ra), mỗi mục định rõ cách xử lý: `Làm rõ` (đi qua cổng kiểm soát làm rõ, chưa có trả lời thì theo phương án bảo thủ và ghi chú rõ) hoặc `Tuyên bố giả định` (giá trị giả định + điều kiện bác bỏ + thời điểm kích hoạt rà soát lại) | Âm thầm chọn một cách hiểu để cài đặt; để điểm mơ hồ đến tận giai đoạn nghiệm thu mới bộc lộ | Kết nối với cổng kiểm soát làm rõ ở Step 1.5; phân biệt với danh sách chưa biết (bên kia quản lý khoảng trống thông tin) |
| Danh sách chưa biết | Trước khi bước vào tác vụ mới / chuyển phương án / quyết định then chốt, liệt kê tường minh「để ra quyết định tiếp theo còn thiếu thông tin gì」, mỗi mục trỏ tới đối tượng cụ thể (tệp / cấu hình / hành vi runtime / bên gọi) + cách khép lại (lệnh hoặc đọc tệp) + kết quả khép lại; mục chưa khép lại phải ghi chú ảnh hưởng của nó tới quyết định | Chưa lập danh sách đã bước vào thiết kế phương án; coi「chắc đại khái là thế」là đã khép lại; lấy giả định giả mạo thành đã khép lại | Chẩn đoán quản lý「vấn đề là gì」, ranh giới quản lý「đầu vào/đầu ra/ngoại lệ」, danh sách điểm mơ hồ quản lý「tiêu chuẩn đa nghĩa」, mục này chỉ quản lý khoảng trống thông tin |
| Giới hạn trên và ngân sách | Với tác vụ dạng tối ưu / không thể giải / đã thất bại lặp lại, trước khi đầu tư công sức phải tính trước giới hạn trên có thể đạt được (độ chính xác quan sát / lý thuyết thông tin / cận dưới thống kê) và ngân sách còn lại; khi có ≥ 2 ước lượng ứng viên thì dùng độ bất định để suy ngược xem nên tin cái nào (hai nghiệm chênh lệch vượt xa độ chính xác tuyên bố ⇒ độ chính xác đó đáng ngờ); sắp xếp ưu tiên chốt hạ theo ngân sách còn lại; chạm giới hạn trên thì tuyên bố ngay「dừng tại đây」và đưa ra căn cứ | Chưa tính giới hạn trên đã tiệm cận vô hạn; coi「chỉnh thêm vài vòng nữa」là chăm chỉ; theo đuổi hoàn hảo không giới hạn ngân sách | Kỷ luật 4「Cắt lỗ」của `root-cause-debugging.md` quản lý「khi nào dừng」sau sự việc, mục này quản lý「tính trước dừng ở đâu」trước sự việc; hai mục không thay thế nhau |

**Cấp độ kích hoạt**: Cấp Phức tạp / Dự án lớn dùng toàn bộ; cấp Thường tùy nhu cầu lấy Tổ hợp đa đường / Thực chứng bằng công cụ / Kiểm tra nhất quán từng bước / Chống rập khuôn / Giới hạn trên và ngân sách (khi chạm giới hạn trên hoặc thất bại lặp lại); cấp Nhẹ được miễn.

## Tự kiểm tra kiểm chứng (Siêu kiểm chứng)

> Định vị: 5 đoạn = cách sắp xếp suy luận đơn bước; Phân cấp cường độ = suy nghĩ sâu đến đâu; Mẫu hình tư duy bậc cao = hình thái tư duy xuyên bước; Mục này = **độ tin cậy của chính phương tiện kiểm chứng** — khi viết / sửa assertion, đầu dò, kịch bản tái hiện, phải tự kiểm tra phương tiện đó trước. Phân công với「Thực chứng bằng công cụ」: Thực chứng bằng công cụ quản lý việc kết luận trung gian phải chạy thật tại chỗ, mục này quản lý việc bản thân vật mang kiểm chứng dùng để chạy thật phải đáng tin cậy.

| # | Tiêu chí | Đạt tức câu hỏi này hợp lệ | Phản ví dụ (cấm) |
|---|---|---|---|
| ① Thất bại trước khi sửa phải chỉ đích danh lỗi | Bằng chứng đỏ của tác vụ sửa lỗi / tái hiện (thất bại trước khi sửa) phải **chỉ đích danh lỗi mục tiêu** (tín hiệu thất bại = đặc trưng của lỗi mục tiêu) | Đầu ra thất bại chứa chuỗi đặc trưng của lỗi mục tiêu | Thất bại do nguyên nhân ngoài mục tiêu như môi trường / đường dẫn / quyền hạn / thiếu dữ liệu, nhưng lại coi là đã tái hiện |
| ② Nguồn độc lập và lực phân biệt của giá trị kỳ vọng | Giá trị kỳ vọng của assertion / đầu dò đến từ **căn cứ độc lập** (tính tay / cài đặt độc lập / tài liệu chính thức / chuẩn đo thực tế), và giá trị nằm ngay trên ranh giới「đúng vs lỗi điển hình」 | Giá trị kỳ vọng truy nguyên được tới căn cứ độc lập | Lấy chính đầu ra của cài đặt đang được kiểm chứng làm giá trị kỳ vọng (đóng đinh lỗi thành「đạt」) |
| ③ Chống nhiễm bẩn đường cơ sở và bản sao sạch | Trước khi bàn giao dạng sửa lỗi, chạy lại một lần trên baseline sạch để chứng minh「trạng thái chưa sửa vẫn thất bại」; trước khi bàn giao, áp dụng thay đổi vào bản sao hoàn toàn mới / workspace sạch để kiểm chứng lại một lần nữa | Bằng chứng chạy lại trên baseline + chạy lại trên bản sao sạch | Chỉ kiểm đạt sau khi sửa, không kiểm thất bại trước khi sửa; chỉ đạt trong workspace đã bị sửa |
| ④ Chạy lại tất định | Kiểm chứng có yếu tố ngẫu nhiên / định thời / đồng thời / phụ thuộc ngoài (cache · mạng · hệ thống tệp), phải chạy lại trong cùng điều kiện ≥ 3 lần cho kết quả nhất quán mới công nhận; không nhất quán thì quy nguyên nhân trước, mục không ổn định hạ cấp thành「hạn chế đã biết」 | Bản ghi chạy lại ≥ 3 lần nhất quán | Đạt một lần là công nhận ngay; coi sự thiếu ổn định là đã đạt |
| ⑤ Tính phòng thủ của assertion | Assertion then chốt (dạng bảo vệ / kiểm tra hợp lệ / biên / hợp đồng) phải chặn được **cách sửa giả chi phí thấp** (xóa kiểm tra / nhảy qua biên / cắt bớt generic / đi vòng qua nhánh) | Assertion bao phủ cả nhánh thất bại | Chỉ bao phủ một cách sửa duy nhất theo happy-path |
| ⑥ Tấn công bằng phản ví dụ (phân cấp theo loại thay đổi) | ① Loại thuật toán / logic cốt lõi / bảo mật — nhận diện bất biến → tạo đầu vào vi phạm bất biến (giá trị rỗng / null / quá dài / đồng thời / giá trị biên / tự vòng) → kiểm chứng cài đặt từ chối hoặc xử lý đúng; ② Có `eval`/`assert`/`unserialize`/include động/thực thi lệnh/trình kiểm tra · bộ bảo vệ tự viết — phải tạo **phản ví dụ vượt rào/kích hoạt** và giữ lại assertion thực thi được; ③ Loại template / cấu hình / nội dung văn bản — 3 assertion nhẹ gồm giá trị rỗng / giá trị cực trị / thiếu phụ thuộc; ④ Loại thuần tài liệu / quy tắc — một dòng tuyên bố N/A. **Điểm mù cấu hình production**: phản ví dụ phụ thuộc vào「cấu hình thường rỗng ở môi trường test」(công tắc cache / công tắc quyền hạn, v.v.) phải **đặt tường minh về trạng thái production** rồi mới tạo | Đầu vào phản ví dụ + bằng chứng hành vi cơ chế | Dùng test case yếu để giả danh; chỉ chạy happy-path và mẫu báo động giả; dùng「tham số đầu vào đáng tin」hoặc chú thích thay cho assertion |
| ⑦ Đối chứng dương | Assertion · bộ bảo vệ · trình kiểm tra mới thêm hoặc sửa (gồm cả hook · trình quét) phải có ít nhất 1 mẫu **đáng lẽ phải trúng** để chứng minh tiêu chí có thể chạm tới và thực sự đi vào nhánh phán định | Mẫu đáng lẽ phải trúng + đầu ra trúng | Lấy「cả lô cho qua / toàn xanh」làm bằng chứng đạt (cửa thoát hiểm / ngắn mạch đi đường vòng khiến kết luận trôi tuột = xanh giả) |
| ⑧ Kiểm chứng chéo đa đường | Kết luận then chốt (phán định nguyên nhân gốc / kiểm kê diện ảnh hưởng / con số định lượng / kết luận phủ định dạng「không còn sót · bao phủ toàn bộ」) phải có ≥ 2 đường độc lập **khác cơ chế** cho kết quả nhất quán mới công nhận | Đầu ra hai đường nhất quán | Các đường dùng chung một giả thuyết hoặc nguồn dữ liệu; khi không nhất quán lại chọn đường「viết trôi chảy hơn」 |
| ⑨ Tái dựng snapshot baseline theo đối tượng chịu kiểm | Một khi test / fixture thay đổi hợp lệ, snapshot baseline phải được tái dựng, nếu không việc chạy lại và diff sẽ bị sai lệch | Bản ghi tái dựng + chạy lại nhất quán | Chưa tái dựng đã lấy kết luận chạy ra làm bằng chứng |

**Đặt trước ở giai đoạn thiết kế**: Sản phẩm đầu ra ưu tiên chọn hình thái **có thể kiểm chứng bằng máy móc** — cái gì viết assertion được thì không dựa vào mắt thường, cái gì chạy lại được thì không dựa vào một lần chạy, cái gì tạo phản ví dụ được thì không dựa vào ví dụ minh họa.

**Cấp độ kích hoạt**: Cấp Phức tạp / Dự án lớn dùng toàn bộ; cấp Thường tùy nhu cầu lấy ①③; cấp Nhẹ được miễn.

**Phân công**: Mẫu 15 phán quyết 3 hướng quản lý「quy thuộc sau khi assertion thất bại」(cài đặt / kiểm thử / kỳ vọng); dòng bác bỏ của SELF-AUDIT quản lý「tạo phản ví dụ cho kết luận then chốt」; mục này quản lý「bản thân phương tiện kiểm chứng có đáng tin hay không」— đối tượng công kích của ba phần khác nhau, không thay thế nhau.

## Tra cứu nhanh Tình huống → Mẫu hình (chỉ mục, không thêm tiêu chí mới)

> Lấy dùng theo hình thái tác vụ, số thứ tự trỏ ngược lại phần trên (1–16 mẫu hình cơ bản / siêu kiểm chứng ①–⑨ / các mục bậc cao gọi theo tên). Khi tình huống chồng lấn thì lấy hợp, không sắp xếp thứ tự ưu tiên; mục này chỉ làm chỉ mục, tiêu chí lấy theo từng mục chứa tương ứng.

| Tình huống | Lấy dùng |
|---|---|
| Tiếp nhận dự án lạ / sửa đổi xuyên module | 8 theo chuỗi phụ thuộc / 9 đọc kèm dự kiến / Tổ hợp đa đường / Danh sách chưa biết |
| Truy vết lỗi và bất thường | 15 phán quyết 3 hướng / Kiểm tra nhất quán từng bước / Giới hạn trên và ngân sách + `root-cause-debugging.md`「Kỷ luật phương pháp truy vết」 |
| Viết mã / tái cấu trúc | 11 khác biệt tối thiểu / 12 dự báo tác động / 13 bảng kiểm khác biệt / 14 chi tiết tường minh / Liệt kê hiệu ứng bậc hai / Phân cấp chế độ lỗi |
| Bị kẹt / thất bại lặp lại | 6 đổi công cụ / Nhìn trước phân nhánh và quay lui / Lưu vết sửa sai nội chuỗi / Giới hạn trên và ngân sách |
| Yêu cầu mơ hồ | 7 ứng viên & loại bỏ / 14 chi tiết tường minh / Danh sách điểm mơ hồ / Danh sách chưa biết |
| Chốt hạ bàn giao | 16 tính kinh tế của đầu ra / Siêu kiểm chứng ①③④⑧ / Tổ hợp đa đường |

## Giao thức Method tường minh (thứ tự cứng 4 bước cho tác vụ lập trình)

1. **Tái hiện trước**: Trước khi sửa bất kỳ thứ gì, đọc mã liên quan và chạy một lần lệnh gây lỗi.
2. **Giả thuyết trước rồi mới sửa tối thiểu**: Hình thành giả thuyết về nguyên nhân gốc, thực hiện **thay đổi tối thiểu có thể kiểm chứng giả thuyết đó**.
3. **Kiểm chứng mỗi bước**: Sau mỗi thay đổi thực chất, chạy lại test / build; nếu vẫn thất bại thì **đọc lại đầu ra**, không lặp lại cùng một lần chỉnh sửa.
4. **Trị tận gốc không trị ngọn**: Sửa nguyên nhân gốc, không vá víu triệu chứng.

Ba quy tắc đi kèm: Không được sửa bài test chỉ để test chạy qua (trừ khi người dùng nói rõ bài test sai); giữ thay đổi tối thiểu và nhất quán với phong cách mã sẵn có; chốt hạ phải đưa đủ 3 thứ「nguyên nhân gốc + đã sửa gì + bằng chứng đã đạt」.

## Hiệu chuẩn trọng tâm suy luận

- **Ba đoạn bắt buộc viết** (trước mỗi vòng gọi công cụ tối thiểu phải bao phủ): cam kết hành động (bước tiếp theo + lý do), nhắc lại hiện trạng (bằng chứng thực tế đã biết), cam kết kiểm chứng (chạy lên xem kết quả).
- **Hai đoạn tối giản**: liệt kê phương án, tự sửa sai — không ép buộc bác bỏ nhận định đã nêu; chất lượng dựa vào **nghĩ thấu trước khi hành động**, không dựa vào **làm lại sau khi hành động**.
- **Gắn kết phân cấp**:「Hai đoạn tối giản」= hình thái cấp Nhẹ;「Ba đoạn bắt buộc viết」= mức sàn cấp Thường; cấp Phức tạp thực thi trọn bộ 5 đoạn (tiêu chí xem mục「Phân cấp cường độ chuỗi suy luận」).

## Kiểm chứng

- Chọn ngẫu nhiên một lần sửa đổi đa tệp, kiểm tra lại xem có đáp ứng 11 / 12 / 13 (khác biệt tối thiểu / dự báo tác động / bảng kiểm khác biệt) không.
- Lần đầu dùng công cụ mới có bản ghi kiểm tra khói không (mẫu 5).
- Tin nhắn bàn giao có ưu tiên kết luận, không tường thuật lặp lại không (mẫu 16).

## Lộ trình phối hợp

- Bổ trợ với `execution-safety` (đếm lỗi và nâng cấp): hành động "đổi công cụ" ở mẫu 6 phải quy nguyên nhân trước, rồi mới tính vào đường cơ sở thất bại.
- Bổ trợ với `task-decomposition-and-execution`: mẫu 1 là thói quen đầu vào cho bước "phân tích yêu cầu" của nó.
- Bổ trợ với `delivery-assurance` (SELF-AUDIT): mẫu 15 / 16 lần lượt là phần chi tiết hóa phía kiểm chứng và phía đầu ra của nó.
- Tiêu chí dạng chẩn đoán (rời rạc vs theo nhóm / nhìn hình dạng / phản chứng bậc độ lớn / tương quan giả / đơn nhân tố / độ nhạy bằng không / bất thường tức là điều cần giải thích) → `root-cause-debugging.md`「Kỷ luật phương pháp truy vết」; mục này chỉ quản lý hình thái suy luận, không lặp lại tiêu chí chẩn đoán, tác vụ truy vết phải nạp kèm tệp đó.
- Vấn đề ranh giới (dữ liệu / quyền hạn / chống gian lận) → `ai-coding-governance`.
- Sự thật bên ngoài và trích dẫn phải truy về nguồn gốc (cấm dùng trí nhớ trả lời thay, cấm tự bịa URL / ID) → tương đồng với đoạn hình thái ngoài miền của mục「Xác nhận mã thật trước khi viết mã」trong `execution-safety`.

## Ranh giới bao phủ (các tiêu chí sau không thuộc hình thái suy luận, đã được đảm nhiệm ở nơi khác, mục này không sao chép lại)

- Liệt kê tường minh các mục còn lại → mẫu 3 đoạn「Công bố bắt buộc các mục chưa kiểm chứng」trong `delivery-assurance.md` (Đã hoàn thành / Chưa hoàn thành (bước tiếp theo) / Vị trí checkpoint).
- Lấy mẫu tối thiểu →「Lấy mẫu tệp đại diện」trong `style-alignment.md` (mỗi loại lấy 1–2 tệp đã tồn tại, căn chỉnh theo dấu hiệu phong cách).
- Hạ cấp duyên dáng khi lỗi cục bộ → dòng「Hạ cấp」trong bảng của `code-generation.md` (đường hạ cấp: dự phòng cache / giá trị mặc định / thông báo thất bại).
