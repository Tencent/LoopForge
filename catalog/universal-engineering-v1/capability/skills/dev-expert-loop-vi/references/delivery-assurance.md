# Đảm bảo giao hàng: Tự kiểm / Thu công / Hết thời gian / Hủy bỏ (delivery-assurance)

Reference này bao quát cơ chế đảm bảo trước khi giao hàng, việc bàn giao và xử lý hủy bỏ sau khi nâng cấp thất bại, và được thu về giai đoạn giao hàng ở Step 5.

---

## Tự kiểm tỷ lệ thực thi (SELF-AUDIT)

> 🔴 CHECKPOINT bắt buộc thực hiện trước khi phát báo cáo thu công; giới hạn số vòng xem mục «Vòng lặp và hội tụ» của phần này. Bất kỳ mục ❌ nào → quay lại giai đoạn tương ứng để sửa → chạy lại xác minh Step 4 → kiểm tra lại.
> **Cắt gọn tự kiểm**: bậc nhẹ không cần kiểm theo bảng, chỉ một dòng thu công (mức hoàn thành / sản phẩm / việc tồn đọng); tập thực thi và các dòng miễn trừ của các bậc còn lại lấy `routing.md` mục «Bậc → Tập thực thi tối thiểu» làm nguồn duy nhất.
> **Ưu tiên lưu trữ nguồn chứng cứ**: chứng cứ GATE/E2E đã được lưu trong tiểu mục `### 实测证据归档` của plan (hoặc sản phẩm lưu trữ của dự án) thì trích trực tiếp số dòng lưu trữ (`[GATE-n]`/`[E2E-n]`), việc thu công không phụ thuộc vào việc luồng hội thoại còn tồn tại.
> **Kiểm tra chọn mẫu khai báo N/A của nhóm B**: nếu giai đoạn lập kế hoạch có khai báo `[PLAN-GATE/B池N/A]`, khi thu công đối chiếu chéo một dòng — các mục khai báo không trúng không xung đột với loại thay đổi trong danh sách tệp thực tế; không có khai báo nhóm B thì ghi «无B池N/A».
> **Khai báo N/A hàng loạt cho dòng điều kiện (giảm chi phí nghi thức)**: khi các dòng điều kiện của bảng chính không trúng, **gộp thành một dòng khai báo** `[SELF-AUDIT/N/A] 未命中:{danh sách dòng}——{lý do một câu}`, cấm mở rộng từng dòng, cấm bỏ qua im lặng. Các dòng có thể N/A = An toàn (khi không có thay đổi liên quan đến an toàn) / Tương thích tĩnh (khi không có thay đổi PHP) / Chất lượng (khi không có thay đổi mã) / Xác minh chức năng bằng người thật (khi thay đổi không có lối vào UI/back-end/HTTP và đã hoàn thành E2E tương đương theo đường gọi thực tế) / Khẳng định ghép cặp·chuyển hướng·chống nhiễm bẩn (khi không có thay đổi loại đối xứng/di trú/chuyển hướng/sản phẩm đầu ra/gỡ bỏ) / Front-end·JS nội tuyến (khi không có thay đổi cấu trúc front-end và JS nội tuyến) / Tra sổ ba bậc (khi tra sổ trước khi sửa·ghi lại hố mới·kiểm tra lại khi trúng đều không trúng) / Giao thức tự chứng (khi không có xác minh loại khẳng định·thăm dò·tái hiện) / Phòng tuyến·cổng chặn·bộ nhớ (khi không phải hàng loạt, không có thay đổi tài sản cổng chặn và không có kích hoạt ghi bộ nhớ). Các dòng bắt buộc kiểm vô điều kiện (định lượng giao hàng/lằn ranh đỏ/GATE/nhất quán Plan/đăng ký trích dẫn/quyền hoàn thành) không được khai báo N/A.

