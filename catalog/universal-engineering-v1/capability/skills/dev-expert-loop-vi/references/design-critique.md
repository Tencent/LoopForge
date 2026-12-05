# Đánh giá thiết kế & Tải nhận thức (Design Critique & Cognitive Load)

> **Định vị**: Cổng kiểm soát đánh giá thiết kế trước khi bàn giao frontend / UI — sử dụng **rà soát hệ thống 10 lăng kính** + **bảng chấm điểm heuristic Nielsen** + **kiểm toán tải nhận thức** + **quy chuẩn câu chữ UX**, biến cảm nhận chủ quan về "dễ dùng hay không" thành danh sách vấn đề có thể định vị, phân cấp và nghiệm thu. Phối hợp với bước thứ 7 của `frontend-design` (kiểm tra khả năng tiếp cận, bảo mật và tính khả dụng), tải vào khi rà soát giao diện các trang phức tạp / luồng nghiệp vụ trọng yếu / trước khi phát hành.
> **Kích hoạt**: "đánh giá", "critique", "chấm điểm thiết kế", "đánh giá heuristic", "tải nhận thức", "câu chữ giao diện", "viết UX", "câu chữ nút bấm", "kiểm toán tính khả dụng", "rà soát thiết kế", "trang này chỗ nào kỳ lạ", "tìm lỗi giúp tôi".
> **Nguyên tắc thép**: **Đánh giá là hoạt động chỉ đọc, xuất danh sách vấn đề đã phân cấp trước, không mặc định viết lại thiết kế**; **mỗi vấn đề phải định vị được (vị trí), tái hiện được (hiện tượng) và nghiệm thu được (tiêu chí xác định)**; **khi còn tồn tại vấn đề P0 / P1 chưa giải quyết thì không được tuyên bố "Thiết kế đạt"**.

## Phần 1: Đánh giá thiết kế (Design Critique)

### Bước 1: Chuẩn bị đánh giá

- Xác định rõ đối tượng đánh giá: trang / component / luồng nghiệp vụ / câu chữ, kèm theo người dùng mục tiêu và tác vụ cốt lõi
- Xác định các chiều đánh giá: rà soát 10 lăng kính + bảng chấm điểm heuristic Nielsen + kiểm toán tải nhận thức
- Nguyên tắc chỉ đọc: không sửa bản thiết kế, không viết mã nguồn; chỉ bước vào sửa chữa sau khi kết luận kiểm toán được xác nhận — **chỉ áp dụng khi người dùng chỉ yêu cầu đánh giá / thẩm định**; nếu người dùng đã yêu cầu "đánh giá và sửa" thì sửa trực tiếp theo kết luận (tương ứng với giới hạn xác nhận của mục "tách biệt kiểm toán và sửa chữa" trong SKILL.md)

### Bước 2: Rà soát lần lượt theo 10 lăng kính

Với mỗi lăng kính, xuất kết quả ✅ / ❌ / Một phần; với ❌ bắt buộc phải kèm vị trí và hiện tượng:

