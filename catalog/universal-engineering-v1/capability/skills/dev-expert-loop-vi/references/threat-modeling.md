# Mô hình hóa mối đe dọa & An ninh chuỗi cung ứng (Threat Modeling & Supply Chain Security)

> **Định vị**: Đưa bảo mật lên tuyến đầu ngay từ giai đoạn phát triển — **Mô hình hóa mối đe dọa** (nhận diện có hệ thống "kẻ tấn công sẽ xâm nhập bằng cách nào", lập danh sách mối đe dọa và biện pháp giảm thiểu trước khi thiết kế / cải tạo) và **An ninh chuỗi cung ứng** (thẩm định, khóa phiên bản và kiểm toán trước khi đưa phụ thuộc vào dự án). Tải tài liệu này khi thiết kế hệ thống mới, cải tạo tính năng nhạy cảm, đưa vào phụ thuộc bên thứ ba, hoặc rà soát bảo mật (phối hợp với `code-review`).
> **Kích hoạt**: "mô hình hóa mối đe dọa", "STRIDE", "thiết kế bảo mật", "bề mặt tấn công", "tính năng này có an toàn không", "kiểm toán phụ thuộc", "an ninh chuỗi cung ứng", "SBOM", "npm audit", "composer audit", "thẩm định thư viện bên thứ ba".
> **Nguyên tắc bất di bất dịch**: **Mô hình hóa mối đe dọa là hoạt động thiết kế, không phải điền biểu mẫu tuân thủ**; **thẩm định trước khi đưa phụ thuộc vào dự án, không phải cài xong rồi mới tính**; **các mối đe dọa mức độ cao chưa được giảm thiểu bắt buộc phải công bố tường minh khi bàn giao**.

## Phần 1: Mô hình hóa mối đe dọa

### Bước 1: Vẽ sơ đồ luồng dữ liệu (DFD)

Vẽ luồng dữ liệu của hệ thống / tính năng trước rồi mới bàn đến mối đe dọa. Các thành phần tối thiểu:

- **Ranh giới tin cậy**: Vùng nào đáng tin cậy (như nội bộ phía máy chủ), vùng nào không đáng tin cậy (như client trên mạng công cộng, callback từ bên thứ ba)
- **Nút xử lý**: Dịch vụ, hàm, lưu trữ
- **Luồng dữ liệu**: Dữ liệu đến từ đâu, đi tới đâu, đi qua những bước xử lý nào
- **Lưu trữ**: Cơ sở dữ liệu, bộ nhớ đệm (cache), tệp tin, nhật ký (log)

Truy vấn thông tin chỉ đọc / tác vụ đơn giản có thể vẽ phiên bản rút gọn (một chuỗi yêu cầu + ranh giới tin cậy); hệ thống phức tạp bắt buộc phải vẽ đầy đủ DFD rồi mới sang bước 2.

### Bước 2: Rà soát mối đe dọa theo từng nhóm STRIDE

Với mỗi luồng dữ liệu / nút xử lý, lần lượt đặt câu hỏi "có thể bị tấn công không" theo 6 nhóm STRIDE:

| Nhóm | Mối đe dọa | Câu hỏi điển hình | Biện pháp giảm thiểu phổ biến |
| ---- | ---- | -------- | -------- |
| Spoofing (Giả mạo) | Mạo danh danh tính | Ai có thể giả mạo người dùng / dịch vụ / IP nguồn? | Xác thực, chữ ký số, kiểm tra nguồn gốc |
| Tampering (Giả sửa) | Dữ liệu bị sửa đổi | Dữ liệu có thể bị sửa đổi khi truyền tải / lưu trữ không? | Kiểm tra tính toàn vẹn, chữ ký số, lưu trữ chống sửa đổi |
| Repudiation (Chối bỏ) | Phủ nhận thao tác | Có thể chối bỏ việc đã thực hiện một thao tác nào đó không? | Nhật ký kiểm toán, chữ ký số, bằng chứng chống chối bỏ |
| Information Disclosure (Tiết lộ thông tin) | Rò rỉ dữ liệu | Dữ liệu nhạy cảm có bị đọc vượt quyền / rò rỉ qua log không? | Đặc quyền tối thiểu, mã hóa, che giấu dữ liệu, lọc log |
| Denial of Service (Từ chối dịch vụ) | Dịch vụ ngừng hoạt động | Có thể bị gửi yêu cầu ồ ạt làm quá tải / đánh sập không? | Giới hạn tốc độ, hạn mức, thời gian chờ, hoạch định dung lượng |
| Elevation of Privilege (Leo thang đặc quyền) | Vượt quyền / leo thang quyền | Quyền thấp có thể thực thi thao tác của quyền cao không? | Kiểm tra phân quyền, phòng thủ theo chiều sâu, đặc quyền tối thiểu |