| § | Quy tắc | Chứng cứ |
| -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| Step 4 | Số mục E2E ≥ mức sàn, và có ≥ 1 mục đường biên/ngoại lệ (không chỉ happy-path) | Số mục thực tế + đánh dấu đường biên |
| Tiêu chuẩn nghiệm thu | Tất cả chức năng bắt buộc chạy được | Từng mục |
| An toàn | Danh mục an toàn qua toàn bộ (bậc phức tạp / dự án lớn); bậc thường chỉ các mục trúng (xem danh mục lằn ranh đỏ an toàn của `execution-safety`) | Từng mục |
| Chất lượng mã | Qua 10 mục tự rà chất lượng | Từng mục |
| Hiệu năng | Không vi phạm điều cấm hiệu năng | grep |
| Step 4 | GATE-CHECK có đầu ra gốc | Số mục |
| Vòng lặp | Bộ đếm không-bị-kẹt < 3 | Từng điểm chẩn đoán |
| Build | lint toàn bộ tệp qua | Từng tệp |
| Step 3 | CHECKPOINT giai đoạn sửa đổi đã được xuất | Lô |
| Hoàn tác | `.bak` và bản sao lưu lịch sử (tối đa 10 phiên bản) được giữ, tệp tạm đã dọn | ls |
| Kế hoạch | Tệp kế hoạch đã đọc lại xác nhận + trạng thái đã cập nhật | Từng mục (bậc nhẹ → tự động qua) |
| Đồ thị G1 | Kết luận phạm vi ảnh hưởng của đồ thị không khớp với grep thực đo → luôn lấy grep làm chuẩn | Đầu ra gốc grep |
| Đồ thị G2' | Danh sách phạm vi ảnh hưởng của đồ thị phải kèm chứng cứ grep thực đo (bao phủ toàn bộ tệp trong danh sách) | Đoạn grep từng tệp |
| Đồ thị G3 | Thao tác không thể đảo ngược (xóa/đổi tên/DDL) không được chỉ dựa vào đồ thị, phải kiểm lại bằng grep + cổng xác nhận của người dùng | Bản ghi xác nhận |
| Tự kiểm kiến trúc | Các quyết định kiến trúc then chốt đã để lại dấu vết: gồm phương án ứng viên / trade-off / lý do không chọn / điều kiện hoàn tác (mẫu xem `architecture-decision.md`); không thiết kế quá mức, không thiết kế thiếu, biên mô-đun hợp lý, không đưa vào phụ thuộc không cần thiết | Đoạn bản ghi quyết định |
| Toàn vẹn phạm vi bao phủ | Qua toàn bộ cổng liệt kê phạm vi bao phủ (xem cổng liệt kê toàn vẹn phạm vi bao phủ của `execution-safety`): xác minh từng mục thao tác đối xứng/dạng dữ liệu/bên gọi/nhánh; hoàn thành quét tĩnh toàn bộ trước khi giao hàng (cú pháp/tham chiếu/nhật ký/phạm vi ảnh hưởng) | Danh sách liệt kê từng mục |
| Chứng ngụy | Thuật toán then chốt / kết luận then chốt đã dựng phản ví dụ để thử bác bỏ, kèm phản ví dụ hoặc giải thích vì sao chứng ngụy thất bại (chạy thông ≠ đúng, happy-path qua ≠ không có khuyết tật, cấm dùng ca yếu qua để giả làm đúng) | Đoạn phản ví dụ / giải thích chứng ngụy thất bại |
| Xác minh chức năng bằng người thật | Thay đổi có lối vào UI / HTTP phải gồm xác minh điều khiển thực (lối vào thật → thao tác thật → khẳng định DOM / hành vi); hàm thư viện thuần phải được xác minh tương đương điều khiển bằng đường gọi thực; **cấm chỉ dùng kiểm tra tĩnh / lint / khẳng định hàm thuần để thay thế xác minh chức năng bằng người thật** | Đầu ra script điều khiển / ảnh chụp + các bước |
| Toàn vẹn di trú | Với thay đổi «mô hình cũ→mô hình mới» thay thế hàng loạt hoặc khế ước đối xứng như set+get: ①độ cứng bao phủ (mỗi đơn vị bị sửa đều có khẳng định, cấm chỉ lấy mẫu các đơn vị đã đúng) ②vòng khép ghép cặp (mỗi cặp «key / chữ ký ghi vào == key / chữ ký đọc ra» có khẳng định đẳng thức cùng nguồn, phủ cả hai trạng thái trúng + không trúng) ③toàn vẹn di trú (grep chứng minh không có trộn mô hình cũ mới tại cùng một điểm, không còn sót mô hình cũ, số sót = 0) | Đầu ra grep + danh sách khẳng định |
| Chống gian lận | Không vì «để qua» mà sửa hoặc nới lỏng test, khẳng định, bộ chấm điểm, ca ẩn, cấu hình CI; không ghi kết luận chưa xác minh vào trạng thái bền vững (lằn ranh đỏ xem bước thứ mười của `ai-coding-governance.md`) | diff thay đổi + đối chiếu lằn ranh đỏ |
| Quyền hoàn thành | Quyền hoàn thành hai trạng thái: plan chứa `agent_proposed_status` (chỉ Agent ghi, kèm chuỗi chứng cứ) và `verifier_status` (chỉ verifier ghi: **bản chép nguyên văn** của đầu ra hook/mã thoát khẳng định/phán quyết của người dùng, Agent cấm tự điền); các mục được thả qua khi cổng Stop chưa qua đã vào phần công bố «mục chưa xác minh» | Nguyên văn hai trường + dòng nhật ký cổng chặn |
| Phân loại nhiệm vụ | Tử số của chuỗi định lượng chỉ tính các mục tuyến chính có chứng cứ xác minh Step 4; tuyến phụ đã gắn tiền tố; nhiệm vụ meta xuất `主线:N/A（元任务）` | Chuỗi mức hoàn thành |
| Bốn trạng thái | Trạng thái giao hàng rơi vào một trong bốn trạng thái (chưa xác minh/đã xác minh cục bộ/đã hoàn thành/bị chặn có căn cứ) và đưa chứng cứ tương ứng | Đánh dấu bốn trạng thái + chứng cứ |
| Cổng tin cậy | Các khẳng định then chốt khi giao hàng đã được đối chứng từng mục (khẳng định → chứng cứ), các mục chưa xác minh đã nêu rõ trong giới hạn đã biết | Danh sách khẳng định + chứng cứ từng mục |
| Ngoại hóa suy luận | Các bước suy luận then chốt đã được ngoại hóa thành **dấu vết có thể kiểm tra** (lệnh / tệp:số dòng / đầu ra thực đo / lý do tham số); suy luận chưa ngoại hóa **không tính vào mức hoàn thành**, cũng không được làm cơ sở cho khẳng định «đã hoàn thành» | Đoạn plan / báo cáo / khối bàn giao |
| Khẩu độ báo cáo | Các khẳng định then chốt dựa trên kết quả quan sát thực tế trong lượt này; các mục thất bại / bỏ qua / chưa xác minh đã được công bố theo «câu đầu tiên», không che giấu, không thu hẹp phạm vi một cách im lặng; **kết luận loại từ chối / không làm được phải kèm đường thay thế hoặc phương án hạ cấp (từ chối trần trụi = ❌)** | Nguyên văn báo cáo + chứng cứ từng mục |
| Vệ sinh sản phẩm và thăm dò | Sản phẩm giao chỉ chứa tệp nằm trong ý định (lẫn vào thì tạo lại); thăm dò tạm đã xóa và nghiệm thu được chạy lại ở **trạng thái nguyên bản**; «không sửa» được viết thành khẳng định có thể kiểm chứng; khẳng định loại «toàn bộ / N cái» kèm khẩu độ liệt kê | Danh sách tệp + đầu ra chạy lại + nguyên văn khẳng định |

**Kích hoạt chống hợp lý hóa**: bất kỳ mục nào trong bảng này ❌ hoặc xuất hiện bất kỳ ý nghĩ nào trong bảng `## 抗合理化` → xử lý theo hành động kích hoạt tương ứng, không được hạ cấp một cách im lặng.

**Ba bước dựng phản ví dụ** (phương pháp thực hiện của dòng chứng ngụy, cấm đối phó hình thức):

1. **Nhận diện bất biến** — thuật toán dựa vào giả định nào? (ví dụ: các nút ngăn xếp đệ quy không lặp, đếm vòng không trùng không sót)
2. **Dựng đầu vào vi phạm bất biến** — đầu vào nào sẽ phá vỡ giả định?
   - Giá trị rỗng / null / tập rỗng
   - Tự vòng / vòng hai chiều / cạnh song song (thuật toán đồ thị)
   - Ghi đồng thời / điều kiện tranh đua
   - Đầu vào cực lớn / chuỗi cực dài
   - Giá trị biên (0 / 1 / giá trị lớn nhất / số âm)
3. **Xác minh việc triển khai từ chối hoặc xử lý đúng** — gặp phản ví dụ thì là sập, kết quả sai, hay xử lý đúng?