| # | Lăng kính | Điểm kiểm tra trọng tâm |
| - | --------- | ----------------------- |
| 1 | Ấn tượng đầu tiên | Trong vòng 3 giây có nhận ra được "đây là trang gì, làm được gì, bước tiếp theo đi đâu" hay không; màn hình đầu tiên có tập trung vào một mục tiêu duy nhất hay không |
| 2 | Tính nhất quán thương hiệu | Màu sắc / phông chữ / khoảng cách / bo góc / đổ bóng / ngôn ngữ biểu tượng có đồng nhất không; có bị lệch phong cách hay cảm giác chắp vá không |
| 3 | Phân cấp thông tin | Phân cấp tiêu đề / nội dung chính / thông tin bổ trợ rõ ràng; thao tác quan trọng nhất có nổi bật nhất về mặt thị giác không; không mắc lỗi "chỗ nào cũng nhấn mạnh = chẳng chỗ nào nổi bật" |
| 4 | Bố cục | Nhịp khoảng cách, căn lề, hệ thống lưới nhất quán; không chật chội, mất cân đối hay khoảng trống bất thường; khoảng trắng bản thân là một phần của thiết kế chứ không phải lỗi |
| 5 | Trạng thái trống | Khi không có dữ liệu / không có kết quả / trạng thái ban đầu có giải thích + hướng dẫn + CTA hay không, thay vì để trống hoặc ghi qua loa "Chưa có dữ liệu" |
| 6 | Phản hồi | Khi nhấp / gửi / lưu có phản hồi tức thì không; thông báo thành công và thất bại có rõ ràng không; thông báo lỗi có định hướng hành động tiếp theo không |
| 7 | Khả năng nhấp & Độ tin cậy | Phần tử có thể nhấp trông phải nhận biết được là nhấp được (trạng thái vô hiệu hóa phân biệt được); không có UI đánh lừa (nút giả / gài đánh dấu chọn); các thao tác nhạy cảm về bảo mật phải có bước xác nhận và đường hoàn tác |
| 8 | Khả năng tiếp cận | Độ tương phản đạt WCAG AA; điều hướng được bằng bàn phím, vùng focus hiển thị rõ, phím Esc đóng được lớp phủ nổi; ảnh có thuộc tính alt; hiệu ứng chuyển động có thể giảm cấp |
| 9 | Di động & Đáp ứng | Luồng tác vụ chính hoàn thành được trên màn hình nhỏ; vùng chạm cảm ứng ≥44px; tại các breakpoint không bị tràn khung, không có thanh cuộn ngang (trừ bảng dữ liệu) |
| 10 | Phát hiện dấu vết AI | Cảm giác rập khuôn / chung chung / nội dung giả / cấu trúc câu lặp lại / văn bản giữ chỗ (Lorem, TODO) / "bố cục 4 thẻ giống hệt nhau"; cấu trúc tổng thể phải khác với các trang khác trong cùng dự án |

### Bước 3: Bảng chấm điểm heuristic Nielsen (1-10)

Chấm điểm lần lượt theo 10 nguyên tắc heuristic của Nielsen, xuất điểm trung bình và 3 hạng mục yếu nhất:

| # | Nguyên tắc heuristic | Điểm | Phát hiện chính |
| - | ------------------------------------------------ | ---- | --------------- |
| 1 | Hiển thị rõ trạng thái hệ thống | | |
| 2 | Tương thích giữa hệ thống và thế giới thực | | |
| 3 | Quyền kiểm soát và tự do của người dùng (Hoàn tác / Làm lại / Thoát) | | |
| 4 | Tính nhất quán và tuân thủ chuẩn mực | | |
| 5 | Phòng ngừa lỗi | | |
| 6 | Nhận diện thay vì phải ghi nhớ | | |
| 7 | Linh hoạt và hiệu quả (Phím tắt / Giá trị mặc định / Xử lý hàng loạt) | | |
| 8 | Thẩm mỹ và thiết kế tối giản | | |
| 9 | Giúp người dùng nhận biết, chẩn đoán và khôi phục sau lỗi | | |
| 10 | Tài liệu trợ giúp và hướng dẫn | | |

- Điểm trung bình < 7 hoặc bất kỳ nguyên tắc heuristic nào trên luồng chính ≤ 5 → trang đó không được tuyên bố "Thiết kế đạt"
- Khi chấm điểm bắt buộc phải kèm một câu giải thích "tại sao", nghiêm cấm chỉ đưa ra con số

### Bước 4: Phân cấp mức độ nghiêm trọng và danh sách vấn đề

| Mức độ | Định nghĩa | Hướng xử lý |
| ------ | ------------------------------------------ | ---------------------- |
| P0 | Chặn đứng tác vụ cốt lõi / rủi ro dữ liệu / thao tác gây hiểu nhầm nghiêm trọng | Bắt buộc sửa trước khi phát hành |
| P1 | Cản trở luồng chính / gây hiểu nhầm rõ rệt / phá vỡ tính nhất quán | Sửa trong vòng lặp hiện tại |
| P2 | Suy giảm trải nghiệm / giảm hiệu suất / lỗi nhất quán thứ yếu | Lên lịch sửa |
| P3 | Điểm cần trau chuốt thêm / sở thích phong cách | Tập hợp lại để xử lý đồng bộ sau |

Định dạng danh sách vấn đề (mỗi dòng bắt buộc phải có đủ ba yếu tố):

```
| 问题 | 位置（页面/组件/步骤） | 严重度 | 依据（透镜/启发式/认知负荷项） | 建议 |
```

### Bước 5: Sắp xếp thứ tự vấn đề và kế hoạch hành động