**Định dạng đầu ra** (mỗi mối đe dọa một mục):

```
- Mối đe dọa: [Mã T1] [Nhóm] [Mô tả trong một câu]
  Vị trí luồng dữ liệu: [Thành phần DFD nào]
  Tác động: [Mức độ nghiêm trọng của hậu quả Cao/Trung bình/Thấp]
  Độ khó khai thác: [Cao/Trung bình/Thấp]
  Giảm thiểu: [Biện pháp tương ứng + áp dụng ở khâu nào]
  Xác minh: [Cách chứng minh biện pháp giảm thiểu có hiệu lực]
```

### Bước 3: Xếp hạng và giảm thiểu mối đe dọa

- Sắp xếp theo `Tác động × Độ khó khai thác`, ưu tiên giảm thiểu mức độ cao (tác động cao + độ khó thấp) trước
- Biện pháp giảm thiểu phải gắn vào **khâu mã nguồn / cấu hình / quy trình cụ thể**, không viết chung chung sáo rỗng ("bảo vệ an toàn tốt" là vô nghĩa; "API đăng nhập giới hạn 5 lần/phút + mã xác thực" mới có giá trị)
- Mỗi biện pháp giảm thiểu kèm theo phương thức xác minh: unit test / rà soát mã nguồn / kiểm thử tấn công thủ công / quét bảo mật
- **Mối đe dọa mức độ cao không thể giảm thiểu / tạm thời chưa giảm thiểu**: Bắt buộc phải công bố tường minh khi bàn giao (xem mục "Bắt buộc công bố các hạng mục chưa được xác minh" trong SKILL.md)

### Bước 4: Phối hợp với rà soát mã nguồn

- Đầu ra của mô hình mối đe dọa đóng vai trò danh sách kiểm tra bảo mật đầu vào cho `code-review`: khi rà soát phải đối chiếu từng mục xem biện pháp giảm thiểu đã thực sự được triển khai hay chưa
- Phát hiện thiếu biện pháp giảm thiểu → ghi nhận là lỗi bảo mật, xuất kết quả theo phân cấp vấn đề rà soát
- Các mối đe dọa Web phổ biến (XSS / CSRF / SQL Injection / vượt quyền) đã có danh sách chuyên biệt: CMS / PHP xem `cms-development`, frontend xem `frontend-design`, cơ sở dữ liệu xem `mysql-database`; chuyên mục này phụ trách **cấp hệ thống** (ranh giới tin cậy, chuỗi leo thang đặc quyền, DoS) và **bề mặt tấn công kiểu mới**

### Bước 5: Phân loại dữ liệu và ánh xạ tuân thủ

Phân cấp dữ liệu ngay từ giai đoạn thiết kế, đối chiếu biện pháp theo từng cấp độ để tránh "mã hóa/giải mã đồng loạt cứng nhắc" hoặc "lưu trữ trần dữ liệu cực kỳ nhạy cảm":

| Cấp độ | Định nghĩa | Biện pháp tối thiểu |
| - | - | - |
| L1 Công khai | Có thể công khai ra bên ngoài | Kiểm tra tính toàn vẹn |
| L2 Nội bộ | Chỉ hiển thị nội bộ | Kiểm soát truy cập + mã hóa khi truyền tải |
| L3 Nhạy cảm | Thông tin cá nhân / bí mật kinh doanh | Mã hóa khi lưu trữ + đặc quyền tối thiểu + che giấu dữ liệu trong log + kiểm toán |
| L4 Cực kỳ nhạy cảm | Thông tin xác thực / thanh toán / sức khỏe / sinh trắc học | Toàn bộ biện pháp L3 + miền khóa riêng biệt + thời hạn lưu giữ + kiểm tra chéo 2 người khi truy cập |

Ba câu hỏi bắt buộc phải trả lời (trả lời riêng cho từng loại dữ liệu, không được chỉ trả lời một lần gộp chung cho toàn hệ thống):

1. **Dữ liệu này thuộc cấp độ nào?** (Xác định theo bảng trên; khi chưa chắc chắn thì **lấy theo mức nghiêm ngặt hơn ở cấp cao hơn một bậc**)
2. **Lưu giữ bao lâu?** (Nêu rõ thời hạn lưu giữ và hành động khi hết hạn: xóa / ẩn danh hóa / lưu trữ dài hạn)
3. **Xóa như thế nào / Xuất dữ liệu như thế nào?** (Việc xóa có bao gồm bản sao lưu và log không; khi xuất có che giấu thông tin nhạy cảm không)