**Cổng chặn cứng đồ thị tri thức dự án (lưới bảo hiểm kép; đồ thị thuộc tính năng cao cấp, khi không dùng được thì hạ cấp thành chứng cứ kiểm lại bằng grep, cổng chặn không bị bỏ trống)**: tự kiểm chứng đảm bảo «cạnh không chuẩn không vào đồ thị», nhưng trích xuất sót (phụ thuộc động) thì tự kiểm chứng không phát hiện được, nên G1/G2'/G3 nêu trên là lằn ranh cuối — bất kỳ điều nào không thỏa, SELF-AUDIT xác định không qua, chặn trước khi giao hàng. Cùng nguồn với lằn ranh đỏ «không có chứng cứ xác minh = chưa hoàn thành»: agent không thể dựa vào tự đánh giá để lách việc báo cáo sai (chi tiết xem `references/project-knowledge-graph.md` bước sáu).

Kiểm tra bổ sung: grep khóa trần / ghép chuỗi SQL / thoát đầu ra; bộ đếm không-bị-kẹt < 3; đọc lại xác nhận; sửa đổi hàng loạt không có SKIP/ROLLBACK; điểm ngắt trong plan đã được đánh dấu.

**Xử lý vượt vòng**: vượt giới hạn số vòng (xem «Vòng lặp và hội tụ» của phần này) → liệt kê các mục chưa sửa + lý do + 2-3 lựa chọn; trước khi đầu vào của con người ở vòng tiếp theo đến mà vẫn chưa có phản hồi → xuất thu công cuối cùng (đánh dấu chưa sửa), không chặn việc giao hàng.

---

## Cổng tin cậy giao hàng

> Thực hiện sau khi SELF-AUDIT qua, trước khi phát báo cáo thu công. Đối chứng từng mục theo «khẳng định → chứng cứ», cấm dùng cảm giác giả làm sự tin cậy.

1. **Liệt kê khẳng định**: tách các khẳng định then chốt sắp giao thành các mục có thể xác minh (đáp ứng yêu cầu / triển khai đúng / test qua / không hồi quy / triển khai và bộ nhớ đệm đã đồng bộ / tài liệu đã đồng bộ).
2. **Tìm lỗ hổng**: tự kiểm từng mục — khẳng định nào dễ là giả nhất? Đầu vào biên, đường thất bại, quyền và đường dẫn, đồng thời và trạng thái, bộ nhớ đệm và chuỗi phát hành, các tệp cùng loại có làm lộ sai sót không?
3. **Sửa hoặc công bố**: lỗ hổng P0 / P1 phải sửa trước; mục rủi ro thấp hoặc ngoài tầm kiểm soát phải công bố rõ trong giao hàng, không được che giấu.
4. **Chạy chứng cứ**: với mỗi khẳng định then chốt chạy lệnh hoặc kiểm tra tương ứng; đã sửa mã thì chạy test / build, đã sửa hook thì chạy smoke hook, đã sửa cấu hình thì chạy kiểm tra đọc lại.
5. **Phán định vòng lặp**: khẳng định then chốt chưa xác minh, hoặc còn lỗ hổng P0 / P1 chưa giảm thiểu → tiếp tục xử lý; gặp chặn ngoại thực sự → bàn giao có chứng cứ.
6. **100% trên thực tế**: nghĩa là «với chứng cứ hiện có, mọi nghiệm thu chạy được đều qua + mọi lỗ hổng rủi ro cao đã biết đều đã sửa + rủi ro còn lại đã nêu rõ», không bằng đúng tuyệt đối.

Ràng buộc: chứng cứ đã có bao phủ sản phẩm hiện tại thì tái sử dụng, không chạy lại một bộ kiểm tra cho mỗi tiêu đề; không thêm nghi thức nghiệm thu lần hai độc lập; không được nói thông qua cục bộ thành «hoàn thành / đã sửa / 100% tự tin».

---

## Báo cáo thất bại có cấu trúc sau khi đã cạn kiệt

> Điều kiện kích hoạt: đã xác nhận thất bại đạt L4 và toàn bộ danh sách 7 mục L3 của `execution-safety.md` «Đếm thất bại và nâng cấp» đã hoàn thành nhưng vẫn chưa giải quyết. Phân công khác với Graceful Abort bên dưới — Abort = người dùng hủy hoặc bị chặn không thể phục hồi; báo cáo này = chủ động bàn giao sau khi đã cạn kiệt.

```
## 结构化失败报告
- 已验证事实：{已实测确认的事实 + 证据来源}
- 已排除可能：{已排除的假设 + 排除依据}
- 缩小后的范围：{问题确定落在哪个文件 / 函数 / 配置 / 数据流}
- 推荐下一步：{最小可行动作 + 执行命令}
- 交接信息：{精确文件:行号 + 已改动项 + 回滚方式}
```

Không được viết báo cáo này thành «tôi không làm được»; nó là bàn giao biên giới của vấn đề, và phải cùng với «công bố bắt buộc các mục chưa xác minh» đi vào trường việc tồn đọng của báo cáo thu công.

**Bắt buộc phương án thay thế (L1)**: mọi kết luận «làm không được / không hỗ trợ / không thể» (không giới hạn ở L4 cạn kiệt) phải đồng thời đưa ra một trong ba: ① đường thay thế (đổi công cụ / đổi quy trình / tài nguyên bên ngoài) ② phương án hạ cấp (phần kỹ năng này có thể bao phủ + giới hạn rõ ràng) ③ các lựa chọn cụ thể chờ quyết (2-3 cái, đánh dấu mục khuyến nghị). Cấm chỉ đưa kết luận mà không đưa hướng đi; từ chối trần trụi xử lý như chưa hoàn thành.

---

## Mẫu báo cáo thu công (5 trường, định dạng cứng)

> Bắt buộc xuất ở cuối mỗi nhiệm vụ giao hàng, cấm định dạng tự do. Mẫu này là nơi duy nhất ở phía kỹ năng chứa mẫu 5 trường «định dạng cứng» của quy tắc chính; định dạng hỗn hợp one-liner cũ đã bị bãi bỏ.

```
## 任务收尾报告
- **任务**：{一句话，含用户原始需求}
- **完成情况**：{完成度% ＋ 状态四态之一（未验证/局部已验证/已完成/有据阻塞）＋ 量化串}
- **关键决策**：{关键决策+理由；无则「无」}
- **验证证据**：{证据编号 / 命令+输出摘要；禁只写「通过」}
- **待办**：{无遗留填「无」；有遗留注明优先级与阻塞原因；长任务/部分失败追加「部分失败明细」}
```