- Sắp xếp theo Mức độ nghiêm trọng × Phạm vi ảnh hưởng: ưu tiên P0 > P1 và các lỗi ảnh hưởng đến luồng chính trước tiên
- Mỗi vấn đề P0 / P1 phải gắn với hành động sửa cụ thể + phương thức nghiệm thu (sau khi sửa sẽ kiểm tra lại ở bước nào)
- P2 / P3 đưa vào backlog vòng lặp sau, không chặn bàn giao; nhưng bắt buộc phải ghi nhận tường minh, nghiêm cấm bỏ qua âm thầm theo kiểu "tạm kệ"

## Phần 2: Tải nhận thức (Cognitive Load)

### Bước 1: Phân loại ba dạng tải nhận thức

| Loại | Ý nghĩa | Mục tiêu đánh giá |
| ---- | -------------------------------------------- | -------- |
| Tải nội tại | Độ phức tạp vốn có của bản thân tác vụ (không thể triệt tiêu) | Tách nhỏ thành các bước, không dồn hết lên một màn hình |
| Tải ngoại lai | Gánh nặng phát sinh thêm do cách trình bày giao diện (có thể tối ưu) | Giảm thiểu tối đa, đây là trọng tâm chính của quá trình đánh giá |
| Tải liên quan | Công sức người dùng bỏ ra để hiểu, học và hình thành mô hình tư duy | Dẫn dắt bằng ngôn ngữ giản dị và tính nhất quán |

### Bước 2: Bốn giới hạn của trí nhớ làm việc

- Số khái niệm trình bày cùng lúc ≤ 4 (trí nhớ làm việc khoảng 4±1)
- Số điểm ra quyết định trên màn hình đầu tiên ≤ 3; trường biểu mẫu nhóm theo ngữ cảnh, mỗi màn hình ≤ 7 mục
- Mỗi trang chỉ có duy nhất một CTA chính; các thao tác đồng cấp ≤ 7 (nếu vượt quá thì gom vào mục "Thêm")
- Thanh tiến trình các bước ≤ 5 bước; luồng quá dài bắt buộc phải chia bước + hiển thị tiến độ (tương ứng với cách hiển thị phía frontend cho tác vụ dài Init→Step→Poll trong `api-design.md`)

### Bước 3: Kiểm toán tải nhận thức với 8 hạng mục

1. Có yêu cầu người dùng phải nhớ lại nội dung từ bước trước không? (Nên áp dụng "nhận diện thay vì ghi nhớ", hiển thị thông tin then chốt ngay tại chỗ)
2. Thuật ngữ có khớp với mô hình tư duy của người dùng không? (Tiếng lóng chuyên ngành / từ viết tắt nội bộ / thuật ngữ kỹ thuật đưa cho người dùng cuối = tăng tải nhận thức)
3. Có tồn tại thao tác nhấp / nhập liệu dư thừa không? (Mỗi bước thừa đều tiêu tốn tải nhận thức; ưu tiên giá trị mặc định, điền sẵn và gợi ý thông minh)
4. Có cung cấp giá trị mặc định và điền sẵn hợp lý không? (Đặt sẵn mặc định cho biểu mẫu, bộ lọc, sắp xếp để người dùng chỉ cần sửa các trường hợp ngoại lệ)
5. Mật độ thông tin có quá cao không? (Mỗi màn hình có một trọng tâm duy nhất không; thông tin thứ yếu có thể thu gọn / hiển thị dần theo nhu cầu)
6. Sau khi xảy ra lỗi có giữ lại nội dung đã nhập không? (Không được xóa trắng biểu mẫu khi tải lại trang hoặc kiểm tra hợp lệ thất bại)
7. Có tránh chuyển đổi chế độ qua lại không? (Nhảy qua lại liên tục giữa danh sách ↔ biểu mẫu, chi tiết ↔ chỉnh sửa = tải nhận thức cao, cân nhắc chỉnh sửa trực tiếp trên dòng hoặc dùng ngăn kéo drawer)
8. Câu chữ có giản dị, dễ hiểu không? (Xem Phần 3; tách câu dài thành câu ngắn, giải thích thuật ngữ ngay lần đầu xuất hiện)

### Bước 4: Nhận diện và giảm nhẹ các mẫu quá tải