- Ánh xạ tuân thủ: Khi liên quan đến thông tin cá nhân, đối chiếu 4 năng lực "có thể truy cập, có thể chỉnh sửa, có thể xóa, có thể xuất", đưa ra kết luận cho từng mục (Có / Không / Không áp dụng + lý do).
- Hệ thống chưa thực hiện phân cấp phải ghi chú tường minh "Dữ liệu chưa được phân loại", không được viện cớ "chưa có yêu cầu tuân thủ" để bỏ qua (nhất quán với nguyên tắc bất di bất dịch: các hạng mục chưa được giảm thiểu bắt buộc phải công bố).
- Phối hợp với `llm-application-security.md`: Ranh giới trước khi dữ liệu đi vào ngữ cảnh mô hình được xử lý theo sơ đồ ranh giới tin cậy trong tệp tham chiếu đó.

## Phần 2: An ninh chuỗi cung ứng

### Bước 1: Cổng kiểm soát thẩm định trước khi đưa phụ thuộc vào dự án

Trước khi đưa vào phụ thuộc mới (npm / composer / pip / maven và các công cụ tương tự), hãy trả lời trước:

| Hạng mục kiểm tra | Tiêu chuẩn đạt |
| ------ | -------- |
| Tính cần thiết | Có thể tự triển khai bằng thư viện chuẩn / phụ thuộc hiện có không? |
| Nguồn gốc | Nguồn chính thức? Độ tin cậy của tác giả? Số Star / mức độ duy trì tích cực / thời gian phát hành gần nhất? |
| Giấy phép | Giấy phép có tương thích với dự án không (MIT/Apache thường thoáng, GPL cần đánh giá)? |
| Lỗ hổng đã biết | Tra cứu thông báo chính thức / cơ sở dữ liệu lỗ hổng, phiên bản hiện tại có lỗ hổng nghiêm trọng nào chưa được vá không? |
| Phụ thuộc bắc cầu | Cây phụ thuộc có kéo theo các phụ thuộc gián tiếp không cần thiết / đáng ngờ không? |
| Kịch bản cài đặt | Quá trình cài đặt có phát sinh yêu cầu mạng / thực thi mã đáng ngờ không? |

**Sau khi quyết định đưa vào**: Khóa chính xác phiên bản (`package-lock.json` / `composer.lock` / `pip freeze`), nghiêm cấm phiên bản thả nổi đi vào bản dựng production.

### Bổ sung Bước 1: Đánh giá lạm dụng phụ thuộc (rủi ro "quá nặng" ngoài yếu tố bảo mật)

Thẩm định ở Bước 1 trả lời câu hỏi "phụ thuộc này **có an toàn không**", mục này trả lời "phụ thuộc này **có đang quá nhiều không**" — chỉ đưa vào khi đạt cả hai.

| # | Chiều đánh giá | Tiêu chí phán đoán | Hành động khi vi phạm |
| --- | --- | --- | --- |
| 1 | Mức độ tập trung phụ thuộc | Đưa vào ≥ 2 thư viện cùng loại cho một năng lực, hoặc một phụ thuộc đơn lẻ xuất hiện ở ≥ 3 điểm gọi trên luồng trọng yếu | Hợp nhất các thư viện cùng loại; bọc lớp thích ứng (có thể thay thế) cho luồng trọng yếu |
| 2 | Phụ thuộc điểm đơn | Khi phụ thuộc này ngừng bảo trì / bị khóa phiên bản / nguồn gốc ngừng cung cấp, tính năng dự án lập tức tê liệt | Ghi vào sổ theo dõi nợ kỹ thuật (`technical-strategy.md`), đồng thời đánh giá phương án thay thế hoặc chi phí tự triển khai |
| 3 | Chi phí rút lui | Thay thế phụ thuộc này cần sửa > 10 điểm gọi, hoặc ảnh hưởng đến cấu trúc dữ liệu / định dạng lưu trữ bền vững | Thêm lớp trừu tượng trước rồi mới mở rộng sử dụng; nếu đã dùng rộng rãi thì ghi sổ theo dõi và hạn chế thêm điểm gọi mới |
| 4 | Rủi ro bị khóa chặt | Sử dụng API độc quyền của nền tảng đám mây / nhà cung cấp, SDK mã nguồn đóng, định dạng không thể xuất | Ghi lại lộ trình di trú và phương án xuất dữ liệu; không thể xuất → xếp vào rủi ro cao và công bố tường minh |
| 5 | Phình to phụ thuộc bắc cầu | Quy mô `node_modules` / `vendor` tăng nhanh rõ rệt hơn tốc độ tăng trưởng tính năng | Rà soát phụ thuộc bắc cầu, loại bỏ các phụ thuộc gián tiếp không cần thiết |

**Ngưỡng và phân công**: Chạm bất kỳ tiêu chí 2 / 3 / 4 nào → ghi vào sổ theo dõi và đưa ra lộ trình rút lui; chạm 1 / 5 → ưu tiên chấn chỉnh ngay trong lần đưa vào này (không trì hoãn). Phân công với "Ba điều kiện nền tảng hóa" trong `technical-strategy.md`: ba điều kiện phán đoán "**khi nào** trừu tượng hóa", còn mục này phán đoán "phụ thuộc **có quá nặng** đến mức cần trừu tượng hóa hay không".