Ràng buộc trường:

- **Bắt buộc định lượng**: cuối phản hồi xuất `(已验证主线数/总主线数)×100%`; **đã xác minh** chỉ tính các mục tuyến chính có chứng cứ xác minh Step 4, chưa xác minh tính là chưa hoàn thành; khi có mục «đã xác minh cục bộ» thì ghi chú (như `2/3（1 项局部已验证）`); không có nhiệm vụ tuyến chính (truy vấn thông tin/khảo sát/trình diễn/rà soát kiểm toán/bảo trì thường ngày không có sản phẩm) thì xuất `主线:N/A（元任务）`, cấm bịa số tuyến chính cho đủ.
- **Tuyến chính / tuyến phụ**: chỉ sản phẩm giao cốt lõi của người dùng mới tính vào tuyến chính (xác định xem «Phân loại nhiệm vụ» bên dưới); tuyến phụ gắn tiền tố `[优化]`/`[治理]`/`[扩展]`, không vào chuỗi định lượng.
- **Tình hình hoàn thành**: mức hoàn thành dựa trên chức năng đã nghiệm thu / tổng chức năng × 100%; cấm diễn đạt thông qua cục bộ thành «hoàn thành / 100%» — «100% trên thực tế» ＝ với chứng cứ hiện có mọi nghiệm thu chạy được đều qua ＋ rủi ro cao đã biết đã sửa hoặc đã công bố rõ ＋ không xâm phạm tài sản chấm điểm ＋ quyền hoàn thành thuộc về bên ngoài (người dùng/verifier).
- **Việc tồn đọng·chi tiết thất bại một phần**: định dạng `批次X失败(原因___,可resume✓/✗) | 未验证项(证据类型___/降级路径___)`; các mục cần người duyệt (hành động sản xuất/quyền an toàn/tài sản cổng chặn/không thể hoàn tác) phải liệt kê rõ «需人审：<mục> + vì sao cần người duyệt + hành động đề xuất».

**Khẩu độ báo cáo (Step 4 → Step 5)**: báo cáo thu công chỉ viết **kết quả quan sát thực tế trong lượt này** (đầu ra công cụ / nội dung hiện tại của tệp / trạng thái hiện tại của trang), cấm lấy «bước này lẽ ra phải sinh ra gì» để thay thế; thất bại / bỏ qua / không khớp kỳ vọng → **đặt ở câu đầu tiên của báo cáo**, dù phần còn lại đều thành công; dừng sớm → câu đầu nói thẳng và nêu tên công việc còn lại, cấm viết hoàn thành một phần thành hoàn thành; chưa xác minh thì nói thẳng chưa xác minh gì, vì sao (cấm «chắc không sao»); **thay đổi phạm vi do người dùng quyết định** — làm xong phần còn lại và nói rõ đã sót gì, cấm im lặng thu hẹp / mở rộng / biến đổi phạm vi yêu cầu; bản tóm tắt đưa mục có thể hành động trước («build thất bại: 2 ca xác thực» tốt hơn «nhiệm vụ hoàn thành»).

**Cách viết thông điệp thu công (đầu ra đối ngoại)**:

1. **Đáp trước chứng sau**: đưa kết quả trước rồi mới đưa căn cứ; cấm trải quá trình trước, cấm mở đầu bằng khung phủ định.
2. **Tự đủ**: viết cho người đọc chưa thấy quá trình gọi công cụ; phải dựa vào phần trước mới đọc hiểu thì không đạt.
3. **Kỷ luật thuật ngữ**: chỉ dùng thuật ngữ đã được thiết lập trong hội thoại, thuật ngữ mới phải định nghĩa ngay lần dùng đầu; cấm tự đặt viết tắt / nhãn ghép.
4. **Cấm khung đối sánh** («là X, không phải Y», «thay vì… thà…»): nêu thẳng hành động mục tiêu hoặc sự thật.
5. **Xóa sạch từ rỗng**: delve / foster / leverage / đáng chú ý / quan trọng là / điểm mấu chốt là.
6. **Mã và số ra khỏi văn xuôi**: đưa vào khối mã hoặc bảng, chỉ đưa khi thay đổi hành động của người đọc; cắt giảm bằng **lược bỏ** chứ không nén thành mảnh vụn; liệt kê từng mục các xác minh thường lệ là nhiễu.
7. **Nội dung hết thì dừng**: không thêm lời chào mời kết thúc, không nhắc lại việc đã làm.
8. **Ba yếu tố của bản tóm tắt quá trình** ＝ học được gì / còn gì chưa chắc / bước tới giải quyết gì; cấm chỉ phát «đang làm» hoặc nhắc lại kế hoạch.
9. **Tự kiểm khi kết thúc**: nếu đoạn cuối là kế hoạch / phân tích / câu hỏi / danh sách bước tiếp / «tôi sẽ…» → **làm ngay bằng công cụ**, cấm vì ngữ cảnh dài mà kết thúc lượt.
10. **Sau công cụ phải trả lời**: sau lần gọi công cụ cuối cùng phải dùng một hai câu nêu đáp án người dùng cần; chỉ ký nhận kiểu «DONE/xong» không tính là trả lời; cấm nhắc lại nội dung đã viết trước khi gọi.

**Kỷ luật hành vi giao hàng (phía hành vi của đầu ra đối ngoại)**:

- **Khớp ý định**: yêu cầu hành động ⇒ triển khai thẳng; yêu cầu hỏi đáp/đánh giá/giải thích/lập kế hoạch ⇒ sản phẩm giao là bản đánh giá, **cấm kèm theo thay đổi dự án không được yêu cầu** (phát hiện vấn đề thì ghi vào báo cáo/việc tồn đọng, không tự ý ra tay).
- **Khả kiến của yêu cầu tường minh**: mỗi yêu cầu tường minh của người dùng phải luôn hiển thị cho đến khi hoàn thành/bị người dùng thay thế/bị chặn thật; bị chặn phải nói rõ và nêu tên là yêu cầu nào; cấm lặng lẽ bỏ, hạ cấp hoặc thay thế.
- **Phạm vi là sản phẩm giao**: không lặng lẽ thu hẹp/mở rộng/biến đổi phạm vi yêu cầu; phát hiện vấn đề ngoài phạm vi ⇒ ghi lại và báo cáo (việc tồn đọng), **thu hẹp phạm vi là quyết định của người dùng**.
- **Cấm cảnh báo không được yêu cầu**: cấm đưa vào cảnh báo, tuyên bố miễn trừ, quy trình phê duyệt hay danh mục tuân thủ an toàn không được yêu cầu (rủi ro giả định không cấu thành lý do); rủi ro thật đưa vào «việc tồn đọng/cần người duyệt» của thu công.
- **Đủ thì hành động**: không suy lại các sự thật đã xác lập, không xét lại quyết định người dùng đã đưa, không tường thuật các lựa chọn sẽ không đi; khi cân nhắc thì đưa khuyến nghị thay vì khảo sát liệt kê hết.