| Mẫu quá tải | Triệu chứng | Cách giảm nhẹ |
| -------- | ------------------------------------ | ------------------------------ |
| Dội bom trình hướng dẫn | Hỏi quá nhiều câu trong một bước | Chia nhỏ từng bước, mỗi bước ≤ 4 khái niệm |
| Ma-ra-tông biểu mẫu | Quá nhiều trường không được phân nhóm | Phân nhóm + hiển thị tiến độ + giá trị mặc định |
| Bức tường thuật ngữ | Toàn bộ là thuật ngữ chuyên môn / tiếng lóng | Viết lại bằng ngôn ngữ người dùng, có bảng thuật ngữ (glossary) làm điểm tựa |
| Tê liệt lựa chọn | Quá nhiều tùy chọn mà không có gợi ý | Đặt đề xuất mặc định + hiển thị dần các tùy chọn nâng cao |
| Lũ lụt thông tin | Nhồi nhét đầy màn hình đầu tiên | Đơn nhất hóa trọng tâm, thu gọn nội dung thứ yếu |

## Phần 3: Câu chữ UX (UX Writing)

### Bước 1: Câu chữ nút bấm và thao tác

- Bắt đầu bằng động từ, hướng đến kết quả: "Lưu bản nháp", "Gửi đơn hàng", "Xóa tệp"; nghiêm cấm dùng trơ trọi "Xác nhận / Gửi / OK"
- Thao tác chính dùng động từ cụ thể; thao tác phụ / hủy giữ sắc thái trung tính, không đặt ngang hàng tranh chấp thị giác với thao tác chính
- Nút thao tác nguy hiểm phải ghi rõ hậu quả: "Xóa" → "Xóa tệp" (+ hộp thoại xác nhận nêu rõ không thể khôi phục)

### Bước 2: Thông báo lỗi

- Cấu trúc: Vấn đề là gì + Tại sao xảy ra + Làm gì tiếp theo (thiếu một trong ba phần là không đạt)
- Không đổ lỗi cho người dùng: "Bạn nhập sai rồi" → "Định dạng này hiện chưa được hỗ trợ, vui lòng sử dụng số điện thoại gồm 11 chữ số"
- Đưa ra bước tiếp theo: thử lại / gợi ý chỉnh sửa / liên hệ hỗ trợ; giữ nguyên nội dung đã điền

### Bước 3: Trạng thái trống

- Cấu trúc: Nơi này là gì + Tại sao đang trống + Bước tiếp theo có thể làm gì
- Bắt buộc phải có CTA, nghiêm cấm chỉ dùng văn bản giữ chỗ đơn thuần (sau "Chưa có dữ liệu" phải đi kèm "Tạo mới ngay")

### Bước 4: Thuật ngữ và tính nhất quán

- Cùng một khái niệm phải dùng thống nhất một tên gọi trên toàn hệ thống (duy trì glossary); nghiêm cấm dùng lẫn lộn "đơn hàng / chứng từ / phiếu xử lý"
- Không dùng tiếng lóng nội bộ với người dùng cuối ("Bác bỏ" → "Trả lại để chỉnh sửa", tùy theo đối tượng người dùng)
- Định dạng số / ngày tháng / đơn vị / tiền tệ thống nhất trên toàn hệ thống

## Mẫu đầu ra

```
## 设计评审报告

**评审对象**：[页面 / 组件 / 流程]
**评审时间 / 评审人**：
**10 透镜结论**：[逐透镜 ✅/❌/部分 + 关键发现]
**启发式评分**：[平均分 + 最弱 3 项 + 一句理由]
**问题清单**：[P0/P1/P2/P3 分级表，三要素齐全]
**认知负荷审计**：[8 项结果 + 命中的过载模式]
**行动计划**：[P0/P1 期限 + 责任归属 + 验收方式；P2/P3 去向]
**评审结论**：[通过 / 条件通过 / 不通过]
```

## Phương án dự phòng khi thất bại

| Loại lỗi | Hành động xử lý |
| -------- | ---- |
| Không có nguyên mẫu / không có môi trường chạy | Xuất danh sách rà soát tĩnh (đánh dấu lần lượt theo 10 lăng kính), ghi chú tường minh các hạng mục chưa kiểm tra thực tế được |
| Tranh cãi về tiêu chí chấm điểm | Quay lại định nghĩa gốc của heuristic Nielsen để đối chiếu từng mục, không sửa điểm theo cảm tính |
| Tranh cãi về câu chữ | Lấy mô hình tư duy người dùng và mục tiêu nghiệp vụ làm chuẩn; dùng glossary của nhóm làm điểm tựa, nghiêm cấm mỗi người viết một kiểu |
| Xung đột với frontend-design | `frontend-design` là mẫu quy trình frontend chính, chuyên mục này chỉ bổ sung khâu đánh giá chứ không ghi đè các bước thiết kế của nó |