### Bước 2: Kiểm toán phụ thuộc (thường xuyên hóa)

| Hệ sinh thái | Lệnh kiểm toán | Tần suất |
| ---- | -------- | ---- |
| Node.js | `npm audit` / `npm audit fix --dry-run` | Mỗi lần thay đổi phụ thuộc + định kỳ |
| PHP / Composer | `composer audit` | Mỗi lần thay đổi phụ thuộc + định kỳ |
| Python | `pip-audit` | Mỗi lần thay đổi phụ thuộc + định kỳ |
| Java / Maven | `mvn dependency-check` / OWASP DC | Mỗi lần thay đổi phụ thuộc + định kỳ |
| Go | `govulncheck` | Mỗi lần thay đổi phụ thuộc + định kỳ |

Khi kiểm toán phát hiện lỗ hổng mức độ cao: đánh giá khả năng tiếp cận thực tế (có nằm trên đường tấn công không) → ưu tiên nâng cấp để vá lỗi → khi không thể nâng cấp thì ghi nhận là **giới hạn đã biết** và công bố khi bàn giao, tuyệt đối không được âm thầm bỏ qua.

### Bước 3: SBOM và truy xuất nguồn gốc

- Các đợt bàn giao quan trọng (phát hành ra bên ngoài, đưa lên production) phải tạo SBOM (Danh mục vật liệu phần mềm): `syft` / `cyclonedx-bom` / `trivy` và các công cụ tương tự
- Ghi nhận nguồn gốc và căn cứ khóa phiên bản đối với các phụ thuộc trọng yếu, giúp nhanh chóng khoanh vùng phạm vi ảnh hưởng sau khi có thông báo lỗ hổng
- Xác minh chữ ký tệp nhị phân / gói cài đặt: sau khi tải về phải đối chiếu mã kiểm tra (checksum) / chữ ký chính thức, nghiêm cấm tin tưởng nguồn chưa được xác minh

### Bước 4: Tuyến phòng thủ chuỗi cung ứng CI/CD

- Pipeline dựng bản dựng phải khóa phiên bản phụ thuộc (bắt buộc xác minh lockfile, nghiêm cấm trôi phiên bản lockfile)
- Bổ sung bước kiểm toán phụ thuộc vào pipeline: cổng chặn làm lỗi bản dựng (fail build) khi có lỗ hổng mức độ cao hoặc yêu cầu phê duyệt thủ công để cho qua
- Đặc quyền tối thiểu: cấp thông tin xác thực CI theo nhu cầu thực tế, không dùng Token vạn năng; các Action / plugin bên thứ ba phải được thẩm định rồi mới tích hợp (phối hợp với `code-review`)

## Mẫu đầu ra

```
## Báo cáo Mô hình hóa mối đe dọa / An ninh chuỗi cung ứng

**Phạm vi**: [Phạm vi hệ thống / tính năng / luồng dữ liệu]
**Ranh giới tin cậy**: [Vùng nào đáng tin cậy / không đáng tin cậy]
**Danh sách mối đe dọa**: [T1..Tn, gồm nhóm, vị trí, tác động, độ khó, biện pháp giảm thiểu, xác minh]
**Hạng mục mức độ cao chưa được giảm thiểu**: [Công bố tường minh + nguyên nhân + hành động khuyến nghị]
**Kết luận thẩm định phụ thuộc**: [Đưa vào / Từ chối / Đưa vào có điều kiện + căn cứ]
**Kết quả kiểm toán phụ thuộc**: [Lệnh + tóm tắt đầu ra + hành động xử lý]
**SBOM / Truy xuất nguồn gốc**: [Sản phẩm được tạo / tệp khóa phiên bản / kết quả xác minh chữ ký]
```

## Xử lý dự phòng khi thất bại

| Loại thất bại | Hành động |
| -------- | ---- |
| Không thể xác định độ tin cậy nguồn gốc phụ thuộc | Đánh dấu "Chờ đánh giá thủ công", không tự động đưa vào production |
| Lỗ hổng không thể vá và đường tấn công có thể tiếp cận | Nâng cấp thành hạng mục mức độ cao chưa được giảm thiểu, công bố tường minh khi bàn giao và đưa ra khung thời gian giảm thiểu |
| Không thể xác minh biện pháp giảm thiểu mối đe dọa | Ghi chú thiếu phương thức xác minh, đưa vào danh sách theo dõi rà soát, không tuyên bố là đã được giảm thiểu |
| Công cụ kiểm toán không khả dụng | Thay thế bằng thông báo lỗ hổng chính thức / đối chiếu phiên bản phụ thuộc, nêu rõ khoảng trống công cụ |