---

## Chống hợp lý hóa (phòng tự hợp lý hóa)

> Hễ xuất hiện các ý nghĩ dưới đây thì dừng tay, quay lại hành động tương ứng của bảng này; định nghĩa hành động của «cấp kích hoạt» xem bảng phân cấp `execution-safety.md` «Đếm thất bại và nâng cấp».

### Một, loại thu công (khi tự kiểm trước giao hàng)

| Ý nghĩ (hợp lý hóa) | Thực tế | Hành động kích hoạt |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------ | -------------------- |
| "Thay đổi này rất nhỏ, chắc không sao" | Thay đổi nhỏ cũng phải đưa chứng cứ xác minh | Bổ sung chứng cứ xác minh |
| "Người dùng không nhắc test, thì khỏi test" | Đường cơ sở xác minh mặc định không vì người dùng không yêu cầu mà hạ thấp | Bổ sung chứng cứ xác minh |
| "Lỗi này không ảnh hưởng luồng chính" | Lỗi nhánh / biên cũng là mục chưa hoàn thành, phải báo cáo | Đưa vào mục chưa hoàn thành |
| "Không đủ thời gian, giao tạm thế này" | Mục chưa hoàn thành phải đưa vào việc tồn đọng và ghi rõ lý do bị chặn | Đưa vào mục chưa hoàn thành |
| "Tôi kiểm rồi, không sao" (không chứng cứ) | Phải kèm chứng cứ lệnh / đầu ra / danh sách | Bổ sung chứng cứ xác minh |
| "Thay đổi này quá nhỏ, không cần lập kế hoạch / không cần qua PLAN-GATE" | Có cần lập kế hoạch hay không xem định nghĩa trúng (nhiều tệp / nhiều bước / sửa nhiều bước), không xem lớn nhỏ; bậc nhẹ cũng phải kiểm tối thiểu | Bổ sung PLAN-GATE |
| "Bỏ qua hoặc bù xác minh sau (sửa xong là tốt / giao trước kiểm sau / đã test tay / chắc không sao)" | Không có chứng cứ thực đo = chưa hoàn thành; chứng cứ phải chạy thực trong lượt hiện tại và thấy đầu ra gốc | Bổ sung chứng cứ xác minh |
| "Tôi biết quy tắc này rồi, không cần đọc lại" | Chỉ cần 1% khả năng áp dụng thì phải nạp reference tương ứng | Bổ sung nạp |
| "Chỉ lần này bỏ qua quy trình" | Quy trình không có ngoại lệ; bỏ qua một lần là mở một kẽ hở | Bổ sung quy trình |
| "Phán định trong tóm tắt nén / bộ nhớ / kết luận cũ đã xác minh rồi, trích thẳng được" | Tóm tắt và bộ nhớ chỉ là bộ đệm, có thể lỗi thời; trước khi trích kết luận về mã phải quay lại mã thực kiểm lại | Quay lại mã thực kiểm lại |
| "Kiểm tĩnh / khẳng định hàm thuần qua rồi thì chức năng bình thường" | Thay đổi có lối vào UI / HTTP bắt buộc xác minh điều khiển thực (xem «Ràng buộc cứng xác minh chức năng bằng người thật» của `execution-safety`) | Bổ sung xác minh người thật |
| Coi "bước này lẽ ra sinh ra X" là đã sinh ra | Báo cáo phải dựa trên kết quả quan sát thực tế của lượt này (đầu ra công cụ / nội dung hiện tại của tệp / trạng thái hiện tại của trang) | Bổ sung kết quả thực đo |
| Chôn thất bại / bỏ qua vào phần cuối hoặc gộp vào "đã hoàn thành" | Thất bại / bỏ qua / không khớp kỳ vọng phải đặt ở câu đầu của báo cáo | Viết lại báo cáo |
| Lặng lẽ thu hẹp / mở rộng / biến đổi phạm vi yêu cầu | Thay đổi phạm vi do người dùng quyết định; làm xong phần còn lại và nói rõ đã sót gì | Khôi phục phạm vi gốc hoặc khai báo tường minh |
| Đoạn cuối là "tôi sẽ…"/danh sách bước tiếp mà kết thúc lượt | Làm ngay bằng công cụ | Thực hiện ngay |

### Hai, loại quá trình (khi kẹt / đổ trách nhiệm)

| Cớ | Tiêu chí | Cấp kích hoạt |
| -------------------- | ------------------------------------------------ | -------- |
| "Vượt quá khả năng" | Đã đi hết 3 phương án độc lập chưa | L1 |
| "Đã thử mọi cách" | Danh sách phương án có < 3 loại không | L2 |
| "Có thể là vấn đề môi trường" | Đã dùng công cụ xác minh chưa (quy kết chưa xác minh = đổ lỗi) | L2 |
| "Cần thêm ngữ cảnh" | Đã tra trước rồi mới hỏi chưa (có công cụ thì tra trước) | L2 |
| "Đây không phải phạm vi của tôi" | Vấn đề có ở ngay trước mắt không (ở trước mắt thì là Owner của nhiệm vụ hiện tại) | L2 |
| "Đề nghị người dùng tự xử lý" | Có thuộc phạm vi nhiệm vụ này phải giao không | L3 |
| "Gần được rồi" | Các mục nghiệm thu đã thỏa thuận có qua hết không | L3 |
| "Tôi không giải quyết được" | Danh sách 7 mục của L3 đã hoàn thành chưa | L4 |
| Coi "nộp lại lệnh một lần nữa" là đổi phương án | Phương án mới có **khác về bản chất** so với lần trước không | L1 |

> Phán định: hễ đóng gói «lười xác minh / không thể xác minh / muốn giao nhanh / không phải việc của tôi» thành «lý do hợp lý», thì xử lý theo hành động của cấp tương ứng; sau khi kích hoạt xử lý như mục chưa hoàn thành, ghi trung thực vào việc tồn đọng của báo cáo thu công, không được hạ cấp một cách im lặng.

---

## Quy tắc mặc định khi xác nhận hết thời gian

| Tình huống | Mặc định khi không có đầu vào |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Chung (không có thỏa thuận riêng) | Tiến hành theo lựa chọn bảo thủ / an toàn nhất và đánh dấu `[超时跳过]` (Agent không chặn chờ; thời điểm phán định ＝ trước khi đầu vào của con người ở vòng tiếp theo đến) |
| Mơ hồ định tuyến (nhiều đường đều được) | Tiến hành theo mục khuyến nghị đã xác minh, phần chưa xác minh giao người dùng |
| Phá hoại (DDL / xóa tệp **không tạm** / ghi đè tệp **không tạm** / ghi hàng loạt) | **Mặc định hủy** (giữ `.bak`, có thể quay lại thử lại); **ưu tiên cao hơn ngoại lệ hạ cấp làm rõ của `execution-safety.md`**, thao tác phá hoại luôn không hạ cấp |
| Xác nhận kế hoạch (tạo / sửa plan xong chờ xác nhận) | **Giữ ở «đang lập kế hoạch», không tự động vào sửa đổi** (plan cấp nhiệm vụ cha phải xác nhận; plan con cùng lô được miễn xác nhận từng lần khi nhiệm vụ cha đã ủy quyền, xem `task-decomposition-and-execution.md` «Thực thi chuỗi nhiệm vụ con theo lô») |
| **Liên quan đến an toàn (chứng thực / quyền / cấu hình sản xuất / không thể hoàn tác)** | **Luôn chờ người dùng xác nhận, không tự động tiến hành** |

> Step 5 dọn dẹp / kiểm tra đọc lại / dọn tệp tạm·test stub do phòng tuyến #6 của lô 7 ủy quyền không nằm trong bảng này. **Im lặng không bằng đồng ý**: không trả lời thì không sinh ủy quyền, chưa được trả lời thì xử lý theo khẩu độ của bảng này, cấm hiểu im lặng là đồng ý rồi tiếp tục.

---

## Graceful Abort (Hủy bỏ êm thấm)

Thực hiện khi người dùng chủ động hủy hoặc gặp chặn không thể phục hồi:

### Quy trình hủy

1. **Xuất tuyên bố hủy**:

   ```
   [ABORT] 中止原因: ___; 当前阶段: ___; 已完成: ___ 项
   ```

2. **Giữ tài sản hoàn tác**:
   - Giữ tất cả `.bak` và tệp sao lưu lịch sử (tối đa 10 phiên bản)
   - \_plan.md ghi `## 状态: 已中止`, điểm ngắt ghi `阶段X / 步骤N / 中止原因`

3. **Dọn tệp tạm**:
   - Xóa test stub / script tạm dùng một lần (không gồm script hàng loạt `tests/s.py`)

4. **Thu công giản lược** (vẫn theo mẫu 5 trường, cấm quay lại one-liner cũ):
   ```
   - 任务：{原任务}（已中止）
   - 完成情况：{完成度% ＋ 状态四态（未验证/局部已验证/有据阻塞）＋ 量化串}
   - 关键决策：{中止原因}
   - 验证证据：{已交付项的证据}
   - 待办：{未完成项 ＋ 恢复方式}
   ```

### Cách khôi phục

- Khôi phục từ `handoff.md` hoặc `## 中断点` của `_plan.md`
- Cách hoàn tác: khôi phục `.bak` từng tệp theo thứ tự ngược → `lint` xác nhận (`.bak` là bản sao lưu mới nhất, số càng lớn càng cũ, giữ tối đa 10 phiên bản)

---

## Đường cơ sở thử lại khi thất bại

| Loại thất bại | Thử lại tối đa | Ghi chú |
| --------------- | -------- | ------------------ |
| Loại an toàn/dữ liệu | 0 | Nâng cấp ngay, không thử lại |
| Loại Lint/cú pháp | 3 | — |
| Thất bại loại xác minh | 2 | — |
| Thất bại loại môi trường | 1 | Thử lại xong thì nâng cấp |
| Quy tắc nghiệp vụ không rõ | 0 | Xin đầu vào từ người dùng |
| Loại mạng/dịch vụ từ xa | 2 | Trước thao tác ghi phải xác nhận tính lũy đẳng |

Nếu bảng hoàn tác thất bại của các reference khác mâu thuẫn với đường cơ sở này, lấy đường cơ sở này làm chuẩn.

**Hội tụ nguồn đơn (chống phình 21 bảng đồng cấu)**: bảng «cơ chế hoàn tác khi thất bại» trong các mẫu kỹ năng con **chỉ liệt kê mục khác biệt** (mục tiêu hoàn tác / giới hạn / đường nâng cấp riêng của kỹ năng đó); **khẩu độ chung (số lần thử lại tối đa của từng loại thất bại) lấy mục này làm nguồn duy nhất** — trong mẫu cấm nhắc lại số liệu đường cơ sở, cấm viết lại câu con trỏ lặp kiểu «khi mâu thuẫn với đường cơ sở thử lại thất bại của SKILL.md thì lấy đường cơ sở làm chuẩn». Khẩu độ kiểm tra sức khỏe: các mục kiểm tra sức khỏe kỹ năng do bên tiếp nhận tự dựng (như nhóm «dòng lặp giữa các tệp») phải có 0 lần trúng (tiêu đề bảng đồng cấu và câu con trỏ lặp không tính).

---
## Vòng lặp và hội tụ

| Tham số | Giá trị mặc định |
| ---------------- | ------------------------------ |
| Số vòng lặp mặc định | 3 |
| Số vòng tối đa an toàn | 6 |
| Số điểm thay đổi tối đa mỗi vòng | 3 |
| Cầu chì thất bại | Cùng một Bug chưa sửa được sau 2 vòng → đánh dấu là hạn chế đã biết |
| Phát hiện lợi ích thấp | 2 vòng liên tiếp chỉ tinh chỉnh P2 → đề nghị kết thúc sớm |

Logic hội tụ: hoàn thành chức năng cuối cùng và kiểm thử đạt → kết thúc bình thường; không có chức năng cuối cùng nhưng đạt số vòng mặc định và kiểm thử đạt → kết thúc theo mặc định; đạt số vòng tối đa an toàn → buộc kết thúc Wave hiện tại, xuất danh sách chưa hoàn thành (tác vụ dài chuyển sang Wave kế tiếp / ghi `handoff.md` để làm tiếp, sản phẩm của Wave đã xác minh không bị quay lui về 0); 2 vòng liên tiếp chỉ ở mức P2 → đề nghị kết thúc.

**Số vòng không phân hạng**: các hạng nhẹ / thông thường / phức tạp / dự án lớn dùng chung một mức vòng lặp cơ sở (mặc định 3 / giới hạn an toàn 6 / mỗi điểm gãy 3). Hạng chỉ quyết định **độ sâu xác minh và tự kiểm tra**, không thay đổi ngân sách thử lại — hạng nhẹ không được lấy lý do "thay đổi nhỏ" để thử lại vô hạn, dự án lớn cũng không được vượt quá 6 vòng trong một Wave; số vòng chỉ tính theo "một điểm gãy", không cộng dồn giữa các Wave. "Cầu chì thất bại (cùng một Bug 2 vòng → đánh dấu hạn chế đã biết)" và số vòng là **hai chiều khác nhau**: cầu chì tính theo chữ ký lỗi (cùng chữ ký 2 vòng thì dừng hướng đó), số vòng tính theo ngân sách điểm gãy (3 vòng); khi cầu chì kích hoạt trước thì lấy cầu chì làm chuẩn.

**Hạng mục nghiệm thu không sinh sôi (L1)**: tự kiểm tra/hội tụ **không được thêm** hạng mục nghiệm thu chưa được thống nhất khi bắt đầu nhiệm vụ; cấm dùng "đối chiếu ngẫu nhiên số lượng lớn / chạy lặp cùng một bài kiểm thử / lại cử người xác nhận" để tạo vẻ chăm chỉ hoặc làm màu "khép kín vòng". **Số lần gọi công cụ, số vòng tự kiểm tra và độ dài đầu ra đều không phải là mức độ hoàn thành**. **Ngoại lệ** (trường hợp duy nhất được thêm kiểm tra): xuất hiện tín hiệu thất bại mới, có thay đổi thực tế, hoặc tồn tại yêu cầu đã thống nhất từ đầu nhiệm vụ nhưng chưa được bao phủ. Cấm diễn đạt **đạt cục bộ** thành "hoàn thành / 100%".

**Xác định chức năng cuối cùng (L1)**: khi chức năng cuối cùng của nhiệm vụ đã hoàn thành và kiểm thử cốt lõi đạt, xác định nhiệm vụ kết thúc bình thường — **Wave đã xác minh không bị quay lui về 0** (vấn đề mới phát hiện sau đó thì mở nhiệm vụ mới để sửa, không ảnh hưởng đến việc xác định bàn giao lần này); cấm phủ nhận bàn giao đã hoàn thành vì lý do "vẫn có thể tối ưu thêm". **Định nghĩa chức năng cuối cùng** lấy từ yếu tố thứ 4 của "Mục tiêu" trong khung plan #1 (mô tả một câu có thể xác minh + giá trị nhị phân có/không); nếu thiếu trường này, giai đoạn lập kế hoạch phải xác nhận với người dùng định nghĩa một câu, cấm phán đoán hội tụ theo cảm giác "chắc là xong rồi".

---

## Phân loại nhiệm vụ (Tuyến chính / Tuyến phụ / Siêu nhiệm vụ)

**Phân biệt ba trục (không thay thế nhau)**: "Phân loại nhiệm vụ" (mục này: thuộc tuyến chính/tuyến phụ) / "Hạng cường độ" (`agent-reasoning-patterns.md`, phân hạng cường độ chuỗi tư duy: độ sâu chuỗi suy luận) / "Loại nhiệm vụ" (`execution-safety.md`, phương pháp luận giải bài: lựa chọn cách đánh).

| Loại | Tính vào tuyến chính | Tiêu chuẩn nghiệm thu |
| --- | --- | --- |
| Tuyến chính (không tiền tố) | Có | Giá trị người dùng rõ ràng + có thể nghiệm thu độc lập |
| Tuyến phụ ([优化]/[治理]/[扩展]) | Không | Không ảnh hưởng đến xác định tuyến chính |

**Thứ tự xác định (từ trên xuống, lấy mục khớp đầu tiên)**:

1. **Siêu nhiệm vụ (N/A)**: chỉ đọc hoặc không có sản phẩm độc lập — truy vấn thông tin, khảo sát, trình diễn, rà soát kiểm toán, **bảo trì thường nhật không có sản phẩm** (xây lại chỉ mục/lưu trữ/tuần tra định kỳ). Xuất `主线:N/A（元任务）`, **cấm bịa số tuyến chính** cho đủ số.
2. **Tuyến chính**: sản phẩm bàn giao loại **thực thi** do người dùng yêu cầu rõ ràng, có sản phẩm độc lập và được nghiệm thu (gồm chỉnh đốn quy tắc/hệ thống, quản trị hàng loạt, công cụ script, v.v.).
3. **Tuyến phụ**: các trường hợp còn lại — gắn tiền tố `[优化]`/`[治理]`/`[扩展]`, ghi vào tiêu đề plan hoặc cột ghi chú của danh sách tệp.

**Xác định tuyến chính (tính vào vs không tính vào)**:

| Tiêu chí | Tính vào tuyến chính | Không tính vào |
| --- | --- | --- |
| Sản phẩm bàn giao cốt lõi do người dùng yêu cầu rõ ràng (có sản phẩm độc lập) | ✅ | |
| Hạng mục phụ thuộc bắt buộc để hoàn thành sản phẩm tuyến chính | ✅ | |
| Sửa kèm lỗi không liên quan | | ❌ |
| Thuần tái cấu trúc / thống nhất phong cách / viết bổ sung tài liệu | | ❌ |
| Đã gắn tiền tố `[优化]`/`[治理]`/`[扩展]` | | ❌ |

- **Giới hạn trên của tuyến chính (cấm sinh sôi)**: tổng số tuyến chính ＝ số mục được thống nhất tính vào tuyến chính khi bắt đầu nhiệm vụ; mục mới thêm trong khi triển khai phải **ghi rõ nguồn + lý do và công bố khi kết thúc** (người dùng có thể phủ quyết), mục không ghi thì không tính.
- **Tiêu chí tối thiểu của một mục tuyến chính**: có thể nghiệm thu độc lập (có sản phẩm rõ ràng hoặc thay đổi hành vi có thể khẳng định) + tương ứng giá trị người dùng; thiếu một trong hai thì hạ xuống tuyến phụ.
- **Bằng chứng nghiệm thu và khẩu độ "đã xác minh"**: loại bằng chứng ＝ lệnh + đầu ra／báo cáo kiểm thử／khẳng định DOM + các bước／phản hồi API; mục tuyến chính còn có thể dùng **xác nhận của người dùng** (loại thứ 5, riêng cho tuyến chính); mỗi mục tuyến chính phải có ít nhất một loại; **số vòng tự kiểm tra và số lần gọi công cụ không cấu thành bằng chứng nghiệm thu**. Xác định `已验证` (khẩu độ tử số của chuỗi định lượng): mục tuyến chính đó có đủ bằng chứng (≥1 loại) **và** trạng thái bốn trạng thái ∈ {已完成, 局部已验证}; khi có mục "局部已验证" thì chuỗi định lượng phải chú thích (ví dụ `2/3（1 项局部已验证）`); các mục `未验证`/`有据阻塞` tính vào mẫu số, không tính vào tử số, và liệt kê trong "Việc tồn đọng" ở phần kết thúc.
- **Nghĩa vụ của tuyến phụ**: tuyến phụ đã hoàn thành phải có ≥1 bằng chứng tối thiểu (không đưa vào chuỗi định lượng); tuyến phụ chưa hoàn thành đưa vào "Việc tồn đọng" ở phần kết thúc và ghi rõ là tuyến phụ.
- **Khi chưa chắc về phân loại**: mục không thể xác định có phải "sản phẩm cốt lõi của người dùng" hay không ⇒ **không tính vào tuyến chính**, và liệt kê trong "Việc tồn đọng" của báo cáo kết thúc để người dùng quyết định.

---

## Gắn nhãn bốn trạng thái (L1)

Khi bàn giao/chuyển giao, trạng thái phải thuộc một trong bốn trạng thái và kèm bằng chứng tương ứng:

| Trạng thái | Xác định | Yêu cầu bằng chứng |
| --- | --- | --- |
| `未验证` | Chỉ có thiết kế/kế hoạch, các khẳng định về vận hành còn thiếu bằng chứng | Nêu rõ loại lỗ hổng (không có điểm vào/không có dữ liệu/môi trường không truy cập được/chưa đo thực tế) |
| `局部已验证` | Một phần nghiệm thu đạt, vẫn còn các mục chưa hoàn thành rõ ràng | Liệt kê mục đã đạt + mục chưa đạt |
| `已完成` | Nghiệm thu **mục tiêu thực tế lần này** thành lập toàn bộ (không đồng nghĩa với đảm bảo thành công cho các nhiệm vụ cùng loại trong tương lai) | Toàn bộ bằng chứng nghiệm thu |
| `有据阻塞` | Nêu **sự thật đã kiểm tra + đường đã loại trừ + vấn đề còn lại + hành động mở khóa tối thiểu** | Đủ bốn yếu tố; cấm chỉ báo "bị kẹt" |

Cấm dùng các cách nói mơ hồ như "gần xong rồi/chắc là hoàn thành" để che các mục chưa hoàn thành; tác vụ dài có thể kèm phần trăm hoàn thành nhưng không được thay thế bốn trạng thái.

---

## Tiêu chuẩn nghiệm thu

| Chiều kiểm tra | Mục kiểm tra | Tiêu chí xác định |
| ---------- | -------------------------------------- | ------------------------------------------------- |
| Tính đầy đủ chức năng | Toàn bộ chức năng bắt buộc chạy được | Toàn bộ chức năng bắt buộc chạy được |
| Chất lượng mã | Không có vấn đề mã mức chặn | Không có vấn đề mã mức chặn |
| Build đạt | Biên dịch/chạy thành công | Trạng thái build là thành công |
| Phủ kiểm thử | Đường dẫn cốt lõi có kiểm thử | Đường dẫn cốt lõi có ca kiểm thử |
| Tuân thủ quy phạm | Karpathy + quy phạm dự án | Không vi phạm quy phạm |
| Truy vết | Ghi chép thay đổi đầy đủ | Có thể tra cứu tệp thay đổi và phạm vi ảnh hưởng |
| Nhất quán logic | Ánh xạ yêu cầu→mã đầy đủ | Quan hệ ánh xạ yêu cầu→mã đầy đủ và truy vết được |
| Tác vụ dài đáng tin cậy | Có điểm kiểm tra + không giấu mục chưa xác minh/chi tiết thất bại một phần | Có tệp handoff/trạng thái; bàn giao kèm mục chưa xác minh và chi tiết thất bại một phần |

---

## Bắt buộc công bố mục chưa xác minh (L0)

Trong bàn giao, mọi mục không thể xác minh, xử lý hạ cấp hoặc thất bại một phần của tác vụ dài đều phải được liệt kê rõ trong "Hạn chế đã biết/Mục chưa xác minh/Chi tiết thất bại một phần", cấm giấu. Tác vụ dài còn phải đính kèm "Đã hoàn thành (kèm bằng chứng) + Chưa hoàn thành (bước tiếp theo) + Vị trí điểm kiểm tra". Xác minh không khai báo loại bằng chứng được coi là chưa hoàn thành (xem SKILL.md Step 4).

Bốn ràng buộc cứng đi kèm:

- **Phải ghi loại lỗ hổng**: mỗi mục chưa xác minh ghi rõ loại lỗ hổng (không có điểm vào / không có dữ liệu / môi trường không truy cập được / chưa đo thực tế), không được chỉ viết "chưa xác minh".
- **Khẳng định định lượng phải kèm khẩu độ**: khẳng định có "toàn bộ / đều / N cái / không còn sót" phải kèm liệt kê hoặc khẩu độ đo thực tế toàn lượng (lệnh quét + số lần khớp); không có khẩu độ thì hạ xuống thành phát biểu lấy mẫu.
- **Khẳng định không sửa**: viết "những thứ không được sửa thì không sửa" thành khẳng định có thể kiểm chứng (như "tệp kiểm thử không bị sửa", "tệp được bảo vệ khớp từng byte"), cấm mặc định bỏ qua.
- **Vệ sinh probe và sản phẩm**: probe tạm / script dùng một lần kết thúc theo trình tự "tạo → dùng → xóa → **chạy lại nghiệm thu ở trạng thái nguyên bản**"; không được nghiệm thu khi probe vẫn còn; sản phẩm bàn giao lẫn tệp ngoài phạm vi ⇒ **tạo lại** chứ không chỉ xóa cho xong.
